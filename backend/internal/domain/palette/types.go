// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package palette implements pure-Go OKLCH color science, Hue-Shifted Ramp synthesis,
// Brettel/Viénot CVD simulation, PAL001-PAL004 audits, image extraction, and deterministic exports.
package palette

import "github.com/GeWuYou/GForge/internal/domain"

// Style profile constants matching schemas/biome-theme.v1.schema.json.
const (
	StyleHighKeyStylized   = "high-key-stylized"
	StyleBalancedStylized  = "balanced-stylized"
	StyleLowKeyAtmospheric = "low-key-atmospheric"
)

// Feedback status constants matching schemas/palette-feedback.v1.schema.json.
const (
	FeedbackPending  = "pending"
	FeedbackApproved = "approved"
	FeedbackRevise   = "revise"
	FeedbackDropped  = "dropped"
)

// Gate code and severity constants matching OpenAPI PaletteGateFinding.
const (
	GatePAL001      = "PAL001"
	GatePAL002      = "PAL002"
	GatePAL003      = "PAL003"
	GatePAL004      = "PAL004"
	SeverityError   = "error"
	SeverityWarning = "warning"
)

// Canonical semantic anchor role names.
const (
	RoleGround      = "ground"
	RoleFoliage     = "foliage"
	RoleStructural  = "structural"
	RoleInteractive = "interactive"
	RoleHazard      = "hazard"
	RoleUISurface   = "uiSurface"
	RoleUIText      = "uiText"
)

// Supported export target identifiers.
const (
	TargetLUT        = "lut"
	TargetRamp       = "ramp"
	TargetGodot      = "godot"
	TargetAseprite   = "aseprite"
	TargetGFramework = "gframework"
	TargetUnity      = "unity"
	TargetUnreal     = "unreal"
	TargetCSS        = "css"
)

// OklchAnchor defines a single semantic color anchor in OKLCH space with ramp stop count.
type OklchAnchor struct {
	L         float64 `json:"l"`
	C         float64 `json:"c"`
	H         float64 `json:"h"`
	RampStops int     `json:"rampStops"`
}

// NamedAnchor pairs a canonical semantic role name with its OKLCH anchor.
type NamedAnchor struct {
	Role   string
	Anchor OklchAnchor
}

// BiomeAnchors defines the 7 semantic color anchors for a biome.
type BiomeAnchors struct {
	Ground      OklchAnchor `json:"ground"`
	Foliage     OklchAnchor `json:"foliage"`
	Structural  OklchAnchor `json:"structural"`
	Interactive OklchAnchor `json:"interactive"`
	Hazard      OklchAnchor `json:"hazard"`
	UISurface   OklchAnchor `json:"uiSurface"`
	UIText      OklchAnchor `json:"uiText"`
}

// OrderedRoles returns all 7 semantic anchors in canonical deterministic order.
func (a BiomeAnchors) OrderedRoles() []NamedAnchor {
	return []NamedAnchor{
		{Role: RoleGround, Anchor: a.Ground},
		{Role: RoleFoliage, Anchor: a.Foliage},
		{Role: RoleStructural, Anchor: a.Structural},
		{Role: RoleInteractive, Anchor: a.Interactive},
		{Role: RoleHazard, Anchor: a.Hazard},
		{Role: RoleUISurface, Anchor: a.UISurface},
		{Role: RoleUIText, Anchor: a.UIText},
	}
}

// BiomeAtmosphere defines directional lighting, shadow, fog, and rim colors for a biome.
type BiomeAtmosphere struct {
	KeyLight      string  `json:"keyLight"`
	ShadowTint    string  `json:"shadowTint"`
	FogColor      string  `json:"fogColor"`
	RimColor      string  `json:"rimColor"`
	BiomeStrength float64 `json:"biomeStrength"`
}

// BiomeLutConfig configures deterministic 3D LUT color grading for a biome.
type BiomeLutConfig struct {
	Size               int     `json:"size"`
	Contrast           float64 `json:"contrast"`
	Saturation         float64 `json:"saturation"`
	ShadowCoolShift    float64 `json:"shadowCoolShift"`
	HighlightWarmShift float64 `json:"highlightWarmShift"`
}

// BiomeSpec describes a single biome's color anchors, atmosphere, and LUT grading.
type BiomeSpec struct {
	ID              string          `json:"id"`
	Name            string          `json:"name"`
	ReferenceImages []string        `json:"referenceImages,omitempty"`
	Anchors         BiomeAnchors    `json:"anchors"`
	Atmosphere      BiomeAtmosphere `json:"atmosphere"`
	Lut             BiomeLutConfig  `json:"lut"`
}

