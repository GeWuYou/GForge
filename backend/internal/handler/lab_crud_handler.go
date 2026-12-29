// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"context"
	"errors"

	"github.com/GeWuYou/GForge/internal/api/generated"
	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/store"
)

// DeletePalette handles DELETE /api/v1/workspaces/{slug}/palettes/{id}.
func (s *Server) DeletePalette(ctx context.Context, req generated.DeletePaletteRequestObject) (generated.DeletePaletteResponseObject, error) {
	if err := s.app.DeletePalette(requestContext(ctx), req.Slug, req.ID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.DeletePalette404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	return generated.DeletePalette200JSONResponse(generated.DeleteResponse{Deleted: true}), nil
}

// DeleteUIChrome handles DELETE /api/v1/workspaces/{slug}/ui-chrome/{id}.
func (s *Server) DeleteUIChrome(ctx context.Context, req generated.DeleteUIChromeRequestObject) (generated.DeleteUIChromeResponseObject, error) {
	if err := s.app.DeleteUIChrome(requestContext(ctx), req.Slug, req.ID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.DeleteUIChrome404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	return generated.DeleteUIChrome200JSONResponse(generated.DeleteResponse{Deleted: true}), nil
}

// DeleteSprite handles DELETE /api/v1/workspaces/{slug}/sprites/{id}.
func (s *Server) DeleteSprite(ctx context.Context, req generated.DeleteSpriteRequestObject) (generated.DeleteSpriteResponseObject, error) {
	if err := s.app.DeleteSprite(requestContext(ctx), req.Slug, req.ID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.DeleteSprite404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	return generated.DeleteSprite200JSONResponse(generated.DeleteResponse{Deleted: true}), nil
}

// DeleteAudioPack handles DELETE /api/v1/workspaces/{slug}/audio/{id}.
func (s *Server) DeleteAudioPack(ctx context.Context, req generated.DeleteAudioPackRequestObject) (generated.DeleteAudioPackResponseObject, error) {
	if err := s.app.DeleteAudioPack(requestContext(ctx), req.Slug, req.ID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.DeleteAudioPack404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	return generated.DeleteAudioPack200JSONResponse(generated.DeleteResponse{Deleted: true}), nil
}

// DeletePortrait handles DELETE /api/v1/workspaces/{slug}/portraits/{id}.
func (s *Server) DeletePortrait(ctx context.Context, req generated.DeletePortraitRequestObject) (generated.DeletePortraitResponseObject, error) {
	if err := s.app.DeletePortrait(requestContext(ctx), req.Slug, req.ID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.DeletePortrait404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	return generated.DeletePortrait200JSONResponse(generated.DeleteResponse{Deleted: true}), nil
}

// DeleteVfxManifest handles DELETE /api/v1/workspaces/{slug}/media-qa/vfx/{id}.
func (s *Server) DeleteVfxManifest(ctx context.Context, req generated.DeleteVfxManifestRequestObject) (generated.DeleteVfxManifestResponseObject, error) {
	if err := s.app.DeleteVfxManifest(requestContext(ctx), req.Slug, req.ID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.DeleteVfxManifest404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	return generated.DeleteVfxManifest200JSONResponse(generated.DeleteResponse{Deleted: true}), nil
}

// DeleteTrailerManifest handles DELETE /api/v1/workspaces/{slug}/media-qa/trailers/{id}.
func (s *Server) DeleteTrailerManifest(ctx context.Context, req generated.DeleteTrailerManifestRequestObject) (generated.DeleteTrailerManifestResponseObject, error) {
	if err := s.app.DeleteTrailerManifest(requestContext(ctx), req.Slug, req.ID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.DeleteTrailerManifest404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	return generated.DeleteTrailerManifest200JSONResponse(generated.DeleteResponse{Deleted: true}), nil
}

// RenameAsset handles POST /api/v1/workspaces/{slug}/assets/{domain}/{id}/rename.
func (s *Server) RenameAsset(ctx context.Context, req generated.RenameAssetRequestObject) (generated.RenameAssetResponseObject, error) {
	if req.Body == nil {
		return generated.RenameAsset400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("newId is required", nil))}, nil
	}
	res, err := s.app.RenameAsset(requestContext(ctx), req.Slug, string(req.Domain), req.ID, req.Body.NewID, derefString(req.Body.NewName))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.RenameAsset404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if errors.Is(err, domain.ErrConflict) {
			return generated.RenameAsset409JSONResponse{ConflictJSONResponse: conflictResp(err)}, nil
		}
		if isBadRequest(err) {
			return generated.RenameAsset400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.RenameAsset200JSONResponse(mapAssetMutation(res)), nil
}

// DuplicateAsset handles POST /api/v1/workspaces/{slug}/assets/{domain}/{id}/duplicate.
func (s *Server) DuplicateAsset(ctx context.Context, req generated.DuplicateAssetRequestObject) (generated.DuplicateAssetResponseObject, error) {
	if req.Body == nil {
		return generated.DuplicateAsset400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("newId is required", nil))}, nil
	}
	res, err := s.app.DuplicateAsset(requestContext(ctx), req.Slug, string(req.Domain), req.ID, req.Body.NewID, derefString(req.Body.NewName))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.DuplicateAsset404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if errors.Is(err, domain.ErrConflict) {
			return generated.DuplicateAsset409JSONResponse{ConflictJSONResponse: conflictResp(err)}, nil
		}
		if isBadRequest(err) {
			return generated.DuplicateAsset400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.DuplicateAsset200JSONResponse(mapAssetMutation(res)), nil
}

// ListAssetTags handles GET /api/v1/workspaces/{slug}/tags.
func (s *Server) ListAssetTags(ctx context.Context, req generated.ListAssetTagsRequestObject) (generated.ListAssetTagsResponseObject, error) {
	dom := ""
	if req.Params.Domain != nil {
		dom = string(*req.Params.Domain)
	}
	items, err := s.app.ListAssetTags(requestContext(ctx), req.Slug, dom, derefString(req.Params.Tag), derefString(req.Params.Collection))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ListAssetTags404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ListAssetTags400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	out := make([]generated.AssetTagsItem, 0, len(items))
	for _, it := range items {
		out = append(out, mapAssetTagsItem(it))
	}
	return generated.ListAssetTags200JSONResponse(generated.AssetTagListResponse{Items: out}), nil
}

// SetAssetTags handles PUT /api/v1/workspaces/{slug}/assets/{domain}/{id}/tags.
func (s *Server) SetAssetTags(ctx context.Context, req generated.SetAssetTagsRequestObject) (generated.SetAssetTagsResponseObject, error) {
	if req.Body == nil {
		return generated.SetAssetTags400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("tags body is required", nil))}, nil
	}
	rec, err := s.app.SetAssetTags(requestContext(ctx), req.Slug, string(req.Domain), req.ID, req.Body.Tags, derefString(req.Body.Collection))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.SetAssetTags404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.SetAssetTags400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.SetAssetTags200JSONResponse(mapAssetTagsItem(rec)), nil
}

func mapAssetMutation(res app.AssetMutationResult) generated.AssetMutationResponse {
	return generated.AssetMutationResponse{
		Domain:    res.Domain,
		OldID:     ptrString(res.OldID),
		NewID:     res.NewID,
		Name:      ptrString(res.Name),
		FilePath:  res.FilePath,
		StudioURL: res.StudioURL,
	}
}

func mapAssetTagsItem(rec store.AssetTagsRecord) generated.AssetTagsItem {
	tags := rec.Tags
	if tags == nil {
		tags = []string{}
	}
	return generated.AssetTagsItem{
		WorkspaceSlug: rec.WorkspaceSlug,
		Domain:        rec.Domain,
		TargetID:      rec.TargetID,
		Tags:          tags,
		Collection:    ptrString(rec.Collection),
		UpdatedAt:     rec.UpdatedAt,
	}
}
