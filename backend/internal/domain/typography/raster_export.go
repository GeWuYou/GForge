// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package typography

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

// CompileExportsWithFont rasterizes a real SDF/MSDF/MTSDF glyph atlas (using fontBytes if provided,
// or deterministic procedural glyphs otherwise) and compiles atlas PNG(s) alongside BMFont (.fnt),
// Godot JSON, Unity TMP JSON, and CSS.
func CompileExportsWithFont(spec TypographySpec, targets []string, fontBytes []byte) ([]ExportArtifact, error) {
	var chain [][]byte
	if len(fontBytes) > 0 {
		chain = [][]byte{fontBytes}
	}
	return CompileExportsWithFontChain(spec, targets, chain)
}

// CompileExportsWithFontChain rasterizes glyphs across primary + fallback fonts and compiles
// all requested engine export artifacts.
func CompileExportsWithFontChain(spec TypographySpec, targets []string, fontChain [][]byte) ([]ExportArtifact, error) {
	if strings.TrimSpace(spec.ID) == "" {
		return nil, domain.InvalidInputError("typography spec id is required", nil)
	}
	ordered, err := normalizeExportTargets(targets)
	if err != nil {
		return nil, err
	}
	if !targetsNeedAtlas(ordered) {
		return compileNonAtlasTargets(spec, ordered), nil
	}
	atlas, err := RasterizeGlyphAtlasWithChain(spec, fontChain)
	if err != nil {
		return nil, err
	}
	return CompileExportsFromAtlas(spec, ordered, atlas)
}

