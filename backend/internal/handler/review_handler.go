// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"context"
	"errors"
	"time"

	"github.com/GeWuYou/GForge/internal/api/generated"
	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain"
)

// ListWorkspaceReviews handles GET /api/v1/workspaces/{slug}/reviews.
func (s *Server) ListWorkspaceReviews(ctx context.Context, req generated.ListWorkspaceReviewsRequestObject) (generated.ListWorkspaceReviewsResponseObject, error) {
	domFilter := ""
	if req.Params.Domain != nil {
		domFilter = string(*req.Params.Domain)
	}
	statusFilter := ""
	if req.Params.Status != nil {
		statusFilter = string(*req.Params.Status)
	}
	items, err := s.app.ListWorkspaceReviews(requestContext(ctx), req.Slug, domFilter, statusFilter)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ListWorkspaceReviews404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ListWorkspaceReviews400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	out := make([]generated.ReviewItem, 0, len(items))
	for _, it := range items {
		ts, parseErr := time.Parse(time.RFC3339, it.UpdatedAt)
		if parseErr != nil {
			ts = time.Now().UTC()
		}
		out = append(out, generated.ReviewItem{
			Domain:      generated.ReviewItemDomain(it.Domain),
			TargetID:    it.TargetID,
			Name:        it.Name,
			Status:      generated.ReviewItemStatus(it.Status),
			Notes:       ptrString(it.Notes),
			AuditPassed: it.AuditPassed,
			FailCount:   it.FailCount,
			StudioURL:   it.StudioURL,
			UpdatedAt:   ts,
		})
	}
	return generated.ListWorkspaceReviews200JSONResponse(generated.ReviewListResponse{Reviews: out}), nil
}

// SaveAssetFeedback handles PUT /api/v1/workspaces/{slug}/reviews/{domain}/{id}.
func (s *Server) SaveAssetFeedback(ctx context.Context, req generated.SaveAssetFeedbackRequestObject) (generated.SaveAssetFeedbackResponseObject, error) {
	if req.Body == nil {
		return generated.SaveAssetFeedback400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("feedback body is required", nil))}, nil
	}
	saved, err := s.app.SaveAssetFeedback(
		requestContext(ctx),
		req.Slug,
		string(req.Domain),
		req.ID,
		string(req.Body.Status),
		derefString(req.Body.Notes),
		derefString(req.Body.DetailJSON),
	)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.SaveAssetFeedback404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.SaveAssetFeedback400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.SaveAssetFeedback200JSONResponse(mapAssetFeedback(saved)), nil
}

func mapAssetFeedback(fb app.AssetFeedback) generated.AssetFeedback {
	ts, err := time.Parse(time.RFC3339, fb.UpdatedAt)
	if err != nil {
		ts = time.Now().UTC()
	}
	return generated.AssetFeedback{
		Domain:     generated.AssetFeedbackDomain(fb.Domain),
		TargetID:   fb.TargetID,
		Status:     generated.AssetFeedbackStatus(fb.Status),
		Notes:      ptrString(fb.Notes),
		DetailJSON: ptrString(fb.DetailJSON),
		UpdatedAt:  ts,
	}
}
