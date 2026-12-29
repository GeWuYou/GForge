// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"

	"github.com/GeWuYou/GForge/internal/domain/tileset"
	"github.com/GeWuYou/GForge/internal/domain/typography"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/store/reviewstore"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func (a *App) collectTilesetReviewsCached(
	ctx context.Context,
	ws store.WorkspaceRecord,
	base string,
	revMap map[string]reviewstore.ReviewRecord,
	storeURI string,
) ([]ReviewItem, []string) {
	files, warnings, err := workspace.ListTilesetsWithWarnings(ws.Path)
	if err != nil {
		return nil, warnings
	}
	out := make([]ReviewItem, 0, len(files))
	for _, f := range files {
		sha := jsonSHA256(f.Spec)
		passed, failCount := a.cachedAuditOutcome(ctx, ws.Slug, DomainTileset, f.ID, sha, func() (bool, int, int) {
			rep := tileset.AuditTileset(f.Spec)
			return rep.Passed, rep.PassCount, rep.FailCount
		})
		prevURL := resolveTilesetTexturePreviewURL(ws.Slug, ws.Path, f.Spec)
		out = append(out, buildManagedReviewItem(ws.Slug, base, DomainTileset, f.ID, f.Name, sha, passed, failCount, prevURL, revMap, storeURI))
	}
	return out, warnings
}

func (a *App) collectTypographyReviewsCached(
	ctx context.Context,
	ws store.WorkspaceRecord,
	base string,
	revMap map[string]reviewstore.ReviewRecord,
	storeURI string,
) ([]ReviewItem, []string) {
	files, warnings, err := workspace.ListTypographyWithWarnings(ws.Path)
	if err != nil {
		return nil, warnings
	}
	out := make([]ReviewItem, 0, len(files))
	for _, f := range files {
		sha := jsonSHA256(f.Spec)
		passed, failCount := a.cachedAuditOutcome(ctx, ws.Slug, DomainTypography, f.ID, sha, func() (bool, int, int) {
			rep := typography.AuditTypography(f.Spec)
			return rep.Passed, rep.PassCount, rep.FailCount
		})
		out = append(out, buildManagedReviewItem(ws.Slug, base, DomainTypography, f.ID, f.Name, sha, passed, failCount, "", revMap, storeURI))
	}
	return out, warnings
}
