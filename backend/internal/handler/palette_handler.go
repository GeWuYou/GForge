// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"context"
	"errors"

	"github.com/GeWuYou/GForge/internal/api/generated"
	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/palette"
)

// ListPalettes handles GET /api/v1/workspaces/{slug}/palettes.
func (s *Server) ListPalettes(ctx context.Context, req generated.ListPalettesRequestObject) (generated.ListPalettesResponseObject, error) {
	items, err := s.app.ListPalettes(requestContext(ctx), req.Slug)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ListPalettes404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	out := make([]generated.PaletteSummary, 0, len(items))
	for _, it := range items {
		out = append(out, generated.PaletteSummary{
			ID:             it.ID,
			Name:           it.Name,
			StyleProfile:   it.StyleProfile,
			BiomeCount:     it.BiomeCount,
			FilePath:       it.FilePath,
			AuditPassed:    it.AuditPassed,
			FeedbackStatus: ptrString(it.FeedbackStatus),
			StudioURL:      it.StudioURL,
		})
	}
	return generated.ListPalettes200JSONResponse(generated.PaletteListResponse{Palettes: out}), nil
}

// GetPalette handles GET /api/v1/workspaces/{slug}/palettes/{id}.
func (s *Server) GetPalette(ctx context.Context, req generated.GetPaletteRequestObject) (generated.GetPaletteResponseObject, error) {
	detail, err := s.app.GetPalette(requestContext(ctx), req.Slug, req.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.GetPalette404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	setSpecETagHeader(ctx, detail.Spec)
	return generated.GetPalette200JSONResponse(mapPaletteDetail(detail)), nil
}

// SavePalette handles PUT /api/v1/workspaces/{slug}/palettes/{id}.
func (s *Server) SavePalette(ctx context.Context, req generated.SavePaletteRequestObject) (generated.SavePaletteResponseObject, error) {
	if req.Body == nil {
		return generated.SavePalette400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("palette spec body is required", nil))}, nil
	}
	reqCtx := requestContext(ctx)
	if err := checkSpecPrecondition(ctx, req.Params.IfMatch, func() (any, error) {
		cur, loadErr := s.app.GetPalette(reqCtx, req.Slug, req.ID)
		if loadErr != nil {
			return nil, loadErr
		}
		return cur.Spec, nil
	}); err != nil {
		if errors.Is(err, domain.ErrPreconditionFailed) {
			return generated.SavePalette412JSONResponse{PreconditionFailedJSONResponse: preconditionFailedResp(err)}, nil
		}
		return nil, err
	}
	spec := unmapBiomeThemeSpec(*req.Body)
	detail, err := s.app.SavePalette(reqCtx, req.Slug, req.ID, spec)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.SavePalette404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.SavePalette400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	setSpecETagHeader(ctx, detail.Spec)
	return generated.SavePalette200JSONResponse(mapPaletteDetail(detail)), nil
}

