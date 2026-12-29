// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/graph"
	"github.com/GeWuYou/GForge/internal/store/blobstore"
	"github.com/GeWuYou/GForge/internal/store/reviewstore"
)

const (
	defaultGCGraceWindow = 5 * time.Minute
	gcStagedBatchPage    = 200
)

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

	allBlobs, err := dirStore.ListBlobs(ctx)
	if err != nil {
		return GCResult{}, err
	}

	referenced, err := a.collectReferencedBlobSHAs(ctx, ws.Slug, ws.Path, storeURI)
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

func (a *App) collectReferencedBlobSHAs(ctx context.Context, targetSlug, targetPath, storeURI string) (map[string]struct{}, error) {
	refs := make(map[string]struct{})
	targets, err := a.resolveGCWorkspaceTargets(ctx, targetSlug, targetPath, storeURI)
	if err != nil {
		return nil, err
	}
	for _, w := range targets {
		if err := a.collectOneWorkspaceBlobSHAs(ctx, w, refs); err != nil {
			return nil, fmt.Errorf("workspace %s: %w", w.slug, err)
		}
	}
	return refs, nil
}

func (a *App) resolveGCWorkspaceTargets(ctx context.Context, targetSlug, targetPath, storeURI string) ([]gcWorkspaceTarget, error) {
	targets := []gcWorkspaceTarget{{slug: targetSlug, path: targetPath}}
	if storeURI != blobstore.DefaultURI || a.store == nil {
		return targets, nil
	}
	allWS, err := a.store.ListWorkspaces(ctx)
	if err != nil {
		return nil, fmt.Errorf("list workspaces for shared CAS GC: %w", err)
	}
	if len(allWS) == 0 {
		return targets, nil
	}
	out := make([]gcWorkspaceTarget, 0, len(allWS))
	for _, w := range allWS {
		out = append(out, gcWorkspaceTarget{slug: w.Slug, path: w.Path})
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
	return nil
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
