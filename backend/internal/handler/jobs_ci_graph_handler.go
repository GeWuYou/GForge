// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"context"
	"errors"
	"strings"

	"github.com/GeWuYou/GForge/internal/api/generated"
	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/graph"
	"github.com/GeWuYou/GForge/internal/jobs"
)

// ListJobs handles GET /api/v1/jobs.
func (s *Server) ListJobs(ctx context.Context, req generated.ListJobsRequestObject) (generated.ListJobsResponseObject, error) {
	ws := derefString(req.Params.Workspace)
	status := ""
	if req.Params.Status != nil {
		status = string(*req.Params.Status)
	}
	limit := 50
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	items, err := s.app.ListJobs(requestContext(ctx), ws, status, limit)
	if err != nil {
		return nil, err
	}
	out := make([]generated.JobItem, 0, len(items))
	for _, it := range items {
		out = append(out, mapJobItem(it))
	}
	return generated.ListJobs200JSONResponse(generated.JobListResponse{Jobs: out}), nil
}

// GetJob handles GET /api/v1/jobs/{id}.
func (s *Server) GetJob(ctx context.Context, req generated.GetJobRequestObject) (generated.GetJobResponseObject, error) {
	item, err := s.app.GetJob(requestContext(ctx), req.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.GetJob404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	return generated.GetJob200JSONResponse(mapJobItem(item)), nil
}

// CancelJob handles DELETE /api/v1/jobs/{id}.
func (s *Server) CancelJob(ctx context.Context, req generated.CancelJobRequestObject) (generated.CancelJobResponseObject, error) {
	item, err := s.app.CancelJob(requestContext(ctx), req.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.CancelJob404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	return generated.CancelJob200JSONResponse(mapJobItem(item)), nil
}

// SubmitWorkspaceJob handles POST /api/v1/workspaces/{slug}/jobs.
func (s *Server) SubmitWorkspaceJob(ctx context.Context, req generated.SubmitWorkspaceJobRequestObject) (generated.SubmitWorkspaceJobResponseObject, error) {
	if req.Body == nil {
		return generated.SubmitWorkspaceJob400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("job request body is required", nil))}, nil
	}
	var params map[string]any
	if req.Body.Params != nil {
		params = *req.Body.Params
	}
	item, err := s.app.SubmitJob(requestContext(ctx), req.Slug, jobs.SubmitRequest{
		Kind:       string(req.Body.Kind),
		TargetID:   derefString(req.Body.TargetID),
		TimeoutSec: derefInt(req.Body.TimeoutSec),
		Params:     params,
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.SubmitWorkspaceJob404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if errors.Is(err, domain.ErrConflict) {
			return generated.SubmitWorkspaceJob409JSONResponse{ConflictJSONResponse: conflictResp(err)}, nil
		}
		if isBadRequest(err) {
			return generated.SubmitWorkspaceJob400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.SubmitWorkspaceJob202JSONResponse(mapJobItem(item)), nil
}

// RunWorkspaceCi handles POST /api/v1/workspaces/{slug}/ci.
func (s *Server) RunWorkspaceCi(ctx context.Context, req generated.RunWorkspaceCiRequestObject) (generated.RunWorkspaceCiResponseObject, error) {
	opts := app.CIOptions{}
	if req.Body != nil {
		if req.Body.Domains != nil {
			for _, d := range *req.Body.Domains {
				opts.Domains = append(opts.Domains, string(d))
			}
		}
		opts.FailOnWarnings = derefBool(req.Body.FailOnWarnings)
		opts.CheckProvenance = req.Body.CheckProvenance
		opts.CheckCrossDomain = req.Body.CheckCrossDomain
	}
	report, err := s.app.RunWorkspaceCI(requestContext(ctx), req.Slug, opts)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.RunWorkspaceCi404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.RunWorkspaceCi400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	findings := make([]generated.CiFinding, 0, len(report.Findings))
	for _, f := range report.Findings {
		findings = append(findings, generated.CiFinding{
			RuleID:   f.RuleID,
			Severity: generated.CiFindingSeverity(f.Severity),
			Domain:   f.Domain,
			TargetID: ptrString(f.TargetID),
			Path:     ptrString(f.Path),
			Message:  f.Message,
		})
	}
	return generated.RunWorkspaceCi200JSONResponse(generated.WorkspaceCiReport{
		WorkspaceSlug: report.WorkspaceSlug,
		Passed:        report.Passed,
		ErrorCount:    report.ErrorCount,
		WarningCount:  report.WarningCount,
		AssetsChecked: report.AssetsChecked,
		Findings:      findings,
		DurationMs:    report.DurationMs,
		CheckedAt:     report.CheckedAt,
	}), nil
}

// GetWorkspaceGraph handles GET /api/v1/workspaces/{slug}/graph.
func (s *Server) GetWorkspaceGraph(ctx context.Context, req generated.GetWorkspaceGraphRequestObject) (generated.GetWorkspaceGraphResponseObject, error) {
	rep, err := s.app.GetWorkspaceGraph(requestContext(ctx), req.Slug)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.GetWorkspaceGraph404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	return generated.GetWorkspaceGraph200JSONResponse(mapGraphReport(rep)), nil
}

// RunWorkspaceGc handles POST /api/v1/workspaces/{slug}/gc.
func (s *Server) RunWorkspaceGc(ctx context.Context, req generated.RunWorkspaceGcRequestObject) (generated.RunWorkspaceGcResponseObject, error) {
	opts := app.GCOptions{DryRun: true}
	if req.Body != nil {
		if req.Body.DryRun != nil {
			opts.DryRun = *req.Body.DryRun
		}
		opts.PreviewStoreURI = derefString(req.Body.PreviewStore)
	}
	if err := validateHTTPStoreURI(opts.PreviewStoreURI); err != nil {
		return generated.RunWorkspaceGc400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
	}
	res, err := s.app.RunWorkspaceGC(requestContext(ctx), req.Slug, opts)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.RunWorkspaceGc404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		if isBadRequest(err) {
			return generated.RunWorkspaceGc400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.RunWorkspaceGc200JSONResponse(generated.WorkspaceGcResult{
		WorkspaceSlug:   res.WorkspaceSlug,
		StoreURI:        res.StoreURI,
		DryRun:          res.DryRun,
		TotalBlobs:      res.TotalBlobs,
		ReferencedBlobs: res.ReferencedBlobs,
		OrphanBlobs:     res.OrphanBlobs,
		ReclaimedBytes:  res.ReclaimedBytes,
		DeletedBlobs:    res.DeletedBlobs,
		OrphanFiles:     res.OrphanFiles,
	}), nil
}

func mapJobItem(j jobs.Job) generated.JobItem {
	logs := j.Logs
	if logs == nil {
		logs = []string{}
	}
	item := generated.JobItem{
		ID:            j.ID,
		WorkspaceSlug: j.WorkspaceSlug,
		Kind:          generated.JobItemKind(j.Kind),
		TargetID:      ptrString(j.TargetID),
		Status:        generated.JobItemStatus(j.Status),
		ProgressPct:   j.ProgressPct,
		Message:       ptrString(j.Message),
		Error:         ptrString(j.Error),
		Logs:          logs,
		CreatedAt:     j.CreatedAt,
		StartedAt:     j.StartedAt,
		FinishedAt:    j.FinishedAt,
	}
	if len(j.Params) > 0 {
		scrubbed := scrubJobParamsMap(j.Params)
		item.Params = &scrubbed
	}
	if j.Result != nil {
		res := j.Result
		item.Result = &res
	}
	return item
}

func scrubJobParamsMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		if isSensitiveJobParamKey(k) {
			out[k] = "[REDACTED]"
			continue
		}
		out[k] = scrubJobParamValue(v)
	}
	return out
}

func scrubJobParamValue(v any) any {
	switch typed := v.(type) {
	case map[string]any:
		return scrubJobParamsMap(typed)
	case []any:
		cp := make([]any, len(typed))
		for i, item := range typed {
			cp[i] = scrubJobParamValue(item)
		}
		return cp
	default:
		return v
	}
}

func isSensitiveJobParamKey(key string) bool {
	upper := strings.ToUpper(strings.TrimSpace(key))
	if upper == "" {
		return false
	}
	for _, frag := range []string{
		"TOKEN", "SECRET", "PASSWORD", "PASSWD", "API_KEY", "APIKEY",
		"ACCESS_KEY", "PRIVATE_KEY", "CREDENTIAL", "AUTHORIZATION", "BEARER",
	} {
		if strings.Contains(upper, frag) {
			return true
		}
	}
	return false
}

func mapGraphReport(rep graph.Report) generated.AssetGraphReport {
	nodes := make([]generated.AssetGraphNode, 0, len(rep.Nodes))
	for _, n := range rep.Nodes {
		gn := generated.AssetGraphNode{
			ID:     n.ID,
			Kind:   n.Kind,
			Domain: n.Domain,
			Name:   n.Name,
			Path:   ptrString(n.Path),
			Sha256: ptrString(n.SHA256),
		}
		if len(n.Metadata) > 0 {
			m := n.Metadata
			gn.Metadata = &m
		}
		nodes = append(nodes, gn)
	}
	edges := make([]generated.AssetGraphEdge, 0, len(rep.Edges))
	for _, e := range rep.Edges {
		ge := generated.AssetGraphEdge{
			From:     e.From,
			To:       e.To,
			Relation: e.Relation,
			Reason:   ptrString(e.Reason),
		}
		if e.Broken {
			b := true
			ge.Broken = &b
		}
		if e.Stale {
			st := true
			ge.Stale = &st
		}
		edges = append(edges, ge)
	}
	mapIssues := func(src []graph.Issue) []generated.AssetGraphIssue {
		out := make([]generated.AssetGraphIssue, 0, len(src))
		for _, is := range src {
			out = append(out, generated.AssetGraphIssue{
				Code:     is.Code,
				Severity: is.Severity,
				Domain:   is.Domain,
				SourceID: ptrString(is.SourceID),
				TargetID: ptrString(is.TargetID),
				Path:     ptrString(is.Path),
				Message:  is.Message,
			})
		}
		return out
	}
	return generated.AssetGraphReport{
		WorkspaceSlug: rep.WorkspaceSlug,
		Nodes:         nodes,
		Edges:         edges,
		BrokenRefs:    mapIssues(rep.BrokenRefs),
		StaleExports:  mapIssues(rep.StaleExports),
		OrphanFiles:   rep.OrphanFiles,
		Stats: generated.AssetGraphStats{
			NodeCount:   rep.Stats.NodeCount,
			EdgeCount:   rep.Stats.EdgeCount,
			BrokenCount: rep.Stats.BrokenCount,
			StaleCount:  rep.Stats.StaleCount,
			OrphanCount: rep.Stats.OrphanCount,
		},
	}
}
