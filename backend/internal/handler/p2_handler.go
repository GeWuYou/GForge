// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"context"
	"errors"

	"github.com/GeWuYou/GForge/internal/api/generated"
	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// PlanDoctorFix handles POST /api/v1/doctor/fix.
func (s *Server) PlanDoctorFix(ctx context.Context, req generated.PlanDoctorFixRequestObject) (generated.PlanDoctorFixResponseObject, error) {
	ws := ""
	apply := false
	if req.Body != nil {
		ws = derefString(req.Body.Workspace)
		apply = derefBool(req.Body.Apply)
	}
	plan := s.app.DoctorFix(requestContext(ctx), ws, apply)
	mapped, err := convertViaJSON[generated.DoctorFixPlan](plan)
	if err != nil {
		return nil, err
	}
	return generated.PlanDoctorFix200JSONResponse(mapped), nil
}

// ExportSprite handles POST /api/v1/workspaces/{slug}/sprites/{id}/export.
func (s *Server) ExportSprite(ctx context.Context, req generated.ExportSpriteRequestObject) (generated.ExportSpriteResponseObject, error) {
	if req.Body == nil {
		return generated.ExportSprite400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("export request body is required", nil))}, nil
	}
	targets := make([]string, 0, len(req.Body.Targets))
	for _, t := range req.Body.Targets {
		targets = append(targets, string(t))
	}
	in := app.ExportSpriteInput{
		Targets:         targets,
		OutDir:          derefString(req.Body.OutDir),
		GodotResPrefix:  derefString(req.Body.GodotResPrefix),
		TextureQuality:  derefInt(req.Body.TextureQuality),
		TextureLossless: derefBool(req.Body.TextureLossless),
		CreateDelivery:  derefBool(req.Body.CreateDelivery),
	}
	if req.Body.TextureFormat != nil {
		in.TextureFormat = string(*req.Body.TextureFormat)
	}
	if req.Body.Ktx2Mode != nil {
		in.KTX2Mode = string(*req.Body.Ktx2Mode)
	}
	res, err := s.app.ExportSprite(requestContext(ctx), req.Slug, req.ID, in)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ExportSprite404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ExportSprite400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	resp := generated.ExportSpriteResponse{
		SpriteID:       res.SpriteID,
		Targets:        res.Targets,
		TextureFormat:  ptrString(res.TextureFormat),
		ProvenancePath: ptrString(res.ProvenancePath),
		Artifacts:      mapGenericArtifacts(res.Artifacts),
	}
	if res.TextureEstimate != nil {
		if mappedEst, mErr := convertViaJSON[generated.TextureCompressionEstimate](res.TextureEstimate); mErr == nil {
			resp.TextureEstimate = &mappedEst
		}
	}
	if res.Delivery != nil {
		d := mapDeliveryItem(*res.Delivery)
		resp.Delivery = &d
	}
	return generated.ExportSprite200JSONResponse(resp), nil
}

// ExportPortrait handles POST /api/v1/workspaces/{slug}/portraits/{id}/export.
func (s *Server) ExportPortrait(ctx context.Context, req generated.ExportPortraitRequestObject) (generated.ExportPortraitResponseObject, error) {
	if req.Body == nil {
		return generated.ExportPortrait400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("export request body is required", nil))}, nil
	}
	targets := make([]string, 0, len(req.Body.Targets))
	for _, t := range req.Body.Targets {
		targets = append(targets, string(t))
	}
	layerFmt := ""
	if req.Body.LayerFormat != nil {
		layerFmt = string(*req.Body.LayerFormat)
	}
	res, err := s.app.ExportPortrait(requestContext(ctx), req.Slug, req.ID, app.ExportPortraitInput{
		Targets:        targets,
		OutDir:         derefString(req.Body.OutDir),
		GodotResPrefix: derefString(req.Body.GodotResPrefix),
		LayerFormat:    layerFmt,
		CreateDelivery: derefBool(req.Body.CreateDelivery),
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ExportPortrait404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ExportPortrait400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	resp := generated.ExportPortraitResponse{
		PortraitID:     res.PortraitID,
		Targets:        res.Targets,
		ProvenancePath: ptrString(res.ProvenancePath),
		Artifacts:      mapGenericArtifacts(res.Artifacts),
	}
	if res.Delivery != nil {
		d := mapDeliveryItem(*res.Delivery)
		resp.Delivery = &d
	}
	return generated.ExportPortrait200JSONResponse(resp), nil
}

// ListSpecSnapshots handles GET /api/v1/workspaces/{slug}/snapshots.
func (s *Server) ListSpecSnapshots(ctx context.Context, req generated.ListSpecSnapshotsRequestObject) (generated.ListSpecSnapshotsResponseObject, error) {
	limit := 50
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	items, err := s.app.ListSpecSnapshots(requestContext(ctx), req.Slug, derefString(req.Params.Domain), derefString(req.Params.TargetID), limit)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ListSpecSnapshots404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[[]generated.SpecSnapshotItem](items)
	if err != nil {
		return nil, err
	}
	return generated.ListSpecSnapshots200JSONResponse(generated.SpecSnapshotListResponse{Snapshots: mapped}), nil
}

// CreateSpecSnapshot handles POST /api/v1/workspaces/{slug}/snapshots.
func (s *Server) CreateSpecSnapshot(ctx context.Context, req generated.CreateSpecSnapshotRequestObject) (generated.CreateSpecSnapshotResponseObject, error) {
	if req.Body == nil {
		return generated.CreateSpecSnapshot400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("snapshot request body is required", nil))}, nil
	}
	item, err := s.app.CreateSpecSnapshot(requestContext(ctx), req.Slug, req.Body.Domain, req.Body.TargetID, derefString(req.Body.Label), derefString(req.Body.Author))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.CreateSpecSnapshot404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.CreateSpecSnapshot400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.SpecSnapshotItem](item)
	if err != nil {
		return nil, err
	}
	return generated.CreateSpecSnapshot200JSONResponse(mapped), nil
}

