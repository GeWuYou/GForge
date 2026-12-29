// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// Supported sprite import pipeline modes.
const (
	SpriteImportSample        = "sample"
	SpriteImportRaw           = "raw"
	SpriteImportStatic        = "sprite"
	SpriteImportSheet         = "spritesheet"
	SpriteImportDoubleBgMatte = "double_bg_matte"
)

// SpriteSummary summarizes one sprite or sprite sheet in a workspace.
type SpriteSummary struct {
	ID               string `json:"id"`
	Cols             int    `json:"cols"`
	Rows             int    `json:"rows"`
	CellWidth        int    `json:"cellWidth"`
	CellHeight       int    `json:"cellHeight"`
	AnchorMode       string `json:"anchorMode"`
	LayerAuditPassed bool   `json:"layerAuditPassed"`
	WalkAuditPassed  *bool  `json:"walkAuditPassed,omitempty"`
	FeedbackStatus   string `json:"feedbackStatus"`
	FilePath         string `json:"filePath"`
	StudioURL        string `json:"studioUrl"`
}

// SpriteDetail bundles sprite preview URL, SheetMeta, layer/walk audits, and review feedback.
type SpriteDetail struct {
	ID         string                  `json:"id"`
	Meta       sprite.SheetMeta        `json:"meta"`
	PreviewURL string                  `json:"previewUrl"`
	PNGDataURL string                  `json:"pngDataUrl,omitempty"`
	SHA256     string                  `json:"sha256,omitempty"`
	ByteSize   int64                   `json:"byteSize,omitempty"`
	MIMEType   string                  `json:"mimeType,omitempty"`
	LayerAudit sprite.LayerAuditReport `json:"layerAudit"`
	WalkAudit  *sprite.WalkGaitReport  `json:"walkAudit,omitempty"`
	Feedback   AssetFeedback           `json:"feedback"`
	FilePath   string                  `json:"filePath"`
	StudioURL  string                  `json:"studioUrl"`
	Delivery   *store.DeliveryRecord   `json:"delivery,omitempty"`
}

// ImportSpriteInput configures importing or processing a sprite into a workspace.
type ImportSpriteInput struct {
	ID             string
	Mode           string
	Path           string
	DataBase64     string
	BlackPath      string
	BlackBase64    string
	WhitePath      string
	WhiteBase64    string
	Cols           int
	Rows           int
	TargetHeight   int
	Pad            int
	AnchorMode     string
	KeyColor       string
	KeyLow         float64
	KeyHigh        float64
	BleedPx        *int
	Tolerance      float64
	EdgeContrast   float64
	ErodePasses    int
	CropTight      bool
	CreateDelivery bool
}

// AdjustSpriteInput configures frame nudging, frame exclusion, alpha bleed, pivot, timing/events, and collision boxes.
type AdjustSpriteInput struct {
	Offsets          map[string][2]int
	Excluded         []string
	BleedPx          *int
	Hitboxes         []sprite.BoxRegion
	Hurtboxes        []sprite.BoxRegion
	Colliders        []sprite.BoxRegion
	AnchorXRatio     *float64
	BottomPadRatio   *float64
	AnchorMode       string
	FPS              *float64
	FrameDurationsMs map[string]int
	FrameEvents      []sprite.FrameEvent
}

// MirrorSpriteRowInput configures mirroring a sprite-sheet row around its horizontal anchor.
type MirrorSpriteRowInput struct {
	SourceRow  int
	TargetRow  *int
	TargetName string
	FlipMode   string
	BleedPx    *int
}

// AuditSpriteInput configures on-demand sprite layer and walk-gait auditing.
type AuditSpriteInput struct {
	CheckDarkHalo bool
	IncludeWalk   *bool
	WalkRow       *int
}

// SpriteAuditResult combines RGBA layer integrity and optional bipedal walk-gait results.
type SpriteAuditResult struct {
	ID         string                  `json:"id"`
	Passed     bool                    `json:"passed"`
	LayerAudit sprite.LayerAuditReport `json:"layerAudit"`
	WalkAudit  *sprite.WalkGaitReport  `json:"walkAudit,omitempty"`
}