// PaletteBudget defines area allocation ratios and perceptual gate thresholds.
//
//nolint:revive // Preserve canonical PaletteBudget name matching OpenAPI schema.
type PaletteBudget struct {
	GroundRatio            float64 `json:"groundRatio"`
	StructuralRatio        float64 `json:"structuralRatio"`
	AccentMaxRatio         float64 `json:"accentMaxRatio"`
	MinFigureGroundDeltaL  float64 `json:"minFigureGroundDeltaL"`
	MinUITextApcaLc        float64 `json:"minUiTextApcaLc"`
	MinCvdSeparationDeltaE float64 `json:"minCvdSeparationDeltaE"`
}

// BiomeThemeSpec is the canonical disk-persisted v1 biome color theme specification.
type BiomeThemeSpec struct {
	SchemaVersion int                    `json:"schemaVersion"`
	ID            string                 `json:"id"`
	Name          string                 `json:"name"`
	StyleProfile  string                 `json:"styleProfile"`
	Budget        PaletteBudget          `json:"budget"`
	Biomes        []BiomeSpec            `json:"biomes"`
	Provenance    *domain.ProvenanceMeta `json:"provenance,omitempty"`
}

// RampStop represents a single synthesized shade stop with CVD previews.
type RampStop struct {
	Index           int     `json:"index"`
	Hex             string  `json:"hex"`
	L               float64 `json:"l"`
	C               float64 `json:"c"`
	H               float64 `json:"h"`
	DeuteranopiaHex string  `json:"deuteranopiaHex"`
	ProtanopiaHex   string  `json:"protanopiaHex"`
	TritanopiaHex   string  `json:"tritanopiaHex"`
}

// SynthesizedBiome holds all synthesized shade ramps for a biome keyed by semantic role.
type SynthesizedBiome struct {
	BiomeID string                `json:"biomeId"`
	Ramps   map[string][]RampStop `json:"ramps"`
}

// GateFinding reports a single PAL001-PAL004 check result with remediation guidance.
type GateFinding struct {
	Code        string  `json:"code"`
	BiomeID     string  `json:"biomeId"`
	Severity    string  `json:"severity"`
	Passed      bool    `json:"passed"`
	Pair        string  `json:"pair,omitempty"`
	Metric      float64 `json:"metric"`
	Threshold   float64 `json:"threshold"`
	Message     string  `json:"message"`
	Remediation string  `json:"remediation,omitempty"`
}

// AuditReport summarizes PAL001-PAL004 audit results for a biome theme spec.
type AuditReport struct {
	PaletteID string        `json:"paletteId"`
	Passed    bool          `json:"passed"`
	PassCount int           `json:"passCount"`
	FailCount int           `json:"failCount"`
	Findings  []GateFinding `json:"findings"`
}

// ColorCluster represents a dominant OKLCH color cluster extracted from a reference image.
type ColorCluster struct {
	Hex           string  `json:"hex"`
	L             float64 `json:"l"`
	C             float64 `json:"c"`
	H             float64 `json:"h"`
	Ratio         float64 `json:"ratio"`
	SuggestedRole string  `json:"suggestedRole"`
}

// ExtractedImageResult summarizes key profile percentiles and clusters for one reference image.
type ExtractedImageResult struct {
	BiomeID    string         `json:"biomeId"`
	Source     string         `json:"source"`
	KeyProfile string         `json:"keyProfile"`
	P10L       float64        `json:"p10L"`
	P50L       float64        `json:"p50L"`
	P90L       float64        `json:"p90L"`
	Clusters   []ColorCluster `json:"clusters"`
}

// FeedbackNote captures per-biome human review status and note.
type FeedbackNote struct {
	BiomeID string `json:"biomeId"`
	Status  string `json:"status"`
	Note    string `json:"note"`
}

// Feedback is the canonical v1 human review feedback record for a palette.
type Feedback struct {
	SchemaVersion int            `json:"schemaVersion"`
	PaletteID     string         `json:"paletteId"`
	UpdatedAt     string         `json:"updatedAt"`
	Status        string         `json:"status"`
	Notes         string         `json:"notes,omitempty"`
	BiomeNotes    []FeedbackNote `json:"biomeNotes,omitempty"`
}

// DefaultBudget returns balanced default perceptual budgets satisfying PAL001-PAL004.
func DefaultBudget() PaletteBudget {
	return PaletteBudget{
		GroundRatio:            0.60,
		StructuralRatio:        0.25,
		AccentMaxRatio:         0.15,
		MinFigureGroundDeltaL:  0.18,
		MinUITextApcaLc:        60.0,
		MinCvdSeparationDeltaE: 0.08,
	}
}

