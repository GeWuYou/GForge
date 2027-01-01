// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package uichrome implements pure-Go procedural 4x-supersampled 9-slice UI chrome baking,
// Lanczos-3 downsampling, UIB001-UIB005 border/margin auditing, and deterministic Godot exports.
package uichrome

import (
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/palette"
)

// Plate kind constants matching schemas/ui-chrome.v1.schema.json.
const (
	KindPanelRecessed = "panel_recessed"
	KindPanelElevated = "panel_elevated"
	KindButton        = "button"
	KindTab           = "tab"
	KindCard          = "card"
	KindSlot          = "slot"
)

// Plate interactive state constants matching schemas/ui-chrome.v1.schema.json.
const (
	StateNormal       = "normal"
	StateHover        = "hover"
	StatePressed      = "pressed"
	StateHoverPressed = "hover_pressed"
	StateDisabled     = "disabled"
	StateFocus        = "focus"
)

// UIB audit gate code constants.
const (
	GateUIB001 = "UIB001"
	GateUIB002 = "UIB002"
	GateUIB003 = "UIB003"
	GateUIB004 = "UIB004"
	GateUIB005 = "UIB005"
	GateUIB006 = "UIB006"
)

// Supported export target identifiers.
const (
	TargetPNG    = "png"
	TargetGodot  = "godot"
	TargetUnity  = "unity"
	TargetUnreal = "unreal"
	TargetCSS    = "css"
	TargetAll    = "all"
)

// DefaultBackdropHex is the default dark studio backdrop matching audit_ui_chrome.py (21, 23, 28).
const DefaultBackdropHex = "#15171C"

// PaletteRef optionally binds a ChromeSpec to a biome inside a GForge palette.
type PaletteRef struct {
	PaletteID string `json:"paletteId"`
	BiomeID   string `json:"biomeId"`
}

// Margins defines 9-slice texture or content margins in pixels.
type Margins struct {
	Left   int `json:"left"`
	Top    int `json:"top"`
	Right  int `json:"right"`
	Bottom int `json:"bottom"`
}

// PlateSpec defines geometry, bevel, grain, and interactive states for one 9-slice UI plate.
type PlateSpec struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Kind           string   `json:"kind"`
	Width          int      `json:"width"`
	Height         int      `json:"height"`
	Margins        Margins  `json:"margins"`
	ContentMargins Margins  `json:"contentMargins"`
	CornerChamfer  int      `json:"cornerChamfer"`
	BevelWidth     int      `json:"bevelWidth"`
	GrainStrength  float64  `json:"grainStrength"`
	States         []string `json:"states"`
}

// ChromeSpec is the canonical disk-persisted v1 UI chrome 9-slice specification.
type ChromeSpec struct {
	SchemaVersion int                    `json:"schemaVersion"`
	ID            string                 `json:"id"`
	Name          string                 `json:"name"`
	PaletteRef    *PaletteRef            `json:"paletteRef,omitempty"`
	RampHex       [7]string              `json:"rampHex"`
	BackdropHex   string                 `json:"backdropHex"`
	Seed          int64                  `json:"seed"`
	Plates        []PlateSpec            `json:"plates"`
	Provenance    *domain.ProvenanceMeta `json:"provenance,omitempty"`
}

