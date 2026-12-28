// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package handler implements the oapi-codegen StrictServerInterface over internal/app.
package handler

import (
	"context"
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/GeWuYou/GForge/internal/api/generated"
	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/realtime"
)

// Server implements generated.StrictServerInterface backed by app.App and realtime.Broker.
type Server struct {
	app    *app.App
	broker *realtime.Broker
}

var _ generated.StrictServerInterface = (*Server)(nil)

// New constructs a new strict OpenAPI handler.
func New(application *app.App, broker *realtime.Broker) *Server {
	return &Server{app: application, broker: broker}
}

// requestContext unwraps *gin.Context to its underlying request context so pooled Gin contexts
// never race with database/sql cancellation goroutines.
func requestContext(ctx context.Context) context.Context {
	if gc, ok := ctx.(*gin.Context); ok && gc.Request != nil {
		return gc.Request.Context()
	}
	return ctx
}

// GetHealth handles GET /api/v1/health.
func (s *Server) GetHealth(_ context.Context, _ generated.GetHealthRequestObject) (generated.GetHealthResponseObject, error) {
	build := s.app.Build()
	var commit *string
	if strings.TrimSpace(build.GitCommit) != "" {
		c := build.GitCommit
		commit = &c
	}
	return generated.GetHealth200JSONResponse(generated.HealthResponse{
		Status:    "ok",
		Version:   build.Version,
		GitCommit: commit,
		StartedAt: build.StartedAt,
	}), nil
}

// GetEventStream handles GET /api/v1/stream.
func (s *Server) GetEventStream(ctx context.Context, _ generated.GetEventStreamRequestObject) (generated.GetEventStreamResponseObject, error) {
	return &sseStreamResponse{
		ctx:    requestContext(ctx),
		broker: s.broker,
	}, nil
}

// GetDoctorReport handles GET /api/v1/doctor.
func (s *Server) GetDoctorReport(ctx context.Context, req generated.GetDoctorReportRequestObject) (generated.GetDoctorReportResponseObject, error) {
	ws := derefString(req.Params.Workspace)
	report := s.app.Doctor(requestContext(ctx), ws)
	return generated.GetDoctorReport200JSONResponse(mapDoctorReport(report)), nil
}

// ListPlugins handles GET /api/v1/plugins.
func (s *Server) ListPlugins(ctx context.Context, req generated.ListPluginsRequestObject) (generated.ListPluginsResponseObject, error) {
	ws := derefString(req.Params.Workspace)
	plugins := s.app.ListPlugins(requestContext(ctx), ws)
	return generated.ListPlugins200JSONResponse(generated.PluginListResponse{
		Plugins: mapPlugins(plugins),
	}), nil
}

// ListWorkspaces handles GET /api/v1/workspaces.
func (s *Server) ListWorkspaces(ctx context.Context, _ generated.ListWorkspacesRequestObject) (generated.ListWorkspacesResponseObject, error) {
	items, err := s.app.ListWorkspaces(requestContext(ctx))
	if err != nil {
		return nil, err
	}
	out := make([]generated.WorkspaceSummary, 0, len(items))
	for _, it := range items {
		out = append(out, mapWorkspaceSummary(it))
	}
	return generated.ListWorkspaces200JSONResponse(generated.WorkspaceListResponse{Workspaces: out}), nil
}

