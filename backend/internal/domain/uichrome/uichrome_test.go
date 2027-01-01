// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package uichrome

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/domain/palette"
)

func TestSampleChromeSpecDeterministicAndPassesAllGates(t *testing.T) {
	spec := SampleChromeSpec("", "", "", "")
	if spec.SchemaVersion != 1 {
		t.Fatalf("expected schemaVersion 1, got %d", spec.SchemaVersion)
	}
	if len(spec.Plates) != 3 {
		t.Fatalf("expected 3 starter plates, got %d", len(spec.Plates))
	}

	first, err := BakeAllPlates(spec, spec.RampHex)
	if err != nil {
		t.Fatalf("BakeAllPlates first run failed: %v", err)
	}
	second, err := BakeAllPlates(spec, spec.RampHex)
	if err != nil {
		t.Fatalf("BakeAllPlates second run failed: %v", err)
	}
	if len(first) != 6 || len(second) != 6 {
		t.Fatalf("expected 6 baked images (1+1+4 states), got %d and %d", len(first), len(second))
	}
	for i := range first {
		if first[i].SHA256 != second[i].SHA256 {
			t.Fatalf("non-deterministic SHA256 for %s/%s: %s vs %s", first[i].PlateID, first[i].State, first[i].SHA256, second[i].SHA256)
		}
		if !bytes.Equal(first[i].PNGBytes, second[i].PNGBytes) {
			t.Fatalf("non-deterministic PNG bytes for %s/%s", first[i].PlateID, first[i].State)
		}
	}

	report := AuditChromeSpec(spec, spec.RampHex)
	if !report.Passed || report.FailCount != 0 {
		t.Fatalf("expected SampleChromeSpec to pass all UIB001-UIB005 gates, got pass=%d fail=%d findings=%+v", report.PassCount, report.FailCount, report.Findings)
	}
	if report.PassCount == 0 || len(report.PlateResults) != 6 {
		t.Fatalf("unexpected report counts: pass=%d plateResults=%d", report.PassCount, len(report.PlateResults))
	}
	for _, pr := range report.PlateResults {
		if !pr.Passed {
			t.Fatalf("plate %s/%s failed audit: %+v", pr.PlateID, pr.State, pr.Failures)
		}
		if pr.Metrics.HorizontalSymmetryDiff > 0.5 {
			t.Fatalf("plate %s/%s symmetry diff unexpectedly high: %.3f", pr.PlateID, pr.State, pr.Metrics.HorizontalSymmetryDiff)
		}
		if pr.Metrics.EdgeOpaqueCoverage["top"] < 1.0 || pr.Metrics.EdgeOpaqueCoverage["bottom"] < 1.0 {
			t.Fatalf("plate %s/%s midpoint vertical coverage expected 100%%, got top=%.4f bottom=%.4f", pr.PlateID, pr.State, pr.Metrics.EdgeOpaqueCoverage["top"], pr.Metrics.EdgeOpaqueCoverage["bottom"])
		}
	}
}

func TestResolveRampFromPalettePassesAllGates(t *testing.T) {
	theme := palette.SampleThemeSpec("starter", "Starter Biomes")
	hexPattern := regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

	for _, biomeID := range []string{"", "meadow", "desert", "lava"} {
		ramp, ok := ResolveRampFromPalette(theme, biomeID)
		if !ok {
			t.Fatalf("ResolveRampFromPalette(%q) returned ok=false", biomeID)
		}
		for i, stop := range ramp {
			if !hexPattern.MatchString(stop) {
				t.Fatalf("biome %q stop %d invalid hex %q", biomeID, i, stop)
			}
		}

		spec := SampleChromeSpec("palette-chrome", "Palette Chrome", theme.ID, biomeID)
		spec.RampHex = ramp
		report := AuditChromeSpec(spec, ramp)
		if !report.Passed {
			t.Fatalf("biome %q resolved ramp failed UIB001-UIB005 audit: %+v", biomeID, report.Findings)
		}
	}

	if _, ok := ResolveRampFromPalette(theme, "missing-biome"); ok {
		t.Fatal("expected ok=false for unknown biome id")
	}
}

