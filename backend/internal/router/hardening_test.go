// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/mcpserver"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/router"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func newTestRouter(t *testing.T, optsFn func(*router.Options)) (*app.App, http.Handler, string) {
	t.Helper()
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	broker := realtime.NewBroker()
	t.Cleanup(broker.Close)

	wsDir := filepath.Join(t.TempDir(), "demo-ws")
	if _, err := workspace.InitWorkspace(wsDir, "demo-ws", "Demo WS", "godot4"); err != nil {
		t.Fatalf("init workspace: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "sample.txt"), []byte("hello-blob"), 0o600); err != nil {
		t.Fatalf("write sample: %v", err)
	}

	application := app.New(app.Config{
		Build:    app.BuildInfo{Version: "v0.1.0-test"},
		Paths:    daemon.ResolvePaths(t.TempDir(), t.TempDir()),
		Store:    st,
		Broker:   broker,
		InDaemon: true,
	})
	if _, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path: wsDir,
		Name: "Demo WS",
	}); err != nil {
		t.Fatalf("register workspace: %v", err)
	}

	opts := router.Options{App: application, Broker: broker, MCP: mcpserver.New(application)}
	if optsFn != nil {
		optsFn(&opts)
	}
	return application, router.New(opts), wsDir
}

func TestSecurityOriginPortAndSensitiveGetGuards(t *testing.T) {
	_, engine, _ := newTestRouter(t, nil)

	// Cross-port loopback Origin must be rejected on POST mutations.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4173/api/v1/daemon/notify", bytes.NewBufferString(`{"topics":["palette"]}`))
	req.Header.Set("Origin", "http://127.0.0.1:9999")
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-port loopback POST: got %d, want 403", rec.Code)
	}

	// Exact host + port loopback Origin succeeds.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4173/api/v1/daemon/notify", bytes.NewBufferString(`{"topics":["palette"]}`))
	req.Header.Set("Origin", "http://127.0.0.1:4173")
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("same-port loopback POST: got %d, want 200 (%s)", rec.Code, rec.Body.String())
	}

	// Sensitive GET endpoints reject Sec-Fetch-Site: cross-site.
	for _, path := range []string{
		"/api/v1/doctor",
		"/api/v1/plugins",
		"/api/v1/workspaces/demo-ws/blobs/" + workspace.EncodeRelBlobRef("sample.txt"),
	} {
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4173"+path, nil)
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		engine.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("cross-site GET %s: got %d, want 403", path, rec.Code)
		}
	}

	// Same-origin blob GET succeeds with CORP header and weak/list If-None-Match returns 304.
	blobURL := "http://127.0.0.1:4173/api/v1/workspaces/demo-ws/blobs/" + workspace.EncodeRelBlobRef("sample.txt")
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, blobURL, nil)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("same-origin blob GET: got %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if corp := rec.Header().Get("Cross-Origin-Resource-Policy"); corp != "same-origin" {
		t.Fatalf("CORP header = %q, want same-origin", corp)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); csp != "sandbox" {
		t.Fatalf("CSP header = %q, want sandbox for all blobs", csp)
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatalf("expected non-empty ETag on blob response")
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, blobURL, nil)
	req.Header.Set("If-None-Match", `"other", W/`+etag)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotModified {
		t.Fatalf("weak list If-None-Match: got %d, want 304", rec.Code)
	}
}

