// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/graph"
	"github.com/GeWuYou/GForge/internal/pipeline"
	"github.com/GeWuYou/GForge/internal/store/blobstore"
	"github.com/GeWuYou/GForge/internal/store/reviewstore"
	"github.com/GeWuYou/GForge/internal/workspace"
)

const (
	defaultGCGraceWindow = 5 * time.Minute
	gcStagedBatchPage    = 200
)

var (
	gcStoreLocksMu sync.Mutex
	gcStoreLocks   = make(map[string]*sync.Mutex)
	sha256HexRe    = regexp.MustCompile(`[0-9a-fA-F]{64}`)
)

func lockGCStore(rootDir string) (func(), error) {
	key := filepath.Clean(rootDir)
	if abs, err := filepath.Abs(key); err == nil {
		key = filepath.Clean(abs)
	}
	gcStoreLocksMu.Lock()
	mu, ok := gcStoreLocks[key]
	if !ok {
		mu = &sync.Mutex{}
		gcStoreLocks[key] = mu
	}
	gcStoreLocksMu.Unlock()

	mu.Lock()
	unlockOS, err := workspace.AcquireExclusiveLock(filepath.Join(key, ".gforge-gc"))
	if err != nil {
		mu.Unlock()
		return nil, fmt.Errorf("acquire GC store lock: %w", err)
	}
	return func() {
		unlockOS()
		mu.Unlock()
	}, nil
}

// GCOptions configures CAS blob garbage collection for a workspace.
type GCOptions struct {
	DryRun          bool
	PreviewStoreURI string
	// GraceWindow overrides the mtime protection window guarding concurrent Put operations.
	// When nil, defaultGCGraceWindow (5m) is applied; <= 0 disables the grace window (useful in tests).
	GraceWindow *time.Duration
}

// GCResult summarizes unreferenced CAS blobs and orphan files detected or pruned.
type GCResult struct {
	WorkspaceSlug   string   `json:"workspaceSlug"`
	StoreURI        string   `json:"storeUri"`
	DryRun          bool     `json:"dryRun"`
	TotalBlobs      int      `json:"totalBlobs"`
	ReferencedBlobs int      `json:"referencedBlobs"`
	OrphanBlobs     int      `json:"orphanBlobs"`
	ReclaimedBytes  int64    `json:"reclaimedBytes"`
	DeletedBlobs    []string `json:"deletedBlobs"`
	OrphanFiles     []string `json:"orphanFiles"`
}

// GetWorkspaceGraph builds the cross-domain asset dependency graph and diagnostic report.
func (a *App) GetWorkspaceGraph(ctx context.Context, slugOrPath string) (graph.Report, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return graph.Report{}, err
	}
	obs, _ := a.observeWorkspaceCached(ctx, ws.Path, "", false)
	return graph.Build(ws.Slug, ws.Path, obs.Assets)
}

// RunWorkspaceGC inspects the configured BlobStore and prunes (or reports under DryRun)
// unreferenced content-addressed blobs alongside unreferenced export files.
// Fails closed without deleting any blobs if reference collection fails for any workspace.
func (a *App) RunWorkspaceGC(ctx context.Context, slugOrPath string, opts GCOptions) (GCResult, error) {
	if err := validateStoreURIForContext(ctx, opts.PreviewStoreURI); err != nil {
		return GCResult{}, err
	}
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return GCResult{}, err
	}
	bs, storeURI, err := a.OpenBlobStore(ctx, ws.Path, opts.PreviewStoreURI)
	if err != nil {
		return GCResult{}, err
	}
	dirStore, ok := bs.(*blobstore.DirStore)
	if !ok {
		return GCResult{}, domain.InvalidInputError("garbage collection requires a local CAS/dir/repo blob store, got: "+storeURI, nil)
	}
	unlockGC, err := lockGCStore(dirStore.RootDir())
	if err != nil {
		return GCResult{}, err
	}
	defer unlockGC()

	allBlobs, err := dirStore.ListBlobs(ctx)
	if err != nil {
		return GCResult{}, err
	}

	referenced, err := a.collectReferencedBlobSHAs(ctx, ws.Slug, ws.Path, storeURI, dirStore.RootDir(), opts.DryRun)
	if err != nil {
		return GCResult{}, fmt.Errorf("aborting GC (fail-closed, 0 blobs deleted): %w", err)
	}
	graphReport, _ := a.GetWorkspaceGraph(ctx, ws.Slug)

	graceWindow := defaultGCGraceWindow
	if opts.GraceWindow != nil {
		graceWindow = *opts.GraceWindow
	}
	cutoff := time.Now().UTC().Add(-graceWindow)

	deleted := make([]string, 0)
	var reclaimed int64
	orphanCount := 0
	referencedCount := 0

	for _, meta := range allBlobs {
		sha := strings.ToLower(strings.TrimSpace(meta.SHA256))
		if _, isRef := referenced[sha]; isRef {
			referencedCount++
			continue
		}
		if graceWindow > 0 && blobWithinGraceWindow(dirStore, sha, meta, cutoff) {
			referencedCount++
			continue
		}
		orphanCount++
		reclaimed += meta.ByteSize
		if !opts.DryRun {
			if delErr := dirStore.Delete(ctx, sha); delErr != nil {
				return GCResult{}, delErr
			}
		}
		deleted = append(deleted, sha)
	}
	sort.Strings(deleted)

	orphanFiles := graphReport.OrphanFiles
	if orphanFiles == nil {
		orphanFiles = []string{}
	}

	return GCResult{
		WorkspaceSlug:   ws.Slug,
		StoreURI:        storeURI,
		DryRun:          opts.DryRun,
		TotalBlobs:      len(allBlobs),
		ReferencedBlobs: referencedCount,
		OrphanBlobs:     orphanCount,
		ReclaimedBytes:  reclaimed,
		DeletedBlobs:    deleted,
		OrphanFiles:     orphanFiles,
	}, nil
}

