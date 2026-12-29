// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/domain/recipe"
	"github.com/GeWuYou/GForge/internal/domain/typography"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func newWave4TestApp(t *testing.T, slug string) (*App, string, string) {
	t.Helper()
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	broker := realtime.NewBroker()
	t.Cleanup(broker.Close)

	tmp := t.TempDir()
	application := New(Config{
		Build:  BuildInfo{Version: "0.15.0-test"},
		Paths:  daemon.ResolvePaths(tmp, tmp),
		Store:  st,
		Broker: broker,
	})
	t.Cleanup(application.Close)

	wsDir := t.TempDir()
	ws, err := application.RegisterWorkspace(ctx, RegisterWorkspaceInput{
		Path: wsDir, Slug: slug, Name: "Wave4 Test WS", InitIfMissing: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return application, ws.Slug, wsDir
}

func writeChromaSpritePNG(t *testing.T, absPath string, w, h int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(absPath), 0o750); err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	bg := color.NRGBA{R: 0, G: 255, B: 0, A: 255}
	fg1 := color.NRGBA{R: 220, G: 70, B: 50, A: 255}
	fg2 := color.NRGBA{R: 40, G: 110, B: 210, A: 255}
	for y := range h {
		for x := range w {
			c := bg
			if x >= 4 && x < w-4 && y >= 4 && y < h-4 {
				if x < w/2 {
					c = fg1
				} else {
					c = fg2
				}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(absPath, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestWave4TypographyL10nSubsetAndMSDFExport(t *testing.T) {
	ctx := context.Background()
	t.Setenv("PATH", "") // exercise seamless pure-Go MSDF fallback
	application, slug, wsDir := newWave4TestApp(t, "w4-typo")

	detail, err := application.CreateSampleTypography(ctx, slug, "hud-msdf", "HUD MSDF Font")
	if err != nil {
		t.Fatalf("CreateSampleTypography: %v", err)
	}

	csvTable := "key,en,de-DE,ja-JP\ngreet,Hello {name},Hallo {name},こんにちは{name}\nplay,Play,Spielen,プレイ\n"
	impRes, err := application.ImportTypographyL10n(ctx, slug, detail.Spec.ID, ImportTypographyL10nInput{
		Filename: "strings.csv",
		RawText:  csvTable,
	})
	if err != nil {
		t.Fatalf("ImportTypographyL10n CSV: %v", err)
	}
	if impRes.ImportedLocales != 3 || impRes.ImportedKeys != 2 {
		t.Fatalf("unexpected import counts: locales=%d keys=%d", impRes.ImportedLocales, impRes.ImportedKeys)
	}

	jsonTable := `{"en":{"play":"Play Now"},"fr-FR":{"play":"Jouer"}}`
	impJSON, err := application.ImportTypographyL10n(ctx, slug, detail.Spec.ID, ImportTypographyL10nInput{
		Filename:      "extra.json",
		ContentBase64: base64.StdEncoding.EncodeToString([]byte(jsonTable)),
	})
	if err != nil {
		t.Fatalf("ImportTypographyL10n JSON: %v", err)
	}
	if impJSON.ImportedLocales != 2 || impJSON.ImportedKeys != 1 {
		t.Fatalf("unexpected JSON import counts: %+v", impJSON)
	}

	// External localization table referenced in spec.LocalizationTablePaths.
	l10nRel := "l10n/extra.csv"
	l10nAbs := filepath.Join(wsDir, l10nRel)
	if err := os.MkdirAll(filepath.Dir(l10nAbs), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(l10nAbs, []byte("key,en,es-ES\nwin,Victory,Victoria\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	spec := impJSON.Detail.Spec
	spec.LocalizationTablePaths = []string{l10nRel}
	if _, err := application.SaveTypography(ctx, slug, spec.ID, spec); err != nil {
		t.Fatalf("SaveTypography with l10n table: %v", err)
	}

	// Compute subset + apply MSDF + multi-page settings.
	multi := true
	maxDim := 512
	subRes, err := application.ComputeTypographySubset(ctx, slug, spec.ID, SubsetTypographyInput{
		Apply:        true,
		AtlasMode:    typography.AtlasModeMSDF,
		MultiPage:    &multi,
		MaxAtlasSize: &maxDim,
	})
	if err != nil {
		t.Fatalf("ComputeTypographySubset: %v", err)
	}
	if subRes.Plan.SubsetGlyphCount == 0 || subRes.Detail == nil {
		t.Fatalf("expected non-empty subset plan and saved detail: %+v", subRes)
	}
	if subRes.Detail.Spec.AtlasMode != typography.AtlasModeMSDF || !subRes.Detail.Spec.MultiPage || subRes.Detail.Spec.MaxAtlasSize != 512 {
		t.Fatalf("expected MSDF/multiPage/512 persisted, got %+v", subRes.Detail.Spec)
	}

	// Export MSDF atlas and check graph indexing of LocalizationTablePaths.
	expRes, err := application.ExportTypography(ctx, slug, spec.ID, ExportTypographyInput{
		Targets: []string{typography.TargetBMFont, typography.TargetGodot},
	})
	if err != nil {
		t.Fatalf("ExportTypography MSDF: %v", err)
	}
	if len(expRes.Artifacts) < 3 {
		t.Fatalf("expected atlas + bmfont + godot artifacts, got %d", len(expRes.Artifacts))
	}

	g, err := application.GetWorkspaceGraph(ctx, slug)
	if err != nil {
		t.Fatalf("GetWorkspaceGraph: %v", err)
	}
	foundL10nEdge := false
	for _, e := range g.Edges {
		if e.Relation == "l10n->typography" && !e.Broken {
			foundL10nEdge = true
			break
		}
	}
	if !foundL10nEdge {
		t.Fatalf("expected l10n->typography edge in workspace graph, got edges=%+v", g.Edges)
	}
}

func TestWave4PaletteSwapLUTAndStaging(t *testing.T) {
	ctx := context.Background()
	application, slug, wsDir := newWave4TestApp(t, "w4-swap")

	palSpec := DefaultSamplePalette("hero-pal", "Hero Biomes")
	if _, err := application.SavePalette(ctx, slug, palSpec.ID, palSpec); err != nil {
		t.Fatalf("SavePalette: %v", err)
	}
	srcRel := "assets/raw/knight.png"
	writeChromaSpritePNG(t, filepath.Join(wsDir, srcRel), 24, 24)

	includeShaders := true
	bakePreviews := true
	res, err := application.GeneratePaletteSwapLUT(ctx, slug, palSpec.ID, GeneratePaletteSwapLUTInput{
		InputPath:      srcRel,
		AssetID:        "knight",
		MaxColors:      16,
		IncludeShaders: &includeShaders,
		BakePreviews:   &bakePreviews,
		CreateDelivery: true,
	})
	if err != nil {
		t.Fatalf("GeneratePaletteSwapLUT: %v", err)
	}
	if res.Manifest.ColorCount < 2 || res.Manifest.LUTHeight < 2 {
		t.Fatalf("unexpected swap manifest dimensions: %+v", res.Manifest)
	}
	if res.IndexedPreviewURL == "" || res.LUTPreviewURL == "" || len(res.SkinPreviews) == 0 {
		t.Fatalf("expected staged preview URLs, got indexed=%q lut=%q skins=%d",
			res.IndexedPreviewURL, res.LUTPreviewURL, len(res.SkinPreviews))
	}
	if res.Delivery == nil || res.ProvenancePath == "" {
		t.Fatalf("expected delivery and provenance path, got delivery=%v prov=%q", res.Delivery, res.ProvenancePath)
	}

	// Verify StageAssets streams cleanly via StreamingBlobStore.PutReader.
	batch, err := application.StageAssets(ctx, slug, StageAssetsInput{
		Domain: DomainSprite,
		Title:  "Streamed Candidate",
		Files:  []string{filepath.Join(wsDir, srcRel)},
		Mode:   "copy",
	})
	if err != nil {
		t.Fatalf("StageAssets streaming copy: %v", err)
	}
	if len(batch.Items) != 1 || batch.Items[0].SHA256 == "" || batch.Items[0].ByteSize <= 0 {
		t.Fatalf("unexpected staged batch item: %+v", batch.Items)
	}
}

func TestWave4BuildCacheSyncPushPullPrune(t *testing.T) {
	ctx := context.Background()
	application, slug, _ := newWave4TestApp(t, "w4-cache")

	palSpec := DefaultSamplePalette("cache-pal", "Cache Palette")
	if _, err := application.SavePalette(ctx, slug, palSpec.ID, palSpec); err != nil {
		t.Fatal(err)
	}
	buildRes, err := application.RunWorkspaceBuild(ctx, slug, RunBuildInput{})
	if err != nil {
		t.Fatalf("RunWorkspaceBuild: %v", err)
	}
	if !buildRes.Passed || buildRes.Executed == 0 {
		t.Fatalf("expected executed build step, got %+v", buildRes)
	}

	status, err := application.GetBuildCacheStatus(ctx, slug)
	if err != nil {
		t.Fatalf("GetBuildCacheStatus: %v", err)
	}
	if status.Stats.EntryCount == 0 || len(status.Entries) == 0 {
		t.Fatalf("expected cached entries after build, got %+v", status)
	}

	remoteURI := "repo://.gforge/team-cas"
	push1, err := application.PushBuildCache(ctx, slug, remoteURI)
	if err != nil {
		t.Fatalf("PushBuildCache #1: %v", err)
	}
	if push1.Report.EntriesSynced == 0 || push1.Report.BlobsUploaded == 0 {
		t.Fatalf("expected uploaded entries & blobs, got %+v", push1.Report)
	}

	// Second push skips already-present blobs via RemoteStatCAS.Stat.
	push2, err := application.PushBuildCache(ctx, slug, remoteURI)
	if err != nil {
		t.Fatalf("PushBuildCache #2: %v", err)
	}
	if push2.Report.BlobsUploaded != 0 || push2.Report.BlobsSkipped == 0 {
		t.Fatalf("expected RemoteStatCAS to skip uploaded blobs, got %+v", push2.Report)
	}

	// Dry-run prune leaves cache intact; execute prune with maxBytes=1 evicts entries.
	dryPrune, err := application.PruneBuildCache(ctx, slug, PruneBuildCacheInput{MaxBytes: 1, DryRun: true})
	if err != nil {
		t.Fatalf("PruneBuildCache dry-run: %v", err)
	}
	if !dryPrune.Report.DryRun || dryPrune.Report.EntriesRemoved == 0 {
		t.Fatalf("expected dry-run prune candidate, got %+v", dryPrune.Report)
	}
	execPrune, err := application.PruneBuildCache(ctx, slug, PruneBuildCacheInput{MaxBytes: 1, DryRun: false})
	if err != nil {
		t.Fatalf("PruneBuildCache execute: %v", err)
	}
	if execPrune.Report.DryRun || execPrune.Report.EntriesRemoved == 0 {
		t.Fatalf("expected entries removed, got %+v", execPrune.Report)
	}

	// Pull restores entries for the current build plan from remote CAS.
	pullRes, err := application.PullBuildCache(ctx, slug, remoteURI, "", nil)
	if err != nil {
		t.Fatalf("PullBuildCache: %v", err)
	}
	if pullRes.Report.EntriesSynced == 0 || pullRes.Report.BlobsDownloaded == 0 {
		t.Fatalf("expected pulled entries & blobs, got %+v", pullRes.Report)
	}
}

func TestWave4RecipeCRUDExecuteGraphAndBuildStep(t *testing.T) {
	ctx := context.Background()
	application, slug, wsDir := newWave4TestApp(t, "w4-recipe")

	palSpec := DefaultSamplePalette("rc-pal", "Recipe Palette")
	if _, err := application.SavePalette(ctx, slug, palSpec.ID, palSpec); err != nil {
		t.Fatal(err)
	}
	srcRel := "assets/raw/character.png"
	writeChromaSpritePNG(t, filepath.Join(wsDir, srcRel), 32, 32)

	sample, err := application.CreateSampleRecipe(ctx, slug, "hero-clean", "Hero Cleanup")
	if err != nil {
		t.Fatalf("CreateSampleRecipe: %v", err)
	}
	if len(sample.TopologicalOrder) != 5 {
		t.Fatalf("expected 5 nodes in topological order, got %v", sample.TopologicalOrder)
	}
	if !strings.HasSuffix(sample.StudioURL, "/w/"+slug+"/pipeline/hero-clean") {
		t.Fatalf("expected recipe studioUrl to point to /w/%s/pipeline/hero-clean, got %q", slug, sample.StudioURL)
	}

	// Add a palette_remap node referencing the workspace palette.
	spec := sample.Spec
	spec.Nodes = append(spec.Nodes, recipe.RecipeNode{
		ID:     "remap",
		Op:     recipe.OpPaletteRemap,
		Label:  "Biome Palette Remap",
		Params: map[string]any{"paletteId": palSpec.ID, "dither": "bayer4"},
	})
	spec.Edges = append(spec.Edges, recipe.RecipeEdge{From: "outline", To: "remap"})
	spec.Outputs = append(spec.Outputs, recipe.RecipeOutput{NodeID: "remap", Name: "hero_remapped.png", Format: "png"})
	saved, err := application.SaveRecipe(ctx, slug, spec.ID, spec)
	if err != nil {
		t.Fatalf("SaveRecipe: %v", err)
	}
	if len(saved.Spec.Nodes) != 6 {
		t.Fatalf("expected 6 nodes, got %d", len(saved.Spec.Nodes))
	}

	list, err := application.ListRecipes(ctx, slug)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListRecipes: err=%v len=%d", err, len(list))
	}

	// Dry run evaluates digests without writing files.
	dryRes, err := application.ExecuteRecipe(ctx, slug, spec.ID, ExecuteRecipeInput{DryRun: true, TargetNodeID: "remap"})
	if err != nil {
		t.Fatalf("ExecuteRecipe dry-run: %v", err)
	}
	if !dryRes.DryRun || len(dryRes.NodeResults) != 5 || len(dryRes.Outputs) != 0 {
		t.Fatalf("unexpected dry-run result: %+v", dryRes)
	}

	// PreviewOnly renders and stages real PNG previews without writing disk exports, provenance, or deliveries.
	previewRes, err := application.ExecuteRecipe(ctx, slug, spec.ID, ExecuteRecipeInput{
		TargetNodeID:   "remap",
		PreviewOnly:    true,
		DryRun:         false,
		CreateDelivery: true,
	})
	if err != nil {
		t.Fatalf("ExecuteRecipe preview-only: %v", err)
	}
	if previewRes.DryRun || !previewRes.Passed || previewRes.ProvenancePath != "" || previewRes.Delivery != nil {
		t.Fatalf("unexpected preview-only envelope: dryRun=%v passed=%v prov=%q deliv=%v",
			previewRes.DryRun, previewRes.Passed, previewRes.ProvenancePath, previewRes.Delivery)
	}
	var remapPreview RecipeNodeResultView
	for _, nr := range previewRes.NodeResults {
		if nr.NodeID == "remap" {
			remapPreview = nr
		}
	}
	if remapPreview.Skipped || remapPreview.Width == 0 || remapPreview.Height == 0 || remapPreview.PreviewURL == "" {
		t.Fatalf("expected preview-only target node to render & stage PNG preview, got %+v", remapPreview)
	}
	for _, out := range previewRes.Outputs {
		if out.Path != "" {
			t.Fatalf("expected preview-only output to skip disk write, got path=%q", out.Path)
		}
	}
	exportDir := filepath.Join(wsDir, "exports", "gforge", "recipes", spec.ID)
	if _, statErr := os.Stat(exportDir); !os.IsNotExist(statErr) {
		t.Fatalf("expected preview-only not to create export dir %s, statErr=%v", exportDir, statErr)
	}
	if _, statErr := os.Stat(filepath.Join(wsDir, "SOURCE.md")); !os.IsNotExist(statErr) {
		t.Fatalf("expected preview-only not to write SOURCE.md, statErr=%v", statErr)
	}

	// Full execution stages node previews and writes outputs + provenance.
	execRes, err := application.ExecuteRecipe(ctx, slug, spec.ID, ExecuteRecipeInput{CreateDelivery: true})
	if err != nil {
		t.Fatalf("ExecuteRecipe full: %v", err)
	}
	if len(execRes.Outputs) != 3 || execRes.ProvenancePath == "" || execRes.Delivery == nil {
		t.Fatalf("unexpected full execution result: outputs=%d prov=%q deliv=%v",
			len(execRes.Outputs), execRes.ProvenancePath, execRes.Delivery)
	}
	hasPreview := false
	for _, nr := range execRes.NodeResults {
		if nr.PreviewURL != "" {
			hasPreview = true
			break
		}
	}
	if !hasPreview {
		t.Fatal("expected at least one staged node previewUrl")
	}

	// Graph indexes recipe source_image, palette_remap, and recipe-exports provenance.
	g, err := application.GetWorkspaceGraph(ctx, slug)
	if err != nil {
		t.Fatalf("GetWorkspaceGraph: %v", err)
	}
	hasSrcEdge, hasPalEdge := false, false
	for _, e := range g.Edges {
		if e.Relation == "source->recipe" && !e.Broken {
			hasSrcEdge = true
		}
		if e.Relation == "palette->recipe" && !e.Broken {
			hasPalEdge = true
		}
	}
	if !hasSrcEdge || !hasPalEdge {
		t.Fatalf("expected source->recipe and palette->recipe edges, got %+v", g.Edges)
	}

	// Verify build pipeline supports domain = "recipe" step.
	cfgPath := filepath.Join(wsDir, "gforge.toml")
	cfgRaw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	stepTOML := "\n[[build.steps]]\nid = \"run-recipes\"\ndomain = \"recipe\"\naction = \"export\"\ntargetId = \"hero-clean\"\n"
	if err := os.WriteFile(cfgPath, append(cfgRaw, []byte(stepTOML)...), 0o600); err != nil {
		t.Fatal(err)
	}
	bRes, err := application.RunWorkspaceBuild(ctx, slug, RunBuildInput{Target: "run-recipes"})
	if err != nil {
		t.Fatalf("RunWorkspaceBuild recipe step: %v", err)
	}
	if !bRes.Passed || bRes.Executed != 1 || len(bRes.Artifacts) == 0 {
		t.Fatalf("unexpected recipe build result: %+v", bRes)
	}
	if !strings.Contains(bRes.Artifacts[0], "hero") && !strings.Contains(bRes.Artifacts[0], "sprite_clean") && !strings.Contains(bRes.Artifacts[0], "layer_audit") {
		t.Fatalf("unexpected recipe build artifacts: %v", bRes.Artifacts)
	}

	if err := application.DeleteRecipe(ctx, slug, spec.ID); err != nil {
		t.Fatalf("DeleteRecipe: %v", err)
	}
}
