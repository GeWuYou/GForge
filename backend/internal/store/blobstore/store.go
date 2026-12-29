// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package blobstore implements pluggable, content-addressed binary preview storage
// for audio, image, video, and staged candidate media without hardcoded host paths.
package blobstore

import (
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
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/store/reviewstore"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// DefaultURI selects the local content-addressed store under <dataDir>/blobs.
const (
	DefaultURI       = "cas://local"
	maxHTTPBlobBytes = 64 << 20
)

// BlobMeta describes a stored binary preview artifact.
type BlobMeta struct {
	SHA256     string    `json:"sha256"`
	ByteSize   int64     `json:"byteSize"`
	MIMEType   string    `json:"mimeType"`
	Filename   string    `json:"filename,omitempty"`
	Mode       string    `json:"mode,omitempty"` // copy | ref
	SourcePath string    `json:"sourcePath,omitempty"`
	StoreURI   string    `json:"storeUri,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
}

// StagedItem represents one candidate asset inside a staged preview batch.
type StagedItem struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	RelPath    string `json:"relPath,omitempty"`
	SHA256     string `json:"sha256"`
	ByteSize   int64  `json:"byteSize"`
	MIMEType   string `json:"mimeType"`
	Mode       string `json:"mode"`
	PreviewURL string `json:"previewUrl"`
}

// StagedBatch groups candidate assets staged from any path (worktree, scratch, or merged repo).
type StagedBatch struct {
	ID        string       `json:"id"`
	ProjectID string       `json:"projectId"`
	Domain    string       `json:"domain"`
	Title     string       `json:"title"`
	Origin    string       `json:"origin"`
	StoreURI  string       `json:"storeUri"`
	Items     []StagedItem `json:"items"`
	CreatedAt time.Time    `json:"createdAt"`
}

// BlobStore abstracts binary media preview persistence and streaming reads.
type BlobStore interface {
	URI() string
	Put(ctx context.Context, data []byte, filename, mimeType string) (BlobMeta, error)
	PutRef(ctx context.Context, sourcePath, filename, mimeType string) (BlobMeta, error)
	Stat(ctx context.Context, shaHex string) (BlobMeta, bool, error)
	Open(ctx context.Context, shaHex string) (io.ReadSeekCloser, BlobMeta, error)
}

// ResolveInput provides store resolution inputs in precedence order.
type ResolveInput struct {
	ExplicitURI   string
	WorkspaceURI  string
	GlobalCfgPath string
}

// ResolveURI resolves the active preview/blob store URI:
// 1) Explicit flag/header  2) GFORGE_PREVIEW_STORE env  3) workspace gforge.toml
// 4) user global config.toml  5) DefaultURI ("cas://local").
func ResolveURI(in ResolveInput) string {
	if v := strings.TrimSpace(in.ExplicitURI); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("GFORGE_PREVIEW_STORE")); v != "" {
		return v
	}
	if v := strings.TrimSpace(in.WorkspaceURI); v != "" {
		return v
	}
	if cfg := reviewstore.LoadUserConfig(in.GlobalCfgPath); strings.TrimSpace(cfg.Preview.Store) != "" {
		return strings.TrimSpace(cfg.Preview.Store)
	}
	return DefaultURI
}

// OpenOptions configures opening a BlobStore from a URI.
type OpenOptions struct {
	URI           string
	WorkspaceRoot string
	DataDir       string
	BearerToken   string
	HTTPClient    *http.Client
}

// Open instantiates a BlobStore for opts.URI.
// Supported URI schemes:
//   - "cas://local" (default): <DataDir>/blobs
//   - "repo://<relpath>": jailed directory inside WorkspaceRoot
//   - "dir://<path>": arbitrary local/harness directory
//   - "http(s)://<host>": remote blob proxy seam
func Open(opts OpenOptions) (BlobStore, error) {
	rawURI := strings.TrimSpace(opts.URI)
	if rawURI == "" || rawURI == "local" || rawURI == DefaultURI {
		if strings.TrimSpace(opts.DataDir) == "" {
			return nil, domain.InvalidInputError("dataDir is required for cas://local blob store", nil)
		}
		return &DirStore{
			uri:           DefaultURI,
			rootDir:       filepath.Join(opts.DataDir, "blobs"),
			workspaceRoot: strings.TrimSpace(opts.WorkspaceRoot),
		}, nil
	}
	switch {
	case strings.HasPrefix(rawURI, "repo://"):
		rel := strings.TrimSpace(strings.TrimPrefix(rawURI, "repo://"))
		if rel == "" {
			rel = ".gforge/previews"
		}
		if strings.TrimSpace(opts.WorkspaceRoot) == "" {
			return nil, domain.InvalidInputError("workspaceRoot is required for repo:// preview store", nil)
		}
		resolved, err := workspace.ResolveSafePath(opts.WorkspaceRoot, rel)
		if err != nil {
			return nil, err
		}
		return &DirStore{
			uri:           rawURI,
			rootDir:       resolved,
			workspaceRoot: strings.TrimSpace(opts.WorkspaceRoot),
			disallowRef:   true,
		}, nil
	case strings.HasPrefix(rawURI, "dir://"):
		dir := strings.TrimSpace(strings.TrimPrefix(rawURI, "dir://"))
		if dir == "" {
			return nil, domain.InvalidInputError("dir:// preview store requires a directory path", nil)
		}
		return &DirStore{
			uri:           rawURI,
			rootDir:       filepath.Clean(dir),
			workspaceRoot: strings.TrimSpace(opts.WorkspaceRoot),
		}, nil
	case strings.HasPrefix(rawURI, "s3://"):
		cfg, err := ParseS3URI(rawURI, opts.HTTPClient)
		if err != nil {
			return nil, err
		}
		return NewS3Store(cfg)
	case strings.HasPrefix(rawURI, "http://") || strings.HasPrefix(rawURI, "https://"):
		return &HTTPStore{
			uri:    strings.TrimRight(rawURI, "/"),
			token:  strings.TrimSpace(opts.BearerToken),
			client: wrapHTTPClientForRedirects(opts.HTTPClient),
		}, nil
	default:
		return &DirStore{
			uri:           "dir://" + filepath.ToSlash(rawURI),
			rootDir:       filepath.Clean(rawURI),
			workspaceRoot: strings.TrimSpace(opts.WorkspaceRoot),
		}, nil
	}
}

// DirStore stores content-addressed blobs under <rootDir>/<sha[:2]>/<sha> with sidecar .meta.json.
type DirStore struct {
	uri           string
	rootDir       string
	workspaceRoot string
	disallowRef   bool
}

var _ BlobStore = (*DirStore)(nil)

// URI returns the logical URI for this store.
func (s *DirStore) URI() string { return s.uri }

// RootDir returns the physical directory for diagnostics/tests.
func (s *DirStore) RootDir() string { return s.rootDir }

// Put writes immutable content-addressed bytes into the store.
// When both blob content and metadata sidecar already exist, it avoids redundant disk fsyncs.
func (s *DirStore) Put(ctx context.Context, data []byte, filename, mimeType string) (BlobMeta, error) {
	sum := sha256.Sum256(data)
	shaHex := hex.EncodeToString(sum[:])
	blobPath, metaPath := s.pathsFor(shaHex)

	if existing, ok := s.existingBlobWithMeta(ctx, shaHex, blobPath, metaPath); ok {
		s.Touch(shaHex)
		return existing, nil
	}
	if _, blobErr := os.Stat(blobPath); errors.Is(blobErr, os.ErrNotExist) {
		if err := workspace.AtomicWriteFile(blobPath, data, 0o600); err != nil {
			return BlobMeta{}, fmt.Errorf("write blob %s: %w", shaHex, err)
		}
	}
	mt := DetectMIME(filename, mimeType, data)
	meta := BlobMeta{
		SHA256:    shaHex,
		ByteSize:  int64(len(data)),
		MIMEType:  mt,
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

func (s *DirStore) existingBlobWithMeta(ctx context.Context, shaHex, blobPath, metaPath string) (BlobMeta, bool) {
	if _, err := os.Stat(blobPath); err != nil {
		return BlobMeta{}, false
	}
	if _, err := os.Stat(metaPath); err != nil {
		return BlobMeta{}, false
	}
	existing, exists, err := s.Stat(ctx, shaHex)
	return existing, err == nil && exists
}

// Touch refreshes the modification time of an existing blob and its sidecar so
// re-referenced blobs stay protected by the GC grace window.
func (s *DirStore) Touch(shaHex string) {
	clean, ok := normalizeSHA(shaHex)
	if !ok {
		return
	}
	blobPath, metaPath := s.pathsFor(clean)
	now := time.Now()
	_ = os.Chtimes(blobPath, now, now)
	_ = os.Chtimes(metaPath, now, now)
}

// PutRef records a lightweight content-addressed reference to an existing file without duplicating bytes.
func (s *DirStore) PutRef(_ context.Context, sourcePath, filename, mimeType string) (BlobMeta, error) {
	abs, err := s.validateRefSourcePath(sourcePath)
	if err != nil {
		return BlobMeta{}, err
	}
	// #nosec G304 -- explicit caller-provided file path for ref staging.
	f, err := os.Open(abs)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return BlobMeta{}, domain.NotFoundError("ref source file not found: "+filepath.Base(abs), nil)
		}
		return BlobMeta{}, fmt.Errorf("open ref source: %w", err)
	}
	defer func() { _ = f.Close() }()
	if info, sErr := f.Stat(); sErr == nil && info.IsDir() {
		return BlobMeta{}, domain.InvalidInputError("ref source path must be a file, not a directory", nil)
	}

	h := sha256.New()
	var head [512]byte
	nHead, _ := io.ReadFull(f, head[:])
	_, _ = h.Write(head[:nHead])
	nRest, err := io.Copy(h, f)
	if err != nil {
		return BlobMeta{}, fmt.Errorf("hash ref source: %w", err)
	}
	shaHex := hex.EncodeToString(h.Sum(nil))
	if strings.TrimSpace(filename) == "" {
		filename = filepath.Base(abs)
	}
	mt := DetectMIME(filename, mimeType, head[:nHead])
	meta := BlobMeta{
		SHA256:     shaHex,
		ByteSize:   int64(nHead) + nRest,
		MIMEType:   mt,
		Filename:   filepath.Base(filename),
		Mode:       "ref",
		SourcePath: abs,
		StoreURI:   s.uri,
		CreatedAt:  time.Now().UTC(),
	}
	_, metaPath := s.pathsFor(shaHex)
	rawMeta, _ := json.Marshal(meta)
	if err := workspace.AtomicWriteFile(metaPath, rawMeta, 0o600); err != nil {
		return BlobMeta{}, fmt.Errorf("write ref blob meta %s: %w", shaHex, err)
	}
	return meta, nil
}

// Stat returns metadata if the blob exists in copy or ref mode.
func (s *DirStore) Stat(_ context.Context, shaHex string) (BlobMeta, bool, error) {
	clean, ok := normalizeSHA(shaHex)
	if !ok {
		return BlobMeta{}, false, nil
	}
	blobPath, metaPath := s.pathsFor(clean)
	// #nosec G304 -- clean is validated 64-hex sha256.
	if raw, err := os.ReadFile(metaPath); err == nil {
		var meta BlobMeta
		if json.Unmarshal(raw, &meta) == nil {
			meta.StoreURI = s.uri
			return meta, true, nil
		}
	}
	info, err := os.Stat(blobPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return BlobMeta{}, false, nil
		}
		return BlobMeta{}, false, err
	}
	return BlobMeta{
		SHA256:    clean,
		ByteSize:  info.Size(),
		MIMEType:  "application/octet-stream",
		Mode:      "copy",
		StoreURI:  s.uri,
		CreatedAt: info.ModTime().UTC(),
	}, true, nil
}

// Open opens a seekable stream for a stored copy or ref blob.
func (s *DirStore) Open(ctx context.Context, shaHex string) (io.ReadSeekCloser, BlobMeta, error) {
	clean, ok := normalizeSHA(shaHex)
	if !ok {
		return nil, BlobMeta{}, domain.NotFoundError("blob not found", nil)
	}
	meta, exists, err := s.Stat(ctx, clean)
	if err != nil {
		return nil, BlobMeta{}, err
	}
	if !exists {
		return nil, BlobMeta{}, domain.NotFoundError("blob not found: "+clean, nil)
	}
	target := ""
	blobPath, _ := s.pathsFor(clean)
	isRef := false
	if _, statErr := os.Stat(blobPath); statErr == nil {
		target = blobPath
	} else if meta.Mode == "ref" && strings.TrimSpace(meta.SourcePath) != "" {
		safeTarget, vErr := s.validateRefSourcePath(meta.SourcePath)
		if vErr != nil {
			return nil, BlobMeta{}, vErr
		}
		target = safeTarget
		isRef = true
	} else {
		return nil, BlobMeta{}, domain.NotFoundError("blob content missing: "+clean, nil)
	}
	// #nosec G304 -- target is validated CAS path or jailed ref path.
	f, err := os.Open(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, BlobMeta{}, domain.NotFoundError("blob content missing: "+clean, nil)
		}
		return nil, BlobMeta{}, err
	}
	if isRef {
		if vErr := verifyRefBlobIntegrity(f, meta); vErr != nil {
			_ = f.Close()
			return nil, BlobMeta{}, vErr
		}
	}
	return f, meta, nil
}

func verifyRefBlobIntegrity(f *os.File, meta BlobMeta) error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.IsDir() {
		return domain.InvalidInputError("ref blob source is a directory", nil)
	}
	if meta.ByteSize >= 0 && info.Size() != meta.ByteSize {
		return domain.ConflictError("ref blob source changed on disk (size mismatch); re-stage asset", nil)
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	actual := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(actual, meta.SHA256) {
		return domain.ConflictError("ref blob source changed on disk (sha256 mismatch); re-stage asset", nil)
	}
	return nil
}

// ListBlobs enumerates all content-addressed blobs stored in DirStore.
func (s *DirStore) ListBlobs(ctx context.Context) ([]BlobMeta, error) {
	entries, err := os.ReadDir(s.rootDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []BlobMeta{}, nil
		}
		return nil, err
	}
	seen := make(map[string]struct{})
	var out []BlobMeta
	for _, sub := range entries {
		if !sub.IsDir() || len(sub.Name()) != 2 {
			continue
		}
		subEntries, rErr := os.ReadDir(filepath.Join(s.rootDir, sub.Name()))
		if rErr != nil {
			continue
		}
		for _, f := range subEntries {
			if f.IsDir() {
				continue
			}
			name := strings.TrimSuffix(f.Name(), ".meta.json")
			clean, ok := normalizeSHA(name)
			if !ok {
				continue
			}
			if _, dup := seen[clean]; dup {
				continue
			}
			seen[clean] = struct{}{}
			if meta, exists, sErr := s.Stat(ctx, clean); sErr == nil && exists {
				out = append(out, meta)
			}
		}
	}
	return out, nil
}

// BlobModTime returns the newest filesystem modification time of a stored blob or its metadata sidecar.
func (s *DirStore) BlobModTime(shaHex string) (time.Time, bool) {
	clean, ok := normalizeSHA(shaHex)
	if !ok {
		return time.Time{}, false
	}
	blobPath, metaPath := s.pathsFor(clean)
	var newest time.Time
	found := false
	for _, p := range []string{blobPath, metaPath} {
		if info, err := os.Stat(p); err == nil {
			found = true
			if mt := info.ModTime().UTC(); mt.After(newest) {
				newest = mt
			}
		}
	}
	return newest, found
}

// Delete removes both the blob payload and sidecar metadata for shaHex if present.
func (s *DirStore) Delete(_ context.Context, shaHex string) error {
	clean, ok := normalizeSHA(shaHex)
	if !ok {
		return nil
	}
	blobPath, metaPath := s.pathsFor(clean)
	var firstErr error
	for _, p := range []string{blobPath, metaPath} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (s *DirStore) pathsFor(shaHex string) (string, string) {
	sub := filepath.Join(s.rootDir, shaHex[:2])
	return filepath.Join(sub, shaHex), filepath.Join(sub, shaHex+".meta.json")
}
