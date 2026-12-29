// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/GeWuYou/GForge/internal/api/generated"
	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/tileset"
	"github.com/GeWuYou/GForge/internal/jobs"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func newTestHandlerServer(t *testing.T) (*Server, *app.App, string, string) {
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
		Build:  app.BuildInfo{Version: "0.12.0-test"},
		Paths:  daemon.ResolvePaths(tmp, tmp),
		Store:  st,
		Broker: broker,
	})
	t.Cleanup(application.Close)

	wsDir := t.TempDir()
	ws, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path: wsDir, Slug: "hdl-ws", Name: "Handler WS", InitIfMissing: true,
	})
	if err != nil {
		t.Fatalf("RegisterWorkspace: %v", err)
	}
	return New(application, broker), application, ws.Slug, wsDir
}

func TestMapJobItemPopulatesTargetIDAndScrubsParams(t *testing.T) {
	item := mapJobItem(jobs.Job{
		ID:            "job-1",
		WorkspaceSlug: "hdl-ws",
		Kind:          jobs.KindGodotHeadless,
		TargetID:      "scene-main",
		Status:        jobs.StatusRunning,
		CreatedAt:     time.Now().UTC(),
		Params: map[string]any{
			"mode":          "import",
			"apiKey":        "super-secret-1",
			"authorization": "Bearer xyz",
			"nested": map[string]any{
				"dbPassword": "pw",
				"safe":       "ok",
			},
			"items": []any{
				map[string]any{"access_key": "ak", "label": "keep"},
			},
		},
	})
	if item.TargetID == nil || *item.TargetID != "scene-main" {
		t.Fatalf("expected TargetID=scene-main, got %v", item.TargetID)
	}
	if item.Params == nil {
		t.Fatal("expected scrubbed Params map")
	}
	p := *item.Params
	if p["mode"] != "import" || p["apiKey"] != "[REDACTED]" || p["authorization"] != "[REDACTED]" {
		t.Fatalf("unexpected top-level scrubbed params: %+v", p)
	}
	nested, _ := p["nested"].(map[string]any)
	if nested["dbPassword"] != "[REDACTED]" || nested["safe"] != "ok" {
		t.Fatalf("unexpected nested scrubbed params: %+v", nested)
	}
	items, _ := p["items"].([]any)
	elem, _ := items[0].(map[string]any)
	if elem["access_key"] != "[REDACTED]" || elem["label"] != "keep" {
		t.Fatalf("unexpected slice scrubbed params: %+v", elem)
	}
}

func TestWave2HandlerNewOpenAPIFieldsAndForceRollback(t *testing.T) {
	srv, application, slug, wsDir := newTestHandlerServer(t)
	ctx := context.Background()

	// 1. Portrait layer previewUrl populated in GetPortrait response.
	pd, err := application.CreateSamplePortrait(ctx, slug, "p-hdl", "Portrait")
	if err != nil {
		t.Fatal(err)
	}
	layer0 := pd.Spec.Layers[0].ID
	layerPath := filepath.Join(wsDir, ".gforge", "portraits", "p-hdl", "layers", layer0+".png")
	if err := os.MkdirAll(filepath.Dir(layerPath), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(layerPath, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	pResp, err := srv.GetPortrait(ctx, generated.GetPortraitRequestObject{Slug: slug, ID: "p-hdl"})
	if err != nil {
		t.Fatalf("GetPortrait handler: %v", err)
	}
	p200, ok := pResp.(generated.GetPortrait200JSONResponse)
	if !ok || p200.Spec.Layers[0].PreviewURL == nil || !strings.Contains(*p200.Spec.Layers[0].PreviewURL, "/blobs/rel:") {
		t.Fatalf("expected layer PreviewURL populated, got %+v", pResp)
	}

	// 2. Context styleBibleUrl/provenanceUrl + bounded UTF-8 content.
	stylePath := filepath.Join(wsDir, "docs", "bible.md")
	if err := os.MkdirAll(filepath.Dir(stylePath), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stylePath, []byte(strings.Repeat("风格-", 20000)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "SOURCE.md"), []byte("# Provenance Doc\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := workspace.LoadConfig(wsDir)
	if err != nil {
		t.Fatal(err)
	}
	cfg.SchemaVersion = 2
	cfg.Project.StyleBible = "docs/bible.md"
	cfg.Project.Provenance = "SOURCE.md"
	if err := workspace.SaveConfig(wsDir, cfg); err != nil {
		t.Fatal(err)
	}
	ctxResp, err := srv.GetWorkspaceContext(ctx, generated.GetWorkspaceContextRequestObject{Slug: slug})
	if err != nil {
		t.Fatalf("GetWorkspaceContext handler: %v", err)
	}
	c200, ok := ctxResp.(generated.GetWorkspaceContext200JSONResponse)
	if !ok {
		t.Fatalf("expected 200 context response, got %T", ctxResp)
	}
	if c200.StyleBibleURL == nil || c200.ProvenanceURL == nil {
		t.Fatalf("expected StyleBibleURL and ProvenanceURL set")
	}
	if c200.StyleBibleContent == nil || len(*c200.StyleBibleContent) > maxContextDocBytes || !utf8.ValidString(*c200.StyleBibleContent) {
		t.Fatalf("expected bounded valid UTF-8 StyleBibleContent")
	}
	if c200.ProvenanceContent == nil || !strings.Contains(*c200.ProvenanceContent, "# Provenance Doc") {
		t.Fatalf("expected ProvenanceContent populated, got %v", c200.ProvenanceContent)
	}

	// 3. Tileset texturePreviewUrl populated in GetTileset response.
	texFile := filepath.Join(wsDir, "assets", "terrain.png")
	if err := os.MkdirAll(filepath.Dir(texFile), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(texFile, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	tsSpec := tileset.SampleTilesetSpec("hdl-ts", "Handler TS")
	tsSpec.TexturePath = "assets/terrain.png"
	tsSaved, err := application.SaveTileset(ctx, slug, tsSpec.ID, tsSpec)
	if err != nil {
		t.Fatal(err)
	}
	tsResp, err := srv.GetTileset(ctx, generated.GetTilesetRequestObject{Slug: slug, ID: "hdl-ts"})
	if err != nil {
		t.Fatal(err)
	}
	ts200, ok := tsResp.(generated.GetTileset200JSONResponse)
	if !ok || ts200.TexturePreviewURL == nil || !strings.Contains(*ts200.TexturePreviewURL, "/blobs/rel:") {
		t.Fatalf("expected TexturePreviewURL populated, got %+v", tsResp)
	}

	// 4. RollbackSpecSnapshot handler passes Force flag through.
	snap, err := application.CreateSpecSnapshot(ctx, slug, app.DomainTileset, "hdl-ts", "v1", "tester")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(tsSaved.FilePath); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.RollbackSpecSnapshot(ctx, generated.RollbackSpecSnapshotRequestObject{
		Slug: slug, ID: snap.ID, Body: &generated.RollbackSpecSnapshotJSONRequestBody{},
	}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict without force=true, got %v", err)
	}
	forceTrue := true
	rbResp, err := srv.RollbackSpecSnapshot(ctx, generated.RollbackSpecSnapshotRequestObject{
		Slug: slug, ID: snap.ID, Body: &generated.RollbackSpecSnapshotJSONRequestBody{Force: &forceTrue},
	})
	if err != nil {
		t.Fatalf("expected forced rollback 200, got err=%v", err)
	}
	if _, ok := rbResp.(generated.RollbackSpecSnapshot200JSONResponse); !ok {
		t.Fatalf("expected RollbackSpecSnapshot200JSONResponse, got %T", rbResp)
	}
}