// ListSprites lists all sprite sheets and standalone sprite PNGs inside a workspace.
func (a *App) ListSprites(ctx context.Context, slugOrPath string) ([]SpriteSummary, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return nil, err
	}
	files, err := workspace.ListSprites(ws.Path)
	if err != nil {
		return nil, err
	}
	base := a.StudioBaseURL(ctx)
	out := make([]SpriteSummary, 0, len(files))
	for _, f := range files {
		sha := spriteCompositeSHA(f)
		_, _, summary := a.cachedAuditOutcomeWithSummary(ctx, ws.Slug, DomainSprite, f.ID, sha, func() (bool, int, int, map[string]any) {
			lp, wp := quickAuditSpriteFile(ws.Path, f.ID)
			passed := lp && (wp == nil || *wp)
			passCount, failCount := 0, 0
			if lp {
				passCount++
			} else {
				failCount++
			}
			m := map[string]any{"layerPassed": lp}
			if wp != nil {
				m["walkPassed"] = *wp
				if *wp {
					passCount++
				} else {
					failCount++
				}
			}
			return passed, passCount, failCount, m
		})
		layerPassed, _ := summary["layerPassed"].(bool)
		var walkPassed *bool
		if wp, ok := summary["walkPassed"].(bool); ok {
			v := wp
			walkPassed = &v
		}
		fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainSprite, f.ID)
		anchor := f.Meta.AnchorMode
		if anchor == "" {
			anchor = sprite.AnchorModeCenter
		}
		out = append(out, SpriteSummary{
			ID:               f.ID,
			Cols:             f.Meta.Cols,
			Rows:             f.Meta.Rows,
			CellWidth:        f.Meta.CellWidth,
			CellHeight:       f.Meta.CellHeight,
			AnchorMode:       anchor,
			LayerAuditPassed: layerPassed,
			WalkAuditPassed:  walkPassed,
			FeedbackStatus:   fb.Status,
			FilePath:         f.FilePath,
			StudioURL:        spriteStudioURL(base, ws.Slug, f.ID, ""),
		})
	}
	return out, nil
}

// GetSprite loads a workspace sprite PNG, metadata, layer/walk audits, and review feedback.
func (a *App) GetSprite(ctx context.Context, slugOrPath, id string) (SpriteDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return SpriteDetail{}, err
	}
	pngBytes, meta, filePath, err := workspace.LoadSprite(ws.Path, id)
	if err != nil {
		return SpriteDetail{}, err
	}
	return a.buildSpriteDetail(ctx, ws, id, pngBytes, meta, filePath)
}

// CreateSampleSprite generates and saves the built-in 4x4 procedural sample sprite sheet.
func (a *App) CreateSampleSprite(ctx context.Context, slugOrPath, id string) (SpriteDetail, error) {
	cleanID := normalizeSpriteID(id, "hero-sample")
	return a.ImportSprite(ctx, slugOrPath, ImportSpriteInput{
		ID:   cleanID,
		Mode: SpriteImportSample,
	})
}

// ImportSprite imports or processes a sprite/spritesheet into the workspace using the requested mode.
func (a *App) ImportSprite(ctx context.Context, slugOrPath string, in ImportSpriteInput) (SpriteDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return SpriteDetail{}, err
	}
	mode := resolveImportMode(in)
	id := resolveImportSpriteID(in, mode)
	if id == "" {
		return SpriteDetail{}, domain.InvalidInputError("valid sprite id is required", nil)
	}
	for _, p := range []*string{&in.Path, &in.BlackPath, &in.WhitePath} {
		if strings.TrimSpace(*p) != "" {
			safe, pErr := jailPathForContext(ctx, ws.Path, *p)
			if pErr != nil {
				return SpriteDetail{}, pErr
			}
			*p = safe
		}
	}

	outImg, meta, err := executeSpriteImport(ws.Path, mode, in)
	if err != nil {
		return SpriteDetail{}, err
	}
	pngBytes, err := sprite.EncodePNG(outImg)
	if err != nil {
		return SpriteDetail{}, domain.InvalidInputError(fmt.Sprintf("encode sprite png: %v", err), nil)
	}
	pngPath, _, err := workspace.SaveSprite(ws.Path, id, pngBytes, meta)
	if err != nil {
		return SpriteDetail{}, err
	}

	detail, err := a.buildSpriteDetail(ctx, ws, id, pngBytes, meta, pngPath)
	if err != nil {
		return SpriteDetail{}, err
	}
	a.recordSpriteAudit(ctx, ws.Slug, SpriteAuditResult{
		ID:         id,
		Passed:     spriteAuditPassed(detail.LayerAudit, detail.WalkAudit),
		LayerAudit: detail.LayerAudit,
		WalkAudit:  detail.WalkAudit,
	})

	topics := []realtime.Topic{realtime.TopicSprite, realtime.TopicWorkspace}
	if in.CreateDelivery {
		deliv, dErr := a.CreateDelivery(ctx, CreateDeliveryInput{
			WorkspaceSlug: ws.Slug,
			Domain:        DomainSprite,
			TargetID:      id,
			Title:         fmt.Sprintf("Sprite Import: %s (%s)", id, mode),
			Summary:       fmt.Sprintf("%dx%d sheet (%dx%d cells)", meta.Cols, meta.Rows, meta.CellWidth, meta.CellHeight),
			ArtifactPaths: []string{pngPath},
		})
		if dErr == nil {
			detail.Delivery = &deliv
			topics = append(topics, realtime.TopicDelivery)
		}
	}
	a.PublishTopics(ctx, topics...)
	return detail, nil
}

