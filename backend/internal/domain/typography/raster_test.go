// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package typography

import (
	"bytes"
	"encoding/json"
	"image/png"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
)

func TestRasterizeGlyphAtlasWithRealTTFAndFallback(t *testing.T) {
	spec := SampleTypographySpec("hud-sdf", "HUD SDF Font")
	spec.BaseSizePx = 24
	spec.SDFSpreadPx = 4
	spec.AvailableGlyphs = "ABCabc0123 !?"

	// 1. Real TTF parsing via opentype + exact 2D EDT SDF rasterization.
	ttfAtlas, err := RasterizeGlyphAtlas(spec, goregular.TTF)
	if err != nil {
		t.Fatalf("RasterizeGlyphAtlas with goregular TTF: %v", err)
	}
	if !ttfAtlas.UsedFont {
		t.Fatal("expected UsedFont=true when TTF bytes provided")
	}
	if ttfAtlas.Width&(ttfAtlas.Width-1) != 0 || ttfAtlas.Height&(ttfAtlas.Height-1) != 0 {
		t.Fatalf("expected POT atlas dimensions, got %dx%d", ttfAtlas.Width, ttfAtlas.Height)
	}
	if len(ttfAtlas.Glyphs) != len(dedupeRunes(spec.AvailableGlyphs)) {
		t.Fatalf("glyph count mismatch: got %d", len(ttfAtlas.Glyphs))
	}
	img, err := png.Decode(bytes.NewReader(ttfAtlas.PNGBytes))
	if err != nil {
		t.Fatalf("decode rasterized SDF PNG: %v", err)
	}
	if img.Bounds().Dx() != ttfAtlas.Width || img.Bounds().Dy() != ttfAtlas.Height {
		t.Fatalf("decoded PNG size %v != atlas %dx%d", img.Bounds(), ttfAtlas.Width, ttfAtlas.Height)
	}

	// Verify SDF values span both sides of the 128 iso-contour (inside > 128, outside halo 1..120).
	hasInside, hasHalo := false, false
	for _, g := range ttfAtlas.Glyphs {
		if g.Rune != 'A' {
			continue
		}
		for y := g.Y; y < g.Y+g.Height; y++ {
			for x := g.X; x < g.X+g.Width; x++ {
				_, _, _, a16 := img.At(x, y).RGBA()
				a := uint8(a16 >> 8)
				if a > 128 {
					hasInside = true
				}
				if a > 10 && a < 120 {
					hasHalo = true
				}
			}
		}
	}
	if !hasInside || !hasHalo {
		t.Fatalf("expected smooth SDF gradient across 128 contour on glyph 'A' (hasInside=%v, hasHalo=%v)", hasInside, hasHalo)
	}

	// Verify exact 2D EDT SDF dynamic range on a 24x24 buffer containing a 12x12 solid core.
	const side = 24
	mask := make([]bool, side*side)
	for y := 6; y < 18; y++ {
		for x := 6; x < 18; x++ {
			mask[y*side+x] = true
		}
	}
	sdf := binaryMaskToSDF(mask, side, side, 4)
	if sdf[12*side+12] != 255 {
		t.Fatalf("expected deep interior SDF pixel = 255, got %d", sdf[12*side+12])
	}
	if sdf[0] != 0 {
		t.Fatalf("expected far exterior SDF pixel = 0, got %d", sdf[0])
	}
	if sdf[6*side+12] <= 128 || sdf[5*side+12] >= 128 {
		t.Fatalf("expected iso-contour straddling edge 128, got inside=%d outside=%d", sdf[6*side+12], sdf[5*side+12])
	}

	// Verify deterministic output.
	ttfAtlas2, err := RasterizeGlyphAtlas(spec, goregular.TTF)
	if err != nil {
		t.Fatalf("second RasterizeGlyphAtlas: %v", err)
	}
	if ttfAtlas.SHA256 != ttfAtlas2.SHA256 {
		t.Fatalf("non-deterministic SDF atlas SHA256: %s vs %s", ttfAtlas.SHA256, ttfAtlas2.SHA256)
	}

	// 2. Procedural fallback when fontBytes is empty.
	fallbackAtlas, err := RasterizeGlyphAtlas(spec, nil)
	if err != nil {
		t.Fatalf("RasterizeGlyphAtlas fallback: %v", err)
	}
	if fallbackAtlas.UsedFont || len(fallbackAtlas.PNGBytes) == 0 || fallbackAtlas.SHA256 == "" {
		t.Fatalf("unexpected fallback atlas: usedFont=%v pngLen=%d", fallbackAtlas.UsedFont, len(fallbackAtlas.PNGBytes))
	}

	// 3. Invalid font bytes fail cleanly.
	if _, err := RasterizeGlyphAtlas(spec, []byte("not-a-font")); err == nil {
		t.Fatal("expected invalid font bytes to return error")
	}
}

func TestCompileExportsWithFontProducesAtlasAndMetrics(t *testing.T) {
	spec := SampleTypographySpec("hud-main", "HUD Main")
	spec.AvailableGlyphs = "ABCDEF012345"

	arts, err := CompileExportsWithFont(spec, []string{"all"}, goregular.TTF)
	if err != nil {
		t.Fatalf("CompileExportsWithFont: %v", err)
	}
	// atlas PNG + bmfont + godot + unity + css = 5 artifacts.
	if len(arts) != 5 {
		t.Fatalf("expected 5 artifacts (atlas+bmfont+godot+unity+css), got %d", len(arts))
	}
	if arts[0].RelPath != "hud-main/hud-main_atlas.png" {
		t.Fatalf("expected first artifact to be atlas PNG, got %s", arts[0].RelPath)
	}
	if !strings.Contains(string(arts[1].Data), "hud-main_atlas.png") {
		t.Fatalf("expected BMFont .fnt referencing atlas png:\n%s", string(arts[1].Data))
	}

	var godotDoc map[string]any
	if err := json.Unmarshal(arts[2].Data, &godotDoc); err != nil {
		t.Fatalf("unmarshal godot font json: %v", err)
	}
	if godotDoc["atlasFile"] != "hud-main_atlas.png" || godotDoc["atlasWidth"] == nil || godotDoc["glyphs"] == nil {
		t.Fatalf("missing atlas fields in godot json: %+v", godotDoc)
	}

	var unityDoc map[string]any
	if err := json.Unmarshal(arts[3].Data, &unityDoc); err != nil {
		t.Fatalf("unmarshal unity tmp json: %v", err)
	}
	if unityDoc["atlasWidth"] == nil || unityDoc["atlasHeight"] == nil || unityDoc["glyphRects"] == nil {
		t.Fatalf("missing atlas fields in unity json: %+v", unityDoc)
	}

	// CSS-only export should not generate an atlas PNG.
	cssOnly, err := CompileExportsWithFont(spec, []string{TargetCSS}, nil)
	if err != nil {
		t.Fatalf("CompileExportsWithFont css only: %v", err)
	}
	if len(cssOnly) != 1 || cssOnly[0].Target != TargetCSS {
		t.Fatalf("expected 1 CSS artifact, got %+v", cssOnly)
	}
}
