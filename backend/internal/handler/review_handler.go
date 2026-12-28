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
	preset := ""
	if req.Params.Preset != nil {
		preset = string(*req.Params.Preset)
	}
	sortBy := ""
	if req.Params.Sort != nil {
		sortBy = string(*req.Params.Sort)
	}
	order := ""
	if req.Params.Order != nil {
		order = string(*req.Params.Order)
	}
	reviewStore := derefString(req.Params.ReviewStore)
	if err := validateHTTPStoreURI(reviewStore); err != nil {
		return generated.ListWorkspaceReviews400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
	}
	page, err := s.app.ListWorkspaceReviewsPage(requestContext(ctx), req.Slug, app.ReviewListOptions{
		Domain:         domFilter,
		Status:         statusFilter,
		ChangedOnly:    derefBool(req.Params.ChangedOnly),
		FailedOnly:     derefBool(req.Params.FailedOnly),
		ReviewStoreURI: reviewStore,
		ListQueryOptions: app.ListQueryOptions{
			Query:    derefString(req.Params.Q),
			Kind:     derefString(req.Params.Kind),
			Preset:   preset,
			Sort:     sortBy,
			Order:    order,
			Page:     derefInt(req.Params.Page),
			PageSize: derefInt(req.Params.PageSize),
			Refresh:  derefBool(req.Params.Refresh),
		},
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ListWorkspaceReviews404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ListWorkspaceReviews400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	out := make([]generated.ReviewItem, 0, len(page.Reviews))
	for _, it := range page.Reviews {
		out = append(out, mapReviewItem(it))
	}
	resp := generated.ReviewListResponse{
		Reviews:    out,
		Total:      ptrIntValue(page.Total),
		Page:       ptrIntValue(page.Page),
		PageSize:   ptrIntValue(page.PageSize),
		TotalPages: ptrIntValue(page.TotalPages),
	}
	if len(page.PresetCounts) > 0 {
		counts := page.PresetCounts
		resp.PresetCounts = &counts
	}
	if len(page.KindCounts) > 0 {
		kc := page.KindCounts
		resp.KindCounts = &kc
	}
	return generated.ListWorkspaceReviews200JSONResponse(resp), nil
}

func mapReviewItem(it app.ReviewItem) generated.ReviewItem {
	ts, parseErr := time.Parse(time.RFC3339, it.UpdatedAt)
	if parseErr != nil {
		ts = time.Now().UTC()
	}
	item := generated.ReviewItem{
		Domain:         generated.ReviewItemDomain(it.Domain),
		TargetID:       it.TargetID,
		Name:           it.Name,
		RelPath:        ptrString(it.RelPath),
		Kind:           ptrString(it.Kind),
		Status:         generated.ReviewItemStatus(it.Status),
		Notes:          ptrString(it.Notes),
		AuditPassed:    it.AuditPassed,
		FailCount:      it.FailCount,
		ContentSha256:  ptrString(it.ContentSHA256),
		GitStatus:      ptrString(it.GitStatus),
		Origin:         ptrString(it.Origin),
		PreviewURL:     ptrString(it.PreviewURL),
		HeadPreviewURL: ptrString(it.HeadPreviewURL),
		MimeType:       ptrString(it.MIMEType),
		StoreURI:       ptrString(it.StoreURI),
		StudioPath:     ptrString(it.StudioPath),
		StudioURL:      it.StudioURL,
		UpdatedAt:      ts,
	}
	if it.Stale {
		st := true
		item.Stale = &st
	}
	if len(it.SubTarget) > 0 {
		sub := it.SubTarget
		item.SubTarget = &sub
	}
	return item
}

// GetWorkspaceReviewSummary handles GET /api/v1/workspaces/{slug}/reviews/summary.
func (s *Server) GetWorkspaceReviewSummary(ctx context.Context, req generated.GetWorkspaceReviewSummaryRequestObject) (generated.GetWorkspaceReviewSummaryResponseObject, error) {
	reviewStore := derefString(req.Params.ReviewStore)
	if err := validateHTTPStoreURI(reviewStore); err != nil {
		return nil, err
	}
	sum, err := s.app.GetWorkspaceReviewSummary(requestContext(ctx), req.Slug, reviewStore)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.GetWorkspaceReviewSummary404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	return generated.GetWorkspaceReviewSummary200JSONResponse(mapReviewSummary(sum)), nil
}

// BatchSaveAssetFeedback handles POST /api/v1/workspaces/{slug}/reviews/batch.
func (s *Server) BatchSaveAssetFeedback(ctx context.Context, req generated.BatchSaveAssetFeedbackRequestObject) (generated.BatchSaveAssetFeedbackResponseObject, error) {
	if req.Body == nil {
		return generated.BatchSaveAssetFeedback400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("batch items are required", nil))}, nil
	}
	reviewStore := derefString(req.Body.ReviewStore)
	if err := validateHTTPStoreURI(reviewStore); err != nil {
		return generated.BatchSaveAssetFeedback400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
	}
	items := make([]app.BatchFeedbackItem, 0, len(req.Body.Items))
	for _, raw := range req.Body.Items {
		var sub map[string]any
		if raw.SubTarget != nil {
			sub = *raw.SubTarget
		}
		items = append(items, app.BatchFeedbackItem{
			Domain:        string(raw.Domain),
			TargetID:      raw.TargetID,
			Status:        string(raw.Status),
			Notes:         derefString(raw.Notes),
			DetailJSON:    derefString(raw.DetailJSON),
			ContentSHA256: derefString(raw.ContentSha256),
			Origin:        derefString(raw.Origin),
			SubTarget:     sub,
		})
	}
	saved, err := s.app.BatchSaveAssetFeedback(requestContext(ctx), req.Slug, items, reviewStore)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.BatchSaveAssetFeedback404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.BatchSaveAssetFeedback400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	out := make([]generated.AssetFeedback, 0, len(saved))
	for _, fb := range saved {
		out = append(out, mapAssetFeedback(fb))
	}
	return generated.BatchSaveAssetFeedback200JSONResponse(generated.BatchSaveAssetFeedbackResponse{Saved: out}), nil
}

