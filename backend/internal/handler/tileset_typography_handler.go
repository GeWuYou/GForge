// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"context"
	"errors"

	"github.com/GeWuYou/GForge/internal/api/generated"
	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/tileset"
	"github.com/GeWuYou/GForge/internal/domain/typography"
)

// ListTilesets handles GET /api/v1/workspaces/{slug}/tilesets.
func (s *Server) ListTilesets(ctx context.Context, req generated.ListTilesetsRequestObject) (generated.ListTilesetsResponseObject, error) {
	items, err := s.app.ListTilesets(requestContext(ctx), req.Slug)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ListTilesets404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[[]generated.TilesetSummary](items)
	if err != nil {
		return nil, err
	}
	return generated.ListTilesets200JSONResponse(generated.TilesetListResponse{Tilesets: mapped}), nil
}

// CreateSampleTileset handles POST /api/v1/workspaces/{slug}/tilesets/sample.
func (s *Server) CreateSampleTileset(ctx context.Context, req generated.CreateSampleTilesetRequestObject) (generated.CreateSampleTilesetResponseObject, error) {
	id, name := "", ""
	if req.Body != nil {
		id = derefString(req.Body.ID)
		name = derefString(req.Body.Name)
	}
	detail, err := s.app.CreateSampleTileset(requestContext(ctx), req.Slug, id, name)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.CreateSampleTileset404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.CreateSampleTileset400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := mapTilesetDetail(detail)
	if err != nil {
		return nil, err
	}
	return generated.CreateSampleTileset200JSONResponse(mapped), nil
}

// GetTileset handles GET /api/v1/workspaces/{slug}/tilesets/{id}.
func (s *Server) GetTileset(ctx context.Context, req generated.GetTilesetRequestObject) (generated.GetTilesetResponseObject, error) {
	detail, err := s.app.GetTileset(requestContext(ctx), req.Slug, req.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.GetTileset404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	mapped, err := mapTilesetDetail(detail)
	if err != nil {
		return nil, err
	}
	setSpecETagHeader(ctx, detail.Spec)
	return generated.GetTileset200JSONResponse(mapped), nil
}

// SaveTileset handles PUT /api/v1/workspaces/{slug}/tilesets/{id}.
func (s *Server) SaveTileset(ctx context.Context, req generated.SaveTilesetRequestObject) (generated.SaveTilesetResponseObject, error) {
	if req.Body == nil {
		return generated.SaveTileset400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("tileset spec body is required", nil))}, nil
	}
	reqCtx := requestContext(ctx)
	if err := checkSpecPrecondition(ctx, req.Params.IfMatch, func() (any, error) {
		cur, loadErr := s.app.GetTileset(reqCtx, req.Slug, req.ID)
		if loadErr != nil {
			return nil, loadErr
		}
		return cur.Spec, nil
	}); err != nil {
		if errors.Is(err, domain.ErrPreconditionFailed) {
			return generated.SaveTileset412JSONResponse{PreconditionFailedJSONResponse: preconditionFailedResp(err)}, nil
		}
		return nil, err
	}
	spec, err := convertViaJSON[tileset.TilesetSpec](*req.Body)
	if err != nil {
		return generated.SaveTileset400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
	}
	detail, err := s.app.SaveTileset(reqCtx, req.Slug, req.ID, spec)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.SaveTileset404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.SaveTileset400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := mapTilesetDetail(detail)
	if err != nil {
		return nil, err
	}
	setSpecETagHeader(ctx, detail.Spec)
	return generated.SaveTileset200JSONResponse(mapped), nil
}

func mapTilesetDetail(detail app.TilesetDetail) (generated.TilesetDetailResponse, error) {
	mapped, err := convertViaJSON[generated.TilesetDetailResponse](detail)
	if err != nil {
		return generated.TilesetDetailResponse{}, err
	}
	mapped.TexturePreviewURL = ptrString(detail.TexturePreviewURL)
	return mapped, nil
}

