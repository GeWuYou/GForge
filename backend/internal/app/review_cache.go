// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"time"

	"github.com/GeWuYou/GForge/internal/domain/audio"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/domain/portrait"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
	"github.com/GeWuYou/GForge/internal/domain/uichrome"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/store/reviewstore"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func (a *App) cachedAuditOutcome(
	ctx context.Context,
	projectID, domainName, relAssetID, contentSHA string,
	compute func() (passed bool, passCount int, failCount int),
) (bool, int) {
	if a.store != nil && contentSHA != "" {
		if hit, ok, err := a.store.GetAuditCache(ctx, projectID, domainName, relAssetID, contentSHA); err == nil && ok {
			return hit.Passed, hit.FailCount
		}
	}
	passed, passCount, failCount := compute()
	if a.store != nil && contentSHA != "" {
		_ = a.store.PutAuditCache(ctx, store.AuditCacheRecord{
			ProjectID:     projectID,
			Domain:        domainName,
			RelAssetID:    relAssetID,
			ContentSHA256: contentSHA,
			Passed:        passed,
			PassCount:     passCount,
			FailCount:     failCount,
		})
	}
	return passed, failCount
}

func fileSHA256(path string) string {
	raw, err := os.ReadFile(path) //nolint:gosec // G304,G703: path originates from jailed workspace loaders
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func jsonSHA256(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (a *App) loadReviewMap(ctx context.Context, ws store.WorkspaceRecord, explicitStoreURI string) map[string]reviewstore.ReviewRecord {
	out := make(map[string]reviewstore.ReviewRecord)
	// First seed from legacy SQLite asset_feedback so existing verdicts remain visible.
	if a.store != nil {
		if legacy, err := a.store.ListAssetFeedback(ctx, ws.Slug, "", 0); err == nil {
			for _, rec := range legacy {
				out[rec.Domain+"\x00"+rec.TargetID] = reviewstore.ReviewRecord{
					ProjectID:  ws.Slug,
					Domain:     rec.Domain,
					RelAssetID: rec.TargetID,
					Status:     rec.Status,
					Notes:      rec.Notes,
					DetailJSON: rec.DetailJSON,
					StoreURI:   "sqlite://",
					UpdatedAt:  rec.UpdatedAt,
				}
			}
		}
	}
	// Overlay active pluggable ReviewStore (takes precedence over legacy SQLite rows).
	if rs, _, err := a.OpenReviewStore(ctx, ws.Slug, ws.Path, explicitStoreURI); err == nil {
		if recs, lErr := rs.List(ctx, reviewstore.ListFilter{ProjectID: ws.Slug}); lErr == nil {
			for _, r := range recs {
				out[r.Domain+"\x00"+r.RelAssetID] = r
			}
		}
	}
	return out
}

func (a *App) collectPaletteReviewsCached(ctx context.Context, ws store.WorkspaceRecord, base string, revMap map[string]reviewstore.ReviewRecord, storeURI string) ([]ReviewItem, []string) {
	files, warnings, err := workspace.ListPalettesWithWarnings(ws.Path)
	if err != nil {
		return nil, warnings
	}
	out := make([]ReviewItem, 0, len(files))
	for _, f := range files {
		sha := jsonSHA256(f.Spec)
		passed, failCount := a.cachedAuditOutcome(ctx, ws.Slug, DomainPalette, f.ID, sha, func() (bool, int, int) {
			rep := palette.AuditTheme(f.Spec)
			return rep.Passed, rep.PassCount, rep.FailCount
		})
		fb, _ := a.GetPaletteFeedback(ctx, ws.Slug, f.ID)
		rev, hasRev := revMap[DomainPalette+"\x00"+f.ID]
		status, notes, updatedAt := fb.Status, fb.Notes, fb.UpdatedAt
		stale := false
		var subTarget map[string]any
		if hasRev && rev.Status != "" {
			status = rev.Status
			notes = rev.Notes
			updatedAt = rev.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00")
			subTarget = rev.SubTarget
			stale = rev.ContentSHA256 != "" && sha != "" && rev.ContentSHA256 != sha
		}
		studioPath := RelativeStudioPath(ws.Slug, DomainPalette, f.ID, "")
		out = append(out, ReviewItem{
			Domain:        DomainPalette,
			TargetID:      f.ID,
			Name:          f.Name,
			Status:        status,
			Notes:         notes,
			AuditPassed:   passed,
			FailCount:     failCount,
			ContentSHA256: sha,
			Stale:         stale,
			GitStatus:     "clean",
			Origin:        "managed",
			SubTarget:     subTarget,
			StoreURI:      storeURI,
			StudioPath:    studioPath,
			StudioURL:     assetStudioURL(base, ws.Slug, DomainPalette, f.ID, ""),
			UpdatedAt:     updatedAt,
		})
	}
	return out, warnings
}

func (a *App) collectUIChromeReviewsCached(ctx context.Context, ws store.WorkspaceRecord, base string, revMap map[string]reviewstore.ReviewRecord, storeURI string) ([]ReviewItem, []string) {
	files, warnings, err := workspace.ListUIChromesWithWarnings(ws.Path)
	if err != nil {
		return nil, warnings
	}
	out := make([]ReviewItem, 0, len(files))
	for _, f := range files {
		sha := uiChromeCompositeSHA(ws.Path, f.Spec)
		passed, failCount := a.cachedAuditOutcome(ctx, ws.Slug, DomainUIChrome, f.ID, sha, func() (bool, int, int) {
			ramp := resolveChromeRamp(ws.Path, f.Spec)
			rep := uichrome.AuditChromeSpec(f.Spec, ramp)
			return rep.Passed, rep.PassCount, rep.FailCount
		})
		out = append(out, buildManagedReviewItem(ws.Slug, base, DomainUIChrome, f.ID, f.Name, sha, passed, failCount, "", revMap, storeURI))
	}
	return out, warnings
}

func (a *App) collectSpriteReviewsCached(ctx context.Context, ws store.WorkspaceRecord, base string, revMap map[string]reviewstore.ReviewRecord, storeURI string) ([]ReviewItem, []string) {
	files, warnings, err := workspace.ListSpritesWithWarnings(ws.Path)
	if err != nil {
		return nil, warnings
	}
	out := make([]ReviewItem, 0, len(files))
	for _, f := range files {
		sha := spriteCompositeSHA(f)
		passed, failCount := a.cachedAuditOutcome(ctx, ws.Slug, DomainSprite, f.ID, sha, func() (bool, int, int) {
			p, fc := spriteReviewAuditCounts(ws.Path, f.ID)
			pc := 0
			if p {
				pc = 1
			}
			return p, pc, fc
		})
		prevURL := ""
		if rel, rErr := workspace.NewLocalFS(ws.Path).Rel(f.FilePath); rErr == nil {
			prevURL = blobPreviewURL(ws.Slug, workspace.EncodeRelBlobRef(rel), "")
		}
		out = append(out, buildManagedReviewItem(ws.Slug, base, DomainSprite, f.ID, f.ID, sha, passed, failCount, prevURL, revMap, storeURI))
	}
	return out, warnings
}

func (a *App) collectAudioReviewsCached(ctx context.Context, ws store.WorkspaceRecord, base string, revMap map[string]reviewstore.ReviewRecord, storeURI string) ([]ReviewItem, []string) {
	files, warnings, err := workspace.ListAudioPacksWithWarnings(ws.Path)
	if err != nil {
		return nil, warnings
	}
	sourcesDir := a.defaultAudioSourcesDir(ws.Path)
	out := make([]ReviewItem, 0, len(files))
	for _, f := range files {
		sha := audioCompositeSHA(sourcesDir, f.Spec)
		passed, failCount := a.cachedAuditOutcome(ctx, ws.Slug, DomainAudio, f.ID, sha, func() (bool, int, int) {
			loader := a.workspaceAudioLoader(ctx, ws.Path)
			variants, _, rErr := audio.RenderPack(f.Spec, loader)
			if rErr != nil {
				return false, 0, 1
			}
			rep := audio.AuditRenderedPack(f.Spec, variants, nil)
			return rep.Passed, rep.PassCount, rep.FailCount
		})
		out = append(out, buildManagedReviewItem(ws.Slug, base, DomainAudio, f.ID, f.Name, sha, passed, failCount, "", revMap, storeURI))
	}
	return out, warnings
}

func (a *App) collectPortraitReviewsCached(ctx context.Context, ws store.WorkspaceRecord, base string, revMap map[string]reviewstore.ReviewRecord, storeURI string) ([]ReviewItem, []string) {
	files, warnings, err := workspace.ListPortraitsWithWarnings(ws.Path)
	if err != nil {
		return nil, warnings
	}
	out := make([]ReviewItem, 0, len(files))
	for _, f := range files {
		sha := jsonSHA256(f.Spec)
		passed, failCount := a.cachedAuditOutcome(ctx, ws.Slug, DomainPortrait, f.ID, sha, func() (bool, int, int) {
			rep, rErr := portrait.AuditRig(f.Spec, portrait.DefaultPhases, portrait.DefaultGrid)
			if rErr != nil {
				return false, 0, 1
			}
			pc, fc := countPortraitAuditStats(rep)
			return rep.Passed, pc, fc
		})
		out = append(out, buildManagedReviewItem(ws.Slug, base, DomainPortrait, f.ID, f.Name, sha, passed, failCount, "", revMap, storeURI))
	}
	return out, warnings
}

func (a *App) collectMediaQAReviewsCached(ctx context.Context, ws store.WorkspaceRecord, base string, revMap map[string]reviewstore.ReviewRecord, storeURI string) ([]ReviewItem, []string) {
	out := make([]ReviewItem, 0)
	var warnings []string
	if vfxFiles, vfxWarn, err := workspace.ListVfxManifestsWithWarnings(ws.Path); err == nil {
		warnings = append(warnings, vfxWarn...)
		for _, f := range vfxFiles {
			sha := vfxCompositeSHA(ws.Path, f)
			passed, failCount := a.cachedAuditOutcome(ctx, ws.Slug, DomainMediaQA, f.ID, sha, func() (bool, int, int) {
				manifest, imgs, _, lErr := workspace.LoadVfxManifest(ws.Path, f.ID)
				if lErr != nil {
					return false, 0, 1
				}
				rep, aErr := auditVfxManifestInWorkspace(ws.Path, manifest, imgs)
				if aErr != nil {
					return false, 0, 1
				}
				return rep.Passed, rep.PassCount, rep.FailCount
			})
			out = append(out, buildManagedReviewItem(ws.Slug, base, DomainMediaQA, f.ID, f.Name, sha, passed, failCount, "", revMap, storeURI))
		}
	}
	if trlFiles, trlWarn, err := workspace.ListTrailerManifestsWithWarnings(ws.Path); err == nil {
		warnings = append(warnings, trlWarn...)
		for _, f := range trlFiles {
			passed, failCount := a.latestTrailerAuditSummary(ctx, ws.Slug, f.ID)
			sha := fileSHA256(f.FilePath)
			out = append(out, buildManagedReviewItem(ws.Slug, base, DomainMediaQA, f.ID, f.Name, sha, passed, failCount, "", revMap, storeURI))
		}
	}
	return out, warnings
}

func buildManagedReviewItem(
	slug, base, domainName, targetID, name, sha string,
	passed bool,
	failCount int,
	previewURL string,
	revMap map[string]reviewstore.ReviewRecord,
	storeURI string,
) ReviewItem {
	status := palette.FeedbackPending
	notes := ""
	updatedAt := ""
	stale := false
	var subTarget map[string]any
	if rev, ok := revMap[domainName+"\x00"+targetID]; ok {
		if rev.Status != "" {
			status = rev.Status
		}
		notes = rev.Notes
		if !rev.UpdatedAt.IsZero() {
			updatedAt = rev.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00")
		}
		subTarget = rev.SubTarget
		stale = rev.ContentSHA256 != "" && sha != "" && rev.ContentSHA256 != sha
	}
	studioPath := RelativeStudioPath(slug, domainName, targetID, "")
	return ReviewItem{
		Domain:        domainName,
		TargetID:      targetID,
		Name:          name,
		Status:        status,
		Notes:         notes,
		AuditPassed:   passed,
		FailCount:     failCount,
		ContentSHA256: sha,
		Stale:         stale,
		GitStatus:     "clean",
		Origin:        "managed",
		PreviewURL:    previewURL,
		SubTarget:     subTarget,
		StoreURI:      storeURI,
		StudioPath:    studioPath,
		StudioURL:     assetStudioURL(base, slug, domainName, targetID, ""),
		UpdatedAt:     updatedAt,
	}
}

func (a *App) collectObservedAndStagedReviews(
	ctx context.Context,
	ws store.WorkspaceRecord,
	domFilter, base, resolvedStoreURI string,
	revMap map[string]reviewstore.ReviewRecord,
	forceRefresh bool,
) ([]ReviewItem, []string) {
	obs, warnings := a.collectObservedReviews(ctx, ws, domFilter, base, resolvedStoreURI, revMap, forceRefresh)
	staged := a.collectStagedReviews(ctx, ws, domFilter, base, resolvedStoreURI, revMap)
	return append(obs, staged...), warnings
}

func (a *App) collectObservedReviews(
	ctx context.Context,
	ws store.WorkspaceRecord,
	domFilter, base, resolvedStoreURI string,
	revMap map[string]reviewstore.ReviewRecord,
	forceRefresh bool,
) ([]ReviewItem, []string) {
	catalog, err := a.observeWorkspaceCached(ctx, ws.Path, domFilter, forceRefresh)
	if err != nil {
		return nil, nil
	}
	out := make([]ReviewItem, 0, len(catalog.Assets))
	for _, asset := range catalog.Assets {
		out = append(out, observedAssetToReviewItem(ws.Slug, base, resolvedStoreURI, asset, revMap))
	}
	return out, catalog.Warnings
}

func observedAssetToReviewItem(slug, base, resolvedStoreURI string, asset workspace.ObservedAsset, revMap map[string]reviewstore.ReviewRecord) ReviewItem {
	auditPassed := asset.AuditPassed == nil || *asset.AuditPassed
	headURL := ""
	if asset.GitStatus == "modified" {
		headURL = headBlobPreviewURL(slug, asset.RelPath)
	}
	status, notes, updatedAt, stale, subTarget := unpackReviewState(revMap[asset.Domain+"\x00"+asset.CanonicalID], asset.SHA256)
	return ReviewItem{
		Domain:         asset.Domain,
		TargetID:       asset.CanonicalID,
		Name:           asset.Name,
		RelPath:        asset.RelPath,
		Kind:           asset.Kind,
		Status:         status,
		Notes:          notes,
		AuditPassed:    auditPassed,
		FailCount:      asset.FailCount,
		ContentSHA256:  asset.SHA256,
		Stale:          stale,
		GitStatus:      asset.GitStatus,
		Origin:         "observed",
		PreviewURL:     blobPreviewURL(slug, workspace.EncodeRelBlobRef(asset.RelPath), ""),
		HeadPreviewURL: headURL,
		MIMEType:       asset.MIMEType,
		SubTarget:      subTarget,
		StoreURI:       resolvedStoreURI,
		StudioPath:     RelativeStudioPath(slug, asset.Domain, "", ""),
		StudioURL:      assetStudioURL(base, slug, asset.Domain, "", ""),
		UpdatedAt:      updatedAt,
	}
}

func (a *App) collectStagedReviews(
	ctx context.Context,
	ws store.WorkspaceRecord,
	domFilter, base, resolvedStoreURI string,
	revMap map[string]reviewstore.ReviewRecord,
) []ReviewItem {
	batches, err := a.ListStagedBatches(ctx, ws.Slug, domFilter, 50)
	if err != nil {
		return nil
	}
	var out []ReviewItem
	for _, b := range batches {
		for _, stItem := range b.Items {
			status, notes, updatedAt, _, subTarget := unpackReviewState(revMap[b.Domain+"\x00"+stItem.ID], stItem.SHA256)
			if updatedAt == "" {
				updatedAt = b.CreatedAt.UTC().Format(time.RFC3339)
			}
			out = append(out, ReviewItem{
				Domain:        b.Domain,
				TargetID:      stItem.ID,
				Name:          stItem.Name,
				RelPath:       stItem.RelPath,
				Kind:          "staged",
				Status:        status,
				Notes:         notes,
				AuditPassed:   true,
				ContentSHA256: stItem.SHA256,
				GitStatus:     "untracked",
				Origin:        b.Origin,
				PreviewURL:    stItem.PreviewURL,
				MIMEType:      stItem.MIMEType,
				SubTarget:     subTarget,
				StoreURI:      resolvedStoreURI,
				StudioPath:    RelativeStudioPath(ws.Slug, b.Domain, "", ""),
				StudioURL:     assetStudioURL(base, ws.Slug, b.Domain, "", ""),
				UpdatedAt:     updatedAt,
			})
		}
	}
	return out
}

func unpackReviewState(rev reviewstore.ReviewRecord, currentSHA string) (string, string, string, bool, map[string]any) {
	status := palette.FeedbackPending
	if rev.Status != "" {
		status = rev.Status
	}
	updatedAt := ""
	if !rev.UpdatedAt.IsZero() {
		updatedAt = rev.UpdatedAt.UTC().Format(time.RFC3339)
	}
	stale := rev.ContentSHA256 != "" && currentSHA != "" && rev.ContentSHA256 != currentSHA
	return status, rev.Notes, updatedAt, stale, rev.SubTarget
}

func spriteReviewAuditCounts(wsRoot, id string) (bool, int) {
	pngBytes, meta, _, err := workspace.LoadSprite(wsRoot, id)
	if err != nil {
		return false, 1
	}
	img, err := sprite.DecodePNG(pngBytes)
	if err != nil {
		return false, 1
	}
	layerRep, err := sprite.AuditLayerIntegrity(img, nil, sprite.DefaultLayerAuditOptions())
	if err != nil {
		return false, 1
	}
	failCount := len(layerRep.Failures)
	passed := layerRep.Passed
	if rowIdx, ok := resolveWalkRow(meta, nil); ok {
		walkOpts := sprite.DefaultWalkGaitOptions()
		walkOpts.RowIndex = rowIdx
		wr := sprite.AuditWalkGait(img, meta, walkOpts)
		failCount += len(wr.Failures)
		if !wr.Passed {
			passed = false
		}
	}
	return passed, failCount
}

func topicForDomain(d string) realtime.Topic {
	switch d {
	case DomainUIChrome:
		return realtime.TopicUIChrome
	case DomainSprite:
		return realtime.TopicSprite
	case DomainAudio:
		return realtime.TopicAudio
	case DomainPortrait:
		return realtime.TopicPortrait
	case DomainMediaQA, "vfx", "trailer":
		return realtime.TopicMediaQA
	case DomainTileset:
		return realtime.TopicTileset
	case DomainTypography:
		return realtime.TopicTypography
	case DomainRecipe:
		return realtime.TopicRecipe
	default:
		return realtime.TopicPalette
	}
}

func isValidAssetDomain(d string) bool {
	switch d {
	case DomainPalette, DomainUIChrome, DomainSprite, DomainAudio, DomainPortrait, DomainMediaQA, DomainTileset, DomainTypography, DomainRecipe:
		return true
	default:
		return false
	}
}

func isValidReviewStatus(s string) bool {
	switch s {
	case palette.FeedbackPending, palette.FeedbackApproved, palette.FeedbackRevise, palette.FeedbackDropped:
		return true
	default:
		return false
	}
}