// AdjustSprite nudges individual frames, removes excluded frames, re-bleeds alpha, and persists.
func (a *App) AdjustSprite(ctx context.Context, slugOrPath, id string, in AdjustSpriteInput) (SpriteDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return SpriteDetail{}, err
	}
	pngBytes, meta, _, err := workspace.LoadSprite(ws.Path, id)
	if err != nil {
		return SpriteDetail{}, err
	}
	img, err := sprite.DecodePNG(pngBytes)
	if err != nil {
		return SpriteDetail{}, domain.InvalidInputError(fmt.Sprintf("decode sprite png: %v", err), nil)
	}
	adjusted, newMeta, err := sprite.ApplyFrameAdjustments(img, meta, in.Offsets, in.Excluded, resolveBleedPx(in.BleedPx))
	if err != nil {
		return SpriteDetail{}, domain.InvalidInputError(err.Error(), nil)
	}
	if in.Hitboxes != nil {
		newMeta.Hitboxes = in.Hitboxes
	}
	if in.Hurtboxes != nil {
		newMeta.Hurtboxes = in.Hurtboxes
	}
	if in.Colliders != nil {
		newMeta.Colliders = in.Colliders
	}
	var fePtr *[]sprite.FrameEvent
	if in.FrameEvents != nil {
		fe := in.FrameEvents
		fePtr = &fe
	}
	if err := applySpriteMetaPatch(&newMeta, UpdateSpriteMetaInput{
		AnchorXRatio:     in.AnchorXRatio,
		BottomPadRatio:   in.BottomPadRatio,
		AnchorMode:       in.AnchorMode,
		FPS:              in.FPS,
		FrameDurationsMs: in.FrameDurationsMs,
		FrameEvents:      fePtr,
	}); err != nil {
		return SpriteDetail{}, err
	}
	return a.saveAndRefreshSprite(ctx, ws, id, adjusted, newMeta)
}

// MirrorSpriteRow mirrors one row horizontally or vertically around its anchor and persists.
func (a *App) MirrorSpriteRow(ctx context.Context, slugOrPath, id string, in MirrorSpriteRowInput) (SpriteDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return SpriteDetail{}, err
	}
	pngBytes, meta, _, err := workspace.LoadSprite(ws.Path, id)
	if err != nil {
		return SpriteDetail{}, err
	}
	img, err := sprite.DecodePNG(pngBytes)
	if err != nil {
		return SpriteDetail{}, domain.InvalidInputError(fmt.Sprintf("decode sprite png: %v", err), nil)
	}
	mirrored, newMeta, err := sprite.MirrorSpritesheetRow(img, meta, sprite.MirrorRowOptions{
		SourceRow:  in.SourceRow,
		TargetRow:  in.TargetRow,
		TargetName: strings.TrimSpace(in.TargetName),
		FlipMode:   strings.TrimSpace(in.FlipMode),
		BleedPx:    resolveBleedPx(in.BleedPx),
	})
	if err != nil {
		return SpriteDetail{}, domain.InvalidInputError(err.Error(), nil)
	}
	return a.saveAndRefreshSprite(ctx, ws, id, mirrored, newMeta)
}

// AuditSprite runs S1-S5 RGBA layer integrity and optional bipedal walk-gait audits on a workspace sprite.
func (a *App) AuditSprite(ctx context.Context, slugOrPath, id string, in AuditSpriteInput) (SpriteAuditResult, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return SpriteAuditResult{}, err
	}
	pngBytes, meta, _, err := workspace.LoadSprite(ws.Path, id)
	if err != nil {
		return SpriteAuditResult{}, err
	}
	img, err := sprite.DecodePNG(pngBytes)
	if err != nil {
		return SpriteAuditResult{}, domain.InvalidInputError(fmt.Sprintf("decode sprite png: %v", err), nil)
	}
	layerOpts := sprite.DefaultLayerAuditOptions()
	layerOpts.CheckDarkHalo = in.CheckDarkHalo
	layerReport, err := sprite.AuditLayerIntegrity(img, nil, layerOpts)
	if err != nil {
		return SpriteAuditResult{}, domain.InvalidInputError(err.Error(), nil)
	}
	var walkReport *sprite.WalkGaitReport
	wantWalk := in.IncludeWalk == nil || *in.IncludeWalk
	if wantWalk {
		if rowIdx, ok := resolveWalkRow(meta, in.WalkRow); ok {
			walkOpts := sprite.DefaultWalkGaitOptions()
			walkOpts.RowIndex = rowIdx
			wr := sprite.AuditWalkGait(img, meta, walkOpts)
			walkReport = &wr
		}
	}
	res := SpriteAuditResult{
		ID:         id,
		Passed:     spriteAuditPassed(layerReport, walkReport),
		LayerAudit: layerReport,
		WalkAudit:  walkReport,
	}
	a.recordSpriteAudit(ctx, ws.Slug, res)
	return res, nil
}

