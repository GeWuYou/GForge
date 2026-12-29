// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package typography implements pure-Go glyph coverage auditing (ASCII/Latin/CJK/custom),
// multi-locale string-expansion & truncation overflow simulation (+35% German, CJK line-height,
// RTL flags), missing-key & placeholder parity checks, and BMFont/SDF font metrics export.
package typography

import "github.com/GeWuYou/GForge/internal/domain"

// Supported typography export targets.
const (
	TargetGodot  = "godot"
	TargetBMFont = "bmfont"
	TargetUnity  = "unity"
	TargetCSS    = "css"
)

// Supported named target charsets for glyph coverage audits.
const (
	CharsetASCII     = "ascii"
	CharsetLatinExt  = "latin-ext"
	CharsetCJKCommon = "cjk-common"
	CharsetCustom    = "custom"
)

// Supported glyph atlas distance-field rendering modes.
const (
	AtlasModeSDF   = "sdf"
	AtlasModeMSDF  = "msdf"
	AtlasModeMTSDF = "mtsdf"
)

// Typography QA gate identifiers.
const (
	GateTYP001 = "TYP001" // Glyph coverage across target charsets
	GateTYP002 = "TYP002" // Localization string expansion / box truncation overflow
	GateTYP003 = "TYP003" // Missing localization keys vs base locale
	GateTYP004 = "TYP004" // Placeholder token parity ({var}, %s, %d, etc.)
)

// LocaleStrings holds localized strings and layout properties for one target locale.
type LocaleStrings struct {
	Locale          string            `json:"locale"`
	Label           string            `json:"label,omitempty"`
	RTL             bool              `json:"rtl,omitempty"`
	ExpansionFactor float64           `json:"expansionFactor,omitempty"`
	LineHeightMult  float64           `json:"lineHeightMult,omitempty"`
	Strings         map[string]string `json:"strings"`
}

// TypographySpec is the canonical disk-persisted v1 typography & localization QA specification.
//
//nolint:revive // Preserve canonical TypographySpec name matching OpenAPI schema.
type TypographySpec struct {
	SchemaVersion          int                    `json:"schemaVersion"`
	ID                     string                 `json:"id"`
	Name                   string                 `json:"name"`
	FontFamily             string                 `json:"fontFamily"`
	FontPath               string                 `json:"fontPath,omitempty"`
	FallbackFontPaths      []string               `json:"fallbackFontPaths,omitempty"`
	LocalizationTablePaths []string               `json:"localizationTablePaths,omitempty"`
	AtlasMode              string                 `json:"atlasMode,omitempty"`
	MultiPage              bool                   `json:"multiPage,omitempty"`
	MaxAtlasSize           int                    `json:"maxAtlasSize,omitempty"`
	BaseSizePx             int                    `json:"baseSizePx"`
	LineHeight             float64                `json:"lineHeight"`
	LetterSpacingPx        float64                `json:"letterSpacingPx,omitempty"`
	SDFSpreadPx            int                    `json:"sdfSpreadPx,omitempty"`
	BoxBudgetWidthPx       int                    `json:"boxBudgetWidthPx"`
	BoxBudgetLines         int                    `json:"boxBudgetLines"`
	TargetCharsets         []string               `json:"targetCharsets"`
	CustomGlyphs           string                 `json:"customGlyphs,omitempty"`
	AvailableGlyphs        string                 `json:"availableGlyphs,omitempty"`
	Provenance             *domain.ProvenanceMeta `json:"provenance,omitempty"`
	Locales                []LocaleStrings        `json:"locales"`
}

// OverflowSimulation reports box-fit simulation for one (locale, key) string.
type OverflowSimulation struct {
	Locale           string  `json:"locale"`
	Key              string  `json:"key"`
	Text             string  `json:"text"`
	RTL              bool    `json:"rtl"`
	ExpansionFactor  float64 `json:"expansionFactor"`
	LineHeightMult   float64 `json:"lineHeightMult"`
	EstimatedWidthPx float64 `json:"estimatedWidthPx"`
	EstimatedLines   int     `json:"estimatedLines"`
	OverflowPx       float64 `json:"overflowPx"`
	Overflows        bool    `json:"overflows"`
}

// PlaceholderMismatch records a placeholder parity discrepancy between base and target locale.
type PlaceholderMismatch struct {
	Locale   string   `json:"locale"`
	Key      string   `json:"key"`
	Expected []string `json:"expected"`
	Actual   []string `json:"actual"`
}

// CharsetCoverage reports glyph coverage metrics for one named charset bucket.
type CharsetCoverage struct {
	Charset      string   `json:"charset"`
	Required     int      `json:"required"`
	Covered      int      `json:"covered"`
	CoveragePct  float64  `json:"coveragePct"`
	MissingRunes []string `json:"missingRunes,omitempty"`
}

// GateFinding reports one TYP001-TYP004 audit check result.
type GateFinding struct {
	Gate      string  `json:"gate"`
	Passed    bool    `json:"passed"`
	Severity  string  `json:"severity"`
	Metric    float64 `json:"metric"`
	Threshold float64 `json:"threshold"`
	Message   string  `json:"message"`
}

// AuditReport summarizes glyph coverage, overflow simulations, missing keys, and placeholder parity.
type AuditReport struct {
	TypographyID          string                `json:"typographyId"`
	Passed                bool                  `json:"passed"`
	GlyphCoveragePct      float64               `json:"glyphCoveragePct"`
	RequiredGlyphCount    int                   `json:"requiredGlyphCount"`
	CoveredGlyphCount     int                   `json:"coveredGlyphCount"`
	MissingGlyphs         []string              `json:"missingGlyphs"`
	CharsetBreakdown      []CharsetCoverage     `json:"charsetBreakdown"`
	MissingKeys           map[string][]string   `json:"missingKeys"`
	PlaceholderMismatches []PlaceholderMismatch `json:"placeholderMismatches"`
	Overflows             []OverflowSimulation  `json:"overflows"`
	OverflowCount         int                   `json:"overflowCount"`
	PassCount             int                   `json:"passCount"`
	FailCount             int                   `json:"failCount"`
	Findings              []GateFinding         `json:"findings"`
}

// ExportArtifact represents one deterministically compiled font/typography export file.
type ExportArtifact struct {
	Target  string
	RelPath string
	Data    []byte
	SHA256  string
}
