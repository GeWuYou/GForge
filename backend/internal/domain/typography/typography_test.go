// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package typography

import (
	"strings"
	"testing"
)

func TestTypographyAuditAndExports(t *testing.T) {
	spec := SampleTypographySpec("hud-main", "HUD Main Font")
	rep := AuditTypography(spec)
	if !rep.Passed || rep.FailCount != 0 || rep.GlyphCoveragePct < 100.0 {
		t.Fatalf("sample typography should pass all gates: %+v", rep)
	}

	// Break glyph coverage, placeholder parity, missing key, and overflow.
	spec.AvailableGlyphs = "ABC"
	spec.Locales[1].Strings["hud.hp"] = "LP {wrong}"
	delete(spec.Locales[2].Strings, "hud.continue")
	spec.Locales[1].Strings["hud.start"] = strings.Repeat("SuperlangesSpielStarten ", 8)
	bad := AuditTypography(spec)
	if bad.Passed || bad.FailCount != 4 {
		t.Fatalf("expected all 4 TYP001-TYP004 failures, got %+v", bad)
	}

	arts, err := CompileExports(SampleTypographySpec("hud-main", "HUD Main Font"), []string{TargetBMFont, TargetGodot, TargetUnity, TargetCSS})
	if err != nil {
		t.Fatalf("CompileExports: %v", err)
	}
	if len(arts) != 4 {
		t.Fatalf("expected 4 typography artifacts, got %d", len(arts))
	}
	if !strings.Contains(string(arts[0].Data), "chars count=") {
		t.Fatalf("unexpected BMFont .fnt content")
	}
	if !strings.Contains(string(arts[3].Data), ":lang(ar)") {
		t.Fatalf("expected RTL locale rule in CSS output")
	}

	// Verify escaping of quotes/newlines in BMFont .fnt and CSS exports.
	tricky := SampleTypographySpec("hud-main", "HUD")
	tricky.FontFamily = `My "Quoted" Font` + "\n}; body { color: red; }"
	trickyArts, err := CompileExports(tricky, []string{TargetBMFont, TargetCSS})
	if err != nil {
		t.Fatalf("CompileExports tricky: %v", err)
	}
	fnt := string(trickyArts[0].Data)
	if !strings.Contains(fnt, `face="My \"Quoted\" Font`) || strings.Contains(strings.Split(fnt, "\n")[0], "body { color: red; }\"") && !strings.Contains(fnt, `\"Quoted\"`) {
		t.Fatalf("expected escaped quotes in .fnt: %s", fnt)
	}
	css := string(trickyArts[1].Data)
	if !strings.Contains(css, `--gf-font-hud-main-family: "My \"Quoted\" Font\a }; body { color: red; }", sans-serif;`) {
		t.Fatalf("expected escaped CSS string literal, got:\n%s", css)
	}
}
