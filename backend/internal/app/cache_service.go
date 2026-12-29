// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/pipeline"
	"github.com/GeWuYou/GForge/internal/store/blobstore"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// BuildCacheStatus summarizes local build cache disk usage, entries, and remote CAS configuration.
type BuildCacheStatus struct {
	WorkspaceSlug    string                `json:"workspaceSlug"`
	Stats            pipeline.CacheStats   `json:"stats"`
	Entries          []pipeline.CacheEntry `json:"entries"`
	RemoteCASURI     string                `json:"remoteCasUri,omitempty"`
	RemoteConfigured bool                  `json:"remoteConfigured"`
}

// BuildCacheSyncResult wraps a push or pull synchronization report with the resolved remote URI.
type BuildCacheSyncResult struct {
	WorkspaceSlug string                   `json:"workspaceSlug"`
	RemoteURI     string                   `json:"remoteUri"`
	Report        pipeline.CacheSyncReport `json:"report"`
}

// PruneBuildCacheInput configures local build cache eviction by entry age and/or byte budget.
type PruneBuildCacheInput struct {
	MaxAgeSec int64 `json:"maxAgeSec,omitempty"`
	MaxBytes  int64 `json:"maxBytes,omitempty"`
	DryRun    bool  `json:"dryRun,omitempty"`
}

// BuildCachePruneResult wraps a local build cache prune report.
type BuildCachePruneResult struct {
	WorkspaceSlug string               `json:"workspaceSlug"`
	Report        pipeline.PruneReport `json:"report"`
}

// GetBuildCacheStatus inspects the workspace's local content-addressed build cache stats,
// stored entry manifests, and configured remote CAS status.
func (a *App) GetBuildCacheStatus(ctx context.Context, slugOrPath string) (BuildCacheStatus, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return BuildCacheStatus{}, err
	}
	cfg, _ := workspace.LoadConfig(ws.Path)
	cache, err := a.openWorkspaceBuildCache(ctx, ws.Path, cfg)
	if err != nil {
		return BuildCacheStatus{}, err
	}
	stats, err := cache.Stats()
	if err != nil {
		return BuildCacheStatus{}, err
	}
	entries, err := cache.ListEntries()
	if err != nil {
		return BuildCacheStatus{}, err
	}
	if entries == nil {
		entries = []pipeline.CacheEntry{}
	}

	wsPreviewURI := ""
	if cfg.Preview != nil {
		wsPreviewURI = strings.TrimSpace(cfg.Preview.Store)
	}
	resolvedURI := blobstore.ResolveURI(blobstore.ResolveInput{WorkspaceURI: wsPreviewURI})
	remoteConfigured := (cfg.Build != nil && cfg.Build.RemoteCAS) || (resolvedURI != "" && resolvedURI != blobstore.DefaultURI)

	return BuildCacheStatus{
		WorkspaceSlug:    ws.Slug,
		Stats:            stats,
		Entries:          entries,
		RemoteCASURI:     resolvedURI,
		RemoteConfigured: remoteConfigured,
	}, nil
}

// PushBuildCache uploads all local build cache entries and missing blobs to the target BlobStore CAS.
func (a *App) PushBuildCache(ctx context.Context, slugOrPath, remoteURI string) (BuildCacheSyncResult, error) {
	if err := validateStoreURIForContext(ctx, remoteURI); err != nil {
		return BuildCacheSyncResult{}, err
	}
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return BuildCacheSyncResult{}, err
	}
	cfg, _ := workspace.LoadConfig(ws.Path)
	cache, err := a.openWorkspaceBuildCache(ctx, ws.Path, cfg)
	if err != nil {
		return BuildCacheSyncResult{}, err
	}
	bs, resolvedURI, err := a.OpenBlobStore(ctx, ws.Path, remoteURI)
	if err != nil {
		return BuildCacheSyncResult{}, err
	}
	rep, err := cache.Push(ctx, &blobStoreCASAdapter{bs: bs})
	if err != nil {
		return BuildCacheSyncResult{}, err
	}
	return BuildCacheSyncResult{
		WorkspaceSlug: ws.Slug,
		RemoteURI:     resolvedURI,
		Report:        rep,
	}, nil
}

// PullBuildCache downloads requested cache keys (or all cache keys for the current build plan)
// from the target BlobStore CAS into the workspace's local build cache.
func (a *App) PullBuildCache(ctx context.Context, slugOrPath, remoteURI, target string, keys []string) (BuildCacheSyncResult, error) {
	if err := validateStoreURIForContext(ctx, remoteURI); err != nil {
		return BuildCacheSyncResult{}, err
	}
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return BuildCacheSyncResult{}, err
	}
	cfg, _ := workspace.LoadConfig(ws.Path)
	cache, err := a.openWorkspaceBuildCache(ctx, ws.Path, cfg)
	if err != nil {
		return BuildCacheSyncResult{}, err
	}

	pullKeys := normalizeCacheKeys(keys)
	if len(pullKeys) == 0 {
		plan, _, pErr := a.prepareBuildPlan(ctx, ws.Path, target)
		if pErr != nil {
			return BuildCacheSyncResult{}, pErr
		}
		for _, ps := range plan.Steps {
			if strings.TrimSpace(ps.CacheKey) != "" {
				pullKeys = append(pullKeys, ps.CacheKey)
			}
		}
	}

	bs, resolvedURI, err := a.OpenBlobStore(ctx, ws.Path, remoteURI)
	if err != nil {
		return BuildCacheSyncResult{}, err
	}
	rep, err := cache.Pull(ctx, pullKeys, &blobStoreCASAdapter{bs: bs})
	if err != nil {
		return BuildCacheSyncResult{}, err
	}
	return BuildCacheSyncResult{
		WorkspaceSlug: ws.Slug,
		RemoteURI:     resolvedURI,
		Report:        rep,
	}, nil
}

// PruneBuildCache evicts expired or over-budget entries and sweeps unreferenced blobs.
func (a *App) PruneBuildCache(ctx context.Context, slugOrPath string, in PruneBuildCacheInput) (BuildCachePruneResult, error) {
	if in.MaxAgeSec < 0 {
		return BuildCachePruneResult{}, domain.InvalidInputError("maxAgeSec must be >= 0", nil)
	}
	if in.MaxBytes < 0 {
		return BuildCachePruneResult{}, domain.InvalidInputError("maxBytes must be >= 0", nil)
	}
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return BuildCachePruneResult{}, err
	}
	cfg, _ := workspace.LoadConfig(ws.Path)
	cache, err := a.openWorkspaceBuildCache(ctx, ws.Path, cfg)
	if err != nil {
		return BuildCachePruneResult{}, err
	}
	rep, err := cache.Prune(ctx, pipeline.PruneOptions{
		MaxAge:   time.Duration(in.MaxAgeSec) * time.Second,
		MaxBytes: in.MaxBytes,
		DryRun:   in.DryRun,
	})
	if err != nil {
		return BuildCachePruneResult{}, err
	}
	return BuildCachePruneResult{
		WorkspaceSlug: ws.Slug,
		Report:        rep,
	}, nil
}

func normalizeCacheKeys(keys []string) []string {
	if len(keys) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(keys))
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		trimmed := strings.TrimSpace(k)
		if trimmed == "" {
			continue
		}
		if _, dup := seen[trimmed]; dup {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}
