// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"context"
	"errors"

	"github.com/GeWuYou/GForge/internal/api/generated"
	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/portrait"
)

// ListPortraits handles GET /api/v1/workspaces/{slug}/portraits.
func (s *Server) ListPortraits(ctx context.Context, req generated.ListPortraitsRequestObject) (generated.ListPortraitsResponseObject, error) {
	items, err := s.app.ListPortraits(requestContext(ctx), req.Slug)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ListPortraits404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	out := make([]generated.PortraitSummary, 0, len(items))
	for _, it := range items {
		out = append(out, generated.PortraitSummary{
			ID:             it.ID,
			Name:           it.Name,
			LayerCount:     it.LayerCount,
			CanvasWidth:    it.CanvasWidth,
			CanvasHeight:   it.CanvasHeight,
			AuditPassed:    it.AuditPassed,
			FailCount:      it.FailCount,
			FeedbackStatus: it.FeedbackStatus,
			FilePath:       it.FilePath,
			StudioURL:      it.StudioURL,
		})
	}
	return generated.ListPortraits200JSONResponse(generated.PortraitListResponse{Portraits: out}), nil
}

// GetPortrait handles GET /api/v1/workspaces/{slug}/portraits/{id}.
func (s *Server) GetPortrait(ctx context.Context, req generated.GetPortraitRequestObject) (generated.GetPortraitResponseObject, error) {
	detail, err := s.app.GetPortrait(requestContext(ctx), req.Slug, req.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.GetPortrait404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	mapped, err := mapPortraitDetail(detail)
	if err != nil {
		return nil, err
	}
	setSpecETagHeader(ctx, detail.Spec)
	return generated.GetPortrait200JSONResponse(mapped), nil
}

// SavePortrait handles PUT /api/v1/workspaces/{slug}/portraits/{id}.
func (s *Server) SavePortrait(ctx context.Context, req generated.SavePortraitRequestObject) (generated.SavePortraitResponseObject, error) {
	if req.Body == nil {
		return generated.SavePortrait400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("portrait rig body is required", nil))}, nil
	}
	reqCtx := requestContext(ctx)
	if err := checkSpecPrecondition(ctx, req.Params.IfMatch, func() (any, error) {
		cur, loadErr := s.app.GetPortrait(reqCtx, req.Slug, req.ID)
		if loadErr != nil {
			return nil, loadErr
		}
		return cur.Spec, nil
	}); err != nil {
		if errors.Is(err, domain.ErrPreconditionFailed) {
			return generated.SavePortrait412JSONResponse{PreconditionFailedJSONResponse: preconditionFailedResp(err)}, nil
		}
		return nil, err
	}
	spec, err := convertViaJSON[portrait.RigSpec](*req.Body)
	if err != nil {
		return generated.SavePortrait400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
	}
	detail, err := s.app.SavePortrait(reqCtx, req.Slug, req.ID, spec)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.SavePortrait404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.SavePortrait400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := mapPortraitDetail(detail)
	if err != nil {
		return nil, err
	}
	setSpecETagHeader(ctx, detail.Spec)
	return generated.SavePortrait200JSONResponse(mapped), nil
}

// AuditPortrait handles POST /api/v1/workspaces/{slug}/portraits/{id}/audit.
func (s *Server) AuditPortrait(ctx context.Context, req generated.AuditPortraitRequestObject) (generated.AuditPortraitResponseObject, error) {
	phases, grid := 0, 0
	if req.Body != nil {
		if req.Body.Phases != nil {
			phases = *req.Body.Phases
		}
		if req.Body.Grid != nil {
			grid = *req.Body.Grid
		}
	}
	report, err := s.app.AuditPortrait(requestContext(ctx), req.Slug, req.ID, phases, grid)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.AuditPortrait404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.AuditPortrait400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.AuditPortrait200JSONResponse(mapPortraitAuditReport(report)), nil
}

func mapPortraitDetail(d app.PortraitDetail) (generated.PortraitDetailResponse, error) {
	spec, err := convertViaJSON[generated.PortraitRigSpec](d.Spec)
	if err != nil {
		return generated.PortraitDetailResponse{}, err
	}
	if len(d.LayerPreviewURLs) > 0 {
		for i := range spec.Layers {
			if u := d.LayerPreviewURLs[spec.Layers[i].ID]; u != "" {
				spec.Layers[i].PreviewURL = ptrString(u)
			}
		}
	}
	return generated.PortraitDetailResponse{
		Spec:      spec,
		Audit:     mapPortraitAuditReport(d.Audit),
		Feedback:  mapAssetFeedback(d.Feedback),
		FilePath:  d.FilePath,
		StudioURL: d.StudioURL,
	}, nil
}

func mapPortraitAuditReport(r portrait.RigAuditReport) generated.PortraitAuditReport {
	gates := make(map[string]generated.PortraitGateResult, len(r.Gates))
	for k, g := range r.Gates {
		var failures *[]string
		if len(g.Failures) > 0 {
			cp := append([]string(nil), g.Failures...)
			failures = &cp
		}
		var warnings *[]string
		if len(g.Warnings) > 0 {
			cp := append([]string(nil), g.Warnings...)
			warnings = &cp
		}
		var metrics *map[string]generated.PortraitLayerMeshMetrics
		if len(g.Metrics) > 0 {
			m := make(map[string]generated.PortraitLayerMeshMetrics, len(g.Metrics))
			for lid, lm := range g.Metrics {
				m[lid] = generated.PortraitLayerMeshMetrics{
					Flips:      lm.Flips,
					MinStretch: lm.MinStretch,
					MaxStretch: lm.MaxStretch,
				}
			}
			metrics = &m
		}
		var prot *map[string]float64
		if len(g.ProtectedPointsPx) > 0 {
			cp := make(map[string]float64, len(g.ProtectedPointsPx))
			for pk, pv := range g.ProtectedPointsPx {
				cp[pk] = pv
			}
			prot = &cp
		}
		var disp *map[string]float64
		if len(g.MaxDispPx) > 0 {
			cp := make(map[string]float64, len(g.MaxDispPx))
			for dk, dv := range g.MaxDispPx {
				cp[dk] = dv
			}
			disp = &cp
		}
		gates[k] = generated.PortraitGateResult{
			Name:              g.Name,
			Passed:            g.Passed,
			Failures:          failures,
			Warnings:          warnings,
			Metrics:           metrics,
			ProtectedPointsPx: prot,
			MaxDispPx:         disp,
		}
	}
	return generated.PortraitAuditReport{
		Passed: r.Passed,
		Canvas: generated.PortraitCanvasSize{
			Width:  r.Canvas.Width,
			Height: r.Canvas.Height,
		},
		Phases:     r.Phases,
		Grid:       r.Grid,
		LayerCount: r.LayerCount,
		Gates:      gates,
	}
}