func TestSecurityBearerFailClosedAndRemoteOriginAllowlist(t *testing.T) {
	// Empty BearerToken in Bearer mode must fail closed even on 127.0.0.1.
	_, closedEngine, _ := newTestRouter(t, func(opts *router.Options) {
		opts.Security = &router.SecurityPolicy{Mode: router.SecurityModeBearer, BearerToken: ""}
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4173/api/v1/health", nil)
	closedEngine.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("empty bearer token on localhost: got %d, want 401", rec.Code)
	}

	// Remote Bearer mode must not trust http://localhost:* unless explicitly configured.
	_, remoteEngine, _ := newTestRouter(t, func(opts *router.Options) {
		opts.Security = &router.SecurityPolicy{
			Mode:           router.SecurityModeBearer,
			BearerToken:    "secret-token-123",
			AllowedOrigins: []string{"https://studio.example"},
		}
	})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://remote.example:4173/api/v1/daemon/notify", bytes.NewBufferString(`{"topics":["palette"]}`))
	req.Header.Set("Authorization", "Bearer secret-token-123")
	req.Header.Set("Origin", "http://localhost:5173")
	remoteEngine.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("remote bearer with unconfigured localhost Origin: got %d, want 403", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://remote.example:4173/api/v1/daemon/notify", bytes.NewBufferString(`{"topics":["palette"]}`))
	req.Header.Set("Authorization", "Bearer secret-token-123")
	req.Header.Set("Origin", "https://studio.example")
	remoteEngine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("remote bearer with allowed Origin: got %d, want 200", rec.Code)
	}
}

func TestMCPEndpointHardeningAndLimits(t *testing.T) {
	var shutdownCalled atomic.Bool
	_, engine, wsDir := newTestRouter(t, func(opts *router.Options) {
		opts.RequestShutdown = func() { shutdownCalled.Store(true) }
	})

	// Non-JSON Content-Type -> 415.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4173/mcp", bytes.NewBufferString(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req.Header.Set("Content-Type", "text/plain")
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("POST /mcp text/plain: got %d, want 415", rec.Code)
	}

	// Oversized POST /mcp (>4 MiB) -> 413 instead of silent truncation.
	bigBody := strings.Repeat("a", (4<<20)+1024)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4173/mcp", strings.NewReader(bigBody))
	req.Header.Set("Content-Type", "application/json")
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized POST /mcp: got %d, want 413 (%s)", rec.Code, rec.Body.String())
	}

	// Tool outside default 6-tool facade is rejected.
	callBody := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"gf_apply_update","arguments":{}}}`
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4173/mcp", strings.NewReader(callBody))
	req.Header.Set("Content-Type", "application/json")
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("MCP tool call HTTP status: got %d, want 200", rec.Code)
	}
	var rpcResp struct {
		Error *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
		Result *struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rpcResp); err != nil {
		t.Fatalf("unmarshal MCP response: %v", err)
	}
	if rpcResp.Error == nil && (rpcResp.Result == nil || !rpcResp.Result.IsError) {
		t.Fatalf("expected error for disabled tool gf_apply_update, got %s", rec.Body.String())
	}

	// Strict slug lookup on POST /mcp rejects raw unregistered filesystem path.
	unregDir := t.TempDir()
	callUnreg, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      3,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "gf_workspace",
			"arguments": map[string]any{"action": "context", "workspace": unregDir},
		},
	})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4173/mcp", bytes.NewReader(callUnreg))
	req.Header.Set("Content-Type", "application/json")
	engine.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), `"isError":true`) && !strings.Contains(rec.Body.String(), `"error"`) {
		t.Fatalf("expected error for unregistered raw path via /mcp, got %s", rec.Body.String())
	}

	// POST /api/v1/workspaces rejects root/home paths.
	homeDir, _ := os.UserHomeDir()
	for _, bad := range []string{"/", homeDir} {
		if bad == "" {
			continue
		}
		payload, _ := json.Marshal(map[string]any{"path": bad})
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4173/api/v1/workspaces", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		engine.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("register forbidden workspace %q: got %d, want 400 (%s)", bad, rec.Code, rec.Body.String())
		}
	}

	// POST /api/v1/deliveries rejects unregistered workspacePath and never creates gforge.toml.
	delivDir := filepath.Join(t.TempDir(), "unregistered-deliv")
	_ = os.MkdirAll(delivDir, 0o755)
	delivPayload, _ := json.Marshal(map[string]any{
		"workspacePath": delivDir,
		"domain":        "palette",
		"targetId":      "p1",
		"title":         "Attempt",
	})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4173/api/v1/deliveries", bytes.NewReader(delivPayload))
	req.Header.Set("Content-Type", "application/json")
	engine.ServeHTTP(rec, req)
	if rec.Code == http.StatusOK || rec.Code == http.StatusCreated {
		t.Fatalf("expected delivery to unregistered workspacePath to fail, got %d (%s)", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(delivDir, workspace.ConfigFileName)); !os.IsNotExist(err) {
		t.Fatalf("POST /api/v1/deliveries must not implicitly create gforge.toml in %s", delivDir)
	}
	_ = wsDir

	// POST /api/v1/daemon/shutdown rejects non-loopback remote addresses.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4173/api/v1/daemon/shutdown", nil)
	req.RemoteAddr = "203.0.113.5:5555"
	req.Header.Set(daemon.HeaderClient, daemon.HeaderClientCLI)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || shutdownCalled.Load() {
		t.Fatalf("expected non-loopback daemon shutdown to be rejected with 403, got code=%d called=%v", rec.Code, shutdownCalled.Load())
	}

	// POST /api/v1/daemon/shutdown from loopback triggers graceful shutdown callback.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4173/api/v1/daemon/shutdown", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	req.Header.Set(daemon.HeaderClient, daemon.HeaderClientCLI)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !shutdownCalled.Load() {
		t.Fatalf("daemon shutdown: code=%d called=%v", rec.Code, shutdownCalled.Load())
	}
}
