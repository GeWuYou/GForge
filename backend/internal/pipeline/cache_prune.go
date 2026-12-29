// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package pipeline

import (
	"context"
	"os"
	"sort"
	"time"
)

// Prune evicts expired entries (MaxAge), enforces a total byte cap (MaxBytes) by evicting oldest
// entries first, and sweeps unreferenced orphan blobs. When DryRun is true, nothing is deleted.
func (c *Cache) Prune(ctx context.Context, opts PruneOptions) (PruneReport, error) {
	if err := ctx.Err(); err != nil {
		return PruneReport{}, err
	}
	entries, err := c.scanLocalEntries()
	if err != nil {
		return PruneReport{}, err
	}
	blobs, err := c.scanLocalBlobs()
	if err != nil {
		return PruneReport{}, err
	}
	blobSizeBySHA := make(map[string]int64, len(blobs))
	for _, b := range blobs {
		blobSizeBySHA[b.sha] = b.size
	}

	removedEntry := selectEntriesToPrune(entries, blobSizeBySHA, opts)
	return applyCachePrune(entries, blobs, removedEntry, opts.DryRun), nil
}

func selectEntriesToPrune(entries []localEntryRecord, blobSizeBySHA map[string]int64, opts PruneOptions) []bool {
	removedEntry := make([]bool, len(entries))
	if opts.MaxAge > 0 {
		cutoff := time.Now().UTC().Add(-opts.MaxAge)
		for i, rec := range entries {
			if rec.timestamp.Before(cutoff) {
				removedEntry[i] = true
			}
		}
	}
	if opts.MaxBytes <= 0 {
		return removedEntry
	}

	order := make([]int, 0, len(entries))
	for i := range entries {
		if !removedEntry[i] {
			order = append(order, i)
		}
	}
	sort.Slice(order, func(a, b int) bool {
		ta, tb := entries[order[a]].timestamp, entries[order[b]].timestamp
		if !ta.Equal(tb) {
			return ta.Before(tb)
		}
		return entries[order[a]].entry.CacheKey < entries[order[b]].entry.CacheKey
	})
	for _, idx := range order {
		if computeActiveBytes(entries, removedEntry, blobSizeBySHA) <= opts.MaxBytes {
			break
		}
		removedEntry[idx] = true
	}
	return removedEntry
}

func applyCachePrune(entries []localEntryRecord, blobs []localBlobRecord, removedEntry []bool, dryRun bool) PruneReport {
	referenced := make(map[string]bool)
	rep := PruneReport{DryRun: dryRun}
	for i, rec := range entries {
		if removedEntry[i] {
			rep.EntriesRemoved++
			rep.BytesReclaimed += rec.fileBytes
			if !dryRun {
				_ = os.Remove(rec.filePath)
			}
			continue
		}
		rep.RemainingBytes += rec.fileBytes
		for _, art := range rec.entry.Artifacts {
			referenced[art.SHA256] = true
		}
	}
	for _, b := range blobs {
		if referenced[b.sha] {
			rep.RemainingBytes += b.size
			continue
		}
		rep.BlobsRemoved++
		rep.BytesReclaimed += b.size
		if !dryRun {
			_ = os.Remove(b.filePath)
		}
	}
	return rep
}

func computeActiveBytes(entries []localEntryRecord, removed []bool, blobSizes map[string]int64) int64 {
	var total int64
	seen := make(map[string]bool)
	for i, rec := range entries {
		if removed[i] {
			continue
		}
		total += rec.fileBytes
		for _, art := range rec.entry.Artifacts {
			if !seen[art.SHA256] {
				seen[art.SHA256] = true
				total += blobSizes[art.SHA256]
			}
		}
	}
	return total
}