func TestAuditPNGDetectsViolations(t *testing.T) {
	opts := DefaultAuditOptions()
	bg := color.NRGBA{R: 21, G: 23, B: 28, A: 255}
	bright := color.NRGBA{R: 160, G: 170, B: 190, A: 255}

	t.Run("vanished dark bottom edge triggers UIB001", func(t *testing.T) {
		img := solidNRGBA(32, 32, bright)
		for y := 30; y < 32; y++ {
			for x := range 32 {
				img.SetNRGBA(x, y, bg)
			}
		}
		res := AuditPNG(img, "dark_bottom.png", opts)
		if res.Passed || !hasGateFailure(res.Failures, GateUIB001, "bottom edge") {
			t.Fatalf("expected UIB001 bottom edge failure, got passed=%v failures=%+v", res.Passed, res.Failures)
		}
	})

	t.Run("asymmetric left and right edges trigger UIB001", func(t *testing.T) {
		img := solidNRGBA(32, 32, bright)
		for y := range 32 {
			for x := range 2 {
				img.SetNRGBA(x, y, color.NRGBA{R: 240, G: 240, B: 240, A: 255})
				img.SetNRGBA(31-x, y, color.NRGBA{R: 60, G: 60, B: 70, A: 255})
			}
		}
		res := AuditPNG(img, "asymmetric.png", opts)
		if res.Passed || !hasGateFailure(res.Failures, GateUIB001, "symmetry") {
			t.Fatalf("expected UIB001 symmetry failure, got passed=%v failures=%+v", res.Passed, res.Failures)
		}
	})

	t.Run("open transparent top border triggers UIB003", func(t *testing.T) {
		img := solidNRGBA(32, 32, bright)
		for y := range 2 {
			for x := 8; x < 24; x++ {
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
			}
		}
		res := AuditPNG(img, "open_top.png", opts)
		if res.Passed || !hasGateFailure(res.Failures, GateUIB003, "top edge opaque coverage") {
			t.Fatalf("expected UIB003 top coverage failure, got passed=%v failures=%+v", res.Passed, res.Failures)
		}
	})

	t.Run("invalid margins L+R >= width trigger UIB005", func(t *testing.T) {
		img := solidNRGBA(32, 32, bright)
		marginOpts := opts
		marginOpts.Margins = &Margins{Left: 16, Top: 4, Right: 16, Bottom: 4}
		res := AuditPNG(img, "bad_margins.png", marginOpts)
		if res.Passed || !hasGateFailure(res.Failures, GateUIB005, "Horizontal margins") {
			t.Fatalf("expected UIB005 horizontal margin failure, got passed=%v failures=%+v", res.Passed, res.Failures)
		}
	})

	t.Run("too small image triggers UIB001", func(t *testing.T) {
		img := solidNRGBA(3, 3, bright)
		res := AuditPNG(img, "tiny.png", opts)
		if res.Passed || !hasGateFailure(res.Failures, GateUIB001, "too small") {
			t.Fatalf("expected UIB001 small-image failure, got passed=%v failures=%+v", res.Passed, res.Failures)
		}
	})
}

