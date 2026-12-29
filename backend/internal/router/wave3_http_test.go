// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package router

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func newWave3TestRouter(t *testing.T) (http.Handler, *app.App, string) {
	t.Helper()
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	broker := realtime.NewBroker()
	t.Cleanup(broker.Close)

	tmp := t.TempDir()
	application := app.New(app.Config{
		Build:  app.BuildInfo{Version: "0.13.0-test"},
		Paths:  daemon.ResolvePaths(tmp, tmp),
		Store:  st,
		Broker: broker,
	})
	t.Cleanup(application.Close)

	wsDir := t.TempDir()
	ws, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path: wsDir, Slug: "w3-http", Name: "Wave3 HTTP WS", InitIfMissing: true,
	})
	if err != nil {
		t.Fatalf("RegisterWorkspace: %v", err)
	}
	r := New(Options{App: application, Broker: broker})
	return r, application, ws.Slug
}

func TestWave3ETagOptimisticConcurrencyAndEndpoints(t *testing.T) {
	r, application, slug := newWave3TestRouter(t)
	ctx := context.Background()

	pal := palette.SampleThemeSpec("pal-etag", "ETag Palette")
	if _, err := application.SavePalette(ctx, slug, pal.ID, pal); err != nil {
		t.Fatal(err)
	}
	if _, err := application.CreateSampleSprite(ctx, slug, "hero-etag"); err != nil {
		t.Fatal(err)
	}
	if _, err := application.CreateSampleAudioPack(ctx, slug, "sfx-etag", "SFX ETag"); err != nil {
		t.Fatal(err)
	}

	// 1. GET palette returns ETag header.
	reqGet := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+slug+"/palettes/pal-etag", nil)
	reqGet.Host = "127.0.0.1:4173"
	recGet := httptest.NewRecorder()
	r.ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusOK {
		t.Fatalf("GET palette status=%d body=%s", recGet.Code, recGet.Body.String())
	}
	etag1 := recGet.Header().Get("ETag")
	if etag1 == "" {
		t.Fatal("expected non-empty ETag header on GET palette")
	}

	// 2. PUT with stale If-Match returns HTTP 412 Precondition Failed.
	pal.Name = "Renamed Stale"
	bodyStale, _ := json.Marshal(pal)
	reqStale := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/"+slug+"/palettes/pal-etag", bytes.NewReader(bodyStale))
	reqStale.Host = "127.0.0.1:4173"
	reqStale.Header.Set("Content-Type", "application/json")
	reqStale.Header.Set("If-Match", `"0000000000000000"`)
	recStale := httptest.NewRecorder()
	r.ServeHTTP(recStale, reqStale)
	if recStale.Code != http.StatusPreconditionFailed {
		t.Fatalf("expected 412 Precondition Failed, got %d body=%s", recStale.Code, recStale.Body.String())
	}

	// 3. PUT with matching If-Match succeeds and returns fresh ETag.
	pal.Name = "Renamed Fresh"
	bodyFresh, _ := json.Marshal(pal)
	reqMatch := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/"+slug+"/palettes/pal-etag", bytes.NewReader(bodyFresh))
	reqMatch.Host = "127.0.0.1:4173"
	reqMatch.Header.Set("Content-Type", "application/json")
	reqMatch.Header.Set("If-Match", etag1)
	recMatch := httptest.NewRecorder()
	r.ServeHTTP(recMatch, reqMatch)
	if recMatch.Code != http.StatusOK {
		t.Fatalf("expected 200 OK with matching If-Match, got %d body=%s", recMatch.Code, recMatch.Body.String())
	}
	etag2 := recMatch.Header().Get("ETag")
	if etag2 == "" || etag2 == etag1 {
		t.Fatalf("expected updated ETag after write: before=%s after=%s", etag1, etag2)
	}

	// 4. PUT without If-Match stays 100% backward-compatible.
	pal.Name = "Renamed Unconditional"
	bodyUncond, _ := json.Marshal(pal)
	reqUncond := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/"+slug+"/palettes/pal-etag", bytes.NewReader(bodyUncond))
	reqUncond.Host = "127.0.0.1:4173"
	reqUncond.Header.Set("Content-Type", "application/json")
	recUncond := httptest.NewRecorder()
	r.ServeHTTP(recUncond, reqUncond)
	if recUncond.Code != http.StatusOK {
		t.Fatalf("expected 200 OK without If-Match, got %d body=%s", recUncond.Code, recUncond.Body.String())
	}

	// 5. GET /build/plan, POST /build, POST /sprites/pack, GET /sbom, GET /budgets, and sprite hitbox adjust.
	for _, tc := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/api/v1/workspaces/" + slug + "/build/plan", nil},
		{http.MethodPost, "/api/v1/workspaces/" + slug + "/build", map[string]any{"dryRun": false}},
		{http.MethodPost, "/api/v1/workspaces/" + slug + "/sprites/pack", map[string]any{"atlasId": "pack-1", "spriteIds": []string{"hero-etag"}, "powerOfTwo": true}},
		{http.MethodPost, "/api/v1/workspaces/" + slug + "/sprites/hero-etag/adjust", map[string]any{
			"hitboxes": []sprite.BoxRegion{{Name: "sword", Kind: "hitbox", X: 10, Y: 10, W: 20, H: 16, Frame: "0:0"}},
		}},
		{http.MethodGet, "/api/v1/workspaces/" + slug + "/sbom?format=cyclonedx", nil},
		{http.MethodGet, "/api/v1/workspaces/" + slug + "/budgets", nil},
	} {
		var buf bytes.Buffer
		if tc.body != nil {
			_ = json.NewEncoder(&buf).Encode(tc.body)
		}
		req := httptest.NewRequest(tc.method, tc.path, &buf)
		req.Host = "127.0.0.1:4173"
		if tc.body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s returned %d: %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
}
