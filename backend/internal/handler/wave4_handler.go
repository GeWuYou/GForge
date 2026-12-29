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

// ImportTypographyL10N handles POST /api/v1/workspaces/{slug}/typography/{id}/import-l10n.
func (s *Server) ImportTypographyL10N(ctx context.Context, req generated.ImportTypographyL10NRequestObject) (generated.ImportTypographyL10NResponseObject, error) {
	if req.Body == nil {
		return generated.ImportTypographyL10N400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("import-l10n request body is required", nil))}, nil
	}
	res, err := s.app.ImportTypographyL10n(requestContext(ctx), req.Slug, req.ID, app.ImportTypographyL10nInput{
		Path:          derefString(req.Body.Path),
		Filename:      derefString(req.Body.Filename),
		ContentBase64: derefString(req.Body.ContentBase64),
		RawText:       derefString(req.Body.RawText),
		Replace:       derefBool(req.Body.Replace),
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ImportTypographyL10N404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ImportTypographyL10N400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.ImportTypographyL10NResponse](res)
	if err != nil {
		return nil, err
	}
	return generated.ImportTypographyL10N200JSONResponse(mapped), nil
}

// SubsetTypography handles POST /api/v1/workspaces/{slug}/typography/{id}/subset.
func (s *Server) SubsetTypography(ctx context.Context, req generated.SubsetTypographyRequestObject) (generated.SubsetTypographyResponseObject, error) {
	in := app.SubsetTypographyInput{}
	if req.Body != nil {
		in.Apply = derefBool(req.Body.Apply)
		if req.Body.AtlasMode != nil {
			in.AtlasMode = string(*req.Body.AtlasMode)
		}
		in.MultiPage = req.Body.MultiPage
		in.MaxAtlasSize = req.Body.MaxAtlasSize
	}
	res, err := s.app.ComputeTypographySubset(requestContext(ctx), req.Slug, req.ID, in)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.SubsetTypography404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.SubsetTypography400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.SubsetTypographyResponse](res)
	if err != nil {
		return nil, err
	}
	return generated.SubsetTypography200JSONResponse(mapped), nil
}

// GeneratePaletteSwapLut handles POST /api/v1/workspaces/{slug}/palettes/{id}/swap-lut.
func (s *Server) GeneratePaletteSwapLut(ctx context.Context, req generated.GeneratePaletteSwapLutRequestObject) (generated.GeneratePaletteSwapLutResponseObject, error) {
	if req.Body == nil {
		return generated.GeneratePaletteSwapLut400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("swap-lut request body is required", nil))}, nil
	}
	in := app.GeneratePaletteSwapLUTInput{
		SpriteID:       derefString(req.Body.SpriteID),
		InputPath:      derefString(req.Body.InputPath),
		AssetID:        derefString(req.Body.AssetID),
		MaxColors:      derefInt(req.Body.MaxColors),
		IncludeShaders: req.Body.IncludeShaders,
		BakePreviews:   req.Body.BakePreviews,
		OutDir:         derefString(req.Body.OutDir),
		CreateDelivery: derefBool(req.Body.CreateDelivery),
	}
	if req.Body.Skins != nil {
		skins, err := convertViaJSON[[]palette.SwapSkinSpec](*req.Body.Skins)
		if err != nil {
			return generated.GeneratePaletteSwapLut400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		in.Skins = skins
	}
	res, err := s.app.GeneratePaletteSwapLUT(requestContext(ctx), req.Slug, req.ID, in)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.GeneratePaletteSwapLut404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.GeneratePaletteSwapLut400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.GeneratePaletteSwapLutResponse](res)
	if err != nil {
		return nil, err
	}
	if res.Delivery != nil {
		d := mapDeliveryItem(*res.Delivery)
		mapped.Delivery = &d
	}
	return generated.GeneratePaletteSwapLut200JSONResponse(mapped), nil
}

// GetBuildCacheStatus handles GET /api/v1/workspaces/{slug}/cache/status.
func (s *Server) GetBuildCacheStatus(ctx context.Context, req generated.GetBuildCacheStatusRequestObject) (generated.GetBuildCacheStatusResponseObject, error) {
	status, err := s.app.GetBuildCacheStatus(requestContext(ctx), req.Slug)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.GetBuildCacheStatus404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.BuildCacheStatusResponse](status)
	if err != nil {
		return nil, err
	}
	return generated.GetBuildCacheStatus200JSONResponse(mapped), nil
}

// PushBuildCache handles POST /api/v1/workspaces/{slug}/cache/push.
func (s *Server) PushBuildCache(ctx context.Context, req generated.PushBuildCacheRequestObject) (generated.PushBuildCacheResponseObject, error) {
	remoteURI := ""
	if req.Body != nil {
		remoteURI = derefString(req.Body.RemoteURI)
	}
	if err := validateHTTPStoreURI(remoteURI); err != nil {
		return generated.PushBuildCache400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
	}
	res, err := s.app.PushBuildCache(requestContext(ctx), req.Slug, remoteURI)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.PushBuildCache404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.PushBuildCache400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.BuildCacheSyncResponse](res)
	if err != nil {
		return nil, err
	}
	return generated.PushBuildCache200JSONResponse(mapped), nil
}

// PullBuildCache handles POST /api/v1/workspaces/{slug}/cache/pull.
func (s *Server) PullBuildCache(ctx context.Context, req generated.PullBuildCacheRequestObject) (generated.PullBuildCacheResponseObject, error) {
	var (
		remoteURI string
		target    string
		keys      []string
	)
	if req.Body != nil {
		remoteURI = derefString(req.Body.RemoteURI)
		target = derefString(req.Body.Target)
		if req.Body.Keys != nil {
			keys = append([]string(nil), (*req.Body.Keys)...)
		}
	}
	if err := validateHTTPStoreURI(remoteURI); err != nil {
		return generated.PullBuildCache400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
	}
	res, err := s.app.PullBuildCache(requestContext(ctx), req.Slug, remoteURI, target, keys)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.PullBuildCache404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.PullBuildCache400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.BuildCacheSyncResponse](res)
	if err != nil {
		return nil, err
	}
	return generated.PullBuildCache200JSONResponse(mapped), nil
}

// PruneBuildCache handles POST /api/v1/workspaces/{slug}/cache/prune.
func (s *Server) PruneBuildCache(ctx context.Context, req generated.PruneBuildCacheRequestObject) (generated.PruneBuildCacheResponseObject, error) {
	in := app.PruneBuildCacheInput{DryRun: true}
	if req.Body != nil {
		if req.Body.MaxAgeSec != nil {
			in.MaxAgeSec = *req.Body.MaxAgeSec
		}
		if req.Body.MaxBytes != nil {
			in.MaxBytes = *req.Body.MaxBytes
		}
		if req.Body.DryRun != nil {
			in.DryRun = *req.Body.DryRun
		}
	}
	res, err := s.app.PruneBuildCache(requestContext(ctx), req.Slug, in)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.PruneBuildCache404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.PruneBuildCache400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.BuildCachePruneResponse](res)
	if err != nil {
		return nil, err
	}
	return generated.PruneBuildCache200JSONResponse(mapped), nil
}
