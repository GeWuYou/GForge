// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/api/generated"
	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain"
)

const (
	maxStagedUploadFileBytes  int64 = 32 << 20
	maxStagedUploadTotalBytes int64 = 64 << 20
	maxStagedUploadFiles            = 32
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
		AtlasID:         req.Body.AtlasID,
		MaxWidth:        derefInt(req.Body.MaxWidth),
		MaxHeight:       derefInt(req.Body.MaxHeight),
		MaxPages:        derefInt(req.Body.MaxPages),
		PaddingPx:       req.Body.PaddingPx,
		ExtrudePx:       req.Body.ExtrudePx,
		TrimAlpha:       req.Body.TrimAlpha,
		PowerOfTwo:      req.Body.PowerOfTwo,
		TextureQuality:  derefInt(req.Body.TextureQuality),
		TextureLossless: derefBool(req.Body.TextureLossless),
		Mipmaps:         req.Body.Mipmaps,
		OutDir:          derefString(req.Body.OutDir),
		GodotResPrefix:  derefString(req.Body.GodotResPrefix),
		CreateDelivery:  derefBool(req.Body.CreateDelivery),
	}
	if req.Body.SpriteIds != nil {
		in.SpriteIDs = append([]string(nil), (*req.Body.SpriteIds)...)
	}
	if req.Body.InputPaths != nil {
		in.InputPaths = append([]string(nil), (*req.Body.InputPaths)...)
	}
	if req.Body.Channels != nil {
		for _, ch := range *req.Body.Channels {
			in.Channels = append(in.Channels, string(ch))
		}
	}
	if req.Body.ChannelPaths != nil {
		in.ChannelPaths = *req.Body.ChannelPaths
	}
	if req.Body.Targets != nil {
		for _, t := range *req.Body.Targets {
			in.Targets = append(in.Targets, string(t))
		}
	}
	if req.Body.TextureFormat != nil {
		in.TextureFormat = string(*req.Body.TextureFormat)
	}
	if req.Body.Ktx2Mode != nil {
		in.KTX2Mode = string(*req.Body.Ktx2Mode)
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

// ExportTexture handles POST /api/v1/workspaces/{slug}/textures/export.
func (s *Server) ExportTexture(ctx context.Context, req generated.ExportTextureRequestObject) (generated.ExportTextureResponseObject, error) {
	if req.Body == nil {
		return generated.ExportTexture400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("texture export request body is required", nil))}, nil
	}
	in := app.ExportTextureInput{
		SpriteID:       derefString(req.Body.SpriteID),
		InputPath:      derefString(req.Body.InputPath),
		Format:         string(req.Body.Format),
		Quality:        derefInt(req.Body.Quality),
		Lossless:       derefBool(req.Body.Lossless),
		Mipmaps:        req.Body.Mipmaps,
		NormalMap:      derefBool(req.Body.NormalMap),
		EstimateOnly:   derefBool(req.Body.EstimateOnly),
		OutDir:         derefString(req.Body.OutDir),
		CreateDelivery: derefBool(req.Body.CreateDelivery),
	}
	if req.Body.Ktx2Mode != nil {
		in.KTX2Mode = string(*req.Body.Ktx2Mode)
	}
	res, err := s.app.ExportTexture(requestContext(ctx), req.Slug, in)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ExportTexture404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ExportTexture400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.ExportTextureResponse](res)
	if err != nil {
		return nil, err
	}
	if res.Delivery != nil {
		d := mapDeliveryItem(*res.Delivery)
		mapped.Delivery = &d
	}
	return generated.ExportTexture200JSONResponse(mapped), nil
}

// BatchSetAssetTags handles POST /api/v1/workspaces/{slug}/reviews/batch-tags.
func (s *Server) BatchSetAssetTags(ctx context.Context, req generated.BatchSetAssetTagsRequestObject) (generated.BatchSetAssetTagsResponseObject, error) {
	if req.Body == nil {
		return generated.BatchSetAssetTags400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("batch-tags request body is required", nil))}, nil
	}
	in := app.BatchSetAssetTagsInput{
		Collection: req.Body.Collection,
		Items:      make([]app.BatchTagItem, 0, len(req.Body.Items)),
	}
	if req.Body.Mode != nil {
		in.Mode = string(*req.Body.Mode)
	}
	if req.Body.Tags != nil {
		in.Tags = append([]string(nil), (*req.Body.Tags)...)
	}
	for _, it := range req.Body.Items {
		item := app.BatchTagItem{
			Domain:     string(it.Domain),
			TargetID:   it.TargetID,
			Collection: it.Collection,
		}
		if it.Tags != nil {
			item.Tags = append([]string(nil), (*it.Tags)...)
		}
		in.Items = append(in.Items, item)
	}
	saved, err := s.app.BatchSetAssetTags(requestContext(ctx), req.Slug, in)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.BatchSetAssetTags404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.BatchSetAssetTags400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	out := make([]generated.AssetTagsItem, 0, len(saved))
	for _, rec := range saved {
		out = append(out, mapAssetTagsItem(rec))
	}
	return generated.BatchSetAssetTags200JSONResponse(generated.AssetTagListResponse{Items: out}), nil
}

