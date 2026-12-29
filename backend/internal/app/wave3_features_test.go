// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/budgets"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/domain/tileset"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func newWave3TestApp(t *testing.T) (*App, string, string) {
	t.Helper()
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	tmp := t.TempDir()
	application := New(Config{
		Build: BuildInfo{Version: "0.13.0-test"},
		Paths: daemon.ResolvePaths(tmp, tmp),
		Store: st,
	})
	t.Cleanup(application.Close)
	wsDir := t.TempDir()
	ws, err := application.RegisterWorkspace(ctx, RegisterWorkspaceInput{
		Path: wsDir, Slug: "w3-ws", Name: "Wave 3 WS", InitIfMissing: true,
	})
	if err != nil {
		t.Fatalf("RegisterWorkspace: %v", err)
	}
	return application, ws.Slug, wsDir
}

func TestWave3BuildPlanCacheHitMaterializationAndBridge(t *testing.T) {
	ctx := context.Background()
	application, slug, wsDir := newWave3TestApp(t)

	var bridgeHits atomic.Int32
	bridgeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			bridgeHits.Add(1)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer bridgeSrv.Close()

	cfg, err := workspace.LoadConfig(wsDir)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Bridge = &workspace.BridgeConfig{HotReloadURL: bridgeSrv.URL + "/reload"}
	if err := workspace.SaveConfig(wsDir, cfg); err != nil {
		t.Fatal(err)
	}

	if _, err := application.SavePalette(ctx, slug, "pal-w3", palette.SampleThemeSpec("pal-w3", "Wave 3 Pal")); err != nil {
		t.Fatal(err)
	}
	if _, err := application.CreateSampleUIChrome(ctx, slug, "ui-w3", "Wave 3 UI", "pal-w3", "meadow"); err != nil {
		t.Fatal(err)
	}
	if _, err := application.CreateSampleTypography(ctx, slug, "typo-w3", "Wave 3 Font"); err != nil {
		t.Fatal(err)
	}

	plan, err := application.PlanWorkspaceBuild(ctx, slug, "")
	if err != nil {
		t.Fatalf("PlanWorkspaceBuild: %v", err)
	}
	if len(plan.Steps) != 3 {
		t.Fatalf("expected 3 DAG steps, got %d (%+v)", len(plan.Steps), plan.TopologicalOrder)
	}
	if plan.TopologicalOrder[0] != "palette" || plan.TopologicalOrder[1] != "uichrome" || plan.TopologicalOrder[2] != "typography" {
		t.Fatalf("unexpected topological order: %v", plan.TopologicalOrder)
	}

	dryRes, err := application.RunWorkspaceBuild(ctx, slug, RunBuildInput{DryRun: true})
	if err != nil || !dryRes.DryRun || dryRes.Executed != 0 || dryRes.Skipped != 3 {
		t.Fatalf("unexpected dry-run build result: %+v err=%v", dryRes, err)
	}

	run1, err := application.RunWorkspaceBuild(ctx, slug, RunBuildInput{})
	if err != nil || !run1.Passed || run1.Executed != 3 || run1.CacheHits != 0 || len(run1.Artifacts) == 0 {
		t.Fatalf("unexpected first build result: %+v err=%v", run1, err)
	}
	if !run1.BridgeNotified || bridgeHits.Load() < 1 {
		t.Fatalf("expected loopback hot-reload bridge notification on build, notified=%v hits=%d", run1.BridgeNotified, bridgeHits.Load())
	}

	// Remove exported output directory and verify second build materializes outputs from cache!
	firstArtifactAbs := filepath.Join(wsDir, filepath.FromSlash(run1.Artifacts[0]))
	if err := os.Remove(firstArtifactAbs); err != nil {
		t.Fatalf("remove artifact before cache hit check: %v", err)
	}
	run2, err := application.RunWorkspaceBuild(ctx, slug, RunBuildInput{})
	if err != nil || !run2.Passed || run2.CacheHits != 3 || run2.Executed != 0 {
		t.Fatalf("expected 100%% cache hit on second build, got %+v err=%v", run2, err)
	}
	if _, err := os.Stat(firstArtifactAbs); err != nil {
		t.Fatalf("expected cached artifact %s to be materialized back to disk: %v", firstArtifactAbs, err)
	}

	// Verify --no-cache forces re-execution.
	run3, err := application.RunWorkspaceBuild(ctx, slug, RunBuildInput{NoCache: true})
	if err != nil || !run3.Passed || run3.Executed != 3 || run3.CacheHits != 0 {
		t.Fatalf("expected --no-cache to re-execute all steps, got %+v err=%v", run3, err)
	}

	// Verify cycle detection on custom [[build.steps]].
	cfg.Build = &workspace.BuildConfig{
		Steps: []workspace.BuildStepConfig{
			{ID: "a", Domain: DomainPalette, Action: "export", DependsOn: []string{"b"}},
			{ID: "b", Domain: DomainUIChrome, Action: "export", DependsOn: []string{"a"}},
		},
	}
	if err := workspace.SaveConfig(wsDir, cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := application.PlanWorkspaceBuild(ctx, slug, ""); err == nil || !strings.Contains(strings.ToLower(err.Error()), "cycle") {
		t.Fatalf("expected cycle error in cyclic build DAG, got %v", err)
	}
}

func TestWave3SbomAndLicensePolicyCIGates(t *testing.T) {
	ctx := context.Background()
	application, slug, wsDir := newWave3TestApp(t)

	pal := palette.SampleThemeSpec("pal-lic", "Licensed Palette")
	pal.Provenance = &domain.ProvenanceMeta{
		LicenseSPDX: "GPL-3.0-only",
		Origin:      domain.OriginAIAssisted,
		Author:      "Art Team",
		Model:       "diffusion-v1",
	}
	if _, err := application.SavePalette(ctx, slug, pal.ID, pal); err != nil {
		t.Fatal(err)
	}
	// Save an unlicensed asset with missing AI disclosure.
	if _, err := application.CreateSampleTileset(ctx, slug, "ts-unlic", "Unlicensed Tileset"); err != nil {
		t.Fatal(err)
	}

	cfg, err := workspace.LoadConfig(wsDir)
	if err != nil {
		t.Fatal(err)
	}
	cfg.LicensePolicy = &workspace.LicensePolicyConfig{
		AllowedSPDX:         []string{"CC0-1.0", "MIT", "Apache-2.0"},
		DeniedSPDX:          []string{"GPL-3.0-only"},
		RequireLicense:      true,
		RequireAIDisclosure: true,
	}
	if err := workspace.SaveConfig(wsDir, cfg); err != nil {
		t.Fatal(err)
	}

	ciRep, err := application.RunWorkspaceCI(ctx, slug, CIOptions{})
	if err != nil {
		t.Fatalf("RunWorkspaceCI: %v", err)
	}
	rules := map[string]bool{}
	for _, f := range ciRep.Findings {
		rules[f.RuleID] = true
	}
	for _, want := range []string{RuleLIC001, RuleLIC002, RuleLIC003} {
		if !rules[want] {
			t.Fatalf("expected CI rule %s in findings, got %+v", want, ciRep.Findings)
		}
	}

	for _, format := range []string{SbomFormatCycloneDX, SbomFormatSPDX, SbomFormatJSON} {
		sbom, err := application.ExportWorkspaceSbom(ctx, slug, format)
		if err != nil {
			t.Fatalf("ExportWorkspaceSbom(%s): %v", format, err)
		}
		if sbom.AssetCount != 2 || sbom.LicensedCount != 1 || sbom.UnlicensedCount != 1 || sbom.AIDisclosedCount != 1 {
			t.Fatalf("unexpected SBOM counts (%s): %+v", format, sbom)
		}
		raw, _ := json.Marshal(sbom.Document)
		if format == SbomFormatCycloneDX && !strings.Contains(string(raw), `"specVersion":"1.5"`) {
			t.Fatalf("expected CycloneDX 1.5 doc, got %s", string(raw))
		}
		if format == SbomFormatSPDX && !strings.Contains(string(raw), `"SPDX-2.3"`) {
			t.Fatalf("expected SPDX 2.3 doc, got %s", string(raw))
		}
	}
}

func TestWave3BudgetsAndBinaryPipelines(t *testing.T) {
	ctx := context.Background()
	application, slug, wsDir := newWave3TestApp(t)

	if _, err := application.CreateSampleSprite(ctx, slug, "hero-w3"); err != nil {
		t.Fatal(err)
	}
	if _, err := application.CreateSampleAudioPack(ctx, slug, "sfx-w3", "SFX W3"); err != nil {
		t.Fatal(err)
	}
	if _, err := application.CreateSampleTypography(ctx, slug, "font-w3", "Font W3"); err != nil {
		t.Fatal(err)
	}

	// 1. Sprite MaxRects atlas pack.
	trueVal := true
	packed, err := application.PackSpriteAtlas(ctx, slug, PackSpriteAtlasInput{
		AtlasID:    "hero-atlas",
		SpriteIDs:  []string{"hero-w3"},
		TrimAlpha:  &trueVal,
		PowerOfTwo: &trueVal,
		Targets:    []string{"json", "godot", "unity"},
	})
	if err != nil {
		t.Fatalf("PackSpriteAtlas: %v", err)
	}
	if packed.Width == 0 || packed.Height == 0 || len(packed.Frames) == 0 || len(packed.Artifacts) < 4 {
		t.Fatalf("unexpected packed atlas result: %+v", packed)
	}

	// 2. Typography export emits a real <id>_atlas.png alongside .fnt/godot/unity.
	typoExp, err := application.ExportTypography(ctx, slug, "font-w3", ExportTypographyInput{
		Targets: []string{"bmfont", "godot", "unity"},
	})
	if err != nil {
		t.Fatalf("ExportTypography: %v", err)
	}
	hasAtlasPNG := false
	for _, art := range typoExp.Artifacts {
		if strings.HasSuffix(art.Path, "_atlas.png") && art.Bytes > 64 {
			hasAtlasPNG = true
		}
	}
	if !hasAtlasPNG {
		t.Fatalf("expected ExportTypography to emit real _atlas.png, got %+v", typoExp.Artifacts)
	}

	// 3. Tileset pixel-level seam audit wired through app service.
	ts := tileset.SampleTilesetSpec("ts-seam", "Seam Tileset")
	ts.TexturePath = "assets/seam_atlas.png"
	texPath := filepath.Join(wsDir, "assets", "seam_atlas.png")
	if err := os.MkdirAll(filepath.Dir(texPath), 0o750); err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, ts.AtlasWidth, ts.AtlasHeight))
	for y := 0; y < ts.AtlasHeight; y++ {
		for x := 0; x < ts.AtlasWidth; x++ {
			if (x/18)%2 == 0 {
				img.SetNRGBA(x, y, color.NRGBA{R: 20, G: 20, B: 20, A: 255})
			} else {
				img.SetNRGBA(x, y, color.NRGBA{R: 240, G: 240, B: 240, A: 255})
			}
		}
	}
	var pngBuf strings.Builder
	f, err := os.Create(texPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	_ = f.Close()
	_ = pngBuf
	tsDetail, err := application.SaveTileset(ctx, slug, ts.ID, ts)
	if err != nil {
		t.Fatalf("SaveTileset: %v", err)
	}
	if tsDetail.Audit.MaxSeamDeltaE <= 6.0 {
		t.Fatalf("expected real pixel seam audit to measure high deltaE > 6.0, got %+v", tsDetail.Audit)
	}

	// 4. Budgets evaluation + CI BUD001-BUD004 gates.
	cfg, err := workspace.LoadConfig(wsDir)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Budgets = &workspace.BudgetsConfig{
		MaxTextureWidth:   32,
		MaxTextureHeight:  32,
		MaxTotalVramMB:    0.001,
		VRAMFormat:        budgets.FormatRGBA8,
		MaxAudioBankMB:    0.001,
		RequirePowerOfTwo: true,
	}
	if err := workspace.SaveConfig(wsDir, cfg); err != nil {
		t.Fatal(err)
	}
	bRep, err := application.EvaluateWorkspaceBudgets(ctx, slug)
	if err != nil {
		t.Fatalf("EvaluateWorkspaceBudgets: %v", err)
	}
	if bRep.Passed || bRep.FailCount == 0 || bRep.TextureCount == 0 || bRep.AudioCount == 0 {
		t.Fatalf("expected strict budgets to fail with texture and audio items, got %+v", bRep)
	}

	// 5. Audio OGG export reports clear structured tool_missing error when ffmpeg is absent.
	t.Setenv("PATH", "")
	_, oggErr := application.ExportAudioPack(ctx, slug, "sfx-w3", ExportAudioPackInput{
		Format: "ogg",
	})
	var appErr *domain.AppError
	if !errors.As(oggErr, &appErr) || appErr.Code != "tool_missing" {
		t.Fatalf("expected tool_missing AppError for OGG export without ffmpeg, got %v", oggErr)
	}
}
