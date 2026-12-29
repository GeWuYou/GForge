// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"context"
	"errors"

	"github.com/GeWuYou/GForge/internal/api/generated"
	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/uichrome"
)

// ListUIChromes handles GET /api/v1/workspaces/{slug}/ui-chrome.
func (s *Server) ListUIChromes(ctx context.Context, req generated.ListUIChromesRequestObject) (generated.ListUIChromesResponseObject, error) {
	items, err := s.app.ListUIChromes(requestContext(ctx), req.Slug)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ListUIChromes404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	out := make([]generated.UIChromeSummary, 0, len(items))
	for _, it := range items {
		out = append(out, generated.UIChromeSummary{
			ID:             it.ID,
			Name:           it.Name,
			PlateCount:     it.PlateCount,
			PaletteRef:     mapUIChromePaletteRef(it.PaletteRef),
			AuditPassed:    it.AuditPassed,
			FailCount:      it.FailCount,
			FeedbackStatus: it.FeedbackStatus,
			FilePath:       it.FilePath,
			StudioURL:      it.StudioURL,
		})
	}
	return generated.ListUIChromes200JSONResponse(generated.UIChromeListResponse{UIChromes: out}), nil
}

// GetUIChrome handles GET /api/v1/workspaces/{slug}/ui-chrome/{id}.
func (s *Server) GetUIChrome(ctx context.Context, req generated.GetUIChromeRequestObject) (generated.GetUIChromeResponseObject, error) {
	detail, err := s.app.GetUIChrome(requestContext(ctx), req.Slug, req.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.GetUIChrome404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	setSpecETagHeader(ctx, detail.Spec)
	return generated.GetUIChrome200JSONResponse(mapUIChromeDetail(detail)), nil
}

// SaveUIChrome handles PUT /api/v1/workspaces/{slug}/ui-chrome/{id}.
func (s *Server) SaveUIChrome(ctx context.Context, req generated.SaveUIChromeRequestObject) (generated.SaveUIChromeResponseObject, error) {
	if req.Body == nil {
		return generated.SaveUIChrome400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("ui-chrome spec body is required", nil))}, nil
	}
	reqCtx := requestContext(ctx)
	if err := checkSpecPrecondition(ctx, req.Params.IfMatch, func() (any, error) {
		cur, loadErr := s.app.GetUIChrome(reqCtx, req.Slug, req.ID)
		if loadErr != nil {
			return nil, loadErr
		}
		return cur.Spec, nil
	}); err != nil {
		if errors.Is(err, domain.ErrPreconditionFailed) {
			return generated.SaveUIChrome412JSONResponse{PreconditionFailedJSONResponse: preconditionFailedResp(err)}, nil
		}
		return nil, err
	}
	spec, convErr := unmapUIChromeSpec(*req.Body)
	if convErr != nil {
		return generated.SaveUIChrome400JSONResponse{BadRequestJSONResponse: badReq(convErr)}, nil
	}
	detail, err := s.app.SaveUIChrome(reqCtx, req.Slug, req.ID, spec)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.SaveUIChrome404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.SaveUIChrome400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	setSpecETagHeader(ctx, detail.Spec)
	return generated.SaveUIChrome200JSONResponse(mapUIChromeDetail(detail)), nil
}

