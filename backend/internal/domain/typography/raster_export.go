// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package typography

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

// CompileExportsWithFont rasterizes a real SDF glyph atlas (using fontBytes if provided, or
// deterministic procedural glyphs otherwise) and compiles <id>/<id>_atlas.png alongside accurate
// glyph rects/metrics for BMFont (.fnt), Godot JSON, Unity TMP JSON, and CSS.
func CompileExportsWithFont(spec TypographySpec, targets []string, fontBytes []byte) ([]ExportArtifact, error) {
	if strings.TrimSpace(spec.ID) == "" {
		return nil, domain.InvalidInputError("typography spec id is required", nil)
	}
	ordered, err := normalizeExportTargets(targets)
	if err != nil {
		return nil, err
	}

	needsAtlas := slices.Contains(ordered, TargetBMFont) ||
		slices.Contains(ordered, TargetGodot) ||
		slices.Contains(ordered, TargetUnity)

	var (
		atlas RasterizedAtlas
		out   []ExportArtifact
	)
	if needsAtlas {
		atlas, err = RasterizeGlyphAtlas(spec, fontBytes)
		if err != nil {
			return nil, err
		}
		out = append(out, newTypographyArtifact("atlas", path.Join(spec.ID, spec.ID+"_atlas.png"), atlas.PNGBytes))
	}

	for _, target := range ordered {
		switch target {
		case TargetBMFont:
			out = append(out, compileBMFontFromAtlas(spec, atlas))
		case TargetGodot:
			art, mErr := compileGodotFromAtlas(spec, atlas)
			if mErr != nil {
				return nil, mErr
			}
			out = append(out, art)
		case TargetUnity:
			art, mErr := compileUnityFromAtlas(spec, atlas)
			if mErr != nil {
				return nil, mErr
			}
			out = append(out, art)
		case TargetCSS:
			out = append(out, compileCSSTypography(spec))
		}
	}
	return out, nil
}

func compileBMFontFromAtlas(spec TypographySpec, atlas RasterizedAtlas) ExportArtifact {
	size := max(8, spec.BaseSizePx)
	var sb strings.Builder
	fmt.Fprintf(&sb, "info face=\"%s\" size=%d bold=0 italic=0 charset=\"\" unicode=1 stretchH=100 smooth=1 aa=1 padding=%d,%d,%d,%d spacing=1,1\n",
		escapeFNTString(spec.FontFamily), size, atlas.SpreadPx, atlas.SpreadPx, atlas.SpreadPx, atlas.SpreadPx)
	fmt.Fprintf(&sb, "common lineHeight=%d base=%d scaleW=%d scaleH=%d pages=1 packed=0\n",
		atlas.LineH, atlas.Base, atlas.Width, atlas.Height)
	fmt.Fprintf(&sb, "page id=0 file=\"%s_atlas.png\"\n", escapeFNTString(spec.ID))
	fmt.Fprintf(&sb, "chars count=%d\n", len(atlas.Glyphs))
	for _, g := range atlas.Glyphs {
		fmt.Fprintf(&sb, "char id=%d x=%d y=%d width=%d height=%d xoffset=%d yoffset=%d xadvance=%d page=0 chnl=15\n",
			g.Rune, g.X, g.Y, g.Width, g.Height, g.XOffset, g.YOffset, g.XAdvance)
	}
	rel := path.Join(spec.ID, spec.ID+".fnt")
	return newTypographyArtifact(TargetBMFont, rel, []byte(sb.String()))
}

func compileGodotFromAtlas(spec TypographySpec, atlas RasterizedAtlas) (ExportArtifact, error) {
	doc := map[string]any{
		"schemaVersion":   1,
		"engine":          "godot4",
		"id":              spec.ID,
		"name":            spec.Name,
		"fontFamily":      spec.FontFamily,
		"baseSizePx":      spec.BaseSizePx,
		"lineHeight":      spec.LineHeight,
		"letterSpacingPx": spec.LetterSpacingPx,
		"msdfPixelRange":  atlas.SpreadPx,
		"glyphCount":      len(atlas.Glyphs),
		"fntFile":         spec.ID + ".fnt",
		"atlasFile":       spec.ID + "_atlas.png",
		"atlasWidth":      atlas.Width,
		"atlasHeight":     atlas.Height,
		"usedFont":        atlas.UsedFont,
		"glyphs":          atlas.Glyphs,
		"locales":         spec.Locales,
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return ExportArtifact{}, err
	}
	return newTypographyArtifact(TargetGodot, path.Join(spec.ID, spec.ID+"_godot_font.json"), append(raw, '\n')), nil
}

func compileUnityFromAtlas(spec TypographySpec, atlas RasterizedAtlas) (ExportArtifact, error) {
	doc := map[string]any{
		"schemaVersion":     1,
		"assetType":         "GForge.UnityTMPSDFMetrics",
		"id":                spec.ID,
		"fontFamily":        spec.FontFamily,
		"samplingPointSize": spec.BaseSizePx,
		"padding":           atlas.SpreadPx,
		"lineHeight":        atlas.LineH,
		"glyphCount":        len(atlas.Glyphs),
		"atlasFile":         spec.ID + "_atlas.png",
		"atlasWidth":        atlas.Width,
		"atlasHeight":       atlas.Height,
		"usedFont":          atlas.UsedFont,
		"glyphRects":        atlas.Glyphs,
		"boxBudgetWidthPx":  spec.BoxBudgetWidthPx,
		"boxBudgetLines":    spec.BoxBudgetLines,
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return ExportArtifact{}, err
	}
	return newTypographyArtifact(TargetUnity, path.Join(spec.ID, "unity", spec.ID+".tmpfont.json"), append(raw, '\n')), nil
}