func blobWithinGraceWindow(dirStore *blobstore.DirStore, sha string, meta blobstore.BlobMeta, cutoff time.Time) bool {
	newest := meta.CreatedAt.UTC()
	if modTime, ok := dirStore.BlobModTime(sha); ok && modTime.After(newest) {
		newest = modTime
	}
	return !newest.IsZero() && newest.After(cutoff)
}

type gcWorkspaceTarget struct {
	slug string
	path string
}

func (a *App) collectReferencedBlobSHAs(ctx context.Context, targetSlug, targetPath, storeURI, storeRoot string, dryRun bool) (map[string]struct{}, error) {
	refs := make(map[string]struct{})
	targets, err := a.resolveGCWorkspaceTargets(ctx, targetSlug, targetPath, storeURI, storeRoot, dryRun)
	if err != nil {
		return nil, err
	}
	for _, w := range targets {
		if err := a.collectOneWorkspaceBlobSHAs(ctx, w, refs); err != nil {
			return nil, fmt.Errorf("workspace %s: %w", w.slug, err)
		}
	}
	// Also scan any build cache entries stored directly inside the shared CAS storeRoot/entries/.
	collectBuildCacheDirBlobSHAs(filepath.Join(storeRoot, "entries"), refs)
	return refs, nil
}

func (a *App) resolveGCWorkspaceTargets(ctx context.Context, targetSlug, targetPath, storeURI, storeRoot string, dryRun bool) ([]gcWorkspaceTarget, error) {
	targets := []gcWorkspaceTarget{{slug: targetSlug, path: targetPath}}
	isSharedDir := strings.HasPrefix(storeURI, "dir://") && !isSubpathOrEqual(targetPath, storeRoot)
	if storeURI != blobstore.DefaultURI && !isSharedDir {
		return targets, nil
	}
	if a.store == nil {
		if isSharedDir && !dryRun {
			return nil, domain.InvalidInputError("cannot prune shared dir:// blob store outside workspace without registered workspace index; run with --dry-run or via daemon", nil)
		}
		return targets, nil
	}
	allWS, err := a.store.ListWorkspaces(ctx)
	if err != nil {
		return nil, fmt.Errorf("list workspaces for shared CAS GC: %w", err)
	}
	if len(allWS) == 0 {
		return targets, nil
	}
	seen := make(map[string]struct{}, len(allWS)+1)
	out := make([]gcWorkspaceTarget, 0, len(allWS)+1)
	for _, w := range allWS {
		seen[w.Slug] = struct{}{}
		out = append(out, gcWorkspaceTarget{slug: w.Slug, path: w.Path})
	}
	if _, ok := seen[targetSlug]; !ok {
		out = append(out, gcWorkspaceTarget{slug: targetSlug, path: targetPath})
	}
	return out, nil
}

