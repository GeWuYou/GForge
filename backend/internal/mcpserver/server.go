// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package mcpserver implements the zero-dependency JSON-RPC 2.0 Model Context Protocol server
// shared by gforge mcp (stdio) and gforge studio (Streamable HTTP /mcp).
package mcpserver

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/plugin"
)

// Supported MCP protocol versions negotiated during initialize.
const (
	defaultProtocolVersion = "2024-11-05"
	LatestProtocolVersion  = "2025-06-18"
	pluginCacheTTL         = 30 * time.Second
	inlineTextJSONMaxBytes = 64 << 10
)

// Options configures which MCP tools are advertised in tools/list.
type Options struct {
	Profiles []string
	AllTools bool
}

// IsSupportedProtocolVersion reports whether v is a supported MCP protocol revision.
func IsSupportedProtocolVersion(v string) bool {
	switch strings.TrimSpace(v) {
	case "2025-06-18", "2025-03-26", "2024-11-05":
		return true
	default:
		return false
	}
}

// Server serves GForge MCP tools over stdio or Streamable HTTP.
type Server struct {
	app           *app.App
	version       string
	opts          Options
	pluginCacheMu sync.Mutex
	pluginCacheAt time.Time
	pluginCache   []plugin.Info
}

// New constructs a new MCP server backed by app.App using the default 6-tool Core Facade.
func New(application *app.App) *Server {
	return NewWithOptions(application, Options{})
}

// NewWithOptions constructs an MCP server with explicit tool profile / catalog options.
func NewWithOptions(application *app.App, opts Options) *Server {
	version := "dev"
	if application != nil && strings.TrimSpace(application.Build().Version) != "" {
		version = application.Build().Version
	}
	return &Server{app: application, version: version, opts: opts}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolAnnotations struct {
	ReadOnlyHint    *bool `json:"readOnlyHint,omitempty"`
	DestructiveHint *bool `json:"destructiveHint,omitempty"`
	IdempotentHint  *bool `json:"idempotentHint,omitempty"`
	OpenWorldHint   *bool `json:"openWorldHint,omitempty"`
}

type toolDefinition struct {
	Name         string           `json:"name"`
	Description  string           `json:"description"`
	InputSchema  map[string]any   `json:"inputSchema"`
	OutputSchema map[string]any   `json:"outputSchema,omitempty"`
	Annotations  *toolAnnotations `json:"annotations,omitempty"`
}

type toolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
}

type toolCallResult struct {
	Content           []toolContent `json:"content"`
	StructuredContent any           `json:"structuredContent,omitempty"`
	IsError           bool          `json:"isError,omitempty"`
}

type toolContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// HandleMessage parses and dispatches one JSON-RPC 2.0 message, shared by stdio and HTTP transports.
func (s *Server) HandleMessage(ctx context.Context, raw []byte) ([]byte, bool, string, string, bool) {
	var req rpcRequest
	if err := json.Unmarshal(bytes.TrimSpace(raw), &req); err != nil {
		b, _ := marshalNoEscape(rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32700, Message: "parse error: " + err.Error()},
		})
		return b, false, "", "", true
	}
	resp, negotiated := s.handleRequest(ctx, req)
	if resp == nil {
		return nil, true, req.Method, negotiated, false
	}
	b, _ := marshalNoEscape(resp)
	return b, false, req.Method, negotiated, false
}

// Serve runs the newline-delimited JSON-RPC loop over stdio until EOF or context cancellation.
func (s *Server) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)

	for scanner.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		respJSON, isNotif, _, _, _ := s.HandleMessage(ctx, []byte(line))
		if isNotif || len(respJSON) == 0 {
			continue
		}
		if _, err := w.Write(append(respJSON, '\n')); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func (s *Server) handleRequest(ctx context.Context, req rpcRequest) (*rpcResponse, string) {
	switch req.Method {
	case "notifications/initialized", "notifications/cancelled":
		return nil, ""
	case "ping":
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}, ""
	case "initialize":
		negotiated := negotiateProtocolVersion(req.Params)
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": negotiated,
				"capabilities": map[string]any{
					"tools":     map[string]any{"listChanged": false},
					"resources": map[string]any{"subscribe": false, "listChanged": false},
					"prompts":   map[string]any{"listChanged": false},
				},
				"serverInfo": map[string]any{
					"name":    "gforge",
					"version": s.version,
				},
			},
		}, negotiated
	case "tools/list":
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"tools": s.allTools(ctx)},
		}, ""
	case "tools/call":
		var params toolCallParams
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return &rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "invalid tool call params: " + err.Error()},
			}, ""
		}
		res := s.dispatchTool(ctx, params.Name, params.Arguments)
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: res}, ""
	case "resources/list":
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: s.handleResourcesList(ctx)}, ""
	case "resources/templates/list":
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: s.handleResourceTemplatesList()}, ""
	case "resources/read":
		res, rpcErr := s.handleResourcesRead(ctx, req.Params)
		if rpcErr != nil {
			return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: rpcErr}, ""
		}
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: res}, ""
	case "prompts/list":
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: s.handlePromptsList()}, ""
	case "prompts/get":
		res, rpcErr := s.handlePromptsGet(req.Params)
		if rpcErr != nil {
			return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: rpcErr}, ""
		}
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: res}, ""
	default:
		if len(req.ID) == 0 {
			return nil, ""
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: fmt.Sprintf("method not found: %s", req.Method)},
		}, ""
	}
}

