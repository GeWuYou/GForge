// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"context"
	"errors"

	"github.com/GeWuYou/GForge/internal/api/generated"
	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain"
)

// GetWorkspaceBuildPlan handles GET /api/v1/workspaces/{slug}/build/plan.
func (s *Server) GetWorkspaceBuildPlan(ctx context.Context, req generated.GetWorkspaceBuildPlanRequestObject) (generated.GetWorkspaceBuildPlanResponseObject, error) {
	plan, err := s.app.PlanWorkspaceBuild(requestContext(ctx), req.Slug, derefString(req.Params.Target))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.GetWorkspaceBuildPlan404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.GetWorkspaceBuildPlan400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.BuildPlanResponse](plan)
	if err != nil {
		return nil, err
	}
	return generated.GetWorkspaceBuildPlan200JSONResponse(mapped), nil
}

// RunWorkspaceBuild handles POST /api/v1/workspaces/{slug}/build.
func (s *Server) RunWorkspaceBuild(ctx context.Context, req generated.RunWorkspaceBuildRequestObject) (generated.RunWorkspaceBuildResponseObject, error) {
	in := app.RunBuildInput{}
	if req.Body != nil {
		in.Target = derefString(req.Body.Target)
		in.DryRun = derefBool(req.Body.DryRun)
		in.NoCache = derefBool(req.Body.NoCache)
	}
	res, err := s.app.RunWorkspaceBuild(requestContext(ctx), req.Slug, in)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.RunWorkspaceBuild404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.RunWorkspaceBuild400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.BuildRunResponse](res)
	if err != nil {
		return nil, err
	}
	return generated.RunWorkspaceBuild200JSONResponse(mapped), nil
}

// PackSpriteAtlas handles POST /api/v1/workspaces/{slug}/sprites/pack.
func (s *Server) PackSpriteAtlas(ctx context.Context, req generated.PackSpriteAtlasRequestObject) (generated.PackSpriteAtlasResponseObject, error) {
	if req.Body == nil {
		return generated.PackSpriteAtlas400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("pack request body is required", nil))}, nil
	}
	in := app.PackSpriteAtlasInput{
		AtlasID:        req.Body.AtlasID,
		MaxWidth:       derefInt(req.Body.MaxWidth),
		MaxHeight:      derefInt(req.Body.MaxHeight),
		PaddingPx:      req.Body.PaddingPx,
		ExtrudePx:      req.Body.ExtrudePx,
		TrimAlpha:      derefBool(req.Body.TrimAlpha),
		PowerOfTwo:     derefBool(req.Body.PowerOfTwo),
		OutDir:         derefString(req.Body.OutDir),
		GodotResPrefix: derefString(req.Body.GodotResPrefix),
		CreateDelivery: derefBool(req.Body.CreateDelivery),
	}
	if req.Body.SpriteIds != nil {
		in.SpriteIDs = append([]string(nil), (*req.Body.SpriteIds)...)
	}
	if req.Body.InputPaths != nil {
		in.InputPaths = append([]string(nil), (*req.Body.InputPaths)...)
	}
	if req.Body.Targets != nil {
		for _, t := range *req.Body.Targets {
			in.Targets = append(in.Targets, string(t))
		}
	}
	res, err := s.app.PackSpriteAtlas(requestContext(ctx), req.Slug, in)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.PackSpriteAtlas404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.PackSpriteAtlas400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.PackSpriteAtlasResponse](res)
	if err != nil {
		return nil, err
	}
	if res.Delivery != nil {
		d := mapDeliveryItem(*res.Delivery)
		mapped.Delivery = &d
	}
	return generated.PackSpriteAtlas200JSONResponse(mapped), nil
}

// GetWorkspaceSbom handles GET /api/v1/workspaces/{slug}/sbom.
func (s *Server) GetWorkspaceSbom(ctx context.Context, req generated.GetWorkspaceSbomRequestObject) (generated.GetWorkspaceSbomResponseObject, error) {
	format := app.SbomFormatCycloneDX
	if req.Params.Format != nil {
		format = string(*req.Params.Format)
	}
	rep, err := s.app.ExportWorkspaceSbom(requestContext(ctx), req.Slug, format)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.GetWorkspaceSbom404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.GetWorkspaceSbom400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.WorkspaceSbomResponse](rep)
	if err != nil {
		return nil, err
	}
	return generated.GetWorkspaceSbom200JSONResponse(mapped), nil
}

// GetWorkspaceBudgets handles GET /api/v1/workspaces/{slug}/budgets.
func (s *Server) GetWorkspaceBudgets(ctx context.Context, req generated.GetWorkspaceBudgetsRequestObject) (generated.GetWorkspaceBudgetsResponseObject, error) {
	rep, err := s.app.EvaluateWorkspaceBudgets(requestContext(ctx), req.Slug)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.GetWorkspaceBudgets404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.WorkspaceBudgetsResponse](rep)
	if err != nil {
		return nil, err
	}
	return generated.GetWorkspaceBudgets200JSONResponse(mapped), nil
}