// DeleteTileset handles DELETE /api/v1/workspaces/{slug}/tilesets/{id}.
func (s *Server) DeleteTileset(ctx context.Context, req generated.DeleteTilesetRequestObject) (generated.DeleteTilesetResponseObject, error) {
	if err := s.app.DeleteTileset(requestContext(ctx), req.Slug, req.ID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.DeleteTileset404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	return generated.DeleteTileset200JSONResponse(generated.DeleteResponse{Deleted: true}), nil
}

// AuditTileset handles POST /api/v1/workspaces/{slug}/tilesets/{id}/audit.
func (s *Server) AuditTileset(ctx context.Context, req generated.AuditTilesetRequestObject) (generated.AuditTilesetResponseObject, error) {
	rep, err := s.app.AuditTileset(requestContext(ctx), req.Slug, req.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.AuditTileset404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.TilesetAuditReport](rep)
	if err != nil {
		return nil, err
	}
	return generated.AuditTileset200JSONResponse(mapped), nil
}

// ExportTileset handles POST /api/v1/workspaces/{slug}/tilesets/{id}/export.
func (s *Server) ExportTileset(ctx context.Context, req generated.ExportTilesetRequestObject) (generated.ExportTilesetResponseObject, error) {
	if req.Body == nil {
		return generated.ExportTileset400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("export request body is required", nil))}, nil
	}
	targets := make([]string, 0, len(req.Body.Targets))
	for _, t := range req.Body.Targets {
		targets = append(targets, string(t))
	}
	res, err := s.app.ExportTileset(requestContext(ctx), req.Slug, req.ID, app.ExportTilesetInput{
		Targets:        targets,
		OutDir:         derefString(req.Body.OutDir),
		CreateDelivery: derefBool(req.Body.CreateDelivery),
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ExportTileset404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ExportTileset400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	resp := generated.ExportTilesetResponse{
		TilesetID:      res.TilesetID,
		Targets:        res.Targets,
		ProvenancePath: ptrString(res.ProvenancePath),
		Artifacts:      mapGenericArtifacts(res.Artifacts),
	}
	if res.Delivery != nil {
		d := mapDeliveryItem(*res.Delivery)
		resp.Delivery = &d
	}
	return generated.ExportTileset200JSONResponse(resp), nil
}

// ListTypography handles GET /api/v1/workspaces/{slug}/typography.
func (s *Server) ListTypography(ctx context.Context, req generated.ListTypographyRequestObject) (generated.ListTypographyResponseObject, error) {
	items, err := s.app.ListTypography(requestContext(ctx), req.Slug)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ListTypography404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[[]generated.TypographySummary](items)
	if err != nil {
		return nil, err
	}
	return generated.ListTypography200JSONResponse(generated.TypographyListResponse{Typography: mapped}), nil
}

// CreateSampleTypography handles POST /api/v1/workspaces/{slug}/typography/sample.
func (s *Server) CreateSampleTypography(ctx context.Context, req generated.CreateSampleTypographyRequestObject) (generated.CreateSampleTypographyResponseObject, error) {
	id, name := "", ""
	if req.Body != nil {
		id = derefString(req.Body.ID)
		name = derefString(req.Body.Name)
	}
	detail, err := s.app.CreateSampleTypography(requestContext(ctx), req.Slug, id, name)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.CreateSampleTypography404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.CreateSampleTypography400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.TypographyDetailResponse](detail)
	if err != nil {
		return nil, err
	}
	return generated.CreateSampleTypography200JSONResponse(mapped), nil
}

// GetTypography handles GET /api/v1/workspaces/{slug}/typography/{id}.
func (s *Server) GetTypography(ctx context.Context, req generated.GetTypographyRequestObject) (generated.GetTypographyResponseObject, error) {
	detail, err := s.app.GetTypography(requestContext(ctx), req.Slug, req.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.GetTypography404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.TypographyDetailResponse](detail)
	if err != nil {
		return nil, err
	}
	setSpecETagHeader(ctx, detail.Spec)
	return generated.GetTypography200JSONResponse(mapped), nil
}