// DiffSpecSnapshot handles GET /api/v1/workspaces/{slug}/snapshots/{id}/diff.
func (s *Server) DiffSpecSnapshot(ctx context.Context, req generated.DiffSpecSnapshotRequestObject) (generated.DiffSpecSnapshotResponseObject, error) {
	res, err := s.app.DiffSpecSnapshot(requestContext(ctx), req.Slug, req.ID, derefString(req.Params.CompareTo))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.DiffSpecSnapshot404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.SnapshotDiffResponse](res)
	if err != nil {
		return nil, err
	}
	return generated.DiffSpecSnapshot200JSONResponse(mapped), nil
}

// RollbackSpecSnapshot handles POST /api/v1/workspaces/{slug}/snapshots/{id}/rollback.
func (s *Server) RollbackSpecSnapshot(ctx context.Context, req generated.RollbackSpecSnapshotRequestObject) (generated.RollbackSpecSnapshotResponseObject, error) {
	opts := app.RollbackSnapshotOptions{}
	if req.Body != nil {
		opts.Author = derefString(req.Body.Author)
		opts.Force = derefBool(req.Body.Force)
	}
	res, err := s.app.RollbackSpecSnapshotWithOptions(requestContext(ctx), req.Slug, req.ID, opts)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.RollbackSpecSnapshot404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.RollbackSpecSnapshot400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.RollbackSpecSnapshotResponse](res)
	if err != nil {
		return nil, err
	}
	return generated.RollbackSpecSnapshot200JSONResponse(mapped), nil
}

// ExportReviewPack handles POST /api/v1/workspaces/{slug}/packs/export.
func (s *Server) ExportReviewPack(ctx context.Context, req generated.ExportReviewPackRequestObject) (generated.ExportReviewPackResponseObject, error) {
	in := app.ExportPackInput{IncludeBlobs: true}
	if req.Body != nil {
		in.OutPath = derefString(req.Body.OutPath)
		in.Domain = derefString(req.Body.Domain)
		if req.Body.IncludeBlobs != nil {
			in.IncludeBlobs = *req.Body.IncludeBlobs
		}
	}
	res, err := s.app.ExportReviewPack(requestContext(ctx), req.Slug, in)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ExportReviewPack404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ExportReviewPack400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.ExportReviewPackResponse](res)
	if err != nil {
		return nil, err
	}
	return generated.ExportReviewPack200JSONResponse(mapped), nil
}

// ImportReviewPack handles POST /api/v1/workspaces/{slug}/packs/import.
func (s *Server) ImportReviewPack(ctx context.Context, req generated.ImportReviewPackRequestObject) (generated.ImportReviewPackResponseObject, error) {
	if req.Body == nil {
		return generated.ImportReviewPack400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("pack file path is required", nil))}, nil
	}
	res, err := s.app.ImportReviewPack(requestContext(ctx), req.Slug, req.Body.File)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ImportReviewPack404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ImportReviewPack400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.MergeReviewPackResponse](res)
	if err != nil {
		return nil, err
	}
	return generated.ImportReviewPack200JSONResponse(mapped), nil
}

// MergeReviewPack handles POST /api/v1/workspaces/{slug}/packs/merge.
func (s *Server) MergeReviewPack(ctx context.Context, req generated.MergeReviewPackRequestObject) (generated.MergeReviewPackResponseObject, error) {
	if req.Body == nil {
		return generated.MergeReviewPack400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("pack file path is required", nil))}, nil
	}
	strategy := ""
	if req.Body.Strategy != nil {
		strategy = string(*req.Body.Strategy)
	}
	res, err := s.app.MergeReviewPack(requestContext(ctx), req.Slug, req.Body.File, strategy)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.MergeReviewPack404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.MergeReviewPack400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	mapped, err := convertViaJSON[generated.MergeReviewPackResponse](res)
	if err != nil {
		return nil, err
	}
	return generated.MergeReviewPack200JSONResponse(mapped), nil
}

func mapGenericArtifacts(items []workspace.WrittenArtifact) []generated.GenericExportArtifact {
	out := make([]generated.GenericExportArtifact, 0, len(items))
	for _, it := range items {
		out = append(out, generated.GenericExportArtifact{
			Target: it.Target,
			Path:   it.Path,
			Sha256: it.SHA256,
			Bytes:  it.Bytes,
		})
	}
	return out
}
