// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package palette

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func TestBuildPaletteSwapLUTExactAndAutoBiomeSkins(t *testing.T) {
	spec := SampleThemeSpec("hero-themes", "Hero Themes")

	// Build a 4x4 sprite with 3 opaque colors + transparent border.
	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	c1 := color.NRGBA{R: 40, G: 160, B: 60, A: 255}
	c2 := color.NRGBA{R: 220, G: 180, B: 90, A: 200}
	c3 := color.NRGBA{R: 30, G: 40, B: 90, A: 255}
	src.SetNRGBA(1, 1, c1)
	src.SetNRGBA(2, 1, c2)
	src.SetNRGBA(1, 2, c3)
	src.SetNRGBA(2, 2, c1)

	res, err := BuildPaletteSwapLUT(spec, src, SwapLUTOptions{
		AssetID:        "knight",
		MaxColors:      64,
		IncludeSkinPNG: true,
		IncludeGodot:   true,
		IncludeUnity:   true,
	})
	if err != nil {
		t.Fatalf("BuildPaletteSwapLUT: %v", err)
	}

	if res.Manifest.ColorCount != 3 || res.Manifest.SkinCount != 3 {
		t.Fatalf("expected 3 colors and 3 auto-derived biome skins, got %+v", res.Manifest)
	}
	if res.Manifest.LUTWidth != 3 || res.Manifest.LUTHeight != 4 {
		t.Fatalf("expected LUT 3x4 (base + 3 skins), got %dx%d", res.Manifest.LUTWidth, res.Manifest.LUTHeight)
	}

	byTarget := make(map[string][]ExportArtifact)
	for _, a := range res.Artifacts {
		byTarget[a.Target] = append(byTarget[a.Target], a)
	}
	if len(byTarget["swap_indexed"]) != 1 || len(byTarget["swap_lut"]) != 1 || len(byTarget["swap_manifest"]) != 1 {
		t.Fatalf("missing core swap artifacts: %v", byTarget)
	}
	if len(byTarget["swap_skin"]) != 3 {
		t.Fatalf("expected 3 baked skin PNGs, got %d", len(byTarget["swap_skin"]))
	}
	if len(byTarget[TargetGodot]) != 1 || !strings.Contains(string(byTarget[TargetGodot][0].Data), "filter_nearest") {
		t.Fatalf("expected Godot nearest-texel swap shader")
	}
	if len(byTarget[TargetUnity]) != 1 || !strings.Contains(string(byTarget[TargetUnity][0].Data), "sampler_PointClamp") {
		t.Fatalf("expected Unity URP PointClamp swap shader")
	}

	// Verify indexed PNG preserves original alpha and stores palette index in R=G=B.
	idxImg, err := png.Decode(bytes.NewReader(byTarget["swap_indexed"][0].Data))
	if err != nil {
		t.Fatalf("decode indexed png: %v", err)
	}
	lutImg, err := png.Decode(bytes.NewReader(byTarget["swap_lut"][0].Data))
	if err != nil {
		t.Fatalf("decode lut png: %v", err)
	}
	px := color.NRGBAModel.Convert(idxImg.At(2, 1)).(color.NRGBA)
	if px.A != 200 || px.R != px.G || px.G != px.B {
		t.Fatalf("unexpected indexed pixel at (2,1): %+v", px)
	}
	lutBase := color.NRGBAModel.Convert(lutImg.At(int(px.R), 0)).(color.NRGBA)
	if lutBase.R != c2.R || lutBase.G != c2.G || lutBase.B != c2.B {
		t.Fatalf("row 0 LUT lookup mismatch: got %+v want %+v", lutBase, c2)
	}
	// Transparent corner must remain transparent.
	corner := color.NRGBAModel.Convert(idxImg.At(0, 0)).(color.NRGBA)
	if corner.A != 0 {
		t.Fatalf("expected transparent corner alpha=0, got %+v", corner)
	}

	// Determinism check.
	res2, err := BuildPaletteSwapLUT(spec, src, SwapLUTOptions{AssetID: "knight"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Artifacts[1].SHA256 != res2.Artifacts[1].SHA256 {
		t.Fatalf("non-deterministic swap LUT SHA256: %s vs %s", res.Artifacts[1].SHA256, res2.Artifacts[1].SHA256)
	}
}

func TestBuildPaletteSwapLUTQuantizationAndExplicitRemap(t *testing.T) {
	// 16x16 gradient = 256 unique colors -> quantized deterministically to MaxColors=16.
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 16), G: uint8(y * 16), B: 128, A: 255})
		}
	}

	res, err := BuildPaletteSwapLUT(BiomeThemeSpec{}, src, SwapLUTOptions{
		AssetID:   "slime",
		MaxColors: 16,
		Skins: []SwapSkinSpec{
			{
				ID:          "toxic",
				Name:        "Toxic Slime",
				HueShiftDeg: 90,
				SatMult:     1.2,
				LightShift:  0.05,
			},
		},
	})
	if err != nil {
		t.Fatalf("BuildPaletteSwapLUT quantized: %v", err)
	}
	if res.Manifest.ColorCount == 0 || res.Manifest.ColorCount > 16 {
		t.Fatalf("expected <=16 quantized colors, got %d", res.Manifest.ColorCount)
	}
	if res.Manifest.SkinCount != 1 || res.Manifest.LUTHeight != 2 {
		t.Fatalf("expected 1 explicit skin (height 2), got %+v", res.Manifest)
	}

	// Test explicit exact hex Remap.
	single := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	single.SetNRGBA(0, 0, color.NRGBA{R: 0xFF, G: 0x00, B: 0x00, A: 255})
	remapRes, err := BuildPaletteSwapLUT(BiomeThemeSpec{}, single, SwapLUTOptions{
		AssetID: "gem",
		Skins: []SwapSkinSpec{
			{ID: "sapphire", Remap: map[string]string{"#ff0000": "#0044FF"}},
		},
	})
	if err != nil {
		t.Fatalf("BuildPaletteSwapLUT remap: %v", err)
	}
	if remapRes.Manifest.Rows[1].Colors[0] != "#0044FF" {
		t.Fatalf("expected exact remapped hex #0044FF, got %s", remapRes.Manifest.Rows[1].Colors[0])
	}
}
