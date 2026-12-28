// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/audio"
	"github.com/GeWuYou/GForge/internal/domain/mediaqa"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/domain/portrait"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
	"github.com/GeWuYou/GForge/internal/domain/uichrome"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// Asset domain identifiers shared across reviews, deliveries, and audit runs.
const (
	DomainPalette  = "palette"
	DomainUIChrome = "uichrome"
	DomainSprite   = "sprite"
	DomainAudio    = "audio"
	DomainPortrait = "portrait"
	DomainMediaQA  = "mediaqa"
)

// AssetFeedback represents unified human review feedback for any asset domain.
type AssetFeedback struct {
	Domain     string `json:"domain"`
	TargetID   string `json:"targetId"`
	Status     string `json:"status"`
	Notes      string `json:"notes,omitempty"`
	DetailJSON string `json:"detailJson,omitempty"`
	UpdatedAt  string `json:"updatedAt"`
}

// ReviewItem aggregates status, audit outcome, and Studio deep-link for any workspace asset.
type ReviewItem struct {
	Domain      string `json:"domain"`
	TargetID    string `json:"targetId"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	Notes       string `json:"notes,omitempty"`
	AuditPassed bool   `json:"auditPassed"`
	FailCount   int    `json:"failCount"`
	StudioURL   string `json:"studioUrl"`
	UpdatedAt   string `json:"updatedAt"`
}

// ListWorkspaceReviews aggregates palette, ui-chrome, and sprite assets in a workspace
// into a unified review queue optionally filtered by domain and review status.
func (a *App) ListWorkspaceReviews(ctx context.Context, slugOrPath, domainFilter, statusFilter string) ([]ReviewItem, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return nil, err
	}
	domFilter := strings.TrimSpace(domainFilter)
	if domFilter != "" && !isValidAssetDomain(domFilter) {
		return nil, domain.InvalidInputError("unsupported review domain filter: "+domFilter, nil)
	}
	stFilter := strings.TrimSpace(statusFilter)
	if stFilter != "" && !isValidReviewStatus(stFilter) {
		return nil, domain.InvalidInputError("unsupported review status filter: "+stFilter, nil)
	}

	base := a.StudioBaseURL(ctx)
	items := make([]ReviewItem, 0)
	if domFilter == "" || domFilter == DomainPalette {
		items = append(items, a.collectPaletteReviews(ctx, ws, base)...)
	}
	if domFilter == "" || domFilter == DomainUIChrome {
		items = append(items, a.collectUIChromeReviews(ctx, ws, base)...)
	}
	if domFilter == "" || domFilter == DomainSprite {
		items = append(items, a.collectSpriteReviews(ctx, ws, base)...)
	}
	if domFilter == "" || domFilter == DomainAudio {
		items = append(items, a.collectAudioReviews(ctx, ws, base)...)
	}
	if domFilter == "" || domFilter == DomainPortrait {
		items = append(items, a.collectPortraitReviews(ctx, ws, base)...)
	}
	if domFilter == "" || domFilter == DomainMediaQA {
		items = append(items, a.collectMediaQAReviews(ctx, ws, base)...)
	}

	filtered := items[:0]
	for _, it := range items {
		if stFilter != "" && it.Status != stFilter {
			continue
		}
		filtered = append(filtered, it)
	}
	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].Domain != filtered[j].Domain {
			return filtered[i].Domain < filtered[j].Domain
		}
		return filtered[i].TargetID < filtered[j].TargetID
	})
	return filtered, nil
}

// SaveAssetFeedback saves human review feedback for any supported asset domain.
// For palettes, it delegates to SavePaletteFeedback so disk JSON and SQLite remain synchronized.
func (a *App) SaveAssetFeedback(ctx context.Context, slugOrPath, domainName, targetID, status, notes, detailJSON string) (AssetFeedback, error) {
	dom := strings.TrimSpace(domainName)
	if !isValidAssetDomain(dom) {
		return AssetFeedback{}, domain.InvalidInputError("unsupported review domain: "+dom, nil)
	}
	tid := strings.TrimSpace(targetID)
	if tid == "" {
		return AssetFeedback{}, domain.InvalidInputError("review targetId is required", nil)
	}
	st := strings.TrimSpace(status)
	if st == "" {
		st = palette.FeedbackPending
	}
	if !isValidReviewStatus(st) {
		return AssetFeedback{}, domain.InvalidInputError("unsupported review status: "+st, nil)
	}

	if dom == DomainPalette {
		var biomeNotes []palette.FeedbackNote
		if strings.TrimSpace(detailJSON) != "" {
			_ = json.Unmarshal([]byte(detailJSON), &biomeNotes)
		}
		saved, err := a.SavePaletteFeedback(ctx, slugOrPath, tid, palette.Feedback{
			Status:     st,
			Notes:      notes,
			BiomeNotes: biomeNotes,
		})
		if err != nil {
			return AssetFeedback{}, err
		}
		return AssetFeedback{
			Domain:     DomainPalette,
			TargetID:   tid,
			Status:     saved.Status,
			Notes:      saved.Notes,
			DetailJSON: detailJSON,
			UpdatedAt:  saved.UpdatedAt,
		}, nil
	}

	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return AssetFeedback{}, err
	}
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if a.store != nil {
		rec, upErr := a.store.UpsertAssetFeedback(ctx, store.AssetFeedbackRecord{
			WorkspaceSlug: ws.Slug,
			Domain:        dom,
			TargetID:      tid,
			Status:        st,
			Notes:         notes,
			DetailJSON:    detailJSON,
		})
		if upErr != nil {
			return AssetFeedback{}, upErr
		}
		updatedAt = rec.UpdatedAt.UTC().Format(time.RFC3339)
	}

	a.PublishTopics(ctx, topicForDomain(dom), realtime.TopicDelivery)
	return AssetFeedback{
		Domain:     dom,
		TargetID:   tid,
		Status:     st,
		Notes:      notes,
		DetailJSON: detailJSON,
		UpdatedAt:  updatedAt,
	}, nil
}

func (a *App) getStoredAssetFeedback(ctx context.Context, slug, domainName, targetID string) AssetFeedback {
	if a.store != nil {
		if rec, err := a.store.GetAssetFeedback(ctx, slug, domainName, targetID); err == nil {
			return AssetFeedback{
				Domain:     domainName,
				TargetID:   targetID,
				Status:     rec.Status,
				Notes:      rec.Notes,
				DetailJSON: rec.DetailJSON,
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

func (a *App) collectPaletteReviews(ctx context.Context, ws store.WorkspaceRecord, base string) []ReviewItem {
	files, err := workspace.ListPalettes(ws.Path)
	if err != nil {
		return nil
	}
	out := make([]ReviewItem, 0, len(files))
	for _, f := range files {
		audit := palette.AuditTheme(f.Spec)
		fb, _ := a.GetPaletteFeedback(ctx, ws.Slug, f.ID)
		out = append(out, ReviewItem{
			Domain:      DomainPalette,
			TargetID:    f.ID,
			Name:        f.Name,
			Status:      fb.Status,
			Notes:       fb.Notes,
			AuditPassed: audit.Passed,
			FailCount:   audit.FailCount,
			StudioURL:   paletteStudioURL(base, ws.Slug, f.ID, ""),
			UpdatedAt:   fb.UpdatedAt,
		})
	}
	return out
}

func (a *App) collectUIChromeReviews(ctx context.Context, ws store.WorkspaceRecord, base string) []ReviewItem {
	files, err := workspace.ListUIChromes(ws.Path)
	if err != nil {
		return nil
	}
	out := make([]ReviewItem, 0, len(files))
	for _, f := range files {
		ramp := resolveChromeRamp(ws.Path, f.Spec)
		audit := uichrome.AuditChromeSpec(f.Spec, ramp)
		fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainUIChrome, f.ID)
		out = append(out, ReviewItem{
			Domain:      DomainUIChrome,
			TargetID:    f.ID,
			Name:        f.Name,
			Status:      fb.Status,
			Notes:       fb.Notes,
			AuditPassed: audit.Passed,
			FailCount:   audit.FailCount,
			StudioURL:   uiChromeStudioURL(base, ws.Slug, f.ID, ""),
			UpdatedAt:   fb.UpdatedAt,
		})
	}
	return out
}

func (a *App) collectSpriteReviews(ctx context.Context, ws store.WorkspaceRecord, base string) []ReviewItem {
	files, err := workspace.ListSprites(ws.Path)
	if err != nil {
		return nil
	}
	out := make([]ReviewItem, 0, len(files))
	for _, f := range files {
		passed, failCount := spriteReviewAuditCounts(ws.Path, f.ID)
		fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainSprite, f.ID)
		out = append(out, ReviewItem{
			Domain:      DomainSprite,
			TargetID:    f.ID,
			Name:        f.ID,
			Status:      fb.Status,
			Notes:       fb.Notes,
			AuditPassed: passed,
			FailCount:   failCount,
			StudioURL:   spriteStudioURL(base, ws.Slug, f.ID, ""),
			UpdatedAt:   fb.UpdatedAt,
		})
	}
	return out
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

func (a *App) collectAudioReviews(ctx context.Context, ws store.WorkspaceRecord, base string) []ReviewItem {
	files, err := workspace.ListAudioPacks(ws.Path)
	if err != nil {
		return nil
	}
	loader := a.workspaceAudioLoader(ctx, ws.Path)
	out := make([]ReviewItem, 0, len(files))
	for _, f := range files {
		passed, failCount := false, 1
		if variants, _, rErr := audio.RenderPack(f.Spec, loader); rErr == nil {
			rep := audio.AuditRenderedPack(f.Spec, variants, nil)
			passed = rep.Passed
			failCount = rep.FailCount
		}
		fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainAudio, f.ID)
		out = append(out, ReviewItem{
			Domain:      DomainAudio,
			TargetID:    f.ID,
			Name:        f.Name,
			Status:      fb.Status,
			Notes:       fb.Notes,
			AuditPassed: passed,
			FailCount:   failCount,
			StudioURL:   audioStudioURL(base, ws.Slug, f.ID, ""),
			UpdatedAt:   fb.UpdatedAt,
		})
	}
	return out
}

func (a *App) collectPortraitReviews(ctx context.Context, ws store.WorkspaceRecord, base string) []ReviewItem {
	files, err := workspace.ListPortraits(ws.Path)
	if err != nil {
		return nil
	}
	out := make([]ReviewItem, 0, len(files))
	for _, f := range files {
		passed, failCount := false, 1
		if rep, rErr := portrait.AuditRig(f.Spec, portrait.DefaultPhases, portrait.DefaultGrid); rErr == nil {
			_, failCount = countPortraitAuditStats(rep)
			passed = rep.Passed
		}
		fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainPortrait, f.ID)
		out = append(out, ReviewItem{
			Domain:      DomainPortrait,
			TargetID:    f.ID,
			Name:        f.Name,
			Status:      fb.Status,
			Notes:       fb.Notes,
			AuditPassed: passed,
			FailCount:   failCount,
			StudioURL:   portraitStudioURL(base, ws.Slug, f.ID, ""),
			UpdatedAt:   fb.UpdatedAt,
		})
	}
	return out
}

func (a *App) collectMediaQAReviews(ctx context.Context, ws store.WorkspaceRecord, base string) []ReviewItem {
	out := make([]ReviewItem, 0)
	if vfxFiles, err := workspace.ListVfxManifests(ws.Path); err == nil {
		for _, f := range vfxFiles {
			passed, failCount := false, 1
			if manifest, imgs, _, lErr := workspace.LoadVfxManifest(ws.Path, f.ID); lErr == nil {
				if rep, aErr := mediaqa.AuditVfxManifest(manifest, imgs); aErr == nil {
					passed = rep.Passed
					failCount = rep.FailCount
				}
			}
			fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainMediaQA, f.ID)
			out = append(out, ReviewItem{
				Domain:      DomainMediaQA,
				TargetID:    f.ID,
				Name:        f.Name,
				Status:      fb.Status,
				Notes:       fb.Notes,
				AuditPassed: passed,
				FailCount:   failCount,
				StudioURL:   mediaQAStudioURL(base, ws.Slug, f.ID, ""),
				UpdatedAt:   fb.UpdatedAt,
			})
		}
	}
	if trlFiles, err := workspace.ListTrailerManifests(ws.Path); err == nil {
		for _, f := range trlFiles {
			passed, failCount := a.latestTrailerAuditSummary(ctx, ws.Slug, f.ID)
			fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainMediaQA, f.ID)
			out = append(out, ReviewItem{
				Domain:      DomainMediaQA,
				TargetID:    f.ID,
				Name:        f.Name,
				Status:      fb.Status,
				Notes:       fb.Notes,
				AuditPassed: passed,
				FailCount:   failCount,
				StudioURL:   mediaQAStudioURL(base, ws.Slug, f.ID, ""),
				UpdatedAt:   fb.UpdatedAt,
			})
		}
	}
	return out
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
	case DomainMediaQA:
		return realtime.TopicMediaQA
	default:
		return realtime.TopicPalette
	}
}

func isValidAssetDomain(d string) bool {
	switch d {
	case DomainPalette, DomainUIChrome, DomainSprite, DomainAudio, DomainPortrait, DomainMediaQA:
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
