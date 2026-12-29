// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/router"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func TestMultipartReviewPackUploadEndpoints(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	paths := daemon.ResolvePaths(filepath.Join(tmp, "data"), filepath.Join(tmp, "state"))
	st, err := sqlite.Open(ctx, paths.DBPath)
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	broker := realtime.NewBroker()
	t.Cleanup(broker.Close)
	application := app.New(app.Config{
		Build:      app.BuildInfo{Version: "test"},
		Paths:      paths,
		StudioBase: "http://127.0.0.1:4173",
		Store:      st,
		Broker:     broker,
		InDaemon:   true,
	})
	t.Cleanup(application.Close)

	wsDir := filepath.Join(tmp, "ws")
	if err := os.MkdirAll(wsDir, 0o750); err != nil {
		t.Fatalf("mkdir wsDir: %v", err)
	}
	ws, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path:          wsDir,
		InitIfMissing: true,
	})
	if err != nil {
		t.Fatalf("RegisterWorkspace: %v", err)
	}
	if _, err := application.SaveAssetFeedback(ctx, ws.Slug, app.DomainPalette, "p1", "approved", "looks good", ""); err != nil {
		t.Fatalf("SaveAssetFeedback: %v", err)
	}
	exp, err := application.ExportReviewPack(ctx, ws.Slug, app.ExportPackInput{})
	if err != nil {
		t.Fatalf("ExportReviewPack: %v", err)
	}
	packBytes, err := os.ReadFile(exp.OutPath)
	if err != nil {
		t.Fatalf("read exported pack: %v", err)
	}

	engine := router.New(router.Options{App: application, Broker: broker})

	// 1. POST /packs/import/upload with valid zip archive returns 200.
	var body1 bytes.Buffer
	mw1 := multipart.NewWriter(&body1)
	fw1, err := mw1.CreateFormFile("file", "review.gforge-pack.zip")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw1.Write(packBytes)
	_ = mw1.Close()

	req1 := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4173/api/v1/workspaces/"+ws.Slug+"/packs/import/upload", &body1)
	req1.Header.Set("Content-Type", mw1.FormDataContentType())
	req1.Header.Set(daemon.HeaderClient, daemon.HeaderClientCLI)
	rec1 := httptest.NewRecorder()
	engine.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("POST /packs/import/upload: code=%d body=%s", rec1.Code, rec1.Body.String())
	}
	var resp1 map[string]any
	if err := json.Unmarshal(rec1.Body.Bytes(), &resp1); err != nil || resp1["strategy"] != "incoming" {
		t.Fatalf("unexpected import upload response: err=%v body=%s", err, rec1.Body.String())
	}

	// 2. POST /packs/merge/upload with strategy=strictest returns 200.
	var body2 bytes.Buffer
	mw2 := multipart.NewWriter(&body2)
	_ = mw2.WriteField("strategy", "strictest")
	fw2, err := mw2.CreateFormFile("file", "review.gforge-pack.zip")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw2.Write(packBytes)
	_ = mw2.Close()

	req2 := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4173/api/v1/workspaces/"+ws.Slug+"/packs/merge/upload", &body2)
	req2.Header.Set("Content-Type", mw2.FormDataContentType())
	req2.Header.Set(daemon.HeaderClient, daemon.HeaderClientCLI)
	rec2 := httptest.NewRecorder()
	engine.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("POST /packs/merge/upload: code=%d body=%s", rec2.Code, rec2.Body.String())
	}
	var resp2 map[string]any
	if err := json.Unmarshal(rec2.Body.Bytes(), &resp2); err != nil || resp2["strategy"] != "strictest" {
		t.Fatalf("unexpected merge upload response: err=%v body=%s", err, rec2.Body.String())
	}

	// 3. Empty file upload returns 400.
	var body3 bytes.Buffer
	mw3 := multipart.NewWriter(&body3)
	_, _ = mw3.CreateFormFile("file", "empty.zip")
	_ = mw3.Close()
	req3 := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4173/api/v1/workspaces/"+ws.Slug+"/packs/import/upload", &body3)
	req3.Header.Set("Content-Type", mw3.FormDataContentType())
	req3.Header.Set(daemon.HeaderClient, daemon.HeaderClientCLI)
	rec3 := httptest.NewRecorder()
	engine.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on empty pack upload, got %d (%s)", rec3.Code, rec3.Body.String())
	}
}