// AuditPalette handles POST /api/v1/workspaces/{slug}/palettes/{id}/audit.
func (s *Server) AuditPalette(ctx context.Context, req generated.AuditPaletteRequestObject) (generated.AuditPaletteResponseObject, error) {
	report, err := s.app.AuditPalette(requestContext(ctx), req.Slug, req.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.AuditPalette404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	return generated.AuditPalette200JSONResponse(mapAuditReport(report)), nil
}

// ExtractPalette handles POST /api/v1/workspaces/{slug}/palettes/extract.
func (s *Server) ExtractPalette(ctx context.Context, req generated.ExtractPaletteRequestObject) (generated.ExtractPaletteResponseObject, error) {
	if req.Body == nil {
		return generated.ExtractPalette400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("extract request body is required", nil))}, nil
	}
	reqCtx := requestContext(ctx)
	ws, wsErr := s.app.ResolveWorkspaceBySlug(reqCtx, req.Slug)
	if wsErr != nil {
		if errors.Is(wsErr, domain.ErrNotFound) {
			return generated.ExtractPalette404JSONResponse{NotFoundJSONResponse: notFound(wsErr)}, nil
		}
		if isBadRequest(wsErr) {
			return generated.ExtractPalette400JSONResponse{BadRequestJSONResponse: badReq(wsErr)}, nil
		}
		return nil, wsErr
	}
	images := make([]app.ExtractImageInput, 0, len(req.Body.Images))
	for _, img := range req.Body.Images {
		imgPath := derefString(img.Path)
		if imgPath != "" {
			safePath, pErr := jailHTTPWorkspacePath(ws.Path, imgPath)
			if pErr != nil {
				return generated.ExtractPalette400JSONResponse{BadRequestJSONResponse: badReq(pErr)}, nil
			}
			imgPath = safePath
		}
		images = append(images, app.ExtractImageInput{
			BiomeID:    derefString(img.BiomeID),
			BiomeName:  derefString(img.BiomeName),
			Path:       imgPath,
			Filename:   derefString(img.Filename),
			DataBase64: derefString(img.DataBase64),
		})
	}
	clusterCount := 8
	if req.Body.ClusterCount != nil {
		clusterCount = *req.Body.ClusterCount
	}
	res, err := s.app.ExtractPalette(reqCtx, req.Slug, app.ExtractPaletteInput{
		PaletteID:    derefString(req.Body.PaletteID),
		PaletteName:  derefString(req.Body.PaletteName),
		ClusterCount: clusterCount,
		Images:       images,
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ExtractPalette404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ExtractPalette400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.ExtractPalette200JSONResponse(mapExtractResult(res)), nil
}

// ExportPalette handles POST /api/v1/workspaces/{slug}/palettes/{id}/export.
func (s *Server) ExportPalette(ctx context.Context, req generated.ExportPaletteRequestObject) (generated.ExportPaletteResponseObject, error) {
	if req.Body == nil {
		return generated.ExportPalette400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("export request body is required", nil))}, nil
	}
	targets := make([]string, 0, len(req.Body.Targets))
	for _, t := range req.Body.Targets {
		targets = append(targets, string(t))
	}
	res, err := s.app.ExportPalette(requestContext(ctx), req.Slug, req.ID, app.ExportPaletteInput{
		Targets:        targets,
		OutDir:         derefString(req.Body.OutDir),
		CreateDelivery: derefBool(req.Body.CreateDelivery),
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ExportPalette404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ExportPalette400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	artifacts := make([]generated.ExportedArtifact, 0, len(res.Artifacts))
	for _, art := range res.Artifacts {
		artifacts = append(artifacts, generated.ExportedArtifact{
			Target:  art.Target,
			BiomeID: art.BiomeID,
			Path:    art.Path,
			Sha256:  art.SHA256,
			Bytes:   art.Bytes,
		})
	}
	resp := generated.ExportPaletteResponse{
		PaletteID:      res.PaletteID,
		OutDir:         res.OutDir,
		ProvenancePath: ptrString(res.ProvenancePath),
		Artifacts:      artifacts,
	}
	if res.Delivery != nil {
		d := mapDeliveryItem(*res.Delivery)
		resp.Delivery = &d
	}
	return generated.ExportPalette200JSONResponse(resp), nil
}

// GetPaletteFeedback handles GET /api/v1/workspaces/{slug}/palettes/{id}/feedback.
func (s *Server) GetPaletteFeedback(ctx context.Context, req generated.GetPaletteFeedbackRequestObject) (generated.GetPaletteFeedbackResponseObject, error) {
	fb, err := s.app.GetPaletteFeedback(requestContext(ctx), req.Slug, req.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.GetPaletteFeedback404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	return generated.GetPaletteFeedback200JSONResponse(mapFeedback(fb)), nil
}

// SavePaletteFeedback handles PUT /api/v1/workspaces/{slug}/palettes/{id}/feedback.
func (s *Server) SavePaletteFeedback(ctx context.Context, req generated.SavePaletteFeedbackRequestObject) (generated.SavePaletteFeedbackResponseObject, error) {
	if req.Body == nil {
		return generated.SavePaletteFeedback400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("feedback body is required", nil))}, nil
	}
	var biomeNotes []palette.FeedbackNote
	if req.Body.BiomeNotes != nil {
		biomeNotes = make([]palette.FeedbackNote, 0, len(*req.Body.BiomeNotes))
		for _, n := range *req.Body.BiomeNotes {
			biomeNotes = append(biomeNotes, palette.FeedbackNote{
				BiomeID: n.BiomeID,
				Status:  string(n.Status),
				Note:    n.Note,
			})
		}
	}
	saved, err := s.app.SavePaletteFeedback(requestContext(ctx), req.Slug, req.ID, palette.Feedback{
		Status:     string(req.Body.Status),
		Notes:      derefString(req.Body.Notes),
		BiomeNotes: biomeNotes,
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.SavePaletteFeedback404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.SavePaletteFeedback400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.SavePaletteFeedback200JSONResponse(mapFeedback(saved)), nil
}