// SaveTypography handles PUT /api/v1/workspaces/{slug}/typography/{id}.
func (s *Server) SaveTypography(ctx context.Context, req generated.SaveTypographyRequestObject) (generated.SaveTypographyResponseObject, error) {
	if req.Body == nil {
		return generated.SaveTypography400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("typography spec body is required", nil))}, nil
	}
	reqCtx := requestContext(ctx)
	if err := checkSpecPrecondition(ctx, req.Params.IfMatch, func() (any, error) {
		cur, loadErr := s.app.GetTypography(reqCtx, req.Slug, req.ID)
		if loadErr != nil {
			return nil, loadErr
		}
		return cur.Spec, nil
	}); err != nil {
		if errors.Is(err, domain.ErrPreconditionFailed) {
			return generated.SaveTypography412JSONResponse{PreconditionFailedJSONResponse: preconditionFailedResp(err)}, nil
		}
		return nil, err
	}
	spec, err := convertViaJSON[typography.TypographySpec](*req.Body)
	if err != nil {
		return generated.SaveTypography400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
	}
	detail, err := s.app.SaveTypography(reqCtx, req.Slug, req.ID, spec)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.SaveTypography404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.SaveTypography400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.TypographyDetailResponse](detail)
	if err != nil {
		return nil, err
	}
	setSpecETagHeader(ctx, detail.Spec)
	return generated.SaveTypography200JSONResponse(mapped), nil
}

// DeleteTypography handles DELETE /api/v1/workspaces/{slug}/typography/{id}.
func (s *Server) DeleteTypography(ctx context.Context, req generated.DeleteTypographyRequestObject) (generated.DeleteTypographyResponseObject, error) {
	if err := s.app.DeleteTypography(requestContext(ctx), req.Slug, req.ID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.DeleteTypography404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	return generated.DeleteTypography200JSONResponse(generated.DeleteResponse{Deleted: true}), nil
}

// AuditTypography handles POST /api/v1/workspaces/{slug}/typography/{id}/audit.
func (s *Server) AuditTypography(ctx context.Context, req generated.AuditTypographyRequestObject) (generated.AuditTypographyResponseObject, error) {
	rep, err := s.app.AuditTypography(requestContext(ctx), req.Slug, req.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.AuditTypography404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.TypographyAuditReport](rep)
	if err != nil {
		return nil, err
	}
	return generated.AuditTypography200JSONResponse(mapped), nil
}

// ExportTypography handles POST /api/v1/workspaces/{slug}/typography/{id}/export.
func (s *Server) ExportTypography(ctx context.Context, req generated.ExportTypographyRequestObject) (generated.ExportTypographyResponseObject, error) {
	if req.Body == nil {
		return generated.ExportTypography400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("export request body is required", nil))}, nil
	}
	targets := make([]string, 0, len(req.Body.Targets))
	for _, t := range req.Body.Targets {
		targets = append(targets, string(t))
	}
	res, err := s.app.ExportTypography(requestContext(ctx), req.Slug, req.ID, app.ExportTypographyInput{
		Targets:        targets,
		OutDir:         derefString(req.Body.OutDir),
		CreateDelivery: derefBool(req.Body.CreateDelivery),
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ExportTypography404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ExportTypography400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	resp := generated.ExportTypographyResponse{
		TypographyID:   res.TypographyID,
		Targets:        res.Targets,
		ProvenancePath: ptrString(res.ProvenancePath),
		Artifacts:      mapGenericArtifacts(res.Artifacts),
	}
	if res.Delivery != nil {
		d := mapDeliveryItem(*res.Delivery)
		resp.Delivery = &d
	}
	return generated.ExportTypography200JSONResponse(resp), nil
}
