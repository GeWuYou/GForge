// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package typography

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/GeWuYou/GForge/internal/domain"
)

// CompileExports deterministically compiles BMFont (.fnt), Godot SDF metrics JSON,
// Unity TMP SDF font metrics JSON, and CSS typography custom properties.
func CompileExports(spec TypographySpec, targets []string) ([]ExportArtifact, error) {
	if strings.TrimSpace(spec.ID) == "" {
		return nil, domain.InvalidInputError("typography spec id is required", nil)
	}
	ordered, err := normalizeExportTargets(targets)
	if err != nil {
		return nil, err
	}
	glyphs := sortedAvailableRunes(spec)
	var out []ExportArtifact
	for _, target := range ordered {
		switch target {
		case TargetBMFont:
			out = append(out, compileBMFontFNT(spec, glyphs))
		case TargetGodot:
			art, err := compileGodotFontMetrics(spec, glyphs)
			if err != nil {
				return nil, err
			}
			out = append(out, art)
		case TargetUnity:
			art, err := compileUnityTMPMetrics(spec, glyphs)
			if err != nil {
				return nil, err
			}
			out = append(out, art)
		case TargetCSS:
			out = append(out, compileCSSTypography(spec))
		}
	}
	return out, nil
}

func normalizeExportTargets(targets []string) ([]string, error) {
	if len(targets) == 0 {
		return []string{TargetBMFont, TargetGodot}, nil
	}
	seen := make(map[string]bool, len(targets))
	for _, raw := range targets {
		t := strings.ToLower(strings.TrimSpace(raw))
		switch t {
		case TargetBMFont, TargetGodot, TargetUnity, TargetCSS:
			seen[t] = true
		case "all":
			seen[TargetBMFont] = true
			seen[TargetGodot] = true
			seen[TargetUnity] = true
			seen[TargetCSS] = true
		default:
			return nil, domain.InvalidInputError(fmt.Sprintf("unsupported typography export target %q (expected: bmfont|godot|unity|css)", raw), nil)
		}
	}
	var ordered []string
	for _, t := range []string{TargetBMFont, TargetGodot, TargetUnity, TargetCSS} {
		if seen[t] {
			ordered = append(ordered, t)
		}
	}
	return ordered, nil
}

func sortedAvailableRunes(spec TypographySpec) []rune {
	runes := dedupeRunes(spec.AvailableGlyphs)
	if len(runes) == 0 {
		runes = CharsetRunes(CharsetASCII, "")
	}
	slices.Sort(runes)
	return runes
}

func compileBMFontFNT(spec TypographySpec, glyphs []rune) ExportArtifact {
	size := max(8, spec.BaseSizePx)
	lineH := int(math.Round(float64(size) * max(1.0, spec.LineHeight)))
	base := int(math.Round(float64(size) * 0.8))
	cell := size + max(2, spec.SDFSpreadPx)
	cols := max(1, int(math.Ceil(math.Sqrt(float64(len(glyphs))))))
	scaleW := nextPOT(cols * cell)
	scaleH := nextPOT(((len(glyphs) + cols - 1) / cols) * cell)

	var sb strings.Builder
	fmt.Fprintf(&sb, "info face=\"%s\" size=%d bold=0 italic=0 charset=\"\" unicode=1 stretchH=100 smooth=1 aa=1 padding=0,0,0,0 spacing=1,1\n", escapeFNTString(spec.FontFamily), size)
	fmt.Fprintf(&sb, "common lineHeight=%d base=%d scaleW=%d scaleH=%d pages=1 packed=0\n", lineH, base, scaleW, scaleH)
	fmt.Fprintf(&sb, "page id=0 file=\"%s_atlas.png\"\n", escapeFNTString(spec.ID))
	fmt.Fprintf(&sb, "chars count=%d\n", len(glyphs))
	for i, r := range glyphs {
		x := (i % cols) * cell
		y := (i / cols) * cell
		adv := glyphAdvancePx(r, size)
		fmt.Fprintf(&sb, "char id=%d x=%d y=%d width=%d height=%d xoffset=0 yoffset=0 xadvance=%d page=0 chnl=15\n",
			r, x, y, adv, size, adv)
	}
	rel := path.Join(spec.ID, spec.ID+".fnt")
	return newTypographyArtifact(TargetBMFont, rel, []byte(sb.String()))
}

