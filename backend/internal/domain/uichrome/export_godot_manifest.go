// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package uichrome

import (
	"encoding/json"
	"fmt"
	"path"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain/palette"
)

var (
	themeTokenColorOrder = []string{
		"surface",
		"surface_elevated",
		"surface_sunken",
		"overlay_scrim",
		"border",
		"border_focused",
		"accent",
		"accent_hover",
		"accent_pressed",
		"text_primary",
		"text_muted",
		"text_disabled",
		"danger",
		"warning",
		"success",
	}
	themeTokenConstantOrder = []string{
		"padding_sm",
		"padding_md",
		"padding_lg",
		"radius_sm",
		"radius_md",
		"radius_lg",
		"border_width",
		"focus_border_width",
	}
	themeTokenFontSizeOrder = []string{
		"font_size_caption",
		"font_size_body",
		"font_size_subtitle",
		"font_size_title",
	}
)

func deriveGodotThemeTokens(spec ChromeSpec, ramp [7]string) ChromeManifestThemeTokens {
	backdrop := strings.TrimSpace(spec.BackdropHex)
	if backdrop == "" {
		backdrop = DefaultBackdropHex
	}
	return ChromeManifestThemeTokens{
		Colors: map[string]string{
			"surface":          ramp[1],
			"surface_elevated": ramp[2],
			"surface_sunken":   ramp[0],
			"overlay_scrim":    backdrop + "B8",
			"border":           ramp[4],
			"border_focused":   ramp[6],
			"accent":           ramp[5],
			"accent_hover":     ramp[6],
			"accent_pressed":   ramp[3],
			"text_primary":     "#F0F4F8",
			"text_muted":       ramp[5],
			"text_disabled":    ramp[4],
			"danger":           "#DC4D47",
			"warning":          "#EBB23D",
			"success":          "#42C285",
		},
		Constants: map[string]int{
			"padding_sm":         8,
			"padding_md":         14,
			"padding_lg":         20,
			"radius_sm":          4,
			"radius_md":          6,
			"radius_lg":          10,
			"border_width":       2,
			"focus_border_width": 2,
		},
		FontSizes: map[string]int{
			"font_size_caption":  13,
			"font_size_body":     16,
			"font_size_subtitle": 20,
			"font_size_title":    26,
		},
	}
}

func hollowFocusSubResourceID(plateID string) string {
	return "StyleBoxFlat_" + plateID + "_focus"
}

func writeHollowFocusSubResource(sb *strings.Builder, plate PlateSpec, borderHex string) {
	radius := max(0, plate.CornerChamfer)
	fmt.Fprintf(sb, "\n[sub_resource type=\"StyleBoxFlat\" id=\"%s\"]\n", hollowFocusSubResourceID(plate.ID))
	fmt.Fprintf(sb, "content_margin_left = %.1f\n", float64(plate.ContentMargins.Left))
	fmt.Fprintf(sb, "content_margin_top = %.1f\n", float64(plate.ContentMargins.Top))
	fmt.Fprintf(sb, "content_margin_right = %.1f\n", float64(plate.ContentMargins.Right))
	fmt.Fprintf(sb, "content_margin_bottom = %.1f\n", float64(plate.ContentMargins.Bottom))
	sb.WriteString("draw_center = false\n")
	sb.WriteString("border_width_left = 2\n")
	sb.WriteString("border_width_top = 2\n")
	sb.WriteString("border_width_right = 2\n")
	sb.WriteString("border_width_bottom = 2\n")
	fmt.Fprintf(sb, "border_color = %s\n", formatGodotColor(borderHex))
	fmt.Fprintf(sb, "corner_radius_top_left = %d\n", radius)
	fmt.Fprintf(sb, "corner_radius_top_right = %d\n", radius)
	fmt.Fprintf(sb, "corner_radius_bottom_right = %d\n", radius)
	fmt.Fprintf(sb, "corner_radius_bottom_left = %d\n", radius)
}

func writeThemeTokensSection(sb *strings.Builder, tokens ChromeManifestThemeTokens) {
	for _, key := range themeTokenColorOrder {
		if hexVal, ok := tokens.Colors[key]; ok {
			fmt.Fprintf(sb, "ThemeTokens/colors/%s = %s\n", key, formatGodotColor(hexVal))
		}
	}
	for _, key := range themeTokenConstantOrder {
		if val, ok := tokens.Constants[key]; ok {
			fmt.Fprintf(sb, "ThemeTokens/constants/%s = %d\n", key, val)
		}
	}
	for _, key := range themeTokenFontSizeOrder {
		if val, ok := tokens.FontSizes[key]; ok {
			fmt.Fprintf(sb, "ThemeTokens/font_sizes/%s = %d\n", key, val)
		}
	}
}

func formatGodotColor(hexStr string) string {
	clean := strings.TrimPrefix(strings.TrimSpace(hexStr), "#")
	alpha := 1.0
	if len(clean) == 8 {
		var aByte uint8
		if _, err := fmt.Sscanf(clean[6:8], "%02x", &aByte); err == nil {
			alpha = float64(aByte) / 255.0
		}
		clean = clean[:6]
	}
	rgb, err := palette.ParseHex("#" + clean)
	if err != nil {
		return "Color(1, 1, 1, 1)"
	}
	return fmt.Sprintf("Color(%.4f, %.4f, %.4f, %.4f)", rgb.R, rgb.G, rgb.B, alpha)
}

func renderGodotManifestJSON(
	spec ChromeSpec,
	ramp [7]string,
	resPrefix string,
	tokens ChromeManifestThemeTokens,
) ([]byte, error) {
	themeRel := path.Join(spec.ID, fmt.Sprintf("%s_theme.tres", spec.ID))
	plates := make([]ChromeManifestPlate, 0, len(spec.Plates))
	for _, plate := range spec.Plates {
		files := make(map[string]string, len(plate.States)*2)
		states := append([]string(nil), plate.States...)
		for _, state := range plate.States {
			pngRel := path.Join(spec.ID, fmt.Sprintf("%s_%s.png", plate.ID, state))
			tresRel := path.Join(spec.ID, fmt.Sprintf("%s_%s.tres", plate.ID, state))
			files[state+"_png"] = godotResPath(resPrefix, pngRel)
			files[state+"_tres"] = godotResPath(resPrefix, tresRel)
		}
		plates = append(plates, ChromeManifestPlate{
			ID:             plate.ID,
			Name:           plate.Name,
			Kind:           plate.Kind,
			Variation:      toPascalCase(plate.ID),
			BaseType:       godotBaseType(plate.Kind),
			Width:          plate.Width,
			Height:         plate.Height,
			Margins:        plate.Margins,
			ContentMargins: plate.ContentMargins,
			States:         states,
			Files:          files,
		})
	}
	manifest := ChromeManifest{
		SchemaVersion: 1,
		ID:            spec.ID,
		Name:          spec.Name,
		ThemePath:     godotResPath(resPrefix, themeRel),
		RampHex:       ramp,
		BackdropHex:   spec.BackdropHex,
		ThemeTokens:   tokens,
		Plates:        plates,
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal godot chrome manifest: %w", err)
	}
	return append(data, '\n'), nil
}
