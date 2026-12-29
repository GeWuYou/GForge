// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"context"
	"errors"

	"github.com/GeWuYou/GForge/internal/api/generated"
	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/recipe"
)

// ListRecipes handles GET /api/v1/workspaces/{slug}/recipes.
func (s *Server) ListRecipes(ctx context.Context, req generated.ListRecipesRequestObject) (generated.ListRecipesResponseObject, error) {
	items, err := s.app.ListRecipes(requestContext(ctx), req.Slug)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ListRecipes404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[[]generated.RecipeSummary](items)
	if err != nil {
		return nil, err
	}
	return generated.ListRecipes200JSONResponse(generated.RecipeListResponse{Recipes: mapped}), nil
}

// CreateSampleRecipe handles POST /api/v1/workspaces/{slug}/recipes/sample.
func (s *Server) CreateSampleRecipe(ctx context.Context, req generated.CreateSampleRecipeRequestObject) (generated.CreateSampleRecipeResponseObject, error) {
	id, name := "", ""
	if req.Body != nil {
		id = derefString(req.Body.ID)
		name = derefString(req.Body.Name)
	}
	detail, err := s.app.CreateSampleRecipe(requestContext(ctx), req.Slug, id, name)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.CreateSampleRecipe404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.CreateSampleRecipe400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.RecipeDetailResponse](detail)
	if err != nil {
		return nil, err
	}
	setSpecETagHeader(ctx, detail.Spec)
	return generated.CreateSampleRecipe200JSONResponse(mapped), nil
}

// GetRecipe handles GET /api/v1/workspaces/{slug}/recipes/{id}.
func (s *Server) GetRecipe(ctx context.Context, req generated.GetRecipeRequestObject) (generated.GetRecipeResponseObject, error) {
	detail, err := s.app.GetRecipe(requestContext(ctx), req.Slug, req.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.GetRecipe404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.RecipeDetailResponse](detail)
	if err != nil {
		return nil, err
	}
	setSpecETagHeader(ctx, detail.Spec)
	return generated.GetRecipe200JSONResponse(mapped), nil
}

// SaveRecipe handles PUT /api/v1/workspaces/{slug}/recipes/{id}.
func (s *Server) SaveRecipe(ctx context.Context, req generated.SaveRecipeRequestObject) (generated.SaveRecipeResponseObject, error) {
	if req.Body == nil {
		return generated.SaveRecipe400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("recipe graph spec body is required", nil))}, nil
	}
	reqCtx := requestContext(ctx)
	if err := checkSpecPrecondition(ctx, req.Params.IfMatch, func() (any, error) {
		cur, loadErr := s.app.GetRecipe(reqCtx, req.Slug, req.ID)
		if loadErr != nil {
			return nil, loadErr
		}
		return cur.Spec, nil
	}); err != nil {
		if errors.Is(err, domain.ErrPreconditionFailed) {
			return generated.SaveRecipe412JSONResponse{PreconditionFailedJSONResponse: preconditionFailedResp(err)}, nil
		}
		return nil, err
	}
	spec, err := convertViaJSON[recipe.RecipeGraphSpec](*req.Body)
	if err != nil {
		return generated.SaveRecipe400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
	}
	detail, err := s.app.SaveRecipe(reqCtx, req.Slug, req.ID, spec)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.SaveRecipe404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.SaveRecipe400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.RecipeDetailResponse](detail)
	if err != nil {
		return nil, err
	}
	setSpecETagHeader(ctx, detail.Spec)
	return generated.SaveRecipe200JSONResponse(mapped), nil
}

// DeleteRecipe handles DELETE /api/v1/workspaces/{slug}/recipes/{id}.
func (s *Server) DeleteRecipe(ctx context.Context, req generated.DeleteRecipeRequestObject) (generated.DeleteRecipeResponseObject, error) {
	if err := s.app.DeleteRecipe(requestContext(ctx), req.Slug, req.ID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.DeleteRecipe404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	return generated.DeleteRecipe200JSONResponse(generated.DeleteResponse{Deleted: true}), nil
}

// ExecuteRecipe handles POST /api/v1/workspaces/{slug}/recipes/{id}/execute.
func (s *Server) ExecuteRecipe(ctx context.Context, req generated.ExecuteRecipeRequestObject) (generated.ExecuteRecipeResponseObject, error) {
	in := app.ExecuteRecipeInput{}
	if req.Body != nil {
		in.TargetNodeID = derefString(req.Body.TargetNodeID)
		in.DryRun = derefBool(req.Body.DryRun)
		in.PreviewOnly = derefBool(req.Body.PreviewOnly)
		in.OutDir = derefString(req.Body.OutDir)
		in.CreateDelivery = derefBool(req.Body.CreateDelivery)
	}
	res, err := s.app.ExecuteRecipe(requestContext(ctx), req.Slug, req.ID, in)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ExecuteRecipe404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ExecuteRecipe400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.ExecuteRecipeResponse](res)
	if err != nil {
		return nil, err
	}
	if res.Delivery != nil {
		d := mapDeliveryItem(*res.Delivery)
		mapped.Delivery = &d
	}
	return generated.ExecuteRecipe200JSONResponse(mapped), nil
}
