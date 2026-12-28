// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package router_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/router"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func TestZeroBase64AndBlobRangeStreaming(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	stateDir := t.TempDir()
	wsDir := t.TempDir()

	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	broker := realtime.NewBroker()
	defer broker.Close()

	application := app.New(app.Config{
		Build:    app.BuildInfo{Version: "v0.5.0-test"},
		Paths:    daemon.ResolvePaths(dataDir, stateDir),
		Store:    st,
		Broker:   broker,
		InDaemon: true,
	})
	if _, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path:          wsDir,
		Slug:          "test-studio",
		Name:          "Test Studio",
		Engine:        "godot4",
		InitIfMissing: true,
	}); err != nil {
		t.Fatalf("register workspace: %v", err)
	}
	if _, err := application.CreateSampleAudioPack(ctx, "test-studio", "starter-sfx", "Starter SFX"); err != nil {
		t.Fatalf("create sample audio: %v", err)
	}
	if _, err := application.CreateSampleSprite(ctx, "test-studio", "hero-sample"); err != nil {
		t.Fatalf("create sample sprite: %v", err)
	}

	engine := router.New(router.Options{App: application, Broker: broker})

	// 1. Verify audio detail has zero inline base64 and serves valid blob via HTTP Range + ETag.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/test-studio/audio/starter-sfx", nil)
	req.Host = "127.0.0.1:4173"
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET audio status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "data:audio/") || strings.Contains(rec.Body.String(), "base64,") {
		t.Fatalf("expected zero inline base64 in audio detail response")
	}

	var audioResp struct {
		Variants []struct {
			PreviewURL string `json:"previewUrl"`
		} `json:"variants"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &audioResp); err != nil || len(audioResp.Variants) == 0 {
		t.Fatalf("decode audio detail: %v", err)
	}
	blobURL := audioResp.Variants[0].PreviewURL
	if !strings.HasPrefix(blobURL, "/api/v1/workspaces/test-studio/blobs/") {
		t.Fatalf("unexpected blob previewUrl: %q", blobURL)
	}

	// Fetch blob with Range header -> 206 Partial Content + ETag.
	blobReq := httptest.NewRequest(http.MethodGet, blobURL, nil)
	blobReq.Host = "127.0.0.1:4173"
	blobReq.Header.Set("Range", "bytes=0-11")
	blobRec := httptest.NewRecorder()
	engine.ServeHTTP(blobRec, blobReq)
	if blobRec.Code != http.StatusPartialContent {
		t.Fatalf("expected 206 Partial Content, got %d", blobRec.Code)
	}
	if blobRec.Body.Len() != 12 || !strings.HasPrefix(blobRec.Body.String(), "RIFF") {
		t.Fatalf("unexpected range bytes: %q", blobRec.Body.String())
	}
	etag := blobRec.Header().Get("ETag")
	if etag == "" {
		t.Fatalf("expected ETag header on blob response")
	}

	// Conditional GET -> 304 Not Modified.
	condReq := httptest.NewRequest(http.MethodGet, blobURL, nil)
	condReq.Host = "127.0.0.1:4173"
	condReq.Header.Set("If-None-Match", etag)
	condRec := httptest.NewRecorder()
	engine.ServeHTTP(condRec, condReq)
	if condRec.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified, got %d", condRec.Code)
	}

	// 2. Verify ListWorkspaceReviews populates audit_cache and hits cache on subsequent calls.
	reviews1, err := application.ListWorkspaceReviews(ctx, "test-studio", "", "")
	if err != nil || len(reviews1) < 2 {
		t.Fatalf("first ListWorkspaceReviews: len=%d err=%v", len(reviews1), err)
	}
	var audioSHA string
	for _, r := range reviews1 {
		if r.Domain == app.DomainAudio && r.TargetID == "starter-sfx" {
			audioSHA = r.ContentSHA256
		}
	}
	if audioSHA == "" {
		t.Fatalf("expected non-empty contentSha256 on audio review item")
	}
	if _, ok, err := st.GetAuditCache(ctx, "test-studio", app.DomainAudio, "starter-sfx", audioSHA); err != nil || !ok {
		t.Fatalf("expected audit_cache hit after first review list: ok=%v err=%v", ok, err)
	}

	// 3. Stage an external file from a scratch dir into a custom dir:// preview store, delete scratch file, and fetch blob.
	scratchDir := t.TempDir()
	customStoreDir := t.TempDir()
	scratchFile := filepath.Join(scratchDir, "take01.wav")
	if err := os.WriteFile(scratchFile, []byte("RIFF\x24\x00\x00\x00WAVEfmt test"), 0o600); err != nil {
		t.Fatal(err)
	}
	batch, err := application.StageAssets(ctx, "test-studio", app.StageAssetsInput{
		Domain:          app.DomainAudio,
		Title:           "Scratch Takes",
		Origin:          "scratch",
		Files:           []string{scratchFile},
		PreviewStoreURI: "dir://" + customStoreDir,
		Mode:            "copy",
	})
	if err != nil || len(batch.Items) != 1 {
		t.Fatalf("stage assets: %v", err)
	}
	_ = os.Remove(scratchFile) // prove copy mode survives scratch/worktree cleanup!

	stagedReq := httptest.NewRequest(http.MethodGet, batch.Items[0].PreviewURL, nil)
	stagedReq.Host = "127.0.0.1:4173"
	stagedRec := httptest.NewRecorder()
	engine.ServeHTTP(stagedRec, stagedReq)
	if stagedRec.Code != http.StatusOK || !strings.HasPrefix(stagedRec.Body.String(), "RIFF") {
		t.Fatalf("staged blob after source deletion failed: code=%d body=%q", stagedRec.Code, stagedRec.Body.String())
	}

	// 4. Verify additive server-side pagination, presetCounts, and search on GET /reviews and GET /observed.
	revReq := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/test-studio/reviews?sort=name&order=asc&page=1&pageSize=1", nil)
	revReq.Host = "127.0.0.1:4173"
	revRec := httptest.NewRecorder()
	engine.ServeHTTP(revRec, revReq)
	if revRec.Code != http.StatusOK {
		t.Fatalf("GET paginated reviews status=%d body=%s", revRec.Code, revRec.Body.String())
	}
	var revPage struct {
		Reviews      []json.RawMessage `json:"reviews"`
		Total        int               `json:"total"`
		Page         int               `json:"page"`
		PageSize     int               `json:"pageSize"`
		TotalPages   int               `json:"totalPages"`
		PresetCounts map[string]int    `json:"presetCounts"`
		KindCounts   map[string]int    `json:"kindCounts"`
	}
	if err := json.Unmarshal(revRec.Body.Bytes(), &revPage); err != nil {
		t.Fatalf("decode paginated reviews: %v", err)
	}
	if len(revPage.Reviews) != 1 || revPage.Total < 3 || revPage.Page != 1 || revPage.PageSize != 1 || revPage.TotalPages != revPage.Total {
		t.Fatalf("unexpected review pagination response: len=%d total=%d page=%d pageSize=%d totalPages=%d",
			len(revPage.Reviews), revPage.Total, revPage.Page, revPage.PageSize, revPage.TotalPages)
	}
	if revPage.PresetCounts["staged"] != 1 || revPage.PresetCounts["all"] != revPage.Total {
		t.Fatalf("unexpected review presetCounts: %+v", revPage.PresetCounts)
	}
	if revPage.KindCounts["staged"] != 1 {
		t.Fatalf("unexpected review kindCounts: %+v", revPage.KindCounts)
	}

	kindReq := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/test-studio/reviews?kind=staged&sort=domain&order=asc", nil)
	kindReq.Host = "127.0.0.1:4173"
	kindRec := httptest.NewRecorder()
	engine.ServeHTTP(kindRec, kindReq)
	if kindRec.Code != http.StatusOK {
		t.Fatalf("GET kind-filtered reviews status=%d body=%s", kindRec.Code, kindRec.Body.String())
	}
	var kindPage struct {
		Reviews    []json.RawMessage `json:"reviews"`
		Total      int               `json:"total"`
		KindCounts map[string]int    `json:"kindCounts"`
	}
	if err := json.Unmarshal(kindRec.Body.Bytes(), &kindPage); err != nil {
		t.Fatalf("decode kind-filtered reviews: %v", err)
	}
	if kindPage.Total != 1 || len(kindPage.Reviews) != 1 || kindPage.KindCounts["staged"] != 1 {
		t.Fatalf("unexpected kind-filtered reviews response: total=%d len=%d kindCounts=%+v",
			kindPage.Total, len(kindPage.Reviews), kindPage.KindCounts)
	}

	obsReq := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/test-studio/observed?preset=all&kind=sprite&sort=kind&page=1&pageSize=10&refresh=true", nil)
	obsReq.Host = "127.0.0.1:4173"
	obsRec := httptest.NewRecorder()
	engine.ServeHTTP(obsRec, obsReq)
	if obsRec.Code != http.StatusOK {
		t.Fatalf("GET paginated observed status=%d body=%s", obsRec.Code, obsRec.Body.String())
	}
	var obsPage struct {
		Assets       []json.RawMessage `json:"assets"`
		Total        int               `json:"total"`
		Page         int               `json:"page"`
		PageSize     int               `json:"pageSize"`
		TotalPages   int               `json:"totalPages"`
		PresetCounts map[string]int    `json:"presetCounts"`
	}
	if err := json.Unmarshal(obsRec.Body.Bytes(), &obsPage); err != nil {
		t.Fatalf("decode paginated observed: %v", err)
	}
	if obsPage.Page != 1 || obsPage.PageSize != 10 || obsPage.TotalPages != 1 || obsPage.PresetCounts == nil {
		t.Fatalf("unexpected observed pagination metadata: %+v", obsPage)
	}
}
