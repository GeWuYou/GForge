// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package pipeline

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type statMemoryRemoteCAS struct {
	*memoryRemoteCAS
	stats int
}

func (s *statMemoryRemoteCAS) Stat(_ context.Context, sha string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stats++
	_, ok := s.blobs[sha]
	return ok, nil
}

func TestCacheStatsListPushPullAndPrune(t *testing.T) {
	ctx := context.Background()
	localA := NewCache(filepath.Join(t.TempDir(), "cache-a"), nil)
	localB := NewCache(filepath.Join(t.TempDir(), "cache-b"), nil)
	remote := &statMemoryRemoteCAS{memoryRemoteCAS: newMemoryRemoteCAS()}

	// Empty cache stats succeed cleanly.
	emptyStats, err := localA.Stats()
	if err != nil || emptyStats.EntryCount != 0 || emptyStats.BlobCount != 0 {
		t.Fatalf("unexpected empty stats: err=%v stats=%+v", err, emptyStats)
	}

	key1 := sha256Hex([]byte("step-1"))
	key2 := sha256Hex([]byte("step-2"))
	oldTS := time.Now().UTC().Add(-48 * time.Hour).Format(time.RFC3339)
	newTS := time.Now().UTC().Format(time.RFC3339)

	if _, err := localA.Store(ctx, CacheEntry{
		CacheKey: key1, StepID: "palette", Domain: "palette", Action: "export", CreatedAt: oldTS,
	}, map[string][]byte{
		"palette/a.bin": []byte(strings.Repeat("A", 2048)),
	}); err != nil {
		t.Fatalf("Store key1: %v", err)
	}
	if _, err := localA.Store(ctx, CacheEntry{
		CacheKey: key2, StepID: "sprite", Domain: "sprite", Action: "export", CreatedAt: newTS,
	}, map[string][]byte{
		"sprite/b.bin": []byte(strings.Repeat("B", 2048)),
	}); err != nil {
		t.Fatalf("Store key2: %v", err)
	}

	stats, err := localA.Stats()
	if err != nil || stats.EntryCount != 2 || stats.BlobCount != 2 || stats.TotalBytes < 4096 {
		t.Fatalf("unexpected stats: err=%v stats=%+v", err, stats)
	}
	entries, err := localA.ListEntries()
	if err != nil || len(entries) != 2 || entries[0].CacheKey != key2 {
		t.Fatalf("expected newest-first ListEntries, got err=%v entries=%+v", err, entries)
	}

	// First Push uploads both blobs and entries.
	push1, err := localA.Push(ctx, remote)
	if err != nil || push1.EntriesSynced != 2 || push1.BlobsUploaded != 2 || push1.BlobsSkipped != 0 {
		t.Fatalf("unexpected first Push: err=%v rep=%+v", err, push1)
	}

	// Second Push skips both blobs via RemoteStatCAS.
	push2, err := localA.Push(ctx, remote)
	if err != nil || push2.BlobsUploaded != 0 || push2.BlobsSkipped != 2 || remote.stats < 2 {
		t.Fatalf("expected RemoteStatCAS skip on second Push: err=%v rep=%+v stats=%d", err, push2, remote.stats)
	}

	// Pull into clean localB downloads entries + blobs and reports missing keys.
	missingKey := sha256Hex([]byte("does-not-exist"))
	pull1, err := localB.Pull(ctx, []string{key1, key2, missingKey}, remote)
	if err != nil || pull1.EntriesSynced != 2 || pull1.BlobsDownloaded != 2 || len(pull1.MissingKeys) != 1 {
		t.Fatalf("unexpected Pull: err=%v rep=%+v", err, pull1)
	}
	// Second Pull skips existing local blobs.
	pull2, err := localB.Pull(ctx, []string{key1}, remote)
	if err != nil || pull2.BlobsDownloaded != 0 || pull2.BlobsSkipped != 1 {
		t.Fatalf("expected local blob skip on second Pull: err=%v rep=%+v", err, pull2)
	}

	// DryRun prune by MaxAge=24h matches only old key1 without deleting files.
	dryPrune, err := localA.Prune(ctx, PruneOptions{MaxAge: 24 * time.Hour, DryRun: true})
	if err != nil || !dryPrune.DryRun || dryPrune.EntriesRemoved != 1 || dryPrune.BlobsRemoved != 1 {
		t.Fatalf("unexpected dry-run prune: err=%v rep=%+v", err, dryPrune)
	}
	stillTwo, _ := localA.ListEntries()
	if len(stillTwo) != 2 {
		t.Fatal("dry-run prune must not delete files")
	}

	// Execute prune by MaxAge=24h removes key1 and its orphan blob.
	execPrune, err := localA.Prune(ctx, PruneOptions{MaxAge: 24 * time.Hour})
	if err != nil || execPrune.EntriesRemoved != 1 || execPrune.BlobsRemoved != 1 || execPrune.BytesReclaimed < 2048 {
		t.Fatalf("unexpected execute prune: err=%v rep=%+v", err, execPrune)
	}
	afterAge, _ := localA.ListEntries()
	if len(afterAge) != 1 || afterAge[0].CacheKey != key2 {
		t.Fatalf("expected only key2 surviving, got %+v", afterAge)
	}

	// Prune by tiny MaxBytes evicts remaining entry + blob.
	capPrune, err := localA.Prune(ctx, PruneOptions{MaxBytes: 16})
	if err != nil || capPrune.EntriesRemoved != 1 || capPrune.BlobsRemoved != 1 || capPrune.RemainingBytes != 0 {
		t.Fatalf("unexpected MaxBytes prune: err=%v rep=%+v", err, capPrune)
	}
}
