// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package blobstore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/workspace"
)

const (
	// EnvMaxBlobBytes configures the maximum single blob size accepted by streaming PutReader/Open.
	EnvMaxBlobBytes = "GFORGE_MAX_BLOB_BYTES"
	// DefaultMaxBlobBytes is the default 2 GiB streaming blob size limit.
	DefaultMaxBlobBytes  = int64(2 << 30)
	streamSpillThreshold = int64(4 << 20) // 4 MiB RAM spill threshold
)

// StreamingBlobStore is an optional BlobStore extension that streams uploads from an io.Reader
// without buffering multi-megabyte payloads in memory.
type StreamingBlobStore interface {
	BlobStore
	PutReader(ctx context.Context, r io.Reader, size int64, filename, mimeType string) (BlobMeta, error)
}

var (
	_ StreamingBlobStore = (*DirStore)(nil)
	_ StreamingBlobStore = (*HTTPStore)(nil)
	_ StreamingBlobStore = (*S3Store)(nil)
)

// MaxBlobBytes returns the active maximum blob byte cap from GFORGE_MAX_BLOB_BYTES,
// defaulting to 2 GiB when unset or invalid.
func MaxBlobBytes() int64 {
	raw := strings.TrimSpace(os.Getenv(EnvMaxBlobBytes))
	if raw == "" {
		return DefaultMaxBlobBytes
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		return DefaultMaxBlobBytes
	}
	return v
}

type tempFileReadSeekCloser struct {
	mu     sync.Mutex
	f      *os.File
	path   string
	closed bool
}

func (t *tempFileReadSeekCloser) Read(p []byte) (int, error) {
	return t.f.Read(p)
}

func (t *tempFileReadSeekCloser) Seek(offset int64, whence int) (int64, error) {
	return t.f.Seek(offset, whence)
}

func (t *tempFileReadSeekCloser) Close() error {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return nil
	}
	t.closed = true
	f := t.f
	p := t.path
	t.mu.Unlock()

	var firstErr error
	if f != nil {
		firstErr = f.Close()
	}
	if p != "" {
		if rmErr := os.Remove(p); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) && firstErr == nil {
			firstErr = rmErr
		}
	}
	return firstErr
}

// readVerifiedStream reads body up to maxBytes, keeping payloads <= 4 MiB in memory and
// spilling larger payloads to a self-cleaning temp file while verifying SHA-256 on the fly.
func readVerifiedStream(
	body io.Reader,
	expectedSHA string,
	maxBytes int64,
	contentTypeHeader string,
) (io.ReadSeekCloser, int64, string, error) {
	if maxBytes <= 0 {
		maxBytes = MaxBlobBytes()
	}
	spillCap := min(streamSpillThreshold, maxBytes)
	h := sha256.New()
	limited := io.LimitReader(body, maxBytes+1)

	var mem bytes.Buffer
	nMem, err := io.Copy(&mem, io.TeeReader(io.LimitReader(limited, spillCap+1), h))
	if err != nil {
		return nil, 0, "", err
	}
	if nMem > maxBytes {
		return nil, 0, "", domain.InvalidInputError(fmt.Sprintf("remote blob %s exceeds %d byte limit", expectedSHA, maxBytes), nil)
	}

	var (
		total = nMem
		sniff []byte
		rc    io.ReadSeekCloser
	)
	if nMem <= spillCap {
		data := mem.Bytes()
		sniff = data[:min(512, len(data))]
		rc = &bytesReadSeekCloser{Reader: bytes.NewReader(data)}
	} else {
		tmp, sErr := spillStreamToTempFile(mem.Bytes(), limited, h, maxBytes)
		if sErr != nil {
			return nil, 0, "", sErr
		}
		total = tmp.total
		sniff = tmp.sniff
		rc = tmp.rsc
	}

	actual := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(actual, expectedSHA) {
		_ = rc.Close()
		return nil, 0, "", domain.ConflictError(fmt.Sprintf("remote blob %s sha256 mismatch (got %s)", expectedSHA, actual), nil)
	}
	mt := strings.TrimSpace(contentTypeHeader)
	if mt == "" {
		mt = http.DetectContentType(sniff)
	}
	return rc, total, mt, nil
}

