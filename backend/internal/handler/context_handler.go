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
	"github.com/GeWuYou/GForge/internal/store/blobstore"
)

const maxContextDocBytes = 64 << 10 // 64 KiB cap for inline Studio StyleBible/Provenance previews

// GetWorkspaceContext handles GET /api/v1/workspaces/{slug}/context.
func (s *Server) GetWorkspaceContext(ctx context.Context, req generated.GetWorkspaceContextRequestObject) (generated.GetWorkspaceContextResponseObject, error) {
	reviewStore := derefString(req.Params.ReviewStore)
	previewStore := derefString(req.Params.PreviewStore)
	if err := validateHTTPStoreURI(reviewStore); err != nil {
		return nil, err
	}
	if err := validateHTTPStoreURI(previewStore); err != nil {
		return nil, err
	}
	reqCtx := requestContext(ctx)
	wctx, err := s.app.GetWorkspaceContext(
		reqCtx,
		req.Slug,
		reviewStore,
		previewStore,
	)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.GetWorkspaceContext404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	checkouts := make([]generated.ProjectCheckoutItem, 0, len(wctx.Checkouts))
	for _, c := range wctx.Checkouts {
		checkouts = append(checkouts, mapProjectCheckout(c))
	}
	var styleBibleContent, provenanceContent *string
	if wctx.StyleBibleURL != "" {
		if text, ok := s.app.ReadWorkspaceDocContent(reqCtx, req.Slug, wctx.StyleBible, maxContextDocBytes); ok {
			styleBibleContent = &text
		}
	}
	if wctx.ProvenanceURL != "" {
		provRel := wctx.Provenance
		if provRel == "" {
			provRel = "SOURCE.md"
		}
		if text, ok := s.app.ReadWorkspaceDocContent(reqCtx, req.Slug, provRel, maxContextDocBytes); ok {
			provenanceContent = &text
		}
	}
	resp := generated.WorkspaceContextResponse{
		ProjectID:         wctx.ProjectID,
		Name:              wctx.Name,
		Engine:            wctx.Engine,
		ActiveCheckout:    wctx.ActiveCheckout,
		Branch:            ptrString(wctx.Branch),
		StyleBible:        ptrString(wctx.StyleBible),
		StyleBibleURL:     ptrString(wctx.StyleBibleURL),
		StyleBibleContent: styleBibleContent,
		Provenance:        ptrString(wctx.Provenance),
		ProvenanceURL:     ptrString(wctx.ProvenanceURL),
		ProvenanceContent: provenanceContent,
		Theme:             ptrString(wctx.Theme),
		ReviewStoreURI:    wctx.ReviewStoreURI,
		PreviewStoreURI:   wctx.PreviewStoreURI,
		StudioPath:        wctx.StudioPath,
		StudioURL:         wctx.StudioURL,
		CountsByDomain:    wctx.CountsByDomain,
		ReviewSummary:     mapReviewSummary(wctx.ReviewSummary),
		StagedBatches:     wctx.StagedBatches,
	}
	if len(checkouts) > 0 {
		resp.Checkouts = &checkouts
	}
	if len(wctx.Warnings) > 0 {
		w := wctx.Warnings
		resp.Warnings = &w
	}
	return generated.GetWorkspaceContext200JSONResponse(resp), nil
}

// ListWorkspaceCheckouts handles GET /api/v1/workspaces/{slug}/checkouts.
func (s *Server) ListWorkspaceCheckouts(ctx context.Context, req generated.ListWorkspaceCheckoutsRequestObject) (generated.ListWorkspaceCheckoutsResponseObject, error) {
	items, err := s.app.ListProjectCheckouts(requestContext(ctx), req.Slug)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ListWorkspaceCheckouts404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	out := make([]generated.ProjectCheckoutItem, 0, len(items))
	for _, it := range items {
		out = append(out, mapProjectCheckout(it))
	}
	return generated.ListWorkspaceCheckouts200JSONResponse(generated.ProjectCheckoutListResponse{Checkouts: out}), nil
}