func TestCompileExportsDeterministicAndComplete(t *testing.T) {
	spec := SampleChromeSpec("forged-hud", "Forged HUD", "", "")
	artifactsA, err := CompileExports(spec, spec.RampHex, []string{TargetAll})
	if err != nil {
		t.Fatalf("CompileExports first run failed: %v", err)
	}
	artifactsB, err := CompileExports(spec, spec.RampHex, []string{TargetGodot, TargetPNG, TargetUnity, TargetUnreal, TargetCSS})
	if err != nil {
		t.Fatalf("CompileExports second run failed: %v", err)
	}
	// 6 PNGs + 6 .png.import + 6 StyleBoxTexture .tres + 1 combined _theme.tres + 1 ui_chrome_manifest.json + unity + unreal + css = 23 artifacts.
	if len(artifactsA) != 23 {
		t.Fatalf("expected 23 export artifacts, got %d", len(artifactsA))
	}
	if len(artifactsA) != len(artifactsB) {
		t.Fatalf("artifact count mismatch: %d vs %d", len(artifactsA), len(artifactsB))
	}

	byRel := make(map[string]ExportArtifact, len(artifactsA))
	for i := range artifactsA {
		if artifactsA[i].RelPath != artifactsB[i].RelPath || artifactsA[i].SHA256 != artifactsB[i].SHA256 {
			t.Fatalf("non-deterministic export at index %d: %+v vs %+v", i, artifactsA[i].RelPath, artifactsB[i].RelPath)
		}
		byRel[artifactsA[i].RelPath] = artifactsA[i]
	}

	imp, ok := byRel["forged-hud/button_primary_normal.png.import"]
	if !ok {
		t.Fatal("missing button_primary_normal.png.import artifact")
	}
	impText := string(imp.Data)
	if !strings.Contains(impText, "mipmaps/generate=false") || !strings.Contains(impText, "compress/mode=0") {
		t.Fatalf("expected lossless no-mipmap import settings, got:\n%s", impText)
	}

	btnTres, ok := byRel["forged-hud/button_primary_hover.tres"]
	if !ok {
		t.Fatal("missing button_primary_hover.tres artifact")
	}
	btnText := string(btnTres.Data)
	for _, want := range []string{
		`type="StyleBoxTexture"`,
		"texture_margin_left = 12.0",
		"texture_margin_top = 10.0",
		"texture_margin_right = 12.0",
		"texture_margin_bottom = 10.0",
		"content_margin_left = 14.0",
		"content_margin_top = 8.0",
		"content_margin_right = 14.0",
		"content_margin_bottom = 8.0",
	} {
		if !strings.Contains(btnText, want) {
			t.Fatalf("expected %q in StyleBoxTexture .tres:\n%s", want, btnText)
		}
	}

	themeTres, ok := byRel["forged-hud/forged-hud_theme.tres"]
	if !ok {
		t.Fatal("missing combined theme .tres artifact")
	}
	themeText := string(themeTres.Data)
	for _, want := range []string{
		`type="Theme"`,
		`ButtonPrimary/base_type = &"Button"`,
		`PanelRecessed/base_type = &"PanelContainer"`,
		`PanelElevated/base_type = &"PanelContainer"`,
		`Button/styles/normal = ExtResource(`,
		`ButtonPrimary/styles/hover_pressed = ExtResource(`,
		`ButtonPrimary/styles/focus = SubResource("StyleBoxFlat_button_primary_focus")`,
		`draw_center = false`,
		`ThemeTokens/colors/surface = Color(`,
		`ThemeTokens/constants/padding_md = 14`,
		`ThemeTokens/font_sizes/font_size_body = 16`,
	} {
		if !strings.Contains(themeText, want) {
			t.Fatalf("expected %q in combined theme .tres:\n%s", want, themeText)
		}
	}

	manifestArt, ok := byRel["forged-hud/ui_chrome_manifest.json"]
	if !ok {
		t.Fatal("missing ui_chrome_manifest.json artifact")
	}
	var manifest ChromeManifest
	if err := json.Unmarshal(manifestArt.Data, &manifest); err != nil {
		t.Fatalf("unmarshal ui_chrome_manifest.json: %v", err)
	}
	if manifest.ID != "forged-hud" || len(manifest.Plates) != 3 || manifest.ThemeTokens.Constants["padding_md"] != 14 {
		t.Fatalf("unexpected manifest payload: %+v", manifest)
	}
}

