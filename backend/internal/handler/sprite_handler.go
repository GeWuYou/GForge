// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"context"
	"errors"

	"github.com/GeWuYou/GForge/internal/api/generated"
	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
)

// ListSprites handles GET /api/v1/workspaces/{slug}/sprites.
func (s *Server) ListSprites(ctx context.Context, req generated.ListSpritesRequestObject) (generated.ListSpritesResponseObject, error) {
	items, err := s.app.ListSprites(requestContext(ctx), req.Slug)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ListSprites404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	out := make([]generated.SpriteSummary, 0, len(items))
	for _, it := range items {
		out = append(out, generated.SpriteSummary{
			ID:               it.ID,
			Cols:             it.Cols,
			Rows:             it.Rows,
			CellWidth:        it.CellWidth,
			CellHeight:       it.CellHeight,
			AnchorMode:       it.AnchorMode,
			LayerAuditPassed: it.LayerAuditPassed,
			WalkAuditPassed:  it.WalkAuditPassed,
			FeedbackStatus:   it.FeedbackStatus,
			FilePath:         it.FilePath,
			StudioURL:        it.StudioURL,
		})
	}
	return generated.ListSprites200JSONResponse(generated.SpriteListResponse{Sprites: out}), nil
}

// ImportSprite handles POST /api/v1/workspaces/{slug}/sprites/import.
func (s *Server) ImportSprite(ctx context.Context, req generated.ImportSpriteRequestObject) (generated.ImportSpriteResponseObject, error) {
	if req.Body == nil {
		return generated.ImportSprite400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("import request body is required", nil))}, nil
	}
	reqCtx := requestContext(ctx)
	in := unmapImportSpriteRequest(*req.Body)
	if err := s.jailOptionalWorkspacePaths(reqCtx, req.Slug, &in.Path, &in.BlackPath, &in.WhitePath); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ImportSprite404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ImportSprite400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	detail, err := s.app.ImportSprite(reqCtx, req.Slug, in)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ImportSprite404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ImportSprite400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.ImportSprite200JSONResponse(mapSpriteDetail(detail)), nil
}

// GetSprite handles GET /api/v1/workspaces/{slug}/sprites/{id}.
func (s *Server) GetSprite(ctx context.Context, req generated.GetSpriteRequestObject) (generated.GetSpriteResponseObject, error) {
	detail, err := s.app.GetSprite(requestContext(ctx), req.Slug, req.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.GetSprite404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	setSpecETagHeader(ctx, detail.Meta)
	return generated.GetSprite200JSONResponse(mapSpriteDetail(detail)), nil
}

// AdjustSprite handles POST /api/v1/workspaces/{slug}/sprites/{id}/adjust.
func (s *Server) AdjustSprite(ctx context.Context, req generated.AdjustSpriteRequestObject) (generated.AdjustSpriteResponseObject, error) {
	if req.Body == nil {
		return generated.AdjustSprite400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("adjust request body is required", nil))}, nil
	}
	reqCtx := requestContext(ctx)
	if err := checkSpecPrecondition(ctx, nil, func() (any, error) {
		cur, gErr := s.app.GetSprite(reqCtx, req.Slug, req.ID)
		if gErr != nil {
			return nil, gErr
		}
		return cur.Meta, nil
	}); err != nil {
		return nil, err
	}
	offsets, convErr := unmapOffsets(req.Body.Offsets)
	if convErr != nil {
		return generated.AdjustSprite400JSONResponse{BadRequestJSONResponse: badReq(convErr)}, nil
	}
	var excluded []string
	if req.Body.Excluded != nil {
		excluded = *req.Body.Excluded
	}
	adjIn := app.AdjustSpriteInput{
		Offsets:        offsets,
		Excluded:       excluded,
		BleedPx:        req.Body.BleedPx,
		Hitboxes:       unmapBoxRegions(req.Body.Hitboxes),
		Hurtboxes:      unmapBoxRegions(req.Body.Hurtboxes),
		Colliders:      unmapBoxRegions(req.Body.Colliders),
		AnchorXRatio:   float32PtrToFloat64Ptr(req.Body.AnchorXRatio),
		BottomPadRatio: float32PtrToFloat64Ptr(req.Body.BottomPadRatio),
		FPS:            float32PtrToFloat64Ptr(req.Body.Fps),
		FrameEvents:    unmapFrameEvents(req.Body.FrameEvents),
	}
	if req.Body.AnchorMode != nil {
		adjIn.AnchorMode = string(*req.Body.AnchorMode)
	}
	if req.Body.FrameDurationsMs != nil {
		adjIn.FrameDurationsMs = *req.Body.FrameDurationsMs
	}
	detail, err := s.app.AdjustSprite(reqCtx, req.Slug, req.ID, adjIn)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.AdjustSprite404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.AdjustSprite400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	setSpecETagHeader(ctx, detail.Meta)
	return generated.AdjustSprite200JSONResponse(mapSpriteDetail(detail)), nil
}

