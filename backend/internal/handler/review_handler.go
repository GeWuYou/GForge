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
	"github.com/GeWuYou/GForge/internal/store/reviewstore"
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
	if len(it.Annotations) > 0 {
		anns := mapReviewAnnotations(it.Annotations)
		item.Annotations = &anns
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
			Force:         derefBool(raw.Force),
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
			ContentSHA256:          derefString(req.Body.ContentSha256),
			Origin:                 derefString(req.Body.Origin),
			SubTarget:              sub,
			ReviewStoreURI:         reviewStore,
			ForceApprove:           derefBool(req.Body.Force),
			BlockApproveOnGateFail: req.Body.BlockApproveOnGateFail,
		},
	)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.SaveAssetFeedback404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if errors.Is(err, domain.ErrConflict) {
			return generated.SaveAssetFeedback409JSONResponse{ConflictJSONResponse: conflictResp(err)}, nil
		}
		if isBadRequest(err) {
			return generated.SaveAssetFeedback400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.SaveAssetFeedback200JSONResponse(mapAssetFeedback(saved)), nil
}

// AddReviewAnnotation handles POST /api/v1/workspaces/{slug}/reviews/{domain}/{id}/annotations.
func (s *Server) AddReviewAnnotation(ctx context.Context, req generated.AddReviewAnnotationRequestObject) (generated.AddReviewAnnotationResponseObject, error) {
	if req.Body == nil {
		return generated.AddReviewAnnotation400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("annotation body is required", nil))}, nil
	}
	reviewStore := derefString(req.Body.ReviewStore)
	if err := validateHTTPStoreURI(reviewStore); err != nil {
		return generated.AddReviewAnnotation400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
	}
	var coords *reviewstore.AnnotationCoords
	if req.Body.Coords != nil {
		c := reviewstore.AnnotationCoords{
			X: float64(req.Body.Coords.X),
			Y: float64(req.Body.Coords.Y),
		}
		if req.Body.Coords.W != nil {
			w := float64(*req.Body.Coords.W)
			c.W = &w
		}
		if req.Body.Coords.H != nil {
			h := float64(*req.Body.Coords.H)
			c.H = &h
		}
		coords = &c
	}
	var rangeMs []float64
	if req.Body.RangeMs != nil {
		rangeMs = make([]float64, len(*req.Body.RangeMs))
		for i, v := range *req.Body.RangeMs {
			rangeMs[i] = float64(v)
		}
	}
	ann, err := s.app.AddReviewAnnotation(requestContext(ctx), req.Slug, string(req.Domain), req.ID, app.AddAnnotationInput{
		Author:         derefString(req.Body.Author),
		Kind:           string(req.Body.Kind),
		Coords:         coords,
		RangeMs:        rangeMs,
		Frame:          req.Body.Frame,
		Biome:          derefString(req.Body.Biome),
		Body:           req.Body.Body,
		ReviewStoreURI: reviewStore,
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.AddReviewAnnotation404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.AddReviewAnnotation400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.AddReviewAnnotation200JSONResponse(mapReviewAnnotation(ann)), nil
}

// ResolveReviewAnnotation handles PATCH /api/v1/workspaces/{slug}/reviews/{domain}/{id}/annotations/{annotationId}.
func (s *Server) ResolveReviewAnnotation(ctx context.Context, req generated.ResolveReviewAnnotationRequestObject) (generated.ResolveReviewAnnotationResponseObject, error) {
	if req.Body == nil {
		return generated.ResolveReviewAnnotation400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("request body is required", nil))}, nil
	}
	reviewStore := derefString(req.Body.ReviewStore)
	if err := validateHTTPStoreURI(reviewStore); err != nil {
		return generated.ResolveReviewAnnotation400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
	}
	ann, err := s.app.ResolveReviewAnnotation(requestContext(ctx), req.Slug, string(req.Domain), req.ID, req.AnnotationID, req.Body.Resolved, reviewStore)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ResolveReviewAnnotation404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ResolveReviewAnnotation400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.ResolveReviewAnnotation200JSONResponse(mapReviewAnnotation(ann)), nil
}

// ReplyReviewAnnotation handles POST /api/v1/workspaces/{slug}/reviews/{domain}/{id}/annotations/{annotationId}/replies.
func (s *Server) ReplyReviewAnnotation(ctx context.Context, req generated.ReplyReviewAnnotationRequestObject) (generated.ReplyReviewAnnotationResponseObject, error) {
	if req.Body == nil {
		return generated.ReplyReviewAnnotation400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("reply body is required", nil))}, nil
	}
	reviewStore := derefString(req.Body.ReviewStore)
	if err := validateHTTPStoreURI(reviewStore); err != nil {
		return generated.ReplyReviewAnnotation400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
	}
	reply, err := s.app.ReplyReviewAnnotation(requestContext(ctx), req.Slug, string(req.Domain), req.ID, req.AnnotationID, app.ReplyAnnotationInput{
		Author:         derefString(req.Body.Author),
		Body:           req.Body.Body,
		ReviewStoreURI: reviewStore,
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ReplyReviewAnnotation404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ReplyReviewAnnotation400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.ReplyReviewAnnotation200JSONResponse(generated.ReviewReply{
		ID:        reply.ID,
		Author:    reply.Author,
		Body:      reply.Body,
		CreatedAt: reply.CreatedAt,
	}), nil
}

func mapReviewAnnotations(src []reviewstore.ReviewAnnotation) []generated.ReviewAnnotation {
	out := make([]generated.ReviewAnnotation, 0, len(src))
	for _, ann := range src {
		out = append(out, mapReviewAnnotation(ann))
	}
	return out
}

func mapReviewAnnotation(ann reviewstore.ReviewAnnotation) generated.ReviewAnnotation {
	out := generated.ReviewAnnotation{
		ID:        ann.ID,
		Author:    ann.Author,
		Kind:      generated.ReviewAnnotationKind(ann.Kind),
		Frame:     ann.Frame,
		Biome:     ptrString(ann.Biome),
		Body:      ann.Body,
		Resolved:  ann.Resolved,
		CreatedAt: ann.CreatedAt,
	}
	if ann.Coords != nil {
		c := &generated.AnnotationCoords{
			X: float32(ann.Coords.X),
			Y: float32(ann.Coords.Y),
		}
		if ann.Coords.W != nil {
			w := float32(*ann.Coords.W)
			c.W = &w
		}
		if ann.Coords.H != nil {
			h := float32(*ann.Coords.H)
			c.H = &h
		}
		out.Coords = c
	}
	if len(ann.RangeMs) > 0 {
		rm := make([]float32, len(ann.RangeMs))
		for i, v := range ann.RangeMs {
			rm[i] = float32(v)
		}
		out.RangeMs = &rm
	}
	if len(ann.Replies) > 0 {
		reps := make([]generated.ReviewReply, 0, len(ann.Replies))
		for _, r := range ann.Replies {
			reps = append(reps, generated.ReviewReply{
				ID:        r.ID,
				Author:    r.Author,
				Body:      r.Body,
				CreatedAt: r.CreatedAt,
			})
		}
		out.Replies = &reps
	}
	return out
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
	if len(fb.Annotations) > 0 {
		anns := mapReviewAnnotations(fb.Annotations)
		out.Annotations = &anns
	}
	return out
}