func TestHoverPressedAndHollowFocusBakeAuditAndExport(t *testing.T) {
	spec := SampleChromeSpec("full-states", "Full States Chrome", "", "")
	spec.Plates[2].States = []string{
		StateNormal,
		StateHover,
		StatePressed,
		StateHoverPressed,
		StateDisabled,
		StateFocus,
	}

	report := AuditChromeSpec(spec, spec.RampHex)
	if !report.Passed || report.FailCount != 0 {
		t.Fatalf("expected 6-state button plate to pass UIB001-UIB006, got fail=%d findings=%+v", report.FailCount, report.Findings)
	}
	foundUIB006 := false
	for _, f := range report.Findings {
		if f.Gate == GateUIB006 && f.Passed {
			foundUIB006 = true
			break
		}
	}
	if !foundUIB006 {
		t.Fatalf("expected passing UIB006 finding for hollow focus state, got %+v", report.Findings)
	}

	// Filled focus image must fail UIB006.
	solidFocus := solidNRGBA(64, 48, color.NRGBA{R: 200, G: 210, B: 230, A: 255})
	failFinding := auditFocusHollowUIB006(solidFocus, "button_primary", StateFocus)
	if failFinding.Passed {
		t.Fatalf("expected solid focus image to fail UIB006, got %+v", failFinding)
	}

	artifacts, err := CompileExports(spec, spec.RampHex, []string{TargetPNG, TargetGodot})
	if err != nil {
		t.Fatalf("CompileExports failed: %v", err)
	}
	var themeBody string
	foundHoverPressedTres := false
	foundFocusTres := false
	for _, a := range artifacts {
		if strings.HasSuffix(a.RelPath, "button_primary_hover_pressed.tres") {
			foundHoverPressedTres = true
		}
		if strings.HasSuffix(a.RelPath, "button_primary_focus.tres") {
			foundFocusTres = true
		}
		if strings.HasSuffix(a.RelPath, "_theme.tres") {
			themeBody = string(a.Data)
		}
	}
	if !foundHoverPressedTres || !foundFocusTres {
		t.Fatalf("expected explicit hover_pressed and focus .tres exports (hp=%v focus=%v)", foundHoverPressedTres, foundFocusTres)
	}
	if !strings.Contains(themeBody, `ButtonPrimary/styles/hover_pressed = ExtResource(`) ||
		!strings.Contains(themeBody, `ButtonPrimary/styles/focus = ExtResource(`) {
		t.Fatalf("expected explicit ExtResource mappings for hover_pressed and focus:\n%s", themeBody)
	}

	// Tab plate with normal + focus + hover_pressed must map focus to tab_focus without overwriting tab_unselected.
	tabSpec := SampleChromeSpec("tab-states", "Tab States Chrome", "", "")
	tabSpec.Plates = []PlateSpec{
		{
			ID:             "nav_tab",
			Name:           "Nav Tab",
			Kind:           KindTab,
			Width:          64,
			Height:         48,
			Margins:        Margins{Left: 12, Top: 10, Right: 12, Bottom: 10},
			ContentMargins: Margins{Left: 12, Top: 8, Right: 12, Bottom: 8},
			CornerChamfer:  4,
			BevelWidth:     3,
			GrainStrength:  0.02,
			States:         []string{StateNormal, StateHover, StatePressed, StateHoverPressed, StateDisabled, StateFocus},
		},
	}
	tabArtifacts, err := CompileExports(tabSpec, tabSpec.RampHex, []string{TargetGodot})
	if err != nil {
		t.Fatalf("CompileExports tabSpec failed: %v", err)
	}
	var tabTheme string
	for _, a := range tabArtifacts {
		if strings.HasSuffix(a.RelPath, "_theme.tres") {
			tabTheme = string(a.Data)
		}
	}
	if strings.Count(tabTheme, "NavTab/styles/tab_unselected = ") != 1 ||
		!strings.Contains(tabTheme, "NavTab/styles/tab_focus = ExtResource(") {
		t.Fatalf("expected unique tab_unselected and explicit tab_focus mapping:\n%s", tabTheme)
	}
}

func TestSchemaFilesIdenticalAndSpecJSONRoundTrip(t *testing.T) {
	spec := SampleChromeSpec("starter-chrome", "Starter Forged Chrome", "starter", "meadow")
	raw, err := json.Marshal(spec)
	if err != nil {
		t.Fatalf("marshal SampleChromeSpec: %v", err)
	}
	var decoded ChromeSpec
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal SampleChromeSpec: %v", err)
	}
	if decoded.ID != spec.ID || len(decoded.Plates) != len(spec.Plates) || decoded.RampHex != spec.RampHex {
		t.Fatalf("JSON round-trip mismatch: %+v vs %+v", decoded, spec)
	}

	rootSchema, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "schemas", "ui-chrome.v1.schema.json"))
	if err != nil {
		t.Fatalf("read root schema: %v", err)
	}
	embedSchema, err := os.ReadFile(filepath.Join("..", "..", "schemas", "files", "ui-chrome.v1.schema.json"))
	if err != nil {
		t.Fatalf("read embedded schema: %v", err)
	}
	if !bytes.Equal(rootSchema, embedSchema) {
		t.Fatal("root and embedded ui-chrome.v1.schema.json files differ")
	}
}

func solidNRGBA(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func hasGateFailure(failures []GateFinding, gate, substr string) bool {
	for _, f := range failures {
		if f.Gate == gate && strings.Contains(f.Message, substr) {
			return true
		}
	}
	return false
}
