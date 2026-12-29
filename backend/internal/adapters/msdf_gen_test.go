// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"path/filepath"
	"testing"

	"github.com/GeWuYou/GForge/internal/domain/typography"
)

func TestGenerateMSDFAtlasExternalFallbackWhenUnavailable(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	spec := typography.SampleTypographySpec("ext-msdf", "External MSDF")
	spec.AtlasMode = typography.AtlasModeMSDF

	_, used, err := GenerateMSDFAtlasExternal(context.Background(), spec, filepath.Join(t.TempDir(), "font.ttf"))
	if err != nil {
		t.Fatalf("expected clean fallback without error, got %v", err)
	}
	if used {
		t.Fatal("expected used=false when msdf-atlas-gen is not on PATH")
	}
}

func TestParseMSDFAtlasGenOutput(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}

	rawJSON := `{
		"atlas": {"type": "mtsdf", "distanceRange": 8, "size": 32, "width": 128, "height": 128, "yOrigin": "bottom"},
		"metrics": {"emSize": 1, "lineHeight": 1.25, "ascender": 0.85, "descender": -0.25},
		"glyphs": [
			{
				"unicode": 65,
				"advance": 0.65,
				"planeBounds": {"left": 0.05, "bottom": 0.0, "right": 0.6, "top": 0.75},
				"atlasBounds": {"left": 2.0, "bottom": 10.0, "right": 26.0, "top": 42.0}
			}
		],
		"kerning": [
			{"unicode1": 65, "unicode2": 86, "advance": -0.0625}
		]
	}`

	spec := typography.SampleTypographySpec("ext-test", "Ext Test")
	atlas, err := parseMSDFAtlasGenOutput(spec, typography.AtlasModeMTSDF, []byte(rawJSON), pngBuf.Bytes())
	if err != nil {
		t.Fatalf("parseMSDFAtlasGenOutput: %v", err)
	}
	if atlas.Generator != "msdf-atlas-gen" || atlas.AtlasMode != typography.AtlasModeMTSDF || !atlas.UsedFont {
		t.Fatalf("unexpected atlas meta: %+v", atlas)
	}
	if atlas.Width != 128 || atlas.Height != 128 || len(atlas.Pages) != 1 || len(atlas.Glyphs) != 1 {
		t.Fatalf("unexpected atlas layout: %+v", atlas)
	}
	g := atlas.Glyphs[0]
	if g.Rune != 'A' || g.X != 2 || g.Y != 86 || g.Width != 24 || g.Height != 32 {
		t.Fatalf("unexpected bottom-origin glyph rect conversion: %+v", g)
	}
	if len(atlas.Kernings) != 1 || atlas.Kernings[0].Amount != -2 {
		t.Fatalf("unexpected kernings: %+v", atlas.Kernings)
	}
}