// BakedPlateImage holds one deterministically baked plate/state PNG and its SHA-256 digest.
type BakedPlateImage struct {
	PlateID  string `json:"plateId"`
	State    string `json:"state"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	PNGBytes []byte `json:"pngBytes,omitempty"`
	SHA256   string `json:"sha256"`
}

// ChromeManifestThemeTokens holds semantic Godot ThemeTokens exported alongside 9-slice chrome.
type ChromeManifestThemeTokens struct {
	Colors    map[string]string `json:"colors"`
	Constants map[string]int    `json:"constants"`
	FontSizes map[string]int    `json:"fontSizes"`
}

// ChromeManifestPlate records exported Godot variation, slice margins, and state style paths for one plate.
type ChromeManifestPlate struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Kind           string            `json:"kind"`
	Variation      string            `json:"variation"`
	BaseType       string            `json:"baseType"`
	Width          int               `json:"width"`
	Height         int               `json:"height"`
	Margins        Margins           `json:"margins"`
	ContentMargins Margins           `json:"contentMargins"`
	States         []string          `json:"states"`
	Files          map[string]string `json:"files"`
}

// ChromeManifest is the deterministic machine-readable manifest emitted under Godot exports.
type ChromeManifest struct {
	SchemaVersion int                       `json:"schemaVersion"`
	ID            string                    `json:"id"`
	Name          string                    `json:"name"`
	ThemePath     string                    `json:"themePath"`
	RampHex       [7]string                 `json:"rampHex"`
	BackdropHex   string                    `json:"backdropHex"`
	ThemeTokens   ChromeManifestThemeTokens `json:"themeTokens"`
	Plates        []ChromeManifestPlate     `json:"plates"`
}

// ExportArtifact represents one deterministically compiled UI chrome export file in memory.
type ExportArtifact struct {
	Target  string
	PlateID string
	State   string
	RelPath string
	Data    []byte
	SHA256  string
}

// AuditOptions configures pixel-level UIB001/UIB003/UIB005 PNG auditing thresholds.
type AuditOptions struct {
	BgRGB                     [3]uint8
	SymmetryTol               float64
	MinEdgeDelta              float64
	MinVerticalOpaqueCoverage float64
	OpaqueAlphaThreshold      uint8
	EdgeStripPx               int
	Margins                   *Margins
}

// GateFinding reports one UIB001-UIB005 check result.
type GateFinding struct {
	Gate      string  `json:"gate"`
	PlateID   string  `json:"plateId,omitempty"`
	State     string  `json:"state,omitempty"`
	Passed    bool    `json:"passed"`
	Message   string  `json:"message"`
	Metric    float64 `json:"metric"`
	Threshold float64 `json:"threshold"`
}

// MarginBoundsCheck summarizes UIB005 9-slice margin bounds validation for one texture.
type MarginBoundsCheck struct {
	Margins       Margins `json:"margins"`
	HorizontalSum int     `json:"horizontalSum"`
	VerticalSum   int     `json:"verticalSum"`
	Passed        bool    `json:"passed"`
}

// PNGMetrics captures exact border contrast, symmetry, coverage, and margin metrics for one PNG.
type PNGMetrics struct {
	EdgeDeltas             map[string]float64 `json:"edgeDeltas,omitempty"`
	EdgeOpaqueCoverage     map[string]float64 `json:"edgeOpaqueCoverage,omitempty"`
	HorizontalSymmetryDiff float64            `json:"horizontalSymmetryDiff"`
	MarginBounds           *MarginBoundsCheck `json:"marginBounds,omitempty"`
}

// PNGAuditResult holds the full UIB001/UIB003/UIB005 audit result for one plate/state PNG.
type PNGAuditResult struct {
	Path     string        `json:"path"`
	PlateID  string        `json:"plateId,omitempty"`
	State    string        `json:"state,omitempty"`
	Width    int           `json:"width"`
	Height   int           `json:"height"`
	Passed   bool          `json:"passed"`
	Metrics  PNGMetrics    `json:"metrics"`
	Failures []GateFinding `json:"failures"`
}

// ChromeAuditReport summarizes UIB001-UIB005 gate evaluation across an entire ChromeSpec.
type ChromeAuditReport struct {
	ChromeID     string           `json:"chromeId"`
	Passed       bool             `json:"passed"`
	PassCount    int              `json:"passCount"`
	FailCount    int              `json:"failCount"`
	Findings     []GateFinding    `json:"findings"`
	PlateResults []PNGAuditResult `json:"plateResults"`
}

// DefaultRampHex returns a dark forged-slate 7-stop hue-shifted ramp
// running from cool blue-violet shadows to a warm ivory specular crest.
func DefaultRampHex() [7]string {
	return [7]string{
		"#10131C",
		"#1B202E",
		"#272F42",
		"#3D465C",
		"#58637D",
		"#848EA3",
		"#C8C4B8",
	}
}

// ResolveRampFromPalette finds biomeID (or the first biome when biomeID is empty)
// in spec and synthesizes a 7-stop Hue-Shifted Ramp from its uiSurface anchor.
func ResolveRampFromPalette(spec palette.BiomeThemeSpec, biomeID string) ([7]string, bool) {
	if len(spec.Biomes) == 0 {
		return DefaultRampHex(), false
	}
	biome, found := findBiome(spec.Biomes, biomeID)
	if !found {
		return DefaultRampHex(), false
	}

	anchor := biome.Anchors.UISurface
	anchor.RampStops = 7
	// Keep midpoint lightness in a balanced range so stops 0..6 preserve bevel
	// separation and outer edges clear UIB001 against dark studio backdrops.
	if anchor.L < 0.40 {
		anchor.L = 0.40
	} else if anchor.L > 0.72 {
		anchor.L = 0.72
	}

	stops := palette.SynthesizeAnchorRamp(anchor)
	if len(stops) != 7 {
		return DefaultRampHex(), false
	}

	var ramp [7]string
	for i := range 7 {
		ramp[i] = stops[i].Hex
	}
	return ramp, true
}

func findBiome(biomes []palette.BiomeSpec, biomeID string) (palette.BiomeSpec, bool) {
	if biomeID == "" {
		return biomes[0], true
	}
	for _, b := range biomes {
		if b.ID == biomeID {
			return b, true
		}
	}
	return palette.BiomeSpec{}, false
}

// SampleChromeSpec builds a starter 3-plate 9-slice UI chrome specification
// engineered to pass all UIB001-UIB005 border, symmetry, coverage, and margin gates.
func SampleChromeSpec(id, name, paletteID, biomeID string) ChromeSpec {
	if id == "" {
		id = "starter-chrome"
	}
	if name == "" {
		name = "Starter Forged Chrome"
	}
	var ref *PaletteRef
	if paletteID != "" {
		ref = &PaletteRef{
			PaletteID: paletteID,
			BiomeID:   biomeID,
		}
	}
	return ChromeSpec{
		SchemaVersion: 1,
		ID:            id,
		Name:          name,
		PaletteRef:    ref,
		RampHex:       DefaultRampHex(),
		BackdropHex:   DefaultBackdropHex,
		Seed:          42,
		Plates: []PlateSpec{
			{
				ID:             "panel_recessed",
				Name:           "Recessed Panel",
				Kind:           KindPanelRecessed,
				Width:          64,
				Height:         64,
				Margins:        Margins{Left: 12, Top: 12, Right: 12, Bottom: 12},
				ContentMargins: Margins{Left: 10, Top: 10, Right: 10, Bottom: 10},
				CornerChamfer:  4,
				BevelWidth:     3,
				GrainStrength:  0.03,
				States:         []string{StateNormal},
			},
			{
				ID:             "panel_elevated",
				Name:           "Elevated Panel",
				Kind:           KindPanelElevated,
				Width:          64,
				Height:         64,
				Margins:        Margins{Left: 12, Top: 12, Right: 12, Bottom: 12},
				ContentMargins: Margins{Left: 10, Top: 10, Right: 10, Bottom: 10},
				CornerChamfer:  4,
				BevelWidth:     3,
				GrainStrength:  0.03,
				States:         []string{StateNormal},
			},
			{
				ID:             "button_primary",
				Name:           "Primary Button",
				Kind:           KindButton,
				Width:          64,
				Height:         48,
				Margins:        Margins{Left: 12, Top: 10, Right: 12, Bottom: 10},
				ContentMargins: Margins{Left: 14, Top: 8, Right: 14, Bottom: 8},
				CornerChamfer:  4,
				BevelWidth:     3,
				GrainStrength:  0.025,
				States:         []string{StateNormal, StateHover, StatePressed, StateDisabled},
			},
		},
	}
}