// ActivateWorkspaceCheckout handles POST /api/v1/workspaces/{slug}/checkouts/activate.
func (s *Server) ActivateWorkspaceCheckout(ctx context.Context, req generated.ActivateWorkspaceCheckoutRequestObject) (generated.ActivateWorkspaceCheckoutResponseObject, error) {
	if req.Body == nil {
		return generated.ActivateWorkspaceCheckout400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("checkoutId is required", nil))}, nil
	}
	rec, err := s.app.ActivateProjectCheckout(requestContext(ctx), req.Slug, req.Body.CheckoutID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ActivateWorkspaceCheckout404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ActivateWorkspaceCheckout400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.ActivateWorkspaceCheckout200JSONResponse(mapProjectCheckout(rec)), nil
}

// ListObservedAssets handles GET /api/v1/workspaces/{slug}/observed.
func (s *Server) ListObservedAssets(ctx context.Context, req generated.ListObservedAssetsRequestObject) (generated.ListObservedAssetsResponseObject, error) {
	domFilter := ""
	if req.Params.Domain != nil {
		domFilter = string(*req.Params.Domain)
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
		return generated.ListObservedAssets400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
	}
	catalog, err := s.app.ListObservedAssetsPage(requestContext(ctx), req.Slug, app.ObservedListOptions{
		Domain:         domFilter,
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
			return generated.ListObservedAssets404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.ListObservedAssets400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	assets := make([]generated.ObservedAssetItem, 0, len(catalog.Assets))
	for _, a := range catalog.Assets {
		item := generated.ObservedAssetItem{
			CanonicalID:    a.CanonicalID,
			Domain:         generated.ObservedAssetItemDomain(a.Domain),
			SourceID:       a.SourceID,
			Kind:           a.Kind,
			Name:           a.Name,
			RelPath:        a.RelPath,
			MimeType:       ptrString(a.MIMEType),
			ByteSize:       a.ByteSize,
			Sha256:         ptrString(a.SHA256),
			GitStatus:      a.GitStatus,
			AuditPassed:    a.AuditPassed,
			FailCount:      a.FailCount,
			PreviewURL:     a.PreviewURL,
			HeadPreviewURL: ptrString(a.HeadPreviewURL),
			ReviewStatus:   a.ReviewStatus,
			ReviewNotes:    ptrString(a.ReviewNotes),
		}
		if a.Stale {
			st := true
			item.Stale = &st
		}
		if len(a.Metadata) > 0 {
			m := a.Metadata
			item.Metadata = &m
		}
		assets = append(assets, item)
	}
	resp := generated.ObservedCatalogResponse{
		Assets:     assets,
		Total:      ptrIntValue(catalog.Total),
		Page:       ptrIntValue(catalog.Page),
		PageSize:   ptrIntValue(catalog.PageSize),
		TotalPages: ptrIntValue(catalog.TotalPages),
	}
	if len(catalog.PresetCounts) > 0 {
		counts := catalog.PresetCounts
		resp.PresetCounts = &counts
	}
	if len(catalog.KindCounts) > 0 {
		kc := catalog.KindCounts
		resp.KindCounts = &kc
	}
	if len(catalog.Warnings) > 0 {
		w := catalog.Warnings
		resp.Warnings = &w
	}
	return generated.ListObservedAssets200JSONResponse(resp), nil
}

// ListStagedBatches handles GET /api/v1/workspaces/{slug}/staged.
func (s *Server) ListStagedBatches(ctx context.Context, req generated.ListStagedBatchesRequestObject) (generated.ListStagedBatchesResponseObject, error) {
	domFilter := ""
	if req.Params.Domain != nil {
		domFilter = string(*req.Params.Domain)
	}
	limit := 50
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	batches, err := s.app.ListStagedBatches(requestContext(ctx), req.Slug, domFilter, limit)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.ListStagedBatches404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	out := make([]generated.StagedBatch, 0, len(batches))
	for _, b := range batches {
		out = append(out, mapStagedBatch(b))
	}
	return generated.ListStagedBatches200JSONResponse(generated.StagedBatchListResponse{Batches: out}), nil
}

// CreateStagedBatch handles POST /api/v1/workspaces/{slug}/staged.
func (s *Server) CreateStagedBatch(ctx context.Context, req generated.CreateStagedBatchRequestObject) (generated.CreateStagedBatchResponseObject, error) {
	if req.Body == nil {
		return generated.CreateStagedBatch400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("stage request body is required", nil))}, nil
	}
	previewStore := derefString(req.Body.PreviewStore)
	if err := validateHTTPStoreURI(previewStore); err != nil {
		return generated.CreateStagedBatch400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
	}
	reqCtx := requestContext(ctx)
	ws, err := s.app.ResolveWorkspaceBySlug(reqCtx, req.Slug)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.CreateStagedBatch404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.CreateStagedBatch400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	jailedFiles := make([]string, 0, len(req.Body.Files))
	for _, f := range req.Body.Files {
		safePath, pErr := jailHTTPWorkspacePath(ws.Path, f)
		if pErr != nil {
			return generated.CreateStagedBatch400JSONResponse{BadRequestJSONResponse: badReq(pErr)}, nil
		}
		jailedFiles = append(jailedFiles, safePath)
	}
	dom := ""
	if req.Body.Domain != nil {
		dom = string(*req.Body.Domain)
	}
	mode := ""
	if req.Body.Mode != nil {
		mode = string(*req.Body.Mode)
	}
	batch, err := s.app.StageAssets(reqCtx, req.Slug, app.StageAssetsInput{
		BatchID:         derefString(req.Body.BatchID),
		Domain:          dom,
		Title:           derefString(req.Body.Title),
		Origin:          derefString(req.Body.Origin),
		Files:           jailedFiles,
		PreviewStoreURI: previewStore,
		Mode:            mode,
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.CreateStagedBatch404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.CreateStagedBatch400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.CreateStagedBatch200JSONResponse(mapStagedBatch(batch)), nil
}

func mapProjectCheckout(c store.ProjectCheckoutRecord) generated.ProjectCheckoutItem {
	return generated.ProjectCheckoutItem{
		ProjectID:       c.ProjectID,
		CheckoutID:      c.CheckoutID,
		Label:           c.Label,
		Path:            c.Path,
		Branch:          ptrString(c.Branch),
		IsActive:        c.IsActive,
		IsPrimary:       c.IsPrimary,
		ReviewStoreURI:  ptrString(c.ReviewStoreURI),
		PreviewStoreURI: ptrString(c.PreviewStoreURI),
		UpdatedAt:       c.UpdatedAt,
	}
}

func mapReviewSummary(s app.ReviewSummary) generated.ReviewSummary {
	return generated.ReviewSummary{
		Total:         s.Total,
		Pending:       s.Pending,
		Approved:      s.Approved,
		Revise:        s.Revise,
		Dropped:       s.Dropped,
		FailedGates:   s.FailedGates,
		ChangedVsHead: s.ChangedVsHead,
		Stale:         s.Stale,
		StoreURI:      s.StoreURI,
	}
}

func mapStagedBatch(b blobstore.StagedBatch) generated.StagedBatch {
	items := make([]generated.StagedItem, 0, len(b.Items))
	for _, it := range b.Items {
		items = append(items, generated.StagedItem{
			ID:         it.ID,
			Name:       it.Name,
			RelPath:    ptrString(it.RelPath),
			Sha256:     it.SHA256,
			ByteSize:   it.ByteSize,
			MimeType:   it.MIMEType,
			Mode:       it.Mode,
			PreviewURL: it.PreviewURL,
		})
	}
	return generated.StagedBatch{
		ID:        b.ID,
		ProjectID: b.ProjectID,
		Domain:    generated.StagedBatchDomain(b.Domain),
		Title:     b.Title,
		Origin:    b.Origin,
		StoreURI:  b.StoreURI,
		Items:     items,
		CreatedAt: b.CreatedAt,
	}
}

func ptrInt64(v int64) *int64 {
	if v == 0 {
		return nil
	}
	cp := v
	return &cp
}