func (a *App) collectOneWorkspaceBlobSHAs(ctx context.Context, w gcWorkspaceTarget, refs map[string]struct{}) error {
	addSHA := func(raw string) {
		clean := strings.ToLower(strings.TrimSpace(raw))
		if len(clean) == 64 {
			refs[clean] = struct{}{}
		}
	}
	if err := a.collectStagedBlobSHAs(ctx, w.slug, addSHA); err != nil {
		return err
	}
	if err := a.collectDeliveryBlobSHAs(ctx, w, addSHA); err != nil {
		return err
	}
	obs, err := a.observeWorkspaceCached(ctx, w.path, "", false)
	if err != nil {
		return fmt.Errorf("observe workspace: %w", err)
	}
	for _, asset := range obs.Assets {
		addSHA(asset.SHA256)
	}
	rs, _, err := a.OpenReviewStore(ctx, w.slug, w.path, "")
	if err != nil {
		return fmt.Errorf("open review store: %w", err)
	}
	revs, err := rs.List(ctx, reviewstore.ListFilter{ProjectID: w.slug})
	if err != nil {
		return fmt.Errorf("list reviews: %w", err)
	}
	for _, r := range revs {
		addSHA(r.ContentSHA256)
	}
	// Scan workspace build cache entries (.gforge/cache/build/entries/*.json or configured cache_dir).
	cacheRel := DefaultBuildCacheRelDir
	if cfg, cfgErr := workspace.LoadConfig(w.path); cfgErr == nil && cfg.Build != nil && strings.TrimSpace(cfg.Build.CacheDir) != "" {
		cacheRel = strings.TrimSpace(cfg.Build.CacheDir)
	}
	if cacheDir, err := workspace.ResolveSafePath(w.path, cacheRel); err == nil {
		collectBuildCacheDirBlobSHAs(filepath.Join(cacheDir, "entries"), refs)
	}
	return nil
}

func (a *App) collectDeliveryBlobSHAs(ctx context.Context, w gcWorkspaceTarget, addSHA func(string)) error {
	if a.store == nil {
		return nil
	}
	deliveries, err := a.store.ListDeliveries(ctx, w.slug, 1000)
	if err != nil {
		return fmt.Errorf("list deliveries: %w", err)
	}
	for _, d := range deliveries {
		for _, match := range sha256HexRe.FindAllString(d.StudioURL, -1) {
			addSHA(match)
		}
		for _, ap := range d.ArtifactPaths {
			for _, match := range sha256HexRe.FindAllString(ap, -1) {
				addSHA(match)
			}
			safe, sErr := workspace.ResolveSafePath(w.path, ap)
			if sErr != nil {
				continue
			}
			info, stErr := os.Stat(safe)
			if stErr != nil || info.IsDir() || info.Size() > 64<<20 {
				continue
			}
			// #nosec G304 -- safe is strictly jailed inside workspace root.
			if raw, rErr := os.ReadFile(safe); rErr == nil {
				sum := sha256.Sum256(raw)
				addSHA(hex.EncodeToString(sum[:]))
			}
		}
	}
	return nil
}

func collectBuildCacheDirBlobSHAs(entriesDir string, refs map[string]struct{}) {
	entries, err := os.ReadDir(entriesDir)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return
		}
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		full := filepath.Join(entriesDir, e.Name())
		// #nosec G304 -- entriesDir is a validated cache/entries directory.
		raw, rErr := os.ReadFile(full)
		if rErr != nil {
			continue
		}
		var ce pipeline.CacheEntry
		if json.Unmarshal(raw, &ce) != nil {
			continue
		}
		for _, art := range ce.Artifacts {
			clean := strings.ToLower(strings.TrimSpace(art.SHA256))
			if len(clean) == 64 {
				refs[clean] = struct{}{}
			}
		}
	}
}

func (a *App) collectStagedBlobSHAs(ctx context.Context, slug string, addSHA func(string)) error {
	if a.store == nil {
		return nil
	}
	offset := 0
	for {
		batches, err := a.store.ListStagedBatchesPage(ctx, slug, "", gcStagedBatchPage, offset)
		if err != nil {
			return fmt.Errorf("list staged batches (offset %d): %w", offset, err)
		}
		for _, b := range batches {
			var parsed blobstore.StagedBatch
			if uErr := json.Unmarshal([]byte(b.ManifestJSON), &parsed); uErr != nil {
				return fmt.Errorf("parse staged batch %s manifest: %w", b.ID, uErr)
			}
			for _, it := range parsed.Items {
				addSHA(it.SHA256)
			}
		}
		if len(batches) < gcStagedBatchPage {
			return nil
		}
		offset += len(batches)
	}
}