// RegisterWorkspace handles POST /api/v1/workspaces.
func (s *Server) RegisterWorkspace(ctx context.Context, req generated.RegisterWorkspaceRequestObject) (generated.RegisterWorkspaceResponseObject, error) {
	if req.Body == nil {
		return generated.RegisterWorkspace400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("request body is required", nil))}, nil
	}
	var engine string
	if req.Body.Engine != nil {
		engine = string(*req.Body.Engine)
	}
	summary, err := s.app.RegisterWorkspace(requestContext(ctx), app.RegisterWorkspaceInput{
		Path:          req.Body.Path,
		Slug:          derefString(req.Body.Slug),
		Name:          derefString(req.Body.Name),
		Engine:        engine,
		InitIfMissing: derefBool(req.Body.InitIfMissing),
	})
	if err != nil {
		if isBadRequest(err) {
			return generated.RegisterWorkspace400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.RegisterWorkspace200JSONResponse(mapWorkspaceSummary(summary)), nil
}

// GetWorkspace handles GET /api/v1/workspaces/{slug}.
func (s *Server) GetWorkspace(ctx context.Context, req generated.GetWorkspaceRequestObject) (generated.GetWorkspaceResponseObject, error) {
	summary, err := s.app.GetWorkspace(requestContext(ctx), req.Slug)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.GetWorkspace404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	return generated.GetWorkspace200JSONResponse(mapWorkspaceSummary(summary)), nil
}

// DeleteWorkspace handles DELETE /api/v1/workspaces/{slug}.
func (s *Server) DeleteWorkspace(ctx context.Context, req generated.DeleteWorkspaceRequestObject) (generated.DeleteWorkspaceResponseObject, error) {
	if err := s.app.DeleteWorkspace(requestContext(ctx), req.Slug); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return generated.DeleteWorkspace404JSONResponse{NotFoundJSONResponse: notFound(err)}, nil
		}
		return nil, err
	}
	return generated.DeleteWorkspace200JSONResponse(generated.DeleteResponse{Deleted: true}), nil
}

// ListDeliveries handles GET /api/v1/deliveries.
func (s *Server) ListDeliveries(ctx context.Context, req generated.ListDeliveriesRequestObject) (generated.ListDeliveriesResponseObject, error) {
	limit := 50
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	items, err := s.app.ListDeliveries(requestContext(ctx), derefString(req.Params.Workspace), limit)
	if err != nil {
		return nil, err
	}
	out := make([]generated.DeliveryItem, 0, len(items))
	for _, it := range items {
		out = append(out, mapDeliveryItem(it))
	}
	return generated.ListDeliveries200JSONResponse(generated.DeliveryListResponse{Deliveries: out}), nil
}

// CreateDelivery handles POST /api/v1/deliveries.
func (s *Server) CreateDelivery(ctx context.Context, req generated.CreateDeliveryRequestObject) (generated.CreateDeliveryResponseObject, error) {
	if req.Body == nil {
		return generated.CreateDelivery400JSONResponse{BadRequestJSONResponse: badReq(domain.InvalidInputError("request body is required", nil))}, nil
	}
	var artifacts []string
	if req.Body.ArtifactPaths != nil {
		artifacts = *req.Body.ArtifactPaths
	}
	item, err := s.app.CreateDelivery(requestContext(ctx), app.CreateDeliveryInput{
		WorkspaceSlug: derefString(req.Body.WorkspaceSlug),
		WorkspacePath: derefString(req.Body.WorkspacePath),
		Domain:        string(req.Body.Domain),
		TargetID:      req.Body.TargetID,
		Title:         derefString(req.Body.Title),
		Summary:       derefString(req.Body.Summary),
		ArtifactPaths: artifacts,
	})
	if err != nil {
		if isBadRequest(err) || errors.Is(err, domain.ErrNotFound) {
			return generated.CreateDelivery400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
		}
		return nil, err
	}
	return generated.CreateDelivery200JSONResponse(mapDeliveryItem(item)), nil
}