// CompileExportsFromAtlas compiles BMFont, Godot, Unity, CSS, and single- or multi-page atlas PNG
// artifacts from a pre-rasterized RasterizedAtlas (e.g. pure-Go MSDF or external msdf-atlas-gen).
func CompileExportsFromAtlas(spec TypographySpec, targets []string, atlas RasterizedAtlas) ([]ExportArtifact, error) {
	if strings.TrimSpace(spec.ID) == "" {
		return nil, domain.InvalidInputError("typography spec id is required", nil)
	}
	ordered, err := normalizeExportTargets(targets)
	if err != nil {
		return nil, err
	}
	if !targetsNeedAtlas(ordered) {
		return compileNonAtlasTargets(spec, ordered), nil
	}

	pages := normalizedAtlasPages(atlas)
	out := make([]ExportArtifact, 0, len(pages)+len(ordered))
	for i, pg := range pages {
		out = append(out, newTypographyArtifact("atlas", path.Join(spec.ID, atlasPageFileName(spec.ID, i, len(pages))), pg.PNGBytes))
	}

	for _, target := range ordered {
		switch target {
		case TargetBMFont:
			out = append(out, compileBMFontFromAtlas(spec, atlas, pages))
		case TargetGodot:
			art, mErr := compileGodotFromAtlas(spec, atlas, pages)
			if mErr != nil {
				return nil, mErr
			}
			out = append(out, art)
		case TargetUnity:
			art, mErr := compileUnityFromAtlas(spec, atlas, pages)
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

func targetsNeedAtlas(ordered []string) bool {
	return slices.Contains(ordered, TargetBMFont) ||
		slices.Contains(ordered, TargetGodot) ||
		slices.Contains(ordered, TargetUnity)
}

func compileNonAtlasTargets(spec TypographySpec, ordered []string) []ExportArtifact {
	out := make([]ExportArtifact, 0, len(ordered))
	for _, target := range ordered {
		if target == TargetCSS {
			out = append(out, compileCSSTypography(spec))
		}
	}
	return out
}

func normalizedAtlasPages(atlas RasterizedAtlas) []AtlasPage {
	if len(atlas.Pages) > 0 {
		return atlas.Pages
	}
	return []AtlasPage{{
		PageIndex:  0,
		Width:      atlas.Width,
		Height:     atlas.Height,
		GlyphCount: len(atlas.Glyphs),
		PNGBytes:   atlas.PNGBytes,
		SHA256:     atlas.SHA256,
	}}
}

func atlasPageFileName(specID string, pageIdx, totalPages int) string {
	if totalPages <= 1 {
		return specID + "_atlas.png"
	}
	return fmt.Sprintf("%s_atlas_%d.png", specID, pageIdx)
}

func atlasPagesJSON(specID string, pages []AtlasPage) []map[string]any {
	out := make([]map[string]any, len(pages))
	for i, pg := range pages {
		out[i] = map[string]any{
			"pageIndex":  pg.PageIndex,
			"file":       atlasPageFileName(specID, i, len(pages)),
			"width":      pg.Width,
			"height":     pg.Height,
			"glyphCount": pg.GlyphCount,
			"sha256":     pg.SHA256,
		}
	}
	return out
}

func compileBMFontFromAtlas(spec TypographySpec, atlas RasterizedAtlas, pages []AtlasPage) ExportArtifact {
	size := max(8, spec.BaseSizePx)
	var sb strings.Builder
	fmt.Fprintf(&sb, "info face=\"%s\" size=%d bold=0 italic=0 charset=\"\" unicode=1 stretchH=100 smooth=1 aa=1 padding=%d,%d,%d,%d spacing=1,1\n",
		escapeFNTString(spec.FontFamily), size, atlas.SpreadPx, atlas.SpreadPx, atlas.SpreadPx, atlas.SpreadPx)
	fmt.Fprintf(&sb, "common lineHeight=%d base=%d scaleW=%d scaleH=%d pages=%d packed=0\n",
		atlas.LineH, atlas.Base, atlas.Width, atlas.Height, len(pages))
	for i := range pages {
		fmt.Fprintf(&sb, "page id=%d file=\"%s\"\n", i, escapeFNTString(atlasPageFileName(spec.ID, i, len(pages))))
	}
	fmt.Fprintf(&sb, "chars count=%d\n", len(atlas.Glyphs))
	for _, g := range atlas.Glyphs {
		fmt.Fprintf(&sb, "char id=%d x=%d y=%d width=%d height=%d xoffset=%d yoffset=%d xadvance=%d page=%d chnl=15\n",
			g.Rune, g.X, g.Y, g.Width, g.Height, g.XOffset, g.YOffset, g.XAdvance, g.Page)
	}
	if len(atlas.Kernings) > 0 {
		fmt.Fprintf(&sb, "kernings count=%d\n", len(atlas.Kernings))
		for _, k := range atlas.Kernings {
			fmt.Fprintf(&sb, "kerning first=%d second=%d amount=%d\n", k.First, k.Second, k.Amount)
		}
	}
	rel := path.Join(spec.ID, spec.ID+".fnt")
	return newTypographyArtifact(TargetBMFont, rel, []byte(sb.String()))
}

func compileGodotFromAtlas(spec TypographySpec, atlas RasterizedAtlas, pages []AtlasPage) (ExportArtifact, error) {
	mode := atlas.AtlasMode
	if mode == "" {
		mode = AtlasModeSDF
	}
	gen := atlas.Generator
	if gen == "" {
		gen = "pure-go-" + mode
	}
	fallbacks := atlas.FallbackFonts
	if fallbacks == nil {
		fallbacks = []string{}
	}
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
		"atlasMode":       mode,
		"generator":       gen,
		"glyphCount":      len(atlas.Glyphs),
		"fntFile":         spec.ID + ".fnt",
		"atlasFile":       atlasPageFileName(spec.ID, 0, len(pages)),
		"atlasWidth":      atlas.Width,
		"atlasHeight":     atlas.Height,
		"pages":           atlasPagesJSON(spec.ID, pages),
		"fallbackFonts":   fallbacks,
		"usedFont":        atlas.UsedFont,
		"glyphs":          atlas.Glyphs,
		"kernings":        atlas.Kernings,
		"locales":         spec.Locales,
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return ExportArtifact{}, err
	}
	return newTypographyArtifact(TargetGodot, path.Join(spec.ID, spec.ID+"_godot_font.json"), append(raw, '\n')), nil
}

func compileUnityFromAtlas(spec TypographySpec, atlas RasterizedAtlas, pages []AtlasPage) (ExportArtifact, error) {
	mode := atlas.AtlasMode
	if mode == "" {
		mode = AtlasModeSDF
	}
	gen := atlas.Generator
	if gen == "" {
		gen = "pure-go-" + mode
	}
	fallbacks := atlas.FallbackFonts
	if fallbacks == nil {
		fallbacks = []string{}
	}
	doc := map[string]any{
		"schemaVersion":     1,
		"assetType":         "GForge.UnityTMPSDFMetrics",
		"id":                spec.ID,
		"fontFamily":        spec.FontFamily,
		"samplingPointSize": spec.BaseSizePx,
		"padding":           atlas.SpreadPx,
		"lineHeight":        atlas.LineH,
		"atlasMode":         mode,
		"generator":         gen,
		"glyphCount":        len(atlas.Glyphs),
		"atlasFile":         atlasPageFileName(spec.ID, 0, len(pages)),
		"atlasWidth":        atlas.Width,
		"atlasHeight":       atlas.Height,
		"pages":             atlasPagesJSON(spec.ID, pages),
		"fallbackFonts":     fallbacks,
		"usedFont":          atlas.UsedFont,
		"glyphRects":        atlas.Glyphs,
		"kernings":          atlas.Kernings,
		"boxBudgetWidthPx":  spec.BoxBudgetWidthPx,
		"boxBudgetLines":    spec.BoxBudgetLines,
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return ExportArtifact{}, err
	}
	return newTypographyArtifact(TargetUnity, path.Join(spec.ID, "unity", spec.ID+".tmpfont.json"), append(raw, '\n')), nil
}

func blitSDFGlyph(dst *image.NRGBA, dstX, dstY, w, h int, sdf []uint8) {
	for y := range h {
		for x := range w {
			v := sdf[y*w+x]
			dst.SetNRGBA(dstX+x, dstY+y, color.NRGBA{R: v, G: v, B: v, A: v})
		}
	}
}

func shelfPackMultiPage(glyphs []rasterizedGlyph, maxDim int) ([]pageSpec, []packedPlacement, error) {
	order := sortedGlyphOrder(glyphs)
	if w, h, pts, err := shelfPackGlyphsBounded(glyphs, maxDim); err == nil {
		pl := make([]packedPlacement, len(pts))
		for i, pt := range pts {
			pl[i] = packedPlacement{page: 0, pt: pt}
		}
		return []pageSpec{{width: w, height: h, count: len(glyphs)}}, pl, nil
	}

	placements := make([]packedPlacement, len(glyphs))
	var pages []pageSpec
	pageIdx := 0
	curX, curY, rowH := 1, 1, 0
	usedW, count := 1, 0

	flushPage := func() {
		if count == 0 {
			return
		}
		pw := min(maxDim, nextPOTBounded(usedW, maxDim))
		ph := min(maxDim, nextPOTBounded(curY+rowH+1, maxDim))
		pages = append(pages, pageSpec{width: pw, height: ph, count: count})
		pageIdx++
		curX, curY, rowH, usedW, count = 1, 1, 0, 1, 0
	}

	for _, idx := range order {
		g := glyphs[idx]
		if g.w+2 > maxDim || g.h+2 > maxDim {
			return nil, nil, domain.InvalidInputError(
				fmt.Sprintf("glyph U+%04X (%dx%d) exceeds maxAtlasSize %d", g.r, g.w, g.h, maxDim),
				nil,
			)
		}
		if curX+g.w+1 > maxDim {
			curX = 1
			curY += rowH + 1
			rowH = 0
		}
		if curY+g.h+1 > maxDim {
			flushPage()
		}
		placements[idx] = packedPlacement{page: pageIdx, pt: image.Pt(curX, curY)}
		curX += g.w + 1
		if curX > usedW {
			usedW = curX
		}
		if g.h > rowH {
			rowH = g.h
		}
		count++
	}
	flushPage()
	return pages, placements, nil
}

func sortedGlyphOrder(glyphs []rasterizedGlyph) []int {
	order := make([]int, len(glyphs))
	for i := range glyphs {
		order[i] = i
	}
	sort.Slice(order, func(i, j int) bool {
		gi, gj := glyphs[order[i]], glyphs[order[j]]
		if gi.h != gj.h {
			return gi.h > gj.h
		}
		return gi.r < gj.r
	})
	return order
}

func shelfPackGlyphsBounded(glyphs []rasterizedGlyph, maxDim int) (int, int, []image.Point, error) {
	order := sortedGlyphOrder(glyphs)
	totalArea := 0
	maxW, maxH := 1, 1
	for _, g := range glyphs {
		totalArea += (g.w + 1) * (g.h + 1)
		maxW = max(maxW, g.w+2)
		maxH = max(maxH, g.h+2)
	}
	startDim := nextPOTBounded(max(maxW, int(math.Ceil(math.Sqrt(float64(totalArea)*1.2)))), maxDim)
	for w := startDim; w <= maxDim; w <<= 1 {
		pts, usedH, ok := tryShelfPackBounded(glyphs, order, w, maxDim)
		if ok {
			h := nextPOTBounded(max(maxH, usedH), maxDim)
			if h <= maxDim {
				return w, h, pts, nil
			}
		}
		if w == maxDim {
			break
		}
	}
	return 0, 0, nil, domain.InvalidInputError(fmt.Sprintf("glyph atlas exceeds maximum %dx%d texture bounds", maxDim, maxDim), nil)
}

func tryShelfPackBounded(glyphs []rasterizedGlyph, order []int, width, maxH int) ([]image.Point, int, bool) {
	pts := make([]image.Point, len(glyphs))
	curX, curY, rowH := 1, 1, 0
	for _, idx := range order {
		g := glyphs[idx]
		if g.w+2 > width {
			return nil, 0, false
		}
		if curX+g.w+1 > width {
			curX = 1
			curY += rowH + 1
			rowH = 0
		}
		pts[idx] = image.Pt(curX, curY)
		curX += g.w + 1
		if g.h > rowH {
			rowH = g.h
		}
	}
	usedH := curY + rowH + 1
	return pts, usedH, usedH <= maxH
}

func nextPOTBounded(v, limit int) int {
	p := 64
	for p < v && p < limit {
		p <<= 1
	}
	return min(p, limit)
}
