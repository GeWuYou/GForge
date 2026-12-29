// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"sort"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/graph"
	"github.com/GeWuYou/GForge/internal/store/blobstore"
	"github.com/GeWuYou/GForge/internal/store/reviewstore"
)

// GCOptions configures CAS blob garbage collection for a workspace.
type GCOptions struct {
	DryRun          bool
	PreviewStoreURI string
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
func (a *App) RunWorkspaceGC(ctx context.Context, slugOrPath string, opts GCOptions) (GCResult, error) {
	if err := validateStoreURIForContext(ctx, opts.PreviewStoreURI); err != nil {
		return GCResult{}, err
	}
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return GCResult{}, err
	}
	bs, storeURI, err := a.OpenBlobStore(ws.Path, opts.PreviewStoreURI)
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

	referenced := a.collectReferencedBlobSHAs(ctx, ws.Slug, ws.Path, storeURI)
	graphReport, _ := a.GetWorkspaceGraph(ctx, ws.Slug)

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

type gcWorkspaceTarget struct {
	slug string
	path string
}

func (a *App) collectReferencedBlobSHAs(ctx context.Context, targetSlug, targetPath, storeURI string) map[string]struct{} {
	refs := make(map[string]struct{})
	targets := a.resolveGCWorkspaceTargets(ctx, targetSlug, targetPath, storeURI)
	for _, w := range targets {
		a.collectOneWorkspaceBlobSHAs(ctx, w, refs)
	}
	return refs
}

func (a *App) resolveGCWorkspaceTargets(ctx context.Context, targetSlug, targetPath, storeURI string) []gcWorkspaceTarget {
	targets := []gcWorkspaceTarget{{slug: targetSlug, path: targetPath}}
	if storeURI != blobstore.DefaultURI || a.store == nil {
		return targets
	}
	allWS, err := a.store.ListWorkspaces(ctx)
	if err != nil || len(allWS) == 0 {
		return targets
	}
	out := make([]gcWorkspaceTarget, 0, len(allWS))
	for _, w := range allWS {
		out = append(out, gcWorkspaceTarget{slug: w.Slug, path: w.Path})
	}
	return out
}

func (a *App) collectOneWorkspaceBlobSHAs(ctx context.Context, w gcWorkspaceTarget, refs map[string]struct{}) {
	addSHA := func(raw string) {
		clean := strings.ToLower(strings.TrimSpace(raw))
		if len(clean) == 64 {
			refs[clean] = struct{}{}
		}
	}
	a.collectStagedBlobSHAs(ctx, w.slug, addSHA)
	if obs, err := a.observeWorkspaceCached(ctx, w.path, "", false); err == nil {
		for _, asset := range obs.Assets {
			addSHA(asset.SHA256)
		}
	}
	if rs, _, err := a.OpenReviewStore(w.slug, w.path, ""); err == nil {
		if revs, lErr := rs.List(ctx, reviewstore.ListFilter{ProjectID: w.slug}); lErr == nil {
			for _, r := range revs {
				addSHA(r.ContentSHA256)
			}
		}
	}
}

func (a *App) collectStagedBlobSHAs(ctx context.Context, slug string, addSHA func(string)) {
	if a.store == nil {
		return
	}
	batches, err := a.store.ListStagedBatches(ctx, slug, "", 500)
	if err != nil {
		return
	}
	for _, b := range batches {
		var parsed blobstore.StagedBatch
		if json.Unmarshal([]byte(b.ManifestJSON), &parsed) != nil {
			continue
		}
		for _, it := range parsed.Items {
			addSHA(it.SHA256)
		}
	}
}