func (a *App) saveAndRefreshSprite(ctx context.Context, ws store.WorkspaceRecord, id string, img *image.NRGBA, meta sprite.SheetMeta) (SpriteDetail, error) {
	outBytes, err := sprite.EncodePNG(img)
	if err != nil {
		return SpriteDetail{}, domain.InvalidInputError(fmt.Sprintf("encode sprite png: %v", err), nil)
	}
	pngPath, _, err := workspace.SaveSprite(ws.Path, id, outBytes, meta)
	if err != nil {
		return SpriteDetail{}, err
	}
	detail, err := a.buildSpriteDetail(ctx, ws, id, outBytes, meta, pngPath)
	if err != nil {
		return SpriteDetail{}, err
	}
	a.recordSpriteAudit(ctx, ws.Slug, SpriteAuditResult{
		ID:         id,
		Passed:     spriteAuditPassed(detail.LayerAudit, detail.WalkAudit),
		LayerAudit: detail.LayerAudit,
		WalkAudit:  detail.WalkAudit,
	})
	a.PublishTopics(ctx, realtime.TopicSprite)
	return detail, nil
}

func (a *App) buildSpriteDetail(ctx context.Context, ws store.WorkspaceRecord, id string, pngBytes []byte, meta sprite.SheetMeta, filePath string) (SpriteDetail, error) {
	img, err := sprite.DecodePNG(pngBytes)
	if err != nil {
		return SpriteDetail{}, domain.InvalidInputError(fmt.Sprintf("decode sprite png: %v", err), nil)
	}
	layerReport, err := sprite.AuditLayerIntegrity(img, nil, sprite.DefaultLayerAuditOptions())
	if err != nil {
		return SpriteDetail{}, domain.InvalidInputError(err.Error(), nil)
	}
	var walkReport *sprite.WalkGaitReport
	if rowIdx, ok := resolveWalkRow(meta, nil); ok {
		walkOpts := sprite.DefaultWalkGaitOptions()
		walkOpts.RowIndex = rowIdx
		wr := sprite.AuditWalkGait(img, meta, walkOpts)
		walkReport = &wr
	}
	prevURL, blobMeta := a.PutWorkspaceBlob(ctx, ws.Slug, ws.Path, pngBytes, id+".png", "image/png")
	fb := a.getStoredAssetFeedback(ctx, ws.Slug, DomainSprite, id)
	return SpriteDetail{
		ID:         id,
		Meta:       meta,
		PreviewURL: prevURL,
		SHA256:     blobMeta.SHA256,
		ByteSize:   blobMeta.ByteSize,
		MIMEType:   "image/png",
		LayerAudit: layerReport,
		WalkAudit:  walkReport,
		Feedback:   fb,
		FilePath:   filePath,
		StudioURL:  spriteStudioURL(a.StudioBaseURL(ctx), ws.Slug, id, ""),
	}, nil
}

func (a *App) recordSpriteAudit(ctx context.Context, slug string, res SpriteAuditResult) {
	if a.store == nil {
		return
	}
	failCount := len(res.LayerAudit.Failures)
	passCount := 0
	if res.LayerAudit.Passed {
		passCount++
	}
	if res.WalkAudit != nil {
		failCount += len(res.WalkAudit.Failures)
		if res.WalkAudit.Passed {
			passCount++
		}
	}
	raw, _ := json.Marshal(res)
	_, _ = a.store.RecordAssetAuditRun(ctx, store.AssetAuditRunRecord{
		WorkspaceSlug: slug,
		Domain:        DomainSprite,
		TargetID:      res.ID,
		Passed:        res.Passed,
		PassCount:     passCount,
		FailCount:     failCount,
		ReportJSON:    string(raw),
	})
}
