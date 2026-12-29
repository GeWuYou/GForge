// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package typography

import "strings"

// SampleTypographySpec builds a multilingual starter typography & localization spec
// (en, de, zh-CN, ar RTL) engineered to pass TYP001-TYP004 out of the box.
func SampleTypographySpec(id, name string) TypographySpec {
	if id == "" {
		id = "starter-hud-font"
	}
	if name == "" {
		name = "Starter HUD & Localization Spec"
	}

	locales := []LocaleStrings{
		{
			Locale:          "en",
			Label:           "English",
			ExpansionFactor: 1.0,
			LineHeightMult:  1.0,
			Strings: map[string]string{
				"hud.start":    "Start Game",
				"hud.hp":       "HP {value}/{max}",
				"hud.crit":     "Crit +%d%%",
				"hud.continue": "Continue",
			},
		},
		{
			Locale:          "de",
			Label:           "Deutsch (+35%)",
			ExpansionFactor: 1.35,
			LineHeightMult:  1.0,
			Strings: map[string]string{
				"hud.start":    "Spiel starten",
				"hud.hp":       "LP {value}/{max}",
				"hud.crit":     "Krit +%d%%",
				"hud.continue": "Weiter",
			},
		},
		{
			Locale:          "zh-CN",
			Label:           "简体中文 (CJK)",
			ExpansionFactor: 1.0,
			LineHeightMult:  1.45,
			Strings: map[string]string{
				"hud.start":    "开始游戏",
				"hud.hp":       "生命 {value}/{max}",
				"hud.crit":     "暴击 +%d%%",
				"hud.continue": "继续",
			},
		},
		{
			Locale:          "ar",
			Label:           "العربية (RTL)",
			RTL:             true,
			ExpansionFactor: 1.15,
			LineHeightMult:  1.2,
			Strings: map[string]string{
				"hud.start":    "ابدأ اللعب",
				"hud.hp":       "الصحة {value}/{max}",
				"hud.crit":     "حرجة +%d%%",
				"hud.continue": "متابعة",
			},
		},
	}

	var avail strings.Builder
	for _, cs := range []string{CharsetASCII, CharsetLatinExt, CharsetCJKCommon} {
		for _, r := range CharsetRunes(cs, "") {
			avail.WriteRune(r)
		}
	}
	for _, loc := range locales {
		for _, text := range loc.Strings {
			avail.WriteString(text)
		}
	}

	return TypographySpec{
		SchemaVersion:    1,
		ID:               id,
		Name:             name,
		FontFamily:       "Noto Sans UI",
		BaseSizePx:       16,
		LineHeight:       1.4,
		LetterSpacingPx:  0.2,
		SDFSpreadPx:      8,
		BoxBudgetWidthPx: 260,
		BoxBudgetLines:   2,
		TargetCharsets:   []string{CharsetASCII, CharsetLatinExt, CharsetCJKCommon},
		AvailableGlyphs:  string(dedupeRunes(avail.String())),
		Locales:          locales,
	}
}