type spilledResult struct {
	rsc   io.ReadSeekCloser
	total int64
	sniff []byte
}

func spillStreamToTempFile(initial []byte, rest io.Reader, h io.Writer, maxBytes int64) (spilledResult, error) {
	tmp, err := os.CreateTemp("", "gforge-blob-read-*")
	if err != nil {
		return spilledResult{}, fmt.Errorf("create temp spill file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(initial); err != nil {
		return spilledResult{}, err
	}
	nRest, err := io.Copy(tmp, io.TeeReader(rest, h))
	if err != nil {
		return spilledResult{}, err
	}
	total := int64(len(initial)) + nRest
	if total > maxBytes {
		return spilledResult{}, domain.InvalidInputError(fmt.Sprintf("remote blob exceeds %d byte limit", maxBytes), nil)
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return spilledResult{}, err
	}
	sniff := make([]byte, min(512, len(initial)))
	copy(sniff, initial)
	cleanup = false
	return spilledResult{
		rsc:   &tempFileReadSeekCloser{f: tmp, path: tmpPath},
		total: total,
		sniff: sniff,
	}, nil
}

// stagedUpload holds an uploaded stream buffered either in memory (<= threshold) or a temp file.
type stagedUpload struct {
	shaHex   string
	size     int64
	mimeType string
	mem      []byte
	tmpFile  *os.File
	tmpPath  string
}

func (u *stagedUpload) cleanup() {
	if u.tmpFile != nil {
		_ = u.tmpFile.Close()
	}
	if u.tmpPath != "" {
		_ = os.Remove(u.tmpPath)
	}
}

func stageUploadReader(r io.Reader, declaredSize int64, filename, mimeType string, spillAt, maxBytes int64) (*stagedUpload, error) {
	if r == nil {
		return nil, domain.InvalidInputError("upload reader is nil", nil)
	}
	if maxBytes <= 0 {
		maxBytes = MaxBlobBytes()
	}
	if declaredSize > maxBytes {
		return nil, domain.InvalidInputError(fmt.Sprintf("blob size %d exceeds %d byte limit", declaredSize, maxBytes), nil)
	}
	spillCap := min(spillAt, maxBytes)
	h := sha256.New()
	limited := io.LimitReader(r, maxBytes+1)

	var mem bytes.Buffer
	nMem, err := io.Copy(&mem, io.TeeReader(io.LimitReader(limited, spillCap+1), h))
	if err != nil {
		return nil, fmt.Errorf("read upload stream: %w", err)
	}
	if nMem > maxBytes {
		return nil, domain.InvalidInputError(fmt.Sprintf("blob stream exceeds %d byte limit", maxBytes), nil)
	}

	u := &stagedUpload{}
	if nMem <= spillCap {
		u.mem = mem.Bytes()
		u.size = nMem
	} else {
		if err := spillUploadToTempFile(u, mem.Bytes(), limited, h, maxBytes); err != nil {
			return nil, err
		}
	}

	if declaredSize > 0 && u.size != declaredSize {
		u.cleanup()
		return nil, domain.InvalidInputError(fmt.Sprintf("upload size mismatch: declared %d, read %d", declaredSize, u.size), nil)
	}
	u.shaHex = hex.EncodeToString(h.Sum(nil))
	sniff := mem.Bytes()[:min(512, mem.Len())]
	u.mimeType = DetectMIME(filename, mimeType, sniff)
	return u, nil
}

func spillUploadToTempFile(u *stagedUpload, initial []byte, rest io.Reader, h io.Writer, maxBytes int64) error {
	tmp, err := os.CreateTemp("", "gforge-blob-put-*")
	if err != nil {
		return fmt.Errorf("create upload spill file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(initial); err != nil {
		return err
	}
	nRest, err := io.Copy(tmp, io.TeeReader(rest, h))
	if err != nil {
		return err
	}
	total := int64(len(initial)) + nRest
	if total > maxBytes {
		return domain.InvalidInputError(fmt.Sprintf("blob stream exceeds %d byte limit", maxBytes), nil)
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	u.size = total
	u.tmpFile = tmp
	u.tmpPath = tmpPath
	cleanup = false
	return nil
}

// PutReader streams content from r into a temporary file under s.rootDir while computing SHA-256,
// then atomically renames it into the CAS path without buffering the payload in memory.
func (s *DirStore) PutReader(ctx context.Context, r io.Reader, size int64, filename, mimeType string) (BlobMeta, error) {
	if r == nil {
		return BlobMeta{}, domain.InvalidInputError("blob reader is nil", nil)
	}
	maxBytes := MaxBlobBytes()
	if size > maxBytes {
		return BlobMeta{}, domain.InvalidInputError(fmt.Sprintf("blob size %d exceeds %d byte limit", size, maxBytes), nil)
	}
	if err := os.MkdirAll(s.rootDir, 0o750); err != nil {
		return BlobMeta{}, fmt.Errorf("create blob store dir: %w", err)
	}

	tmp, err := os.CreateTemp(s.rootDir, ".gforge-blob-*.tmp")
	if err != nil {
		return BlobMeta{}, fmt.Errorf("create blob temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	h := sha256.New()
	var sniffBuf bytes.Buffer
	sniffWriter := &cappedWriter{dst: &sniffBuf, limit: 512}
	mw := io.MultiWriter(tmp, h, sniffWriter)
	written, err := io.Copy(mw, io.LimitReader(r, maxBytes+1))
	if err != nil {
		return BlobMeta{}, fmt.Errorf("stream blob to temp file: %w", err)
	}
	if written > maxBytes {
		return BlobMeta{}, domain.InvalidInputError(fmt.Sprintf("blob stream exceeds %d byte limit", maxBytes), nil)
	}
	if size > 0 && written != size {
		return BlobMeta{}, domain.InvalidInputError(fmt.Sprintf("blob size mismatch: declared %d, read %d", size, written), nil)
	}

	shaHex := hex.EncodeToString(h.Sum(nil))
	blobPath, metaPath := s.pathsFor(shaHex)
	if existing, ok := s.existingBlobWithMeta(ctx, shaHex, blobPath, metaPath); ok {
		s.Touch(shaHex)
		return existing, nil
	}

	if err := tmp.Sync(); err != nil {
		return BlobMeta{}, fmt.Errorf("sync blob temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return BlobMeta{}, fmt.Errorf("close blob temp file: %w", err)
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		return BlobMeta{}, fmt.Errorf("chmod blob temp file: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(blobPath), 0o750); err != nil {
		return BlobMeta{}, fmt.Errorf("create blob bucket dir: %w", err)
	}
	if _, statErr := os.Stat(blobPath); errors.Is(statErr, os.ErrNotExist) {
		if err := os.Rename(tmpPath, blobPath); err != nil {
			return BlobMeta{}, fmt.Errorf("rename blob %s: %w", shaHex, err)
		}
		cleanup = false
	}

	meta := BlobMeta{
		SHA256:    shaHex,
		ByteSize:  written,
		MIMEType:  DetectMIME(filename, mimeType, sniffBuf.Bytes()),
		Filename:  filepath.Base(filename),
		Mode:      "copy",
		StoreURI:  s.uri,
		CreatedAt: time.Now().UTC(),
	}
	rawMeta, _ := json.Marshal(meta)
	if err := workspace.AtomicWriteFile(metaPath, rawMeta, 0o600); err != nil {
		return BlobMeta{}, fmt.Errorf("write blob meta %s: %w", shaHex, err)
	}
	return meta, nil
}

type cappedWriter struct {
	dst   *bytes.Buffer
	limit int
}

func (w *cappedWriter) Write(p []byte) (int, error) {
	rem := w.limit - w.dst.Len()
	if rem > 0 {
		n := min(rem, len(p))
		_, _ = w.dst.Write(p[:n])
	}
	return len(p), nil
}
