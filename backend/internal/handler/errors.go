// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/GeWuYou/GForge/internal/api/generated"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// WriteAPIError maps domain, context, filesystem, and SQLite errors to canonical JSON
// ErrorResponse envelopes without ever leaking raw internal errors on HTTP 500.
func WriteAPIError(c *gin.Context, err error) {
	if err == nil {
		return
	}
	if errors.Is(err, context.Canceled) {
		c.Abort()
		return
	}
	if errors.Is(err, context.DeadlineExceeded) {
		c.JSON(http.StatusGatewayTimeout, generated.ErrorResponse{
			Code:    "timeout",
			Message: "request timed out",
		})
		return
	}
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		c.JSON(http.StatusRequestEntityTooLarge, generated.ErrorResponse{
			Code:    "payload_too_large",
			Message: "request body exceeds maximum allowed size",
		})
		return
	}
	if isBadRequest(err) {
		c.JSON(http.StatusBadRequest, errorResponseFromErr(err))
		return
	}
	if errors.Is(err, domain.ErrNotFound) || errors.Is(err, os.ErrNotExist) || errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusNotFound, notFoundResponseFromErr(err))
		return
	}
	if errors.Is(err, domain.ErrPreconditionFailed) {
		resp := errorResponseFromErr(err)
		if resp.Code == "internal_error" {
			resp.Code = "precondition_failed"
		}
		c.JSON(http.StatusPreconditionFailed, resp)
		return
	}
	if errors.Is(err, domain.ErrConflict) {
		resp := errorResponseFromErr(err)
		if resp.Code == "internal_error" {
			resp.Code = "conflict"
		}
		c.JSON(http.StatusConflict, resp)
		return
	}
	if isSQLiteBusyError(err) {
		c.JSON(http.StatusServiceUnavailable, generated.ErrorResponse{
			Code:    "service_busy",
			Message: "storage is temporarily busy; retry shortly",
		})
		return
	}

	method, reqPath := "", ""
	if c.Request != nil {
		method = c.Request.Method
		if c.Request.URL != nil {
			reqPath = c.Request.URL.Path
		}
	}
	slog.Error("internal api error", "method", method, "path", reqPath, "error", err.Error())
	c.JSON(http.StatusInternalServerError, generated.ErrorResponse{
		Code:    "internal_error",
		Message: "internal server error",
	})
}

// WriteRequestBindError emits canonical JSON error envelopes for OpenAPI request/query/path binding errors.
func WriteRequestBindError(c *gin.Context, err error, statusCode int) {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		c.JSON(http.StatusRequestEntityTooLarge, generated.ErrorResponse{
			Code:    "payload_too_large",
			Message: "request body exceeds maximum allowed size",
		})
		return
	}
	if statusCode >= http.StatusInternalServerError {
		WriteAPIError(c, err)
		return
	}
	if statusCode < http.StatusBadRequest {
		statusCode = http.StatusBadRequest
	}
	msg := "invalid request parameters"
	if err != nil && strings.TrimSpace(err.Error()) != "" {
		msg = err.Error()
	}
	c.JSON(statusCode, generated.ErrorResponse{
		Code:    "invalid_input",
		Message: msg,
	})
}

func badReq(err error) generated.BadRequestJSONResponse {
	return generated.BadRequestJSONResponse(errorResponseFromErr(err))
}

func notFound(err error) generated.NotFoundJSONResponse {
	return generated.NotFoundJSONResponse(notFoundResponseFromErr(err))
}

func conflictResp(err error) generated.ConflictJSONResponse {
	resp := errorResponseFromErr(err)
	if resp.Code == "internal_error" {
		resp.Code = "conflict"
	}
	return generated.ConflictJSONResponse(resp)
}

func preconditionFailedResp(err error) generated.PreconditionFailedJSONResponse {
	resp := errorResponseFromErr(err)
	if resp.Code == "internal_error" {
		resp.Code = "precondition_failed"
	}
	return generated.PreconditionFailedJSONResponse(resp)
}