// UploadStagedAssets handles POST /api/v1/workspaces/{slug}/staged/upload.
func (s *Server) UploadStagedAssets(ctx context.Context, req generated.UploadStagedAssetsRequestObject) (generated.UploadStagedAssetsResponseObject, error) {
	if req.Body == nil {
		return generated.UploadStagedAssets400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("multipart form body with file part is required", nil))}, nil
	}
	in, err := readStagedUploadMultipart(req.Body)
	if err != nil {
		return generated.UploadStagedAssets400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
	}
	if err := validateHTTPStoreURI(in.PreviewStoreURI); err != nil {
		return generated.UploadStagedAssets400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
	}
	batch, err := s.app.StageUploadedAssets(requestContext(ctx), req.Slug, in)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.UploadStagedAssets404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.UploadStagedAssets400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.UploadStagedAssets200JSONResponse(mapStagedBatch(batch)), nil
}

func readStagedUploadMultipart(mr *multipart.Reader) (app.StageUploadedFilesInput, error) {
	var in app.StageUploadedFilesInput
	var totalBytes int64
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return app.StageUploadedFilesInput{}, domain.InvalidInputError(fmt.Sprintf("read multipart upload: %v", err), nil)
		}
		name := strings.TrimSpace(part.FormName())
		switch name {
		case "domain":
			raw, _ := io.ReadAll(io.LimitReader(part, 64))
			_ = part.Close()
			in.Domain = strings.TrimSpace(string(raw))
		case "title":
			raw, _ := io.ReadAll(io.LimitReader(part, 256))
			_ = part.Close()
			in.Title = strings.TrimSpace(string(raw))
		case "origin":
			raw, _ := io.ReadAll(io.LimitReader(part, 256))
			_ = part.Close()
			in.Origin = strings.TrimSpace(string(raw))
		case "batchId":
			raw, _ := io.ReadAll(io.LimitReader(part, 128))
			_ = part.Close()
			in.BatchID = strings.TrimSpace(string(raw))
		case "previewStore":
			raw, _ := io.ReadAll(io.LimitReader(part, 512))
			_ = part.Close()
			in.PreviewStoreURI = strings.TrimSpace(string(raw))
		case "file", "files":
			if len(in.Files) >= maxStagedUploadFiles {
				_ = part.Close()
				return app.StageUploadedFilesInput{}, domain.InvalidInputError(fmt.Sprintf("too many uploaded files (max %d)", maxStagedUploadFiles), nil)
			}
			data, rErr := io.ReadAll(io.LimitReader(part, maxStagedUploadFileBytes+1))
			_ = part.Close()
			if rErr != nil {
				return app.StageUploadedFilesInput{}, domain.InvalidInputError(fmt.Sprintf("read uploaded file: %v", rErr), nil)
			}
			if len(data) == 0 {
				return app.StageUploadedFilesInput{}, domain.InvalidInputError("uploaded file is empty", nil)
			}
			if int64(len(data)) > maxStagedUploadFileBytes {
				return app.StageUploadedFilesInput{}, domain.InvalidInputError("uploaded file exceeds 32 MiB limit", nil)
			}
			totalBytes += int64(len(data))
			if totalBytes > maxStagedUploadTotalBytes {
				return app.StageUploadedFilesInput{}, domain.InvalidInputError("total uploaded batch exceeds 64 MiB limit", nil)
			}
			in.Files = append(in.Files, app.UploadedStagedFile{
				Filename: filepath.Base(strings.TrimSpace(part.FileName())),
				MIMEType: strings.TrimSpace(part.Header.Get("Content-Type")),
				Data:     data,
			})
		default:
			_, _ = io.Copy(io.Discard, io.LimitReader(part, 4096))
			_ = part.Close()
		}
	}
	if len(in.Files) == 0 {
		return app.StageUploadedFilesInput{}, domain.InvalidInputError("multipart field 'file' with at least one non-empty file is required", nil)
	}
	return in, nil
}