// SampleThemeSpec builds a bright stylized 3-biome starter palette (meadow, desert, lava)
// engineered to pass all PAL001-PAL004 color and accessibility gates out of the box.
func SampleThemeSpec(id, name string) BiomeThemeSpec {
	if id == "" {
		id = "starter-biomes"
	}
	if name == "" {
		name = "Starter Stylized Biomes"
	}
	return BiomeThemeSpec{
		SchemaVersion: 1,
		ID:            id,
		Name:          name,
		StyleProfile:  StyleHighKeyStylized,
		Budget:        DefaultBudget(),
		Biomes: []BiomeSpec{
			sampleMeadowBiome(),
			sampleDesertBiome(),
			sampleLavaBiome(),
		},
	}
}

func sampleMeadowBiome() BiomeSpec {
	return BiomeSpec{
		ID:   "meadow",
		Name: "Sunlit Meadow",
		Anchors: BiomeAnchors{
			Ground:      OklchAnchor{L: 0.80, C: 0.08, H: 130, RampStops: 5},
			Foliage:     OklchAnchor{L: 0.74, C: 0.11, H: 148, RampStops: 5},
			Structural:  OklchAnchor{L: 0.62, C: 0.03, H: 235, RampStops: 5},
			Interactive: OklchAnchor{L: 0.50, C: 0.20, H: 255, RampStops: 5},
			Hazard:      OklchAnchor{L: 0.44, C: 0.21, H: 28, RampStops: 5},
			UISurface:   OklchAnchor{L: 0.96, C: 0.02, H: 92, RampStops: 3},
			UIText:      OklchAnchor{L: 0.22, C: 0.03, H: 255, RampStops: 3},
		},
		Atmosphere: BiomeAtmosphere{
			KeyLight:      "#FFF6DE",
			ShadowTint:    "#445A84",
			FogColor:      "#DCEBC8",
			RimColor:      "#7EC8FF",
			BiomeStrength: 0.30,
		},
		Lut: BiomeLutConfig{
			Size:               32,
			Contrast:           1.04,
			Saturation:         1.05,
			ShadowCoolShift:    0.12,
			HighlightWarmShift: 0.10,
		},
	}
}

func sampleDesertBiome() BiomeSpec {
	return BiomeSpec{
		ID:   "desert",
		Name: "Sunstone Desert",
		Anchors: BiomeAnchors{
			Ground:      OklchAnchor{L: 0.83, C: 0.08, H: 78, RampStops: 5},
			Foliage:     OklchAnchor{L: 0.75, C: 0.07, H: 122, RampStops: 5},
			Structural:  OklchAnchor{L: 0.65, C: 0.06, H: 60, RampStops: 5},
			Interactive: OklchAnchor{L: 0.50, C: 0.20, H: 250, RampStops: 5},
			Hazard:      OklchAnchor{L: 0.42, C: 0.22, H: 24, RampStops: 5},
			UISurface:   OklchAnchor{L: 0.96, C: 0.02, H: 84, RampStops: 3},
			UIText:      OklchAnchor{L: 0.20, C: 0.03, H: 46, RampStops: 3},
		},
		Atmosphere: BiomeAtmosphere{
			KeyLight:      "#FFF0CC",
			ShadowTint:    "#5B4E7D",
			FogColor:      "#F2DEC0",
			RimColor:      "#FFD17A",
			BiomeStrength: 0.35,
		},
		Lut: BiomeLutConfig{
			Size:               32,
			Contrast:           1.06,
			Saturation:         1.04,
			ShadowCoolShift:    0.14,
			HighlightWarmShift: 0.12,
		},
	}
}

func sampleLavaBiome() BiomeSpec {
	return BiomeSpec{
		ID:   "lava",
		Name: "Volcanic Caldera",
		Anchors: BiomeAnchors{
			Ground:      OklchAnchor{L: 0.34, C: 0.04, H: 270, RampStops: 5},
			Foliage:     OklchAnchor{L: 0.38, C: 0.05, H: 36, RampStops: 5},
			Structural:  OklchAnchor{L: 0.48, C: 0.03, H: 265, RampStops: 5},
			Interactive: OklchAnchor{L: 0.84, C: 0.15, H: 205, RampStops: 5},
			Hazard:      OklchAnchor{L: 0.64, C: 0.22, H: 42, RampStops: 5},
			UISurface:   OklchAnchor{L: 0.20, C: 0.02, H: 275, RampStops: 3},
			UIText:      OklchAnchor{L: 0.95, C: 0.02, H: 85, RampStops: 3},
		},
		Atmosphere: BiomeAtmosphere{
			KeyLight:      "#FFD8A8",
			ShadowTint:    "#28233C",
			FogColor:      "#4B3642",
			RimColor:      "#FF844B",
			BiomeStrength: 0.42,
		},
		Lut: BiomeLutConfig{
			Size:               32,
			Contrast:           1.10,
			Saturation:         1.08,
			ShadowCoolShift:    0.16,
			HighlightWarmShift: 0.14,
		},
	}
}
