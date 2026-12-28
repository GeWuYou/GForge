// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package blobstore implements pluggable, content-addressed binary preview storage
// for audio, image, video, and staged candidate media without hardcoded host paths.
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
	"mime"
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
const DefaultURI = "cas://local"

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
		return &DirStore{uri: DefaultURI, rootDir: filepath.Join(opts.DataDir, "blobs")}, nil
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
		return &DirStore{uri: rawURI, rootDir: resolved}, nil
	case strings.HasPrefix(rawURI, "dir://"):
		dir := strings.TrimSpace(strings.TrimPrefix(rawURI, "dir://"))
		if dir == "" {
			return nil, domain.InvalidInputError("dir:// preview store requires a directory path", nil)
		}
		return &DirStore{uri: rawURI, rootDir: filepath.Clean(dir)}, nil
	case strings.HasPrefix(rawURI, "http://") || strings.HasPrefix(rawURI, "https://"):
		client := opts.HTTPClient
		if client == nil {
			client = &http.Client{Timeout: 30 * time.Second}
		}
		return &HTTPStore{
			uri:    strings.TrimRight(rawURI, "/"),
			token:  strings.TrimSpace(opts.BearerToken),
			client: client,
		}, nil
	default:
		return &DirStore{uri: "dir://" + filepath.ToSlash(rawURI), rootDir: filepath.Clean(rawURI)}, nil
	}
}

// DirStore stores content-addressed blobs under <rootDir>/<sha[:2]>/<sha> with sidecar .meta.json.
type DirStore struct {
	uri     string
	rootDir string
}

var _ BlobStore = (*DirStore)(nil)

// URI returns the logical URI for this store.
func (s *DirStore) URI() string { return s.uri }

// RootDir returns the physical directory for diagnostics/tests.
func (s *DirStore) RootDir() string { return s.rootDir }

// Put writes immutable content-addressed bytes into the store.
func (s *DirStore) Put(_ context.Context, data []byte, filename, mimeType string) (BlobMeta, error) {
	sum := sha256.Sum256(data)
	shaHex := hex.EncodeToString(sum[:])
	mt := DetectMIME(filename, mimeType, data)
	blobPath, metaPath := s.pathsFor(shaHex)

	if _, err := os.Stat(blobPath); errors.Is(err, os.ErrNotExist) {
		if err := workspace.AtomicWriteFile(blobPath, data, 0o600); err != nil {
			return BlobMeta{}, fmt.Errorf("write blob %s: %w", shaHex, err)
		}
	}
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

// PutRef records a lightweight content-addressed reference to an existing file without duplicating bytes.
func (s *DirStore) PutRef(_ context.Context, sourcePath, filename, mimeType string) (BlobMeta, error) {
	abs, err := filepath.Abs(strings.TrimSpace(sourcePath))
	if err != nil {
		return BlobMeta{}, domain.InvalidInputError(fmt.Sprintf("invalid ref source path: %v", err), nil)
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
	if _, statErr := os.Stat(blobPath); statErr == nil {
		target = blobPath
	} else if meta.Mode == "ref" && strings.TrimSpace(meta.SourcePath) != "" {
		target = meta.SourcePath
	} else {
		return nil, BlobMeta{}, domain.NotFoundError("blob content missing: "+clean, nil)
	}
	// #nosec G304 -- target is validated CAS path or explicitly staged ref path.
	f, err := os.Open(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, BlobMeta{}, domain.NotFoundError("blob content missing: "+clean, nil)
		}
		return nil, BlobMeta{}, err
	}
	return f, meta, nil
}

func (s *DirStore) pathsFor(shaHex string) (string, string) {
	sub := filepath.Join(s.rootDir, shaHex[:2])
	return filepath.Join(sub, shaHex), filepath.Join(sub, shaHex+".meta.json")
}

// HTTPStore is a remote proxy seam for cloud/remote blob storage.
type HTTPStore struct {
	uri    string
	token  string
	client *http.Client
}

var _ BlobStore = (*HTTPStore)(nil)

// URI returns the remote blob store base URL.
func (s *HTTPStore) URI() string { return s.uri }

// Put is reserved for future remote blob upload.
func (s *HTTPStore) Put(_ context.Context, _ []byte, _, _ string) (BlobMeta, error) {
	return BlobMeta{}, domain.InvalidInputError("remote blob upload requires gforge sync (not enabled in local daemon)", nil)
}

// PutRef is unsupported on remote HTTP blob stores.
func (s *HTTPStore) PutRef(_ context.Context, _, _, _ string) (BlobMeta, error) {
	return BlobMeta{}, domain.InvalidInputError("ref mode is unsupported on remote http(s) blob stores", nil)
}

// Stat probes a remote blob via HEAD.
func (s *HTTPStore) Stat(ctx context.Context, shaHex string) (BlobMeta, bool, error) {
	clean, ok := normalizeSHA(shaHex)
	if !ok {
		return BlobMeta{}, false, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, s.uri+"/"+clean, nil)
	if err != nil {
		return BlobMeta{}, false, err
	}
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return BlobMeta{}, false, err
	}
	_ = resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return BlobMeta{}, false, nil
	}
	if resp.StatusCode >= 400 {
		return BlobMeta{}, false, fmt.Errorf("remote blob HEAD %d", resp.StatusCode)
	}
	return BlobMeta{
		SHA256:   clean,
		ByteSize: resp.ContentLength,
		MIMEType: resp.Header.Get("Content-Type"),
		StoreURI: s.uri,
	}, true, nil
}