func negotiateProtocolVersion(rawParams json.RawMessage) string {
	var params struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if len(rawParams) > 0 {
		_ = json.Unmarshal(rawParams, &params)
	}
	requested := strings.TrimSpace(params.ProtocolVersion)
	if requested == "" {
		return defaultProtocolVersion
	}
	if IsSupportedProtocolVersion(requested) {
		return requested
	}
	return LatestProtocolVersion
}

func marshalNoEscape(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func okResult(payload any) toolCallResult {
	clean := sanitizePayload(payload)
	encoded, _ := marshalNoEscape(clean)
	text := string(encoded)
	if len(encoded) > inlineTextJSONMaxBytes {
		text = fmt.Sprintf(`{"truncated":true,"byteSize":%d,"note":"Full payload returned in structuredContent."}`, len(encoded))
	}
	return toolCallResult{
		Content:           []toolContent{{Type: "text", Text: text}},
		StructuredContent: clean,
	}
}

func sanitizePayload(payload any) any {
	raw, err := marshalNoEscape(payload)
	if err != nil {
		return payload
	}
	if !bytes.Contains(raw, []byte(";base64,")) {
		return payload
	}
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return payload
	}
	return stripInlineBase64(generic)
}

func stripInlineBase64(v any) any {
	switch x := v.(type) {
	case string:
		if strings.HasPrefix(x, "data:") && strings.Contains(x, ";base64,") {
			return "[omitted-inline-base64; fetch via previewUrl]"
		}
		return x
	case map[string]any:
		for k, val := range x {
			x[k] = stripInlineBase64(val)
		}
		return x
	case []any:
		for i, val := range x {
			x[i] = stripInlineBase64(val)
		}
		return x
	default:
		return v
	}
}

type structuredErrorPayload struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	HTTPStatus int    `json:"httpStatus"`
}

func errResult(err error) toolCallResult {
	msg := "unknown error"
	if err != nil {
		msg = err.Error()
	}
	return toolCallResult{
		Content:           []toolContent{{Type: "text", Text: msg}},
		StructuredContent: classifyMCPError(err),
		IsError:           true,
	}
}

func classifyMCPError(err error) structuredErrorPayload {
	if err == nil {
		return structuredErrorPayload{
			Code:       "internal_error",
			Message:    "unknown error",
			HTTPStatus: http.StatusInternalServerError,
		}
	}
	errCode := ""
	msg := err.Error()
	var appErr *domain.AppError
	if errors.As(err, &appErr) {
		errCode = strings.TrimSpace(appErr.Code)
		if strings.TrimSpace(appErr.Message) != "" && !errors.Is(err, domain.ErrSchemaValidation) {
			msg = appErr.Message
		}
	}

	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError

	switch {
	case errCode == "unauthorized":
		return structuredErrorPayload{Code: errCode, Message: msg, HTTPStatus: http.StatusUnauthorized}
	case errCode == "forbidden" || errCode == "forbidden_origin" || errCode == "forbidden_host":
		return structuredErrorPayload{Code: errCode, Message: msg, HTTPStatus: http.StatusForbidden}
	case errors.Is(err, domain.ErrPathEscape):
		return structuredErrorPayload{Code: fallbackCode(errCode, "path_escape"), Message: msg, HTTPStatus: http.StatusBadRequest}
	case errors.Is(err, domain.ErrSchemaValidation):
		return structuredErrorPayload{Code: fallbackCode(errCode, "schema_invalid"), Message: msg, HTTPStatus: http.StatusBadRequest}
	case errors.Is(err, domain.ErrInvalidInput) || errors.As(err, &syntaxErr) || errors.As(err, &typeErr):
		return structuredErrorPayload{Code: fallbackCode(errCode, "invalid_input"), Message: msg, HTTPStatus: http.StatusBadRequest}
	case errors.Is(err, domain.ErrNotFound) || errors.Is(err, os.ErrNotExist) || errors.Is(err, sql.ErrNoRows):
		return structuredErrorPayload{Code: fallbackCode(errCode, "not_found"), Message: msg, HTTPStatus: http.StatusNotFound}
	case errors.Is(err, domain.ErrConflict):
		return structuredErrorPayload{Code: fallbackCode(errCode, "conflict"), Message: msg, HTTPStatus: http.StatusConflict}
	case errors.Is(err, domain.ErrPreconditionFailed):
		return structuredErrorPayload{Code: fallbackCode(errCode, "precondition_failed"), Message: msg, HTTPStatus: http.StatusPreconditionFailed}
	case errors.Is(err, context.DeadlineExceeded):
		return structuredErrorPayload{Code: fallbackCode(errCode, "timeout"), Message: msg, HTTPStatus: http.StatusGatewayTimeout}
	case errors.Is(err, domain.ErrNotImplemented):
		return structuredErrorPayload{Code: fallbackCode(errCode, "not_implemented"), Message: msg, HTTPStatus: http.StatusNotImplemented}
	default:
		return structuredErrorPayload{
			Code:       fallbackCode(errCode, "internal_error"),
			Message:    msg,
			HTTPStatus: http.StatusInternalServerError,
		}
	}
}

func fallbackCode(code, def string) string {
	if strings.TrimSpace(code) != "" {
		return code
	}
	return def
}

func boolPtr(v bool) *bool { return &v }
