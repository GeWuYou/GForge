// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package pipeline

import (
	"context"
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

// RemoteStatCAS is an optional extension of RemoteCAS allowing zero-transfer existence probes
// before uploading blobs during remote cache synchronization.
type RemoteStatCAS interface {
	Stat(ctx context.Context, sha string) (bool, error)
}

// CacheStats summarizes local content-addressed build cache disk usage and entry timestamps.
type CacheStats struct {
	CacheDir      string `json:"cacheDir"`
	EntryCount    int    `json:"entryCount"`
	BlobCount     int    `json:"blobCount"`
	TotalBytes    int64  `json:"totalBytes"`
	OldestEntryAt string `json:"oldestEntryAt,omitempty"`
	NewestEntryAt string `json:"newestEntryAt,omitempty"`
}

// CacheSyncReport reports results from pushing or pulling build cache entries and blobs.
type CacheSyncReport struct {
	Direction        string   `json:"direction"`
	EntriesScanned   int      `json:"entriesScanned"`
	EntriesSynced    int      `json:"entriesSynced"`
	BlobsUploaded    int      `json:"blobsUploaded"`
	BlobsDownloaded  int      `json:"blobsDownloaded"`
	BlobsSkipped     int      `json:"blobsSkipped"`
	BytesTransferred int64    `json:"bytesTransferred"`
	MissingKeys      []string `json:"missingKeys,omitempty"`
}

// PruneOptions configures local build cache eviction by entry age and/or byte budget.
type PruneOptions struct {
	MaxAge   time.Duration `json:"maxAge,omitempty"`
	MaxBytes int64         `json:"maxBytes,omitempty"`
	DryRun   bool          `json:"dryRun,omitempty"`
}

// PruneReport summarizes removed (or dry-run matched) entries, orphan blobs, and reclaimed bytes.
type PruneReport struct {
	DryRun         bool  `json:"dryRun"`
	EntriesRemoved int   `json:"entriesRemoved"`
	BlobsRemoved   int   `json:"blobsRemoved"`
	BytesReclaimed int64 `json:"bytesReclaimed"`
	RemainingBytes int64 `json:"remainingBytes"`
}

type localEntryRecord struct {
	entry     CacheEntry
	filePath  string
	fileBytes int64
	timestamp time.Time
}

type localBlobRecord struct {
	sha      string
	filePath string
	size     int64
}

// Stats computes local build cache entry count, blob count, total byte size, and entry time span.
func (c *Cache) Stats() (CacheStats, error) {
	entries, err := c.scanLocalEntries()
	if err != nil {
		return CacheStats{}, err
	}
	blobs, err := c.scanLocalBlobs()
	if err != nil {
		return CacheStats{}, err
	}
	stats := CacheStats{
		CacheDir:   filepath.ToSlash(c.cacheDir),
		EntryCount: len(entries),
		BlobCount:  len(blobs),
	}
	var oldest, newest time.Time
	for _, rec := range entries {
		stats.TotalBytes += rec.fileBytes
		if oldest.IsZero() || rec.timestamp.Before(oldest) {
			oldest = rec.timestamp
		}
		if newest.IsZero() || rec.timestamp.After(newest) {
			newest = rec.timestamp
		}
	}
	for _, b := range blobs {
		stats.TotalBytes += b.size
	}
	if !oldest.IsZero() {
		stats.OldestEntryAt = oldest.UTC().Format(time.RFC3339)
	}
	if !newest.IsZero() {
		stats.NewestEntryAt = newest.UTC().Format(time.RFC3339)
	}
	return stats, nil
}

// ListEntries returns all valid local build cache manifests sorted newest-first, then by CacheKey.
func (c *Cache) ListEntries() ([]CacheEntry, error) {
	records, err := c.scanLocalEntries()
	if err != nil {
		return nil, err
	}
	sort.Slice(records, func(i, j int) bool {
		if !records[i].timestamp.Equal(records[j].timestamp) {
			return records[i].timestamp.After(records[j].timestamp)
		}
		return records[i].entry.CacheKey < records[j].entry.CacheKey
	})
	out := make([]CacheEntry, len(records))
	for i, r := range records {
		out[i] = r.entry
	}
	return out, nil
}

// Push synchronizes all local build cache entries and their referenced blobs to remote (or c.remote).
// When remote implements RemoteStatCAS, already-present blobs are skipped without re-uploading.
func (c *Cache) Push(ctx context.Context, remote RemoteCAS) (CacheSyncReport, error) {
	target := remote
	if target == nil {
		target = c.remote
	}
	if target == nil {
		return CacheSyncReport{}, domain.InvalidInputError("remote CAS backend is required for cache push", nil)
	}
	records, err := c.scanLocalEntries()
	if err != nil {
		return CacheSyncReport{}, err
	}
	statCAS, hasStat := target.(RemoteStatCAS)
	entryStore, hasEntryStore := target.(RemoteEntryStore)

	rep := CacheSyncReport{
		Direction:      "push",
		EntriesScanned: len(records),
	}
	pushedBlobs := make(map[string]bool)
	for _, rec := range records {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		if err := c.pushEntryBlobs(ctx, rec.entry, target, statCAS, hasStat, pushedBlobs, &rep); err != nil {
			return rep, err
		}
		if hasEntryStore {
			raw, rErr := os.ReadFile(rec.filePath) //nolint:gosec // G304: rec.filePath is enumerated under cacheDir/entries
			if rErr != nil {
				return rep, fmt.Errorf("read local cache entry %s: %w", rec.entry.CacheKey, rErr)
			}
			if pErr := entryStore.PutEntry(ctx, rec.entry.CacheKey, raw); pErr != nil {
				return rep, fmt.Errorf("push cache entry %s: %w", rec.entry.CacheKey, pErr)
			}
			rep.EntriesSynced++
		}
	}
	return rep, nil
}

func (c *Cache) pushEntryBlobs(
	ctx context.Context,
	entry CacheEntry,
	target RemoteCAS,
	statCAS RemoteStatCAS,
	hasStat bool,
	seen map[string]bool,
	rep *CacheSyncReport,
) error {
	for _, art := range entry.Artifacts {
		if seen[art.SHA256] {
			continue
		}
		seen[art.SHA256] = true
		if err := validateSHA256Hex(art.SHA256); err != nil {
			return err
		}
		if hasStat {
			exists, sErr := statCAS.Stat(ctx, art.SHA256)
			if sErr != nil {
				return fmt.Errorf("stat remote blob %s: %w", art.SHA256, sErr)
			}
			if exists {
				rep.BlobsSkipped++
				continue
			}
		}
		bp := c.blobPath(art.SHA256)
		data, rErr := os.ReadFile(bp) //nolint:gosec // G304: art.SHA256 is validated 64-hex under cacheDir/blobs
		if rErr != nil {
			return fmt.Errorf("read local blob %s: %w", art.SHA256, rErr)
		}
		if sha256Hex(data) != art.SHA256 {
			return domain.ConflictError(fmt.Sprintf("local cache blob %s corrupted", art.SHA256), nil)
		}
		if _, pErr := target.Put(ctx, data, path.Base(art.RelPath), "application/octet-stream"); pErr != nil {
			return fmt.Errorf("push remote blob %s: %w", art.SHA256, pErr)
		}
		rep.BlobsUploaded++
		rep.BytesTransferred += int64(len(data))
	}
	return nil
}

// Pull downloads the requested cache keys (entries + missing artifact blobs) from remote (or c.remote)
// into the local build cache with full SHA-256 verification.
func (c *Cache) Pull(ctx context.Context, keys []string, remote RemoteCAS) (CacheSyncReport, error) {
	source := remote
	if source == nil {
		source = c.remote
	}
	if source == nil {
		return CacheSyncReport{}, domain.InvalidInputError("remote CAS backend is required for cache pull", nil)
	}
	entryStore, hasEntryStore := source.(RemoteEntryStore)
	if !hasEntryStore {
		return CacheSyncReport{}, domain.InvalidInputError("remote CAS backend does not support entry manifest retrieval", nil)
	}

	rep := CacheSyncReport{
		Direction:      "pull",
		EntriesScanned: len(keys),
	}
	seenBlobs := make(map[string]bool)
	for _, rawKey := range keys {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		key := strings.TrimSpace(rawKey)
		if err := validateSHA256Hex(key); err != nil {
			return rep, err
		}
		entry, found, err := c.ensureEntryFromRemote(ctx, key, entryStore)
		if err != nil {
			return rep, err
		}
		if !found {
			rep.MissingKeys = append(rep.MissingKeys, key)
			continue
		}
		if err := c.pullEntryBlobs(ctx, entry, source, seenBlobs, &rep); err != nil {
			return rep, err
		}
		rep.EntriesSynced++
	}
	return rep, nil
}

func (c *Cache) ensureEntryFromRemote(ctx context.Context, key string, entryStore RemoteEntryStore) (CacheEntry, bool, error) {
	entryPath := c.entryPath(key)
	if raw, err := os.ReadFile(entryPath); err == nil { //nolint:gosec // G304: validated 64-hex key
		if entry, valid := decodeValidCacheEntry(raw, key); valid {
			return entry, true, nil
		}
	}
	remoteRaw, found, err := entryStore.GetEntry(ctx, key)
	if err != nil {
		return CacheEntry{}, false, fmt.Errorf("fetch remote cache entry %s: %w", key, err)
	}
	if !found {
		return CacheEntry{}, false, nil
	}
	entry, valid := decodeValidCacheEntry(remoteRaw, key)
	if !valid {
		return CacheEntry{}, false, domain.InvalidInputError(fmt.Sprintf("remote cache entry %s is invalid", key), nil)
	}
	if err := workspace.AtomicWriteFile(entryPath, remoteRaw, 0o600); err != nil {
		return CacheEntry{}, false, fmt.Errorf("write pulled cache entry %s: %w", key, err)
	}
	return entry, true, nil
}

func (c *Cache) pullEntryBlobs(
	ctx context.Context,
	entry CacheEntry,
	source RemoteCAS,
	seen map[string]bool,
	rep *CacheSyncReport,
) error {
	for _, art := range entry.Artifacts {
		if seen[art.SHA256] {
			continue
		}
		seen[art.SHA256] = true
		if err := validateSHA256Hex(art.SHA256); err != nil {
			return err
		}
		bp := c.blobPath(art.SHA256)
		if existing, rErr := os.ReadFile(bp); rErr == nil && sha256Hex(existing) == art.SHA256 { //nolint:gosec // G304: validated sha256
			rep.BlobsSkipped++
			continue
		}
		data, found, gErr := source.Get(ctx, art.SHA256)
		if gErr != nil {
			return fmt.Errorf("download remote blob %s: %w", art.SHA256, gErr)
		}
		if !found {
			return domain.NotFoundError(fmt.Sprintf("remote cache blob %s missing for entry %s", art.SHA256, entry.CacheKey), nil)
		}
		if sha256Hex(data) != art.SHA256 {
			return domain.ConflictError(fmt.Sprintf("remote cache blob %s digest mismatch", art.SHA256), nil)
		}
		if err := writeFileAtomic(bp, data); err != nil {
			return fmt.Errorf("store pulled blob %s: %w", art.SHA256, err)
		}
		rep.BlobsDownloaded++
		rep.BytesTransferred += int64(len(data))
	}
	return nil
}

func (c *Cache) scanLocalEntries() ([]localEntryRecord, error) {
	dir := filepath.Join(c.cacheDir, "entries")
	dirEntries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read cache entries dir: %w", err)
	}
	var out []localEntryRecord
	for _, de := range dirEntries {
		if de.IsDir() || !strings.HasSuffix(de.Name(), ".json") {
			continue
		}
		key := strings.TrimSuffix(de.Name(), ".json")
		if validateSHA256Hex(key) != nil {
			continue
		}
		fullPath := filepath.Join(dir, de.Name())
		info, sErr := de.Info()
		if sErr != nil {
			continue
		}
		raw, rErr := os.ReadFile(fullPath) //nolint:gosec // G304: key validated 64-hex under fixed cacheDir/entries
		if rErr != nil {
			continue
		}
		var entry CacheEntry
		if json.Unmarshal(raw, &entry) != nil || entry.CacheKey != key {
			continue
		}
		ts := info.ModTime().UTC()
		if parsed, pErr := time.Parse(time.RFC3339, strings.TrimSpace(entry.CreatedAt)); pErr == nil {
			ts = parsed.UTC()
		}
		out = append(out, localEntryRecord{
			entry:     entry,
			filePath:  fullPath,
			fileBytes: info.Size(),
			timestamp: ts,
		})
	}
	return out, nil
}

func (c *Cache) scanLocalBlobs() ([]localBlobRecord, error) {
	dir := filepath.Join(c.cacheDir, "blobs")
	buckets, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read cache blobs dir: %w", err)
	}
	var out []localBlobRecord
	for _, sub := range buckets {
		if !sub.IsDir() || len(sub.Name()) != 2 {
			continue
		}
		subPath := filepath.Join(dir, sub.Name())
		files, rErr := os.ReadDir(subPath)
		if rErr != nil {
			continue
		}
		for _, f := range files {
			if f.IsDir() || validateSHA256Hex(f.Name()) != nil {
				continue
			}
			info, sErr := f.Info()
			if sErr != nil {
				continue
			}
			out = append(out, localBlobRecord{
				sha:      f.Name(),
				filePath: filepath.Join(subPath, f.Name()),
				size:     info.Size(),
			})
		}
	}
	return out, nil
}