// Open downloads a remote blob into a seekable memory reader.
func (s *HTTPStore) Open(ctx context.Context, shaHex string) (io.ReadSeekCloser, BlobMeta, error) {
	clean, ok := normalizeSHA(shaHex)
	if !ok {
		return nil, BlobMeta{}, domain.NotFoundError("blob not found", nil)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.uri+"/"+clean, nil)
	if err != nil {
		return nil, BlobMeta{}, err
	}
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, BlobMeta{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return nil, BlobMeta{}, domain.NotFoundError("blob not found: "+clean, nil)
	}
	if resp.StatusCode >= 400 {
		return nil, BlobMeta{}, fmt.Errorf("remote blob GET %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, BlobMeta{}, err
	}
	mt := resp.Header.Get("Content-Type")
	if mt == "" {
		mt = http.DetectContentType(data)
	}
	return &bytesReadSeekCloser{Reader: bytes.NewReader(data)}, BlobMeta{
		SHA256:   clean,
		ByteSize: int64(len(data)),
		MIMEType: mt,
		StoreURI: s.uri,
	}, nil
}

type bytesReadSeekCloser struct{ *bytes.Reader }

func (b *bytesReadSeekCloser) Close() error { return nil }

// DetectMIME infers a reliable MIME type from explicit input, filename extension, or sniffed bytes.
func DetectMIME(filename, explicit string, sniff []byte) string {
	if mt := strings.TrimSpace(explicit); mt != "" {
		return mt
	}
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".svg":
		return "image/svg+xml"
	case ".wav":
		return "audio/wav"
	case ".ogg":
		return "audio/ogg"
	case ".mp3":
		return "audio/mpeg"
	case ".flac":
		return "audio/flac"
	case ".mp4":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".json":
		return "application/json"
	}
	if ext := filepath.Ext(filename); ext != "" {
		if byExt := mime.TypeByExtension(ext); byExt != "" {
			return byExt
		}
	}
	if len(sniff) > 0 {
		return http.DetectContentType(sniff)
	}
	return "application/octet-stream"
}

func normalizeSHA(raw string) (string, bool) {
	clean := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(raw)), "sha256:")
	if len(clean) != 64 {
		return "", false
	}
	for _, r := range clean {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return "", false
		}
	}
	return clean, true
}
