// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/domain/uichrome"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/router"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func TestMultiDomainAssetHTTPEndpoints(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	broker := realtime.NewBroker()
	defer broker.Close()

	application := app.New(app.Config{
		Build:      app.BuildInfo{Version: "v0.3.0-test"},
		Paths:      daemon.ResolvePaths(t.TempDir(), t.TempDir()),
		StudioBase: "http://127.0.0.1:4173",
		Store:      st,
		Broker:     broker,
		InDaemon:   true,
	})
	engine := router.New(router.Options{App: application, Broker: broker})

	wsDir := t.TempDir()
	regBody, _ := json.Marshal(map[string]any{
		"path":          wsDir,
		"slug":          "demo-game",
		"name":          "Demo Game",
		"engine":        "godot4",
		"initIfMissing": true,
	})
	doJSONReq(t, engine, http.MethodPost, "/api/v1/workspaces", regBody, http.StatusOK)

	// 1. UI Chrome save, list, get, audit, export.
	chromeSpec := uichrome.SampleChromeSpec("hud-frame", "HUD Frame", "", "")
	chromeRaw, _ := json.Marshal(chromeSpec)
	saveUIResp := doJSONReq(t, engine, http.MethodPut, "/api/v1/workspaces/demo-game/ui-chrome/hud-frame", chromeRaw, http.StatusOK)
	if !strings.Contains(saveUIResp, `"bakedPlates"`) || !strings.Contains(saveUIResp, `"passed":true`) {
		t.Fatalf("unexpected saveUiChrome response: %s", saveUIResp)
	}

	listUIResp := doJSONReq(t, engine, http.MethodGet, "/api/v1/workspaces/demo-game/ui-chrome", nil, http.StatusOK)
	if !strings.Contains(listUIResp, `"hud-frame"`) {
		t.Fatalf("listUiChromes missing hud-frame: %s", listUIResp)
	}

	getUIResp := doJSONReq(t, engine, http.MethodGet, "/api/v1/workspaces/demo-game/ui-chrome/hud-frame", nil, http.StatusOK)
	if !strings.Contains(getUIResp, `"/api/v1/workspaces/`) || !strings.Contains(getUIResp, `/blobs/`) {
		t.Fatalf("getUiChrome missing blob previewUrl: %s", getUIResp)
	}

	auditUIResp := doJSONReq(t, engine, http.MethodPost, "/api/v1/workspaces/demo-game/ui-chrome/hud-frame/audit", nil, http.StatusOK)
	if !strings.Contains(auditUIResp, `"passed":true`) {
		t.Fatalf("auditUiChrome did not pass: %s", auditUIResp)
	}

	exportUIResp := doJSONReq(t, engine, http.MethodPost, "/api/v1/workspaces/demo-game/ui-chrome/hud-frame/export",
		[]byte(`{"targets":["all"],"createDelivery":true}`), http.StatusOK)
	if !strings.Contains(exportUIResp, `"delivery"`) || !strings.Contains(exportUIResp, `/w/demo-game/ui-chrome/hud-frame`) {
		t.Fatalf("exportUiChrome missing delivery URL: %s", exportUIResp)
	}

	// 2. Sprite import (sample), list, get, adjust, mirror-row, audit.
	impResp := doJSONReq(t, engine, http.MethodPost, "/api/v1/workspaces/demo-game/sprites/import",
		[]byte(`{"id":"hero","mode":"sample","createDelivery":true}`), http.StatusOK)
	if !strings.Contains(impResp, `/w/demo-game/sprites/hero`) || !strings.Contains(impResp, `"layerAudit"`) {
		t.Fatalf("importSprite unexpected response: %s", impResp)
	}

	listSpResp := doJSONReq(t, engine, http.MethodGet, "/api/v1/workspaces/demo-game/sprites", nil, http.StatusOK)
	if !strings.Contains(listSpResp, `"hero"`) {
		t.Fatalf("listSprites missing hero: %s", listSpResp)
	}

	getSpResp := doJSONReq(t, engine, http.MethodGet, "/api/v1/workspaces/demo-game/sprites/hero", nil, http.StatusOK)
	if !strings.Contains(getSpResp, `"walkAudit"`) {
		t.Fatalf("getSprite missing walkAudit: %s", getSpResp)
	}

	adjResp := doJSONReq(t, engine, http.MethodPost, "/api/v1/workspaces/demo-game/sprites/hero/adjust",
		[]byte(`{"offsets":{"0:0":[1,-1]},"bleedPx":2}`), http.StatusOK)
	if !strings.Contains(adjResp, `"id":"hero"`) {
		t.Fatalf("adjustSprite unexpected response: %s", adjResp)
	}

	mirResp := doJSONReq(t, engine, http.MethodPost, "/api/v1/workspaces/demo-game/sprites/hero/mirror-row",
		[]byte(`{"sourceRow":1,"targetName":"walk_left","flipMode":"horizontal"}`), http.StatusOK)
	if !strings.Contains(mirResp, `"rows":5`) || !strings.Contains(mirResp, `"walk_left"`) {
		t.Fatalf("mirrorSpriteRow unexpected response: %s", mirResp)
	}

	audSpResp := doJSONReq(t, engine, http.MethodPost, "/api/v1/workspaces/demo-game/sprites/hero/audit",
		[]byte(`{"checkDarkHalo":true,"includeWalk":true}`), http.StatusOK)
	if !strings.Contains(audSpResp, `"passed":true`) {
		t.Fatalf("auditSprite failed: %s", audSpResp)
	}

	// 3. Reviews: save feedback on uichrome & sprite, verify workspace counts & filtered review queue.
	fbResp := doJSONReq(t, engine, http.MethodPut, "/api/v1/workspaces/demo-game/reviews/uichrome/hud-frame",
		[]byte(`{"status":"approved","notes":"Crisp bevels"}`), http.StatusOK)
	if !strings.Contains(fbResp, `"status":"approved"`) {
		t.Fatalf("saveAssetFeedback uichrome unexpected response: %s", fbResp)
	}
	doJSONReq(t, engine, http.MethodPut, "/api/v1/workspaces/demo-game/reviews/sprite/hero",
		[]byte(`{"status":"revise","notes":"Tighten attack swing"}`), http.StatusOK)

	revAll := doJSONReq(t, engine, http.MethodGet, "/api/v1/workspaces/demo-game/reviews", nil, http.StatusOK)
	if !strings.Contains(revAll, `"hud-frame"`) || !strings.Contains(revAll, `"hero"`) {
		t.Fatalf("listWorkspaceReviews missing assets: %s", revAll)
	}
	revFiltered := doJSONReq(t, engine, http.MethodGet, "/api/v1/workspaces/demo-game/reviews?domain=sprite&status=revise", nil, http.StatusOK)
	if !strings.Contains(revFiltered, `"hero"`) || strings.Contains(revFiltered, `"hud-frame"`) {
		t.Fatalf("listWorkspaceReviews filter mismatch: %s", revFiltered)
	}

	wsResp := doJSONReq(t, engine, http.MethodGet, "/api/v1/workspaces/demo-game", nil, http.StatusOK)
	if !strings.Contains(wsResp, `"uiChromeCount":1`) || !strings.Contains(wsResp, `"spriteCount":1`) {
		t.Fatalf("getWorkspace missing multi-domain counts: %s", wsResp)
	}
}

func doJSONReq(t *testing.T, handler http.Handler, method, path string, body []byte, wantCode int) string {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, "http://127.0.0.1:4173"+path, reader)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != wantCode {
		t.Fatalf("%s %s status=%d want=%d body=%s", method, path, rec.Code, wantCode, rec.Body.String())
	}
	return rec.Body.String()
}
