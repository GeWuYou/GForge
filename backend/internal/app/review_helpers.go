// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"time"

	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/store/reviewstore"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// SyncWorkspaceReviews copies review records from fromURI to toURI for a workspace.
func (a *App) SyncWorkspaceReviews(ctx context.Context, slugOrPath, fromURI, toURI string) (int, error) {
	if err := validateStoreURIForContext(ctx, fromURI); err != nil {
		return 0, err
	}
	if err := validateStoreURIForContext(ctx, toURI); err != nil {
		return 0, err
	}
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return 0, err
	}
	src, _, err := a.OpenReviewStore(ctx, ws.Slug, ws.Path, fromURI)
	if err != nil {
		return 0, err
	}
	dst, _, err := a.OpenReviewStore(ctx, ws.Slug, ws.Path, toURI)
	if err != nil {
		return 0, err
	}
	return reviewstore.Sync(ctx, ws.Slug, src, dst)
}

func (a *App) getStoredAssetFeedback(ctx context.Context, slug, domainName, targetID string) AssetFeedback {
	if fb, ok := a.getReviewStoreFeedback(ctx, slug, domainName, targetID); ok {
		return fb
	}
	if a.store != nil {
		if rec, err := a.store.GetAssetFeedback(ctx, slug, domainName, targetID); err == nil {
			return AssetFeedback{
				Domain:     domainName,
				TargetID:   targetID,
				Status:     rec.Status,
				Notes:      rec.Notes,
				DetailJSON: rec.DetailJSON,
				StoreURI:   "sqlite://",
				UpdatedAt:  rec.UpdatedAt.UTC().Format(time.RFC3339),
			}
		}
	}
	return AssetFeedback{
		Domain:    domainName,
		TargetID:  targetID,
		Status:    palette.FeedbackPending,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
}

func (a *App) getReviewStoreFeedback(ctx context.Context, slug, domainName, targetID string) (AssetFeedback, bool) {
	if a.store == nil {
		return AssetFeedback{}, false
	}
	ws, err := a.store.GetWorkspace(ctx, slug)
	if err != nil {
		return AssetFeedback{}, false
	}
	rs, uri, err := a.OpenReviewStore(ctx, ws.Slug, ws.Path, "")
	if err != nil {
		return AssetFeedback{}, false
	}
	rec, ok, err := rs.Get(ctx, ws.Slug, domainName, targetID)
	if err != nil || !ok {
		return AssetFeedback{}, false
	}
	return AssetFeedback{
		Domain:        domainName,
		TargetID:      targetID,
		Status:        rec.Status,
		Notes:         rec.Notes,
		DetailJSON:    rec.DetailJSON,
		ContentSHA256: rec.ContentSHA256,
		Origin:        rec.Origin,
		SubTarget:     rec.SubTarget,
		StoreURI:      uri,
		UpdatedAt:     rec.UpdatedAt.UTC().Format(time.RFC3339),
	}, true
}

func (a *App) summarizeWorkspace(ctx context.Context, rec store.WorkspaceRecord, baseURL string) WorkspaceSummary {
	paletteCount := 0
	if items, err := workspace.ListPalettes(rec.Path); err == nil {
		paletteCount = len(items)
	}
	uiChromeCount := 0
	if items, err := workspace.ListUIChromes(rec.Path); err == nil {
		uiChromeCount = len(items)
	}
	spriteCount := 0
	if items, err := workspace.ListSprites(rec.Path); err == nil {
		spriteCount = len(items)
	}
	audioCount := 0
	if items, err := workspace.ListAudioPacks(rec.Path); err == nil {
		audioCount = len(items)
	}
	portraitCount := 0
	if items, err := workspace.ListPortraits(rec.Path); err == nil {
		portraitCount = len(items)
	}
	mediaQaCount := 0
	if items, err := workspace.ListVfxManifests(rec.Path); err == nil {
		mediaQaCount += len(items)
	}
	if items, err := workspace.ListTrailerManifests(rec.Path); err == nil {
		mediaQaCount += len(items)
	}
	if cat, err := a.observeWorkspaceCached(ctx, rec.Path, "", false); err == nil {
		for _, item := range cat.Assets {
			switch item.Domain {
			case DomainPalette:
				paletteCount++
			case DomainUIChrome:
				uiChromeCount++
			case DomainSprite:
				spriteCount++
			case DomainAudio:
				audioCount++
			case DomainPortrait:
				portraitCount++
			case DomainMediaQA:
				mediaQaCount++
			}
		}
	}
	return WorkspaceSummary{
		Slug:          rec.Slug,
		Name:          rec.Name,
		Path:          rec.Path,
		Engine:        rec.Engine,
		PaletteCount:  paletteCount,
		UIChromeCount: uiChromeCount,
		SpriteCount:   spriteCount,
		AudioCount:    audioCount,
		PortraitCount: portraitCount,
		MediaQaCount:  mediaQaCount,
		StudioURL:     paletteStudioURL(baseURL, rec.Slug, "", ""),
		RegisteredAt:  rec.RegisteredAt,
		UpdatedAt:     rec.UpdatedAt,
	}
}
