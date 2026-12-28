// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/handler"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/router"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func setupHardeningTestServer(t *testing.T, policy *router.SecurityPolicy, maxSubs int) (*gin.Engine, *app.App, string) {
	t.Helper()
	ctx := context.Background()
	dataDir := t.TempDir()
	wsDir := t.TempDir()

	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	broker := realtime.NewBroker(realtime.WithMaxSubscribers(maxSubs))
	t.Cleanup(broker.Close)

	application := app.New(app.Config{
		Build:    app.BuildInfo{Version: "v0.10.0"},
		Paths:    daemon.ResolvePaths(dataDir, dataDir),
		Store:    st,
		Broker:   broker,
		InDaemon: true,
	})
	if _, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path:          wsDir,
		Slug:          "demo",
		Name:          "Demo",
		Engine:        "godot4",
		InitIfMissing: true,
	}); err != nil {
		t.Fatalf("register workspace: %v", err)
	}
	engine := router.New(router.Options{
		App:      application,
		Broker:   broker,
		Security: policy,
	})
	return engine, application, wsDir
}

func TestNoRouteAPIReturnsJSON404AndCustomRecoveryAndBindErrors(t *testing.T) {
	engine, _, _ := setupHardeningTestServer(t, nil, 8)

	// 1. Unknown /api/* returns JSON 404 instead of SPA HTML 200.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4173/api/v1/nonexistent-endpoint", nil)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown /api/ path, got %d: %s", rec.Code, rec.Body.String())
	}
	var env map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || env["code"] != "not_found" {
		t.Fatalf("unexpected 404 envelope: %s", rec.Body.String())
	}

	// 2. OpenAPI query binding error emits canonical {code: "invalid_input", message: ...}, not {msg: ...}.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4173/api/v1/workspaces/demo/reviews?page=not-an-int", nil)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid query int, got %d: %s", rec.Code, rec.Body.String())
	}
	env = nil
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || env["code"] != "invalid_input" || env["msg"] != nil {
		t.Fatalf("expected canonical invalid_input envelope, got %s", rec.Body.String())
	}

	// 3. Panic recovery emits sanitized JSON 500 without leaking panic string.
	engine.GET("/api/v1/test-panic", func(_ *gin.Context) {
		panic("super-secret-internal-panic")
	})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4173/api/v1/test-panic", nil)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 on panic, got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "super-secret-internal-panic") {
		t.Fatalf("panic leaked in 500 body: %s", rec.Body.String())
	}
	env = nil
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || env["code"] != "internal_error" {
		t.Fatalf("unexpected 500 recovery envelope: %s", rec.Body.String())
	}

	// 4. WriteAPIError maps SQLITE_BUSY -> 503, DeadlineExceeded -> 504, unknown -> sanitized 500.
	engine.GET("/api/v1/test-err-busy", func(c *gin.Context) {
		handler.WriteAPIError(c, errors.New("SQLITE_BUSY: database is locked"))
	})
	engine.GET("/api/v1/test-err-timeout", func(c *gin.Context) {
		handler.WriteAPIError(c, context.DeadlineExceeded)
	})
	engine.GET("/api/v1/test-err-internal", func(c *gin.Context) {
		handler.WriteAPIError(c, errors.New("sensitive stack detail /home/secret"))
	})

	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4173/api/v1/test-err-busy", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on SQLITE_BUSY, got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4173/api/v1/test-err-timeout", nil))
	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("expected 504 on DeadlineExceeded, got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4173/api/v1/test-err-internal", nil))
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "sensitive stack detail") {
		t.Fatalf("expected sanitized 500, got code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHTTPStoreURIAllowlistAndWorkspacePathJailAndBlobHeaders(t *testing.T) {
	engine, application, wsDir := setupHardeningTestServer(t, nil, 8)
	outsideFile := filepath.Join(t.TempDir(), "secret.png")
	if err := os.WriteFile(outsideFile, []byte("not-for-http"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. Disallowed store URIs must be rejected with 400 across blobs, reviews, context, and observed.
	badURIs := []string{
		"dir:///tmp",
		"file:///etc/passwd",
		"http://127.0.0.1:9999",
		"https://evil.example",
		"/etc/passwd",
		"repo://../escape",
	}
	for _, uri := range badURIs {
		for _, target := range []string{
			"/api/v1/workspaces/demo/reviews?reviewStore=" + uri,
			"/api/v1/workspaces/demo/context?reviewStore=" + uri,
			"/api/v1/workspaces/demo/observed?reviewStore=" + uri,
			"/api/v1/workspaces/demo/blobs/0000000000000000000000000000000000000000000000000000000000000000?store=" + uri,
		} {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4173"+target, nil)
			engine.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400 for bad store URI %q on %s, got %d: %s", uri, target, rec.Code, rec.Body.String())
			}
		}
	}

	// 2. HTTP workspace path jail rejects outside paths on stage, palette extract, sprite import, and audio export.
	stageBody, _ := json.Marshal(map[string]any{"files": []string{outsideFile}})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4173/api/v1/workspaces/demo/staged", bytes.NewReader(stageBody))
	req.Header.Set("Content-Type", "application/json")
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for outside path on POST /staged, got %d: %s", rec.Code, rec.Body.String())
	}

	extractBody, _ := json.Marshal(map[string]any{"images": []map[string]any{{"path": outsideFile}}})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4173/api/v1/workspaces/demo/palettes/extract", bytes.NewReader(extractBody))
	req.Header.Set("Content-Type", "application/json")
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for outside path on POST /palettes/extract, got %d: %s", rec.Code, rec.Body.String())
	}

	spriteBody, _ := json.Marshal(map[string]any{"mode": "raw", "path": outsideFile})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4173/api/v1/workspaces/demo/sprites/import", bytes.NewReader(spriteBody))
	req.Header.Set("Content-Type", "application/json")
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for outside path on POST /sprites/import, got %d: %s", rec.Code, rec.Body.String())
	}

	if _, err := application.CreateSampleAudioPack(context.Background(), "demo", "sfx", "SFX"); err != nil {
		t.Fatalf("create sample audio: %v", err)
	}
	audioBody, _ := json.Marshal(map[string]any{"sourcesDir": filepath.Dir(outsideFile)})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4173/api/v1/workspaces/demo/audio/sfx/export", bytes.NewReader(audioBody))
	req.Header.Set("Content-Type", "application/json")
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for outside sourcesDir on POST /audio/sfx/export, got %d: %s", rec.Code, rec.Body.String())
	}

	// 3. Blob security headers: SVG gets X-Content-Type-Options: nosniff + Content-Security-Policy: sandbox.
	svgPath := filepath.Join(wsDir, "icon.svg")
	if err := os.WriteFile(svgPath, []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), 0o600); err != nil {
		t.Fatal(err)
	}
	svgRef := workspace.EncodeRelBlobRef("icon.svg")
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4173/api/v1/workspaces/demo/blobs/"+svgRef, nil)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for svg blob, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing X-Content-Type-Options: nosniff")
	}
	if rec.Header().Get("Content-Security-Policy") != "sandbox" {
		t.Fatalf("expected Content-Security-Policy: sandbox on SVG blob, got %q", rec.Header().Get("Content-Security-Policy"))
	}

	// Directory rel ref returns 400 instead of 500.
	if err := os.MkdirAll(filepath.Join(wsDir, "subdir"), 0o750); err != nil {
		t.Fatal(err)
	}
	dirRef := workspace.EncodeRelBlobRef("subdir")
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4173/api/v1/workspaces/demo/blobs/"+dirRef, nil)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for directory blob ref, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSSECapacityReturns503Before200AndBearerCORSPreflight(t *testing.T) {
	// 1. SSE capacity exceeded must return 503 JSON before writing 200.
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	broker := realtime.NewBroker(realtime.WithMaxSubscribers(1))
	defer broker.Close()
	firstSub, err := broker.Subscribe(realtime.AllTopics()...)
	if err != nil {
		t.Fatal(err)
	}
	defer broker.Unsubscribe(firstSub)

	application := app.New(app.Config{
		Build:    app.BuildInfo{Version: "v0.10.0"},
		Paths:    daemon.ResolvePaths(t.TempDir(), t.TempDir()),
		Store:    st,
		Broker:   broker,
		InDaemon: true,
	})
	engine := router.New(router.Options{App: application, Broker: broker})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4173/api/v1/stream", nil)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when SSE capacity exceeded, got %d: %s", rec.Code, rec.Body.String())
	}
	var sseErr map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &sseErr); err != nil || sseErr["code"] != "stream_capacity_exceeded" {
		t.Fatalf("unexpected SSE 503 envelope: %s", rec.Body.String())
	}

	// 2. Bearer mode CORS preflight (OPTIONS) returns 204 without requiring Authorization.
	bearerPolicy := &router.SecurityPolicy{
		Mode:           router.SecurityModeBearer,
		BearerToken:    "top-secret-token",
		AllowedOrigins: []string{"https://studio.example.com"},
	}
	bearerEngine, _, _ := setupHardeningTestServer(t, bearerPolicy, 8)

	preflightReq := httptest.NewRequest(http.MethodOptions, "http://studio.internal:4173/api/v1/workspaces", nil)
	preflightReq.Header.Set("Origin", "https://studio.example.com")
	preflightRec := httptest.NewRecorder()
	bearerEngine.ServeHTTP(preflightRec, preflightReq)
	if preflightRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for allowed CORS preflight, got %d: %s", preflightRec.Code, preflightRec.Body.String())
	}
	if preflightRec.Header().Get("Access-Control-Allow-Origin") != "https://studio.example.com" ||
		!strings.Contains(preflightRec.Header().Get("Access-Control-Allow-Headers"), "Authorization") ||
		preflightRec.Header().Get("Vary") != "Origin" {
		t.Fatalf("missing expected CORS preflight headers: %+v", preflightRec.Header())
	}

	// Disallowed origin preflight gets 403.
	badOriginReq := httptest.NewRequest(http.MethodOptions, "http://studio.internal:4173/api/v1/workspaces", nil)
	badOriginReq.Header.Set("Origin", "https://evil.example.com")
	badOriginRec := httptest.NewRecorder()
	bearerEngine.ServeHTTP(badOriginRec, badOriginReq)
	if badOriginRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for disallowed origin preflight, got %d", badOriginRec.Code)
	}

	// Authorized GET emits Access-Control-Allow-Origin + Vary: Origin.
	authReq := httptest.NewRequest(http.MethodGet, "http://studio.internal:4173/api/v1/workspaces", nil)
	authReq.Header.Set("Origin", "https://studio.example.com")
	authReq.Header.Set("Authorization", "Bearer top-secret-token")
	authRec := httptest.NewRecorder()
	bearerEngine.ServeHTTP(authRec, authReq)
	if authRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for authorized bearer GET, got %d: %s", authRec.Code, authRec.Body.String())
	}
	if authRec.Header().Get("Access-Control-Allow-Origin") != "https://studio.example.com" || authRec.Header().Get("Vary") != "Origin" {
		t.Fatalf("missing CORS headers on authorized response: %+v", authRec.Header())
	}
}