func isBadRequest(err error) bool {
	return errors.Is(err, domain.ErrInvalidInput) ||
		errors.Is(err, domain.ErrSchemaValidation) ||
		errors.Is(err, domain.ErrPathEscape)
}

func isSQLiteBusyError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "SQLITE_BUSY") || strings.Contains(msg, "database is locked")
}

func notFoundResponseFromErr(err error) generated.ErrorResponse {
	var appErr *domain.AppError
	if errors.As(err, &appErr) {
		return errorResponseFromErr(err)
	}
	if errors.Is(err, domain.ErrNotFound) {
		return generated.ErrorResponse{
			Code:    "not_found",
			Message: err.Error(),
		}
	}
	return generated.ErrorResponse{
		Code:    "not_found",
		Message: "resource not found",
	}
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
	case errors.Is(err, domain.ErrConflict):
		resp.Code = "conflict"
	case errors.Is(err, domain.ErrPreconditionFailed):
		resp.Code = "precondition_failed"
	}
	return resp
}

// validateHTTPStoreURI enforces an allowlist of safe review/preview store URIs accepted over HTTP.
// Arbitrary http(s)://, file://, dir://, and host-absolute or traversal paths are rejected.
func validateHTTPStoreURI(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	lower := strings.ToLower(trimmed)
	switch {
	case trimmed == "cas://local" || trimmed == "local://project" || trimmed == "sqlite://" || trimmed == "sqlite://local":
		return nil
	case strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://"):
		return domain.InvalidInputError("remote http(s) store URIs are not permitted over HTTP", nil)
	case strings.HasPrefix(lower, "file://") || strings.HasPrefix(lower, "dir://"):
		return domain.InvalidInputError("host filesystem store URIs are not permitted over HTTP", nil)
	case strings.HasPrefix(trimmed, "repo://"):
		rel := strings.TrimSpace(strings.TrimPrefix(trimmed, "repo://"))
		if rel == "" {
			return nil
		}
		if strings.ContainsRune(rel, '\x00') || strings.ContainsRune(rel, '\\') || filepath.IsAbs(rel) || strings.HasPrefix(rel, "/") {
			return domain.PathEscapeError(trimmed)
		}
		if len(rel) >= 2 && rel[1] == ':' {
			return domain.PathEscapeError(trimmed)
		}
		cleaned := path.Clean(rel)
		if cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.Contains("/"+rel+"/", "/../") {
			return domain.PathEscapeError(trimmed)
		}
		return nil
	default:
		return domain.InvalidInputError("unsupported store URI over HTTP: "+trimmed, nil)
	}
}

// jailHTTPWorkspacePath verifies that a path supplied over HTTP stays strictly inside wsRoot.
func jailHTTPWorkspacePath(wsRoot, rawPath string) (string, error) {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return "", domain.InvalidInputError("workspace file path is required", nil)
	}
	return workspace.ResolveSafePath(wsRoot, trimmed)
}

func (s *Server) jailOptionalWorkspacePaths(ctx context.Context, slug string, ptrs ...*string) error {
	anySet := false
	for _, p := range ptrs {
		if p != nil && strings.TrimSpace(*p) != "" {
			anySet = true
			break
		}
	}
	if !anySet {
		return nil
	}
	ws, err := s.app.ResolveWorkspaceBySlug(ctx, slug)
	if err != nil {
		return err
	}
	for _, p := range ptrs {
		if p == nil || strings.TrimSpace(*p) == "" {
			continue
		}
		safePath, pErr := jailHTTPWorkspacePath(ws.Path, *p)
		if pErr != nil {
			return pErr
		}
		*p = safePath
	}
	return nil
}

func setBlobSecurityHeaders(c *gin.Context, _ string) {
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cross-Origin-Resource-Policy", "same-origin")
	c.Header("Content-Security-Policy", "sandbox")
}