// AuditUIChrome handles POST /api/v1/workspaces/{slug}/ui-chrome/{id}/audit.
func (s *Server) AuditUIChrome(ctx context.Context, req generated.AuditUIChromeRequestObject) (generated.AuditUIChromeResponseObject, error) {
	report, err := s.app.AuditUIChrome(requestContext(ctx), req.Slug, req.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.AuditUIChrome404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	return generated.AuditUIChrome200JSONResponse(mapUIChromeAuditReport(report)), nil
}

// ExportUIChrome handles POST /api/v1/workspaces/{slug}/ui-chrome/{id}/export.
func (s *Server) ExportUIChrome(ctx context.Context, req generated.ExportUIChromeRequestObject) (generated.ExportUIChromeResponseObject, error) {
	if req.Body == nil {
		return generated.ExportUIChrome400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("export request body is required", nil))}, nil
	}
	targets := make([]string, 0, len(req.Body.Targets))
	for _, t := range req.Body.Targets {
		targets = append(targets, string(t))
	}
	res, err := s.app.ExportUIChrome(requestContext(ctx), req.Slug, req.ID, app.ExportUIChromeInput{
		Targets:        targets,
		OutDir:         derefString(req.Body.OutDir),
		CreateDelivery: derefBool(req.Body.CreateDelivery),
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ExportUIChrome404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ExportUIChrome400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	artifacts := make([]generated.UIChromeExportedArtifact, 0, len(res.Artifacts))
	for _, art := range res.Artifacts {
		artifacts = append(artifacts, generated.UIChromeExportedArtifact{
			Target:  art.Target,
			PlateID: art.PlateID,
			State:   art.State,
			Path:    art.Path,
			Sha256:  art.SHA256,
			Bytes:   art.Bytes,
		})
	}
	resp := generated.ExportUIChromeResponse{
		ChromeID:       res.ChromeID,
		OutDir:         res.OutDir,
		ProvenancePath: ptrString(res.ProvenancePath),
		Artifacts:      artifacts,
	}
	if res.Delivery != nil {
		d := mapDeliveryItem(*res.Delivery)
		resp.Delivery = &d
	}
	return generated.ExportUIChrome200JSONResponse(resp), nil
}

func mapUIChromeDetail(d app.UIChromeDetail) generated.UIChromeDetailResponse {
	previews := make([]generated.BakedPlatePreview, 0, len(d.BakedPlates))
	for _, p := range d.BakedPlates {
		previews = append(previews, generated.BakedPlatePreview{
			PlateID:    p.PlateID,
			State:      p.State,
			Width:      p.Width,
			Height:     p.Height,
			PreviewURL: p.PreviewURL,
			DataURL:    ptrString(p.DataURL),
			Sha256:     p.SHA256,
			ByteSize:   ptrInt64(p.ByteSize),
			MimeType:   ptrString(p.MIMEType),
		})
	}
	resolved := make([]string, len(d.ResolvedRamp))
	copy(resolved, d.ResolvedRamp[:])
	return generated.UIChromeDetailResponse{
		Spec:         mapUIChromeSpec(d.Spec),
		ResolvedRamp: resolved,
		BakedPlates:  previews,
		Audit:        mapUIChromeAuditReport(d.Audit),
		Feedback:     mapAssetFeedback(d.Feedback),
		FilePath:     d.FilePath,
		StudioURL:    d.StudioURL,
	}
}

func mapUIChromePaletteRef(ref *uichrome.PaletteRef) *generated.UIChromePaletteRef {
	if ref == nil {
		return nil
	}
	return &generated.UIChromePaletteRef{
		PaletteID: ref.PaletteID,
		BiomeID:   ref.BiomeID,
	}
}

func mapUIChromeMargins(m uichrome.Margins) generated.UIChromeMargins {
	return generated.UIChromeMargins{
		Left:   m.Left,
		Top:    m.Top,
		Right:  m.Right,
		Bottom: m.Bottom,
	}
}

func unmapUIChromeMargins(m generated.UIChromeMargins) uichrome.Margins {
	return uichrome.Margins{
		Left:   m.Left,
		Top:    m.Top,
		Right:  m.Right,
		Bottom: m.Bottom,
	}
}

func mapUIChromeSpec(s uichrome.ChromeSpec) generated.UIChromeSpec {
	plates := make([]generated.UIChromePlateSpec, 0, len(s.Plates))
	for _, p := range s.Plates {
		states := make([]generated.UIChromePlateSpecStates, 0, len(p.States))
		for _, st := range p.States {
			states = append(states, generated.UIChromePlateSpecStates(st))
		}
		plates = append(plates, generated.UIChromePlateSpec{
			ID:             p.ID,
			Name:           p.Name,
			Kind:           generated.UIChromePlateSpecKind(p.Kind),
			Width:          p.Width,
			Height:         p.Height,
			Margins:        mapUIChromeMargins(p.Margins),
			ContentMargins: mapUIChromeMargins(p.ContentMargins),
			CornerChamfer:  p.CornerChamfer,
			BevelWidth:     p.BevelWidth,
			GrainStrength:  float32(p.GrainStrength),
			States:         states,
		})
	}
	ramp := make([]string, len(s.RampHex))
	copy(ramp, s.RampHex[:])
	return generated.UIChromeSpec{
		SchemaVersion: s.SchemaVersion,
		ID:            s.ID,
		Name:          s.Name,
		PaletteRef:    mapUIChromePaletteRef(s.PaletteRef),
		RampHex:       ramp,
		BackdropHex:   s.BackdropHex,
		Seed:          s.Seed,
		Plates:        plates,
		Provenance:    mapProvenanceMeta(s.Provenance),
	}
}

func unmapUIChromeSpec(s generated.UIChromeSpec) (uichrome.ChromeSpec, error) {
	if len(s.RampHex) != 7 {
		return uichrome.ChromeSpec{}, domain.InvalidInputError("rampHex must contain exactly 7 hex stops", nil)
	}
	var ramp [7]string
	copy(ramp[:], s.RampHex)

	var ref *uichrome.PaletteRef
	if s.PaletteRef != nil {
		ref = &uichrome.PaletteRef{
			PaletteID: s.PaletteRef.PaletteID,
			BiomeID:   s.PaletteRef.BiomeID,
		}
	}
	plates := make([]uichrome.PlateSpec, 0, len(s.Plates))
	for _, p := range s.Plates {
		states := make([]string, 0, len(p.States))
		for _, st := range p.States {
			states = append(states, string(st))
		}
		plates = append(plates, uichrome.PlateSpec{
			ID:             p.ID,
			Name:           p.Name,
			Kind:           string(p.Kind),
			Width:          p.Width,
			Height:         p.Height,
			Margins:        unmapUIChromeMargins(p.Margins),
			ContentMargins: unmapUIChromeMargins(p.ContentMargins),
			CornerChamfer:  p.CornerChamfer,
			BevelWidth:     p.BevelWidth,
			GrainStrength:  float64(p.GrainStrength),
			States:         states,
		})
	}
	return uichrome.ChromeSpec{
		SchemaVersion: s.SchemaVersion,
		ID:            s.ID,
		Name:          s.Name,
		PaletteRef:    ref,
		RampHex:       ramp,
		BackdropHex:   s.BackdropHex,
		Seed:          s.Seed,
		Plates:        plates,
		Provenance:    unmapProvenanceMeta(s.Provenance),
	}, nil
}

func mapUIChromeAuditReport(r uichrome.ChromeAuditReport) generated.UIChromeAuditReport {
	findings := make([]generated.UIChromeGateFinding, 0, len(r.Findings))
	for _, f := range r.Findings {
		findings = append(findings, mapUIChromeGateFinding(f))
	}
	plates := make([]generated.UIChromePngAuditResult, 0, len(r.PlateResults))
	for _, p := range r.PlateResults {
		plates = append(plates, mapUIChromePNGResult(p))
	}
	return generated.UIChromeAuditReport{
		ChromeID:     r.ChromeID,
		Passed:       r.Passed,
		PassCount:    r.PassCount,
		FailCount:    r.FailCount,
		Findings:     findings,
		PlateResults: plates,
	}
}

func mapUIChromeGateFinding(f uichrome.GateFinding) generated.UIChromeGateFinding {
	return generated.UIChromeGateFinding{
		Gate:      f.Gate,
		PlateID:   ptrString(f.PlateID),
		State:     ptrString(f.State),
		Passed:    f.Passed,
		Message:   f.Message,
		Metric:    float32(f.Metric),
		Threshold: float32(f.Threshold),
	}
}

func mapUIChromePNGResult(p uichrome.PNGAuditResult) generated.UIChromePngAuditResult {
	failures := make([]generated.UIChromeGateFinding, 0, len(p.Failures))
	for _, f := range p.Failures {
		failures = append(failures, mapUIChromeGateFinding(f))
	}
	var edgeDeltas *map[string]float32
	if len(p.Metrics.EdgeDeltas) > 0 {
		m := make(map[string]float32, len(p.Metrics.EdgeDeltas))
		for k, v := range p.Metrics.EdgeDeltas {
			m[k] = float32(v)
		}
		edgeDeltas = &m
	}
	var edgeCov *map[string]float32
	if len(p.Metrics.EdgeOpaqueCoverage) > 0 {
		m := make(map[string]float32, len(p.Metrics.EdgeOpaqueCoverage))
		for k, v := range p.Metrics.EdgeOpaqueCoverage {
			m[k] = float32(v)
		}
		edgeCov = &m
	}
	var mb *generated.UIChromeMarginBoundsCheck
	if p.Metrics.MarginBounds != nil {
		mb = &generated.UIChromeMarginBoundsCheck{
			Margins:       mapUIChromeMargins(p.Metrics.MarginBounds.Margins),
			HorizontalSum: p.Metrics.MarginBounds.HorizontalSum,
			VerticalSum:   p.Metrics.MarginBounds.VerticalSum,
			Passed:        p.Metrics.MarginBounds.Passed,
		}
	}
	return generated.UIChromePngAuditResult{
		Path:    p.Path,
		PlateID: ptrString(p.PlateID),
		State:   ptrString(p.State),
		Width:   p.Width,
		Height:  p.Height,
		Passed:  p.Passed,
		Metrics: generated.UIChromePngMetrics{
			EdgeDeltas:             edgeDeltas,
			EdgeOpaqueCoverage:     edgeCov,
			HorizontalSymmetryDiff: float32(p.Metrics.HorizontalSymmetryDiff),
			MarginBounds:           mb,
		},
		Failures: failures,
	}
}
