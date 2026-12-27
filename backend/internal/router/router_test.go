// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package router_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/router"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func TestLocalSecurityMiddlewareAndHealth(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	broker := realtime.NewBroker()
	defer broker.Close()

	application := app.New(app.Config{
		Build:    app.BuildInfo{Version: "v0.1.0-test"},
		Paths:    daemon.ResolvePaths(t.TempDir(), t.TempDir()),
		Store:    st,
		Broker:   broker,
		InDaemon: true,
	})
	engine := router.New(router.Options{App: application, Broker: broker})

	// 1. Valid loopback Host succeeds on health.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4173/api/v1/health", nil)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for localhost health, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Non-loopback Host is rejected (DNS rebinding protection).
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://evil.example:4173/api/v1/health", nil)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-loopback Host, got %d", rec.Code)
	}

	// 3. Cross-origin POST mutation is rejected.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4173/api/v1/daemon/notify", bytes.NewBufferString(`{"topics":["palette"]}`))
	req.Header.Set("Origin", "https://attacker.example")
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin POST, got %d", rec.Code)
	}

	// 4. Same-origin / CLI notify succeeds and reconciles workspace watchers when workspace topic fires.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4173/api/v1/daemon/notify", bytes.NewBufferString(`{"topics":["workspace","palette"]}`))
	req.Header.Set(daemon.HeaderClient, daemon.HeaderClientCLI)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for CLI notify, got %d: %s", rec.Code, rec.Body.String())
	}
}