// GetDaemonStatus handles GET /api/v1/daemon/status.
func (s *Server) GetDaemonStatus(ctx context.Context, _ generated.GetDaemonStatusRequestObject) (generated.GetDaemonStatusResponseObject, error) {
	st := s.app.DaemonStatus(requestContext(ctx))
	watched := st.WatchedWorkspaces
	if watched == nil {
		watched = []string{}
	}
	resp := generated.DaemonStatusResponse{
		Running:           st.Running,
		Version:           st.Version,
		GitCommit:         ptrString(st.GitCommit),
		StartedAt:         st.StartedAt,
		WatchedWorkspaces: watched,
	}
	if st.ManagedBy != "" {
		mb := generated.DaemonStatusResponseManagedBy(st.ManagedBy)
		resp.ManagedBy = &mb
	}
	if st.PID > 0 {
		pid := st.PID
		resp.Pid = &pid
	}
	if st.URL != "" {
		u := st.URL
		resp.URL = &u
	}
	if st.DataDir != "" {
		d := st.DataDir
		resp.DataDir = &d
	}
	if st.StateDir != "" {
		d := st.StateDir
		resp.StateDir = &d
	}
	return generated.GetDaemonStatus200JSONResponse(resp), nil
}

// CheckUpdate handles GET /api/v1/system/update.
func (s *Server) CheckUpdate(ctx context.Context, req generated.CheckUpdateRequestObject) (generated.CheckUpdateResponseObject, error) {
	channel := "stable"
	if req.Params.Channel != nil {
		channel = string(*req.Params.Channel)
	}
	res, err := s.app.CheckUpdate(requestContext(ctx), channel)
	if err != nil {
		return nil, err
	}
	return generated.CheckUpdate200JSONResponse(mapUpdateResult(res)), nil
}

// ApplyUpdate handles POST /api/v1/system/update/apply.
func (s *Server) ApplyUpdate(ctx context.Context, req generated.ApplyUpdateRequestObject) (generated.ApplyUpdateResponseObject, error) {
	in := app.ApplyUpdateInput{Channel: "stable"}
	if req.Body != nil {
		if req.Body.Channel != nil {
			in.Channel = string(*req.Body.Channel)
		}
		in.TargetVersion = derefString(req.Body.TargetVersion)
		in.Force = derefBool(req.Body.Force)
		in.RestartDaemon = derefBool(req.Body.RestartDaemon)
	}
	res, err := s.app.ApplyUpdate(requestContext(ctx), in)
	if err != nil {
		return generated.ApplyUpdate400JSONResponse{BadRequestJSONResponse: badReq(err)}, nil
	}
	return generated.ApplyUpdate200JSONResponse(mapUpdateResult(res)), nil
}

func badReq(err error) generated.BadRequestJSONResponse {
	return generated.BadRequestJSONResponse(errorResponseFromErr(err))
}

func notFound(err error) generated.NotFoundJSONResponse {
	return generated.NotFoundJSONResponse(errorResponseFromErr(err))
}

func isBadRequest(err error) bool {
	return errors.Is(err, domain.ErrInvalidInput) ||
		errors.Is(err, domain.ErrSchemaValidation) ||
		errors.Is(err, domain.ErrPathEscape)
}

func errorResponseFromErr(err error) generated.ErrorResponse {
	resp := generated.ErrorResponse{
		Code:    "internal_error",
		Message: err.Error(),
	}
	var appErr *domain.AppError
	if errors.As(err, &appErr) {
		resp.Code = appErr.Code
		resp.Message = appErr.Message
		if appErr.MessageKey != "" {
			k := appErr.MessageKey
			resp.MessageKey = &k
		}
		if len(appErr.MessageParams) > 0 {
			params := appErr.MessageParams
			resp.MessageParams = &params
		}
		return resp
	}
	switch {
	case errors.Is(err, domain.ErrNotFound):
		resp.Code = "not_found"
	case errors.Is(err, domain.ErrInvalidInput):
		resp.Code = "invalid_input"
	case errors.Is(err, domain.ErrSchemaValidation):
		resp.Code = "schema_invalid"
	case errors.Is(err, domain.ErrPathEscape):
		resp.Code = "path_escape"
	}
	return resp
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func derefBool(p *bool) bool {
	if p == nil {
		return false
	}
	return *p
}

func ptrIntValue(v int) *int {
	cp := v
	return &cp
}

func ptrString(s string) *string {
	if s == "" {
		return nil
	}
	v := s
	return &v
}