// SaveAssetFeedback handles PUT /api/v1/workspaces/{slug}/reviews/{domain}/{id}.
func (s *Server) SaveAssetFeedback(ctx context.Context, req generated.SaveAssetFeedbackRequestObject) (generated.SaveAssetFeedbackResponseObject, error) {
	if req.Body == nil {
		return generated.SaveAssetFeedback400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("feedback body is required", nil))}, nil
	}
	reviewStore := derefString(req.Body.ReviewStore)
	if err := validateHTTPStoreURI(reviewStore); err != nil {
		return generated.SaveAssetFeedback400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
	}
	var sub map[string]any
	if req.Body.SubTarget != nil {
		sub = *req.Body.SubTarget
	}
	saved, err := s.app.SaveAssetFeedbackWithOptions(
		requestContext(ctx),
		req.Slug,
		string(req.Domain),
		req.ID,
		string(req.Body.Status),
		derefString(req.Body.Notes),
		derefString(req.Body.DetailJSON),
		app.SaveFeedbackOptions{
			ContentSHA256:  derefString(req.Body.ContentSha256),
			Origin:         derefString(req.Body.Origin),
			SubTarget:      sub,
			ReviewStoreURI: reviewStore,
		},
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
	out := generated.AssetFeedback{
		Domain:        generated.AssetFeedbackDomain(fb.Domain),
		TargetID:      fb.TargetID,
		Status:        generated.AssetFeedbackStatus(fb.Status),
		Notes:         ptrString(fb.Notes),
		DetailJSON:    ptrString(fb.DetailJSON),
		ContentSha256: ptrString(fb.ContentSHA256),
		Origin:        ptrString(fb.Origin),
		StoreURI:      ptrString(fb.StoreURI),
		UpdatedAt:     ts,
	}
	if len(fb.SubTarget) > 0 {
		sub := fb.SubTarget
		out.SubTarget = &sub
	}
	return out
}
