// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package pipeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// RemoteCAS abstracts an optional remote content-addressed blob backend (e.g. HTTP or S3 blobstore).
type RemoteCAS interface {
	Put(ctx context.Context, data []byte, filename, mimeType string) (sha string, err error)
	Get(ctx context.Context, sha string) ([]byte, bool, error)
}

// RemoteEntryStore is an optional extension of RemoteCAS that persists build entry
// manifests (`entries/<cacheKey>.json`) so remote cache hits succeed on clean runners.
type RemoteEntryStore interface {
	PutEntry(ctx context.Context, cacheKey string, data []byte) error
	GetEntry(ctx context.Context, cacheKey string) ([]byte, bool, error)
}

// ProvenanceBlock aliases workspace.ProvenanceBlock for SOURCE.md provenance replay on cache hits.
type ProvenanceBlock = workspace.ProvenanceBlock

// CachedArtifact records one content-addressed output artifact inside a CacheEntry.
type CachedArtifact struct {
	RelPath string `json:"relPath"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
}

// CacheEntry is the persisted JSON manifest stored per deterministic build cache key.
type CacheEntry struct {
	CacheKey    string            `json:"cacheKey"`
	StepID      string            `json:"stepId"`
	Domain      string            `json:"domain"`
	Action      string            `json:"action"`
	ToolVersion string            `json:"toolVersion,omitempty"`
	CreatedAt   string            `json:"createdAt"`
	Artifacts   []CachedArtifact  `json:"artifacts"`
	Provenance  []ProvenanceBlock `json:"provenance,omitempty"`
}

// Cache manages deterministic content-addressed build artifacts under a local cache directory
// with optional remote CAS read-through and write-through synchronization.
type Cache struct {
	cacheDir string
	remote   RemoteCAS
}

// NewCache creates a build Cache rooted at cacheDir (e.g. ".gforge/cache/build") with optional remote CAS.
func NewCache(cacheDir string, remote RemoteCAS) *Cache {
	return &Cache{
		cacheDir: filepath.Clean(cacheDir),
		remote:   remote,
	}
}

// Lookup resolves a cacheKey manifest and verifies every referenced artifact blob is available
// locally or via the optional RemoteCAS backend.
func (c *Cache) Lookup(ctx context.Context, cacheKey string) (CacheEntry, bool, error) {
	if err := validateSHA256Hex(cacheKey); err != nil {
		return CacheEntry{}, false, err
	}
	entryPath := c.entryPath(cacheKey)
	raw, found, err := c.loadOrFetchEntryRaw(ctx, cacheKey, entryPath)
	if err != nil || !found {
		return CacheEntry{}, false, err
	}
	entry, valid := decodeValidCacheEntry(raw, cacheKey)
	if !valid {
		return CacheEntry{}, false, nil
	}
	for _, art := range entry.Artifacts {
		if _, ok, err := c.fetchBlob(ctx, art.SHA256); err != nil {
			return CacheEntry{}, false, err
		} else if !ok {
			return CacheEntry{}, false, nil
		}
	}
	return entry, true, nil
}

func (c *Cache) loadOrFetchEntryRaw(ctx context.Context, cacheKey, entryPath string) ([]byte, bool, error) {
	raw, err := os.ReadFile(entryPath) //nolint:gosec // G304: cacheKey is validated 64-hex under fixed cacheDir
	if err == nil {
		return raw, true, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, false, fmt.Errorf("read cache entry %s: %w", cacheKey, err)
	}
	es, hasEntryStore := c.remote.(RemoteEntryStore)
	if !hasEntryStore {
		return nil, false, nil
	}
	remoteRaw, found, rErr := es.GetEntry(ctx, cacheKey)
	if rErr != nil {
		return nil, false, fmt.Errorf("fetch remote cache entry %s: %w", cacheKey, rErr)
	}
	if !found {
		return nil, false, nil
	}
	if _, valid := decodeValidCacheEntry(remoteRaw, cacheKey); !valid {
		return nil, false, nil
	}
	_ = workspace.AtomicWriteFile(entryPath, remoteRaw, 0o600)
	return remoteRaw, true, nil
}

func decodeValidCacheEntry(raw []byte, expectedKey string) (CacheEntry, bool) {
	var entry CacheEntry
	if json.Unmarshal(raw, &entry) != nil || entry.CacheKey != expectedKey {
		return CacheEntry{}, false
	}
	for _, art := range entry.Artifacts {
		if _, err := validateSafeRelPath(art.RelPath); err != nil {
			return CacheEntry{}, false
		}
	}
	return entry, true
}

// Store writes all artifact blobs atomically into the local CAS (and remote CAS when configured)
// and persists the entry manifest atomically.
func (c *Cache) Store(ctx context.Context, entry CacheEntry, artifacts map[string][]byte) (CacheEntry, error) {
	if err := validateSHA256Hex(entry.CacheKey); err != nil {
		return CacheEntry{}, err
	}
	keys := make([]string, 0, len(artifacts))
	for rel := range artifacts {
		keys = append(keys, rel)
	}
	sort.Strings(keys)

	stored := make([]CachedArtifact, 0, len(keys))
	for _, rawRel := range keys {
		cleanRel, err := validateSafeRelPath(rawRel)
		if err != nil {
			return CacheEntry{}, err
		}
		data := artifacts[rawRel]
		sha := sha256Hex(data)
		if err := writeFileAtomic(c.blobPath(sha), data); err != nil {
			return CacheEntry{}, fmt.Errorf("store cache blob %s: %w", sha, err)
		}
		if c.remote != nil {
			if _, rErr := c.remote.Put(ctx, data, path.Base(cleanRel), "application/octet-stream"); rErr != nil {
				return CacheEntry{}, fmt.Errorf("sync cache blob %s to remote CAS: %w", sha, rErr)
			}
		}
		stored = append(stored, CachedArtifact{
			RelPath: cleanRel,
			SHA256:  sha,
			Size:    int64(len(data)),
		})
	}

	entry.Artifacts = stored
	if strings.TrimSpace(entry.CreatedAt) == "" {
		entry.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	raw, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return CacheEntry{}, fmt.Errorf("marshal cache entry: %w", err)
	}
	entryBytes := append(raw, '\n')
	if err := workspace.AtomicWriteFile(c.entryPath(entry.CacheKey), entryBytes, 0o600); err != nil {
		return CacheEntry{}, fmt.Errorf("write cache entry: %w", err)
	}
	if es, ok := c.remote.(RemoteEntryStore); ok {
		if rErr := es.PutEntry(ctx, entry.CacheKey, entryBytes); rErr != nil {
			return CacheEntry{}, fmt.Errorf("sync cache entry %s to remote CAS: %w", entry.CacheKey, rErr)
		}
	}
	return entry, nil
}

// Materialize atomically restores all artifacts listed in entry into outRoot, enforcing strict
// symlink-safe path-traversal rejection, 0o644 file permissions, SHA-256 blob verification,
// and SOURCE.md provenance replay.
func (c *Cache) Materialize(ctx context.Context, entry CacheEntry, outRoot string) ([]string, error) {
	absRoot, err := resolveOutRoot(outRoot)
	if err != nil {
		return nil, err
	}
	written := make([]string, 0, len(entry.Artifacts))
	for _, art := range entry.Artifacts {
		cleanRel, destPath, err := resolveSafeDest(absRoot, art.RelPath)
		if err != nil {
			return nil, err
		}
		data, ok, err := c.fetchBlob(ctx, art.SHA256)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, domain.NotFoundError(fmt.Sprintf("cached blob %s missing for %s", art.SHA256, cleanRel), nil)
		}
		if err := workspace.AtomicWriteFile(destPath, data, 0o644); err != nil {
			return nil, fmt.Errorf("materialize %s: %w", cleanRel, err)
		}
		written = append(written, cleanRel)
	}
	for _, pb := range entry.Provenance {
		if len(pb.Entries) == 0 {
			continue
		}
		if _, pErr := workspace.UpdateProvenanceEntries(absRoot, pb.Section, pb.ScopeCol, pb.Entries); pErr != nil {
			return nil, fmt.Errorf("replay provenance %s: %w", pb.Section, pErr)
		}
	}
	sort.Strings(written)
	return written, nil
}

func (c *Cache) fetchBlob(ctx context.Context, sha string) ([]byte, bool, error) {
	if err := validateSHA256Hex(sha); err != nil {
		return nil, false, err
	}
	bp := c.blobPath(sha)
	if raw, err := os.ReadFile(bp); err == nil { //nolint:gosec // G304: sha is validated 64-hex under fixed cacheDir
		if sha256Hex(raw) == sha {
			return raw, true, nil
		}
	}
	if c.remote == nil {
		return nil, false, nil
	}
	data, ok, err := c.remote.Get(ctx, sha)
	if err != nil || !ok {
		return nil, ok, err
	}
	if sha256Hex(data) != sha {
		return nil, false, domain.InvalidInputError(fmt.Sprintf("remote CAS blob digest mismatch for %s", sha), nil)
	}
	if err := writeFileAtomic(bp, data); err != nil {
		return nil, false, fmt.Errorf("cache remote blob locally: %w", err)
	}
	return data, true, nil
}

func (c *Cache) entryPath(cacheKey string) string {
	return filepath.Join(c.cacheDir, "entries", cacheKey+".json")
}

func (c *Cache) blobPath(sha string) string {
	return filepath.Join(c.cacheDir, "blobs", sha[:2], sha)
}

func resolveOutRoot(outRoot string) (string, error) {
	trimmed := strings.TrimSpace(outRoot)
	if trimmed == "" {
		return "", domain.InvalidInputError("output root directory is required", nil)
	}
	return filepath.Abs(trimmed)
}

func resolveSafeDest(absRoot, rawRel string) (string, string, error) {
	cleanRel, err := validateSafeRelPath(rawRel)
	if err != nil {
		return "", "", err
	}
	resolved, err := workspace.ResolveSafePath(absRoot, filepath.FromSlash(cleanRel))
	if err != nil {
		return "", "", err
	}
	return cleanRel, resolved, nil
}

func validateSafeRelPath(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" || strings.Contains(raw, "\\") || strings.ContainsRune(raw, '\x00') {
		return "", domain.PathEscapeError(raw)
	}
	if strings.HasPrefix(raw, "/") || (len(raw) >= 2 && raw[1] == ':') {
		return "", domain.PathEscapeError(raw)
	}
	for _, seg := range strings.Split(raw, "/") {
		if seg == ".." {
			return "", domain.PathEscapeError(raw)
		}
	}
	cleaned := path.Clean(raw)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", domain.PathEscapeError(raw)
	}
	return cleaned, nil
}

func validateSHA256Hex(s string) error {
	if len(s) != 64 {
		return domain.InvalidInputError(fmt.Sprintf("invalid sha256 hex length %d", len(s)), nil)
	}
	for _, ch := range s {
		if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') {
			return domain.InvalidInputError("invalid sha256 hex character", nil)
		}
	}
	return nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func writeFileAtomic(destPath string, data []byte) error {
	dir := filepath.Dir(destPath)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".gforge-cache-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, destPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}