// MirrorSpriteRow handles POST /api/v1/workspaces/{slug}/sprites/{id}/mirror-row.
func (s *Server) MirrorSpriteRow(ctx context.Context, req generated.MirrorSpriteRowRequestObject) (generated.MirrorSpriteRowResponseObject, error) {
	if req.Body == nil {
		return generated.MirrorSpriteRow400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("mirror-row request body is required", nil))}, nil
	}
	reqCtx := requestContext(ctx)
	if err := checkSpecPrecondition(ctx, nil, func() (any, error) {
		cur, gErr := s.app.GetSprite(reqCtx, req.Slug, req.ID)
		if gErr != nil {
			return nil, gErr
		}
		return cur.Meta, nil
	}); err != nil {
		return nil, err
	}
	flipMode := ""
	if req.Body.FlipMode != nil {
		flipMode = string(*req.Body.FlipMode)
	}
	detail, err := s.app.MirrorSpriteRow(reqCtx, req.Slug, req.ID, app.MirrorSpriteRowInput{
		SourceRow:  req.Body.SourceRow,
		TargetRow:  req.Body.TargetRow,
		TargetName: derefString(req.Body.TargetName),
		FlipMode:   flipMode,
		BleedPx:    req.Body.BleedPx,
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.MirrorSpriteRow404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.MirrorSpriteRow400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	setSpecETagHeader(ctx, detail.Meta)
	return generated.MirrorSpriteRow200JSONResponse(mapSpriteDetail(detail)), nil
}

// AuditSprite handles POST /api/v1/workspaces/{slug}/sprites/{id}/audit.
func (s *Server) AuditSprite(ctx context.Context, req generated.AuditSpriteRequestObject) (generated.AuditSpriteResponseObject, error) {
	in := app.AuditSpriteInput{}
	if req.Body != nil {
		in.CheckDarkHalo = derefBool(req.Body.CheckDarkHalo)
		in.IncludeWalk = req.Body.IncludeWalk
		in.WalkRow = req.Body.WalkRow
	}
	res, err := s.app.AuditSprite(requestContext(ctx), req.Slug, req.ID, in)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.AuditSprite404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.AuditSprite400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.AuditSprite200JSONResponse(generated.SpriteAuditResponse{
		ID:         res.ID,
		Passed:     res.Passed,
		LayerAudit: mapSpriteLayerAudit(res.LayerAudit),
		WalkAudit:  mapSpriteWalkAudit(res.WalkAudit),
	}), nil
}

func unmapImportSpriteRequest(b generated.ImportSpriteRequest) app.ImportSpriteInput {
	in := app.ImportSpriteInput{
		ID:             derefString(b.ID),
		Path:           derefString(b.Path),
		DataBase64:     derefString(b.DataBase64),
		BlackPath:      derefString(b.BlackPath),
		BlackBase64:    derefString(b.BlackBase64),
		WhitePath:      derefString(b.WhitePath),
		WhiteBase64:    derefString(b.WhiteBase64),
		Cols:           derefInt(b.Cols),
		Rows:           derefInt(b.Rows),
		TargetHeight:   derefInt(b.TargetHeight),
		Pad:            derefInt(b.Pad),
		KeyLow:         derefFloat32(b.KeyLow),
		KeyHigh:        derefFloat32(b.KeyHigh),
		BleedPx:        b.BleedPx,
		Tolerance:      derefFloat32(b.Tolerance),
		EdgeContrast:   derefFloat32(b.EdgeContrast),
		ErodePasses:    derefInt(b.ErodePasses),
		CropTight:      derefBool(b.CropTight),
		CreateDelivery: derefBool(b.CreateDelivery),
	}
	if b.Mode != nil {
		in.Mode = string(*b.Mode)
	}
	if b.AnchorMode != nil {
		in.AnchorMode = string(*b.AnchorMode)
	}
	if b.KeyColor != nil {
		in.KeyColor = string(*b.KeyColor)
	}
	return in
}

func unmapOffsets(raw *map[string][]int) (map[string][2]int, error) {
	if raw == nil || len(*raw) == 0 {
		return nil, nil
	}
	out := make(map[string][2]int, len(*raw))
	for k, v := range *raw {
		if len(v) != 2 {
			return nil, domain.InvalidInputError("each frame offset must be [dx, dy]", map[string]string{"key": k})
		}
		out[k] = [2]int{v[0], v[1]}
	}
	return out, nil
}

func mapSpriteDetail(d app.SpriteDetail) generated.SpriteDetailResponse {
	resp := generated.SpriteDetailResponse{
		ID:         d.ID,
		Meta:       mapSpriteSheetMeta(d.Meta),
		PreviewURL: d.PreviewURL,
		PngDataURL: ptrString(d.PNGDataURL),
		Sha256:     ptrString(d.SHA256),
		ByteSize:   ptrInt64(d.ByteSize),
		MimeType:   ptrString(d.MIMEType),
		LayerAudit: mapSpriteLayerAudit(d.LayerAudit),
		WalkAudit:  mapSpriteWalkAudit(d.WalkAudit),
		Feedback:   mapAssetFeedback(d.Feedback),
		FilePath:   d.FilePath,
		StudioURL:  d.StudioURL,
	}
	if d.Delivery != nil {
		item := mapDeliveryItem(*d.Delivery)
		resp.Delivery = &item
	}
	return resp
}

func mapSpriteSheetMeta(m sprite.SheetMeta) generated.SpriteSheetMeta {
	out := generated.SpriteSheetMeta{
		Cols:           m.Cols,
		Rows:           m.Rows,
		CellWidth:      m.CellWidth,
		CellHeight:     m.CellHeight,
		BottomPadRatio: float32(m.BottomPadRatio),
	}
	if m.StandingHeightRatio > 0 {
		v := float32(m.StandingHeightRatio)
		out.StandingHeightRatio = &v
	}
	if m.AnchorXRatio > 0 {
		v := float32(m.AnchorXRatio)
		out.AnchorXRatio = &v
	}
	if m.AnchorMode != "" {
		v := generated.SpriteSheetMetaAnchorMode(m.AnchorMode)
		out.AnchorMode = &v
	}
	if len(m.Animations) > 0 {
		cp := make(map[string]int, len(m.Animations))
		for k, v := range m.Animations {
			cp[k] = v
		}
		out.Animations = &cp
	}
	if len(m.RowFrames) > 0 {
		cp := append([]int(nil), m.RowFrames...)
		out.RowFrames = &cp
	}
	if m.FPS > 0 {
		v := float32(m.FPS)
		out.Fps = &v
	}
	if len(m.FrameDurationsMs) > 0 {
		cp := make(map[string]int, len(m.FrameDurationsMs))
		for k, v := range m.FrameDurationsMs {
			cp[k] = v
		}
		out.FrameDurationsMs = &cp
	}
	out.FrameEvents = mapFrameEvents(m.FrameEvents)
	if len(m.Offsets) > 0 {
		cp := make(map[string][]int, len(m.Offsets))
		for k, v := range m.Offsets {
			cp[k] = []int{v[0], v[1]}
		}
		out.Offsets = &cp
	}
	if len(m.ExcludedFrames) > 0 {
		cp := append([]string(nil), m.ExcludedFrames...)
		out.ExcludedFrames = &cp
	}
	out.Hitboxes = mapBoxRegions(m.Hitboxes)
	out.Hurtboxes = mapBoxRegions(m.Hurtboxes)
	out.Colliders = mapBoxRegions(m.Colliders)
	out.Provenance = mapProvenanceMeta(m.Provenance)
	return out
}

func mapBoxRegions(in []sprite.BoxRegion) *[]generated.SpriteBoxRegion {
	if len(in) == 0 {
		return nil
	}
	out := make([]generated.SpriteBoxRegion, 0, len(in))
	for _, b := range in {
		out = append(out, generated.SpriteBoxRegion{
			Name:  b.Name,
			Kind:  generated.SpriteBoxRegionKind(b.Kind),
			X:     b.X,
			Y:     b.Y,
			W:     b.W,
			H:     b.H,
			Frame: ptrString(b.Frame),
		})
	}
	return &out
}

func unmapBoxRegions(in *[]generated.SpriteBoxRegion) []sprite.BoxRegion {
	if in == nil {
		return nil
	}
	out := make([]sprite.BoxRegion, 0, len(*in))
	for _, b := range *in {
		out = append(out, sprite.BoxRegion{
			Name:  b.Name,
			Kind:  string(b.Kind),
			X:     b.X,
			Y:     b.Y,
			W:     b.W,
			H:     b.H,
			Frame: derefString(b.Frame),
		})
	}
	return out
}

func mapSpriteLayerAudit(r sprite.LayerAuditReport) generated.SpriteLayerAuditReport {
	cuts := make([]generated.SpriteStraightCut, 0, len(r.S3StraightCuts))
	for _, c := range r.S3StraightCuts {
		cuts = append(cuts, generated.SpriteStraightCut{
			Orientation: c.Orientation,
			Axis:        c.Axis,
			Direction:   c.Direction,
			Start:       c.Start,
			Length:      c.Length,
		})
	}
	failures := r.Failures
	if failures == nil {
		failures = []string{}
	}
	advisories := r.Advisories
	if advisories == nil {
		advisories = []string{}
	}
	return generated.SpriteLayerAuditReport{
		Size:               []int{r.Size[0], r.Size[1]},
		S1BlackCorePx:      r.S1BlackCorePx,
		S1Mode:             r.S1Mode,
		S2OrphanPx:         r.S2OrphanPx,
		S2OrphanComponents: r.S2OrphanComponents,
		S2TotalComponents:  r.S2TotalComponents,
		S3StraightCuts:     cuts,
		S3StraightCutCount: r.S3StraightCutCount,
		S3MaxStraightCutPx: r.S3MaxStraightCutPx,
		S5DarkHaloPx:       r.S5DarkHaloPx,
		S5Strict:           r.S5Strict,
		Passed:             r.Passed,
		Failures:           failures,
		Advisories:         advisories,
	}
}

func mapSpriteWalkAudit(r *sprite.WalkGaitReport) *generated.SpriteWalkGaitReport {
	if r == nil {
		return nil
	}
	lum := make([]float32, len(r.FrontMinusBackLum))
	for i, v := range r.FrontMinusBackLum {
		lum[i] = float32(v)
	}
	adj := make([]float32, len(r.AdjLegDiffs))
	for i, v := range r.AdjLegDiffs {
		adj[i] = float32(v)
	}
	headYs := r.HeadYsPx
	if headYs == nil {
		headYs = []int{}
	}
	legSpans := r.LegSpansPx
	if legSpans == nil {
		legSpans = []int{}
	}
	failures := r.Failures
	if failures == nil {
		failures = []string{}
	}
	return &generated.SpriteWalkGaitReport{
		RowIndex:             r.RowIndex,
		FrameCount:           r.FrameCount,
		TorsoJitterPx:        float32(r.TorsoJitterPx),
		HeadYsPx:             headYs,
		HeadBobRangePx:       r.HeadBobRangePx,
		LegSpansPx:           legSpans,
		LegSpanRangePx:       r.LegSpanRangePx,
		FrontMinusBackLum:    lum,
		LegLumSignFlips:      r.LegLumSignFlips,
		AdjLegDiffs:          adj,
		MeanAdjLegDiff:       float32(r.MeanAdjLegDiff),
		HasStrideAlternation: r.HasStrideAlternation,
		Passed:               r.Passed,
		Failures:             failures,
	}
}

func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func derefFloat32(p *float32) float64 {
	if p == nil {
		return 0
	}
	return float64(*p)
}