func compileGodotFontMetrics(spec TypographySpec, glyphs []rune) (ExportArtifact, error) {
	doc := map[string]any{
		"schemaVersion":   1,
		"engine":          "godot4",
		"id":              spec.ID,
		"name":            spec.Name,
		"fontFamily":      spec.FontFamily,
		"baseSizePx":      spec.BaseSizePx,
		"lineHeight":      spec.LineHeight,
		"letterSpacingPx": spec.LetterSpacingPx,
		"msdfPixelRange":  max(4, spec.SDFSpreadPx),
		"glyphCount":      len(glyphs),
		"fntFile":         spec.ID + ".fnt",
		"locales":         spec.Locales,
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return ExportArtifact{}, err
	}
	rel := path.Join(spec.ID, spec.ID+"_godot_font.json")
	return newTypographyArtifact(TargetGodot, rel, append(raw, '\n')), nil
}

func compileUnityTMPMetrics(spec TypographySpec, glyphs []rune) (ExportArtifact, error) {
	doc := map[string]any{
		"schemaVersion":     1,
		"assetType":         "GForge.UnityTMPSDFMetrics",
		"id":                spec.ID,
		"fontFamily":        spec.FontFamily,
		"samplingPointSize": spec.BaseSizePx,
		"padding":           max(4, spec.SDFSpreadPx),
		"lineHeight":        round2(float64(spec.BaseSizePx) * max(1.0, spec.LineHeight)),
		"glyphCount":        len(glyphs),
		"boxBudgetWidthPx":  spec.BoxBudgetWidthPx,
		"boxBudgetLines":    spec.BoxBudgetLines,
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return ExportArtifact{}, err
	}
	rel := path.Join(spec.ID, "unity", spec.ID+".tmpfont.json")
	return newTypographyArtifact(TargetUnity, rel, append(raw, '\n')), nil
}

func compileCSSTypography(spec TypographySpec) ExportArtifact {
	var sb strings.Builder
	cssID := sanitizeCSSIdent(spec.ID)
	commentID := strings.ReplaceAll(strings.ReplaceAll(spec.ID, "*/", ""), "\n", " ")
	fmt.Fprintf(&sb, "/* Generated deterministically by GForge — Typography %s */\n:root {\n", commentID)
	fmt.Fprintf(&sb, "  --gf-font-%s-family: \"%s\", sans-serif;\n", cssID, escapeCSSString(spec.FontFamily))
	fmt.Fprintf(&sb, "  --gf-font-%s-size: %dpx;\n", cssID, max(8, spec.BaseSizePx))
	fmt.Fprintf(&sb, "  --gf-font-%s-line-height: %.2f;\n", cssID, max(1.0, spec.LineHeight))
	fmt.Fprintf(&sb, "  --gf-font-%s-letter-spacing: %.2fpx;\n", cssID, spec.LetterSpacingPx)
	sb.WriteString("}\n")
	for _, loc := range spec.Locales {
		lh := round2(max(1.0, spec.LineHeight) * resolveLineHeightMult(loc))
		dir := "ltr"
		if loc.RTL {
			dir = "rtl"
		}
		fmt.Fprintf(&sb, ":lang(%s) {\n  line-height: %.2f;\n  direction: %s;\n}\n", sanitizeCSSIdent(loc.Locale), lh, dir)
	}
	rel := path.Join(spec.ID, "css", spec.ID+"_typography.css")
	return newTypographyArtifact(TargetCSS, rel, []byte(sb.String()))
}

func escapeFNTString(raw string) string {
	r := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		"\n", " ",
		"\r", " ",
	)
	return r.Replace(raw)
}

func escapeCSSString(raw string) string {
	r := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		"\n", `\a `,
		"\r", "",
	)
	return r.Replace(raw)
}

func sanitizeCSSIdent(raw string) string {
	var sb strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			sb.WriteRune(r)
		} else {
			sb.WriteByte('-')
		}
	}
	cleaned := strings.Trim(sb.String(), "-")
	if cleaned == "" {
		return "font"
	}
	return cleaned
}

func glyphAdvancePx(r rune, size int) int {
	if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) {
		return size
	}
	return max(4, int(math.Round(float64(size)*0.6)))
}

func nextPOT(v int) int {
	p := 64
	for p < v && p < 4096 {
		p <<= 1
	}
	return p
}

func newTypographyArtifact(target, relPath string, data []byte) ExportArtifact {
	sum := sha256.Sum256(data)
	return ExportArtifact{
		Target:  target,
		RelPath: relPath,
		Data:    data,
		SHA256:  hex.EncodeToString(sum[:]),
	}
}
