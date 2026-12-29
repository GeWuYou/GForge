// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package typography

import (
	"bytes"
	"encoding/json"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

func TestParseLocalizationTableCSVAndJSONAndMerge(t *testing.T) {
	csvRaw := "\xEF\xBB\xBFkey,en,de,zh-CN,ar,he\n" +
		"hud.play,\"Play, Now\",Jetzt spielen,开始游戏,العب الآن,שחק עכשיו\n" +
		"hud.hp,HP {v},LP {v},生命 {v},الصحة {v},בריאות {v}\n"

	parsedCSV, err := ParseLocalizationTable("strings.csv", []byte(csvRaw))
	if err != nil {
		t.Fatalf("ParseLocalizationTable CSV: %v", err)
	}
	if len(parsedCSV) != 5 {
		t.Fatalf("expected 5 locales from CSV, got %d", len(parsedCSV))
	}
	byCode := make(map[string]LocaleStrings)
	for _, l := range parsedCSV {
		byCode[l.Locale] = l
	}
	if byCode["en"].Strings["hud.play"] != "Play, Now" {
		t.Fatalf("RFC4180 quoted comma failed: %q", byCode["en"].Strings["hud.play"])
	}
	if byCode["de"].ExpansionFactor != 1.35 {
		t.Fatalf("expected de expansionFactor 1.35, got %v", byCode["de"].ExpansionFactor)
	}
	if byCode["zh-CN"].LineHeightMult != 1.45 {
		t.Fatalf("expected zh-CN lineHeightMult 1.45, got %v", byCode["zh-CN"].LineHeightMult)
	}
	if !byCode["ar"].RTL || !byCode["he"].RTL || byCode["en"].RTL {
		t.Fatalf("unexpected RTL flags: ar=%v he=%v en=%v", byCode["ar"].RTL, byCode["he"].RTL, byCode["en"].RTL)
	}

	// JSON map format
	jsonMap := `{"fa": {"k1": "سلام"}, "ur": {"k1": "سلام"}, "ja": {"k1": "開始"}}`
	parsedMap, err := ParseLocalizationTable("l10n.json", []byte(jsonMap))
	if err != nil {
		t.Fatalf("ParseLocalizationTable JSON map: %v", err)
	}
	if len(parsedMap) != 3 {
		t.Fatalf("expected 3 locales from JSON map, got %d", len(parsedMap))
	}
	for _, l := range parsedMap {
		if (l.Locale == "fa" || l.Locale == "ur") && !l.RTL {
			t.Fatalf("expected RTL=true for %s", l.Locale)
		}
		if l.Locale == "ja" && l.LineHeightMult != 1.45 {
			t.Fatalf("expected CJK lineHeightMult 1.45 for ja, got %v", l.LineHeightMult)
		}
	}

	// JSON {"locales":[...]} format
	jsonWrapped := `{"locales":[{"locale":"en","strings":{"hud.play":"Start","hud.new":"New"}}]}`
	parsedWrapped, err := ParseLocalizationTable("wrapped.json", []byte(jsonWrapped))
	if err != nil {
		t.Fatalf("ParseLocalizationTable wrapped JSON: %v", err)
	}

	// Merge (replace=false) preserves base keys and appends new keys/locales without mutating inputs.
	merged := MergeLocaleStrings(parsedCSV, parsedWrapped, false)
	if parsedCSV[0].Strings["hud.play"] != "Play, Now" {
		t.Fatal("MergeLocaleStrings mutated base slice")
	}
	if merged[0].Strings["hud.play"] != "Start" || merged[0].Strings["hud.new"] != "New" || merged[0].Strings["hud.hp"] != "HP {v}" {
		t.Fatalf("unexpected merged en strings: %+v", merged[0].Strings)
	}

	// Replace (replace=true) replaces entire base list.
	replaced := MergeLocaleStrings(parsedCSV, parsedWrapped, true)
	if len(replaced) != 1 || replaced[0].Locale != "en" {
		t.Fatalf("expected 1 locale on replace=true, got %+v", replaced)
	}
}

func TestComputeFontSubsetAndAuditFontChain(t *testing.T) {
	spec := TypographySpec{
		SchemaVersion:     1,
		ID:                "subset-test",
		Name:              "Subset Test",
		FontFamily:        "Go Regular",
		FontPath:          "fonts/go-regular.ttf",
		FallbackFontPaths: []string{"fonts/go-bold.ttf"},
		BaseSizePx:        18,
		LineHeight:        1.3,
		BoxBudgetWidthPx:  300,
		BoxBudgetLines:    2,
		TargetCharsets:    []string{CharsetCustom},
		CustomGlyphs:      "ABC123",
		Locales: []LocaleStrings{
			{Locale: "en", Strings: map[string]string{"title": "ABC 123"}},
		},
	}
	extra := []LocaleStrings{
		{Locale: "zh-CN", Strings: map[string]string{"title": "DEF龙"}},
	}

	plan := ComputeFontSubset(spec, extra, [][]byte{goregular.TTF, gobold.TTF})
	if plan.SubsetGlyphCount == 0 || plan.TotalFontGlyphs <= plan.SubsetGlyphCount {
		t.Fatalf("expected subset smaller than full font: %+v", plan)
	}
	if plan.ReductionPct <= 50.0 {
		t.Fatalf("expected >50%% subset reduction, got %.2f%%", plan.ReductionPct)
	}
	if len(plan.UnicodeRanges) == 0 || !strings.HasPrefix(plan.UnicodeRanges[0], "U+") {
		t.Fatalf("expected formatted UnicodeRanges, got %v", plan.UnicodeRanges)
	}
	if len(plan.CoveredByFont) != 2 || plan.CoveredByFont[0].GlyphCount == 0 {
		t.Fatalf("expected font chain buckets, got %+v", plan.CoveredByFont)
	}
	if len(plan.MissingRunes) != 1 || plan.MissingRunes[0] != "龙" {
		t.Fatalf("expected CJK rune missing from Latin Go fonts, got %v", plan.MissingRunes)
	}

	// AuditTypographyWithFontChain passes on covered ASCII spec.
	asciiSpec := spec
	asciiSpec.Locales = []LocaleStrings{{Locale: "en", Strings: map[string]string{"t": "ABC 123"}}}
	rep := AuditTypographyWithFontChain(asciiSpec, [][]byte{goregular.TTF, gobold.TTF})
	if !rep.Passed || rep.GlyphCoveragePct != 100.0 {
		t.Fatalf("expected 100%% coverage with font chain, got %+v", rep)
	}
}

func TestRasterizeMSDFMTSDFAndMultiPageExport(t *testing.T) {
	// 1. MSDF & MTSDF pure-Go deterministic rendering.
	msdfSpec := SampleTypographySpec("hud-msdf", "HUD MSDF")
	msdfSpec.BaseSizePx = 24
	msdfSpec.SDFSpreadPx = 4
	msdfSpec.AtlasMode = AtlasModeMSDF
	msdfSpec.AvailableGlyphs = "ELTH0123"
	msdfSpec.FallbackFontPaths = []string{"fonts/fallback.ttf"}

	msdfAtlas, err := RasterizeGlyphAtlasWithChain(msdfSpec, [][]byte{goregular.TTF, gobold.TTF})
	if err != nil {
		t.Fatalf("RasterizeGlyphAtlasWithChain msdf: %v", err)
	}
	if msdfAtlas.AtlasMode != AtlasModeMSDF || msdfAtlas.Generator != "pure-go-msdf" {
		t.Fatalf("unexpected atlas metadata: mode=%q gen=%q", msdfAtlas.AtlasMode, msdfAtlas.Generator)
	}
	if len(msdfAtlas.Pages) != 1 || msdfAtlas.SHA256 != msdfAtlas.Pages[0].SHA256 {
		t.Fatalf("expected single page mirrored to top-level: pages=%d", len(msdfAtlas.Pages))
	}
	msdfImg, err := png.Decode(bytes.NewReader(msdfAtlas.PNGBytes))
	if err != nil {
		t.Fatalf("decode msdf png: %v", err)
	}
	hasRGBDivergence := false
	allAlphaOpaque := true
	b := msdfImg.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(msdfImg.At(x, y)).(color.NRGBA)
			if c.A != 255 {
				allAlphaOpaque = false
			}
			if c.R != c.G || c.G != c.B {
				hasRGBDivergence = true
			}
		}
	}
	if !allAlphaOpaque || !hasRGBDivergence {
		t.Fatalf("expected MSDF opaque alpha and RGB corner channel divergence: opaque=%v diverge=%v", allAlphaOpaque, hasRGBDivergence)
	}

	// MTSDF puts isotropic SDF in alpha channel (so alpha has <255 outside pixels).
	mtsdfSpec := msdfSpec
	mtsdfSpec.AtlasMode = AtlasModeMTSDF
	mtsdfAtlas, err := RasterizeGlyphAtlasWithChain(mtsdfSpec, [][]byte{goregular.TTF})
	if err != nil {
		t.Fatalf("RasterizeGlyphAtlasWithChain mtsdf: %v", err)
	}
	mtsdfImg, err := png.Decode(bytes.NewReader(mtsdfAtlas.PNGBytes))
	if err != nil {
		t.Fatalf("decode mtsdf png: %v", err)
	}
	hasVaryingAlpha := false
	mb := mtsdfImg.Bounds()
	for y := mb.Min.Y; y < mb.Max.Y; y++ {
		for x := mb.Min.X; x < mb.Max.X; x++ {
			c := color.NRGBAModel.Convert(mtsdfImg.At(x, y)).(color.NRGBA)
			if c.A > 0 && c.A < 255 {
				hasVaryingAlpha = true
				break
			}
		}
	}
	if !hasVaryingAlpha {
		t.Fatal("expected MTSDF alpha channel to carry smooth isotropic SDF values")
	}

	// 2. Multi-page splitting when MaxAtlasSize is small (256) and many glyphs are packed.
	mpSpec := SampleTypographySpec("hud-mp", "HUD MultiPage")
	mpSpec.BaseSizePx = 36
	mpSpec.SDFSpreadPx = 4
	mpSpec.MultiPage = true
	mpSpec.MaxAtlasSize = 256
	mpSpec.AtlasMode = AtlasModeSDF
	mpSpec.AvailableGlyphs = string(CharsetRunes(CharsetASCII, "")) + string(CharsetRunes(CharsetLatinExt, ""))

	mpAtlas, err := RasterizeGlyphAtlasWithChain(mpSpec, [][]byte{goregular.TTF})
	if err != nil {
		t.Fatalf("RasterizeGlyphAtlasWithChain multi-page: %v", err)
	}
	if len(mpAtlas.Pages) < 2 {
		t.Fatalf("expected >=2 atlas pages at MaxAtlasSize=256, got %d", len(mpAtlas.Pages))
	}
	sawPage1 := false
	for _, g := range mpAtlas.Glyphs {
		if g.Page >= 1 {
			sawPage1 = true
			break
		}
	}
	if !sawPage1 {
		t.Fatal("expected glyphs assigned to page >= 1 in multi-page atlas")
	}

	arts, err := CompileExportsFromAtlas(mpSpec, []string{"all"}, mpAtlas)
	if err != nil {
		t.Fatalf("CompileExportsFromAtlas multi-page: %v", err)
	}
	var fntData, godotData, unityData []byte
	atlasCount := 0
	for _, a := range arts {
		switch a.Target {
		case "atlas":
			atlasCount++
			if !strings.Contains(a.RelPath, "_atlas_") {
				t.Fatalf("expected numbered multi-page atlas filename, got %s", a.RelPath)
			}
		case TargetBMFont:
			fntData = a.Data
		case TargetGodot:
			godotData = a.Data
		case TargetUnity:
			unityData = a.Data
		}
	}
	if atlasCount != len(mpAtlas.Pages) {
		t.Fatalf("expected %d atlas PNG artifacts, got %d", len(mpAtlas.Pages), atlasCount)
	}
	if !strings.Contains(string(fntData), "page id=1 file=\"hud-mp_atlas_1.png\"") {
		t.Fatalf("expected BMFont page 1 entry in .fnt:\n%s", string(fntData))
	}
	var godotDoc, unityDoc map[string]any
	if err := json.Unmarshal(godotData, &godotDoc); err != nil {
		t.Fatalf("unmarshal godot: %v", err)
	}
	if err := json.Unmarshal(unityData, &unityDoc); err != nil {
		t.Fatalf("unmarshal unity: %v", err)
	}
	if godotDoc["atlasMode"] == nil || godotDoc["generator"] == nil || godotDoc["pages"] == nil {
		t.Fatalf("missing multi-page fields in godot json: %+v", godotDoc)
	}
	if unityDoc["atlasMode"] == nil || unityDoc["generator"] == nil || unityDoc["pages"] == nil {
		t.Fatalf("missing multi-page fields in unity json: %+v", unityDoc)
	}
}
