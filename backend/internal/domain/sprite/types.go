// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package sprite implements a pure-Go 2D sprite & sprite-sheet post-processing,
// chroma-key/double-background matting, RGBA layer integrity audit, walk-gait audit,
// and declarative recipe execution engine.
package sprite

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"

	"github.com/GeWuYou/GForge/internal/domain"
)

// Chroma key color identifiers.
const (
	KeyColorGreen   = "green"
	KeyColorMagenta = "magenta"
	KeyColorNone    = "none"
)

// Anchor alignment mode identifiers.
const (
	AnchorModeFoot   = "foot"
	AnchorModeCenter = "center"
)

// Row mirroring flip mode identifiers.
const (
	FlipModeHorizontal = "horizontal"
	FlipModeVertical   = "vertical"
)

// Strip scaling reference modes for row splicing.
const (
	ScaleRefAuto = "auto"
	ScaleRefBBox = "bbox"
	ScaleRefBody = "body"
)

// BoxRegion defines a named gameplay collision or combat rectangle on a sprite sheet or frame.
type BoxRegion struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"` // hitbox | hurtbox | collider
	X     int    `json:"x"`
	Y     int    `json:"y"`
	W     int    `json:"w"`
	H     int    `json:"h"`
	Frame string `json:"frame,omitempty"` // e.g. "0:0" (row:col)
}

// FrameEvent defines a named gameplay animation trigger on a specific sprite frame
// (e.g. hit_start, footstep, sfx_cue, vfx_socket).
type FrameEvent struct {
	Frame   string         `json:"frame"`
	Name    string         `json:"name"`
	Tag     string         `json:"tag,omitempty"`
	Payload map[string]any `json:"payload,omitempty"`
}

// SheetMeta is the canonical v1 metadata sidecar (*.sheet.json) for an aligned sprite sheet.
type SheetMeta struct {
	Cols                int                    `json:"cols"`
	Rows                int                    `json:"rows"`
	CellWidth           int                    `json:"cell_width"`
	CellHeight          int                    `json:"cell_height"`
	StandingHeightRatio float64                `json:"standing_height_ratio,omitempty"`
	BottomPadRatio      float64                `json:"bottom_pad_ratio"`
	AnchorXRatio        float64                `json:"anchor_x_ratio,omitempty"`
	AnchorMode          string                 `json:"anchor_mode,omitempty"`
	Animations          map[string]int         `json:"animations,omitempty"`
	RowFrames           []int                  `json:"row_frames,omitempty"`
	FPS                 float64                `json:"fps,omitempty"`
	FrameDurationsMs    map[string]int         `json:"frame_durations_ms,omitempty"`
	FrameEvents         []FrameEvent           `json:"frame_events,omitempty"`
	Offsets             map[string][2]int      `json:"offsets,omitempty"`
	ExcludedFrames      []string               `json:"excluded_frames,omitempty"`
	Hitboxes            []BoxRegion            `json:"hitboxes,omitempty"`
	Hurtboxes           []BoxRegion            `json:"hurtboxes,omitempty"`
	Colliders           []BoxRegion            `json:"colliders,omitempty"`
	Provenance          *domain.ProvenanceMeta `json:"provenance,omitempty"`
}

// ProcessSpriteOptions configures single static sprite chroma-keying, cropping, and resizing.
type ProcessSpriteOptions struct {
	TargetHeight    int
	Pad             int
	KeyLow          float64
	KeyHigh         float64
	DespillStrength float64
	KeyColor        string
	BleedPx         int
}

// DefaultProcessSpriteOptions returns standard defaults for single static sprite processing.
func DefaultProcessSpriteOptions() ProcessSpriteOptions {
	return ProcessSpriteOptions{
		TargetHeight:    128,
		Pad:             4,
		KeyLow:          28.0,
		KeyHigh:         95.0,
		DespillStrength: 1.0,
		KeyColor:        KeyColorGreen,
		BleedPx:         2,
	}
}

// ProcessSheetOptions configures chroma-keyed sprite-sheet slicing, scaling, and alignment.
type ProcessSheetOptions struct {
	TargetStandingHeight int
	Cols                 int
	Rows                 int
	AnchorMode           string
	PadX                 int
	PadTop               int
	PadBottom            int
	ZeroPad              bool
	KeyLow               float64
	KeyHigh              float64
	DespillStrength      float64
	KeyColor             string
	BleedPx              int
}

// DefaultProcessSheetOptions returns standard defaults for animated sprite-sheet processing.
func DefaultProcessSheetOptions() ProcessSheetOptions {
	return ProcessSheetOptions{
		TargetStandingHeight: 144,
		Cols:                 4,
		Rows:                 4,
		AnchorMode:           AnchorModeFoot,
		PadX:                 8,
		PadTop:               8,
		PadBottom:            6,
		KeyLow:               34.0,
		KeyHigh:              96.0,
		DespillStrength:      1.0,
		KeyColor:             KeyColorGreen,
		BleedPx:              2,
	}
}

// SpliceRowOptions configures replacing one action row in an existing sprite sheet from a strip.
type SpliceRowOptions struct {
	RowIndex             int
	StripCols            int
	StripRows            int
	TargetStandingHeight int
	AnchorMode           string
	StripScaleRef        string
	StripHeightMult      float64
	PadX                 int
	PadTop               int
	PadBottom            int
	ZeroPad              bool
	KeyLow               float64
	KeyHigh              float64
	KeyColor             string
	BleedPx              int
}

// DefaultSpliceRowOptions returns standard defaults for row splicing.
func DefaultSpliceRowOptions() SpliceRowOptions {
	return SpliceRowOptions{
		RowIndex:        1,
		StripCols:       4,
		StripRows:       2,
		StripScaleRef:   ScaleRefAuto,
		StripHeightMult: 1.0,
		PadX:            8,
		PadTop:          8,
		PadBottom:       6,
		KeyLow:          34.0,
		KeyHigh:         96.0,
		KeyColor:        KeyColorGreen,
		BleedPx:         2,
	}
}

// MirrorRowOptions configures mirroring a sprite-sheet row horizontally or vertically around its anchor.
type MirrorRowOptions struct {
	SourceRow  int
	TargetRow  *int
	TargetName string
	FlipMode   string
	BleedPx    int
}

// PackFramesOptions configures packing individual frame images into an aligned sprite sheet.
type PackFramesOptions struct {
	TargetStandingHeight int
	AnchorMode           string
	ChromaKey            string
	KeyLow               float64
	KeyHigh              float64
	BleedPx              int
	RowName              string
	ColsPerRow           int
	PadX                 int
	PadTop               int
	PadBottom            int
	ZeroPad              bool
}

// DefaultPackFramesOptions returns standard defaults for packing loose frame images.
func DefaultPackFramesOptions() PackFramesOptions {
	return PackFramesOptions{
		TargetStandingHeight: 128,
		AnchorMode:           AnchorModeFoot,
		ChromaKey:            KeyColorNone,
		KeyLow:               34.0,
		KeyHigh:              96.0,
		BleedPx:              2,
		RowName:              "action",
		PadX:                 8,
		PadTop:               8,
		PadBottom:            6,
	}
}

// DoubleBgMatteOptions configures dual black/white background physical alpha matting.
type DoubleBgMatteOptions struct {
	Tolerance           float64
	EdgeContrast        float64
	FrontierErodePasses int
	BleedPx             int
	CropTight           bool
	Pad                 int
}

// DefaultDoubleBgMatteOptions returns standard defaults for dual-background matting.
func DefaultDoubleBgMatteOptions() DoubleBgMatteOptions {
	return DoubleBgMatteOptions{
		Tolerance:    50.0,
		EdgeContrast: 50.0,
		BleedPx:      2,
	}
}

// LayerAuditOptions configures S1/S2/S3/S5 RGBA layer integrity gates.
type LayerAuditOptions struct {
	MaxBlackCore       int
	MaxOrphanPx        int
	OrphanMaxComponent int
	MinStraightCut     int
	CheckDarkHalo      bool
}

// StraightCut describes an interior axis-aligned alpha boundary cut flagged by S3.
type StraightCut struct {
	Orientation string `json:"orientation"`
	Axis        int    `json:"axis"`
	Direction   string `json:"direction"`
	Start       int    `json:"start"`
	Length      int    `json:"length"`
}

// LayerAuditReport summarizes S1/S2/S3/S5 RGBA layer integrity audit findings.
type LayerAuditReport struct {
	Size               [2]int        `json:"size"`
	S1BlackCorePx      int           `json:"s1_black_core_px"`
	S1Mode             string        `json:"s1_mode"`
	S2OrphanPx         int           `json:"s2_orphan_px"`
	S2OrphanComponents int           `json:"s2_orphan_components"`
	S2TotalComponents  int           `json:"s2_total_components"`
	S3StraightCuts     []StraightCut `json:"s3_straight_cuts"`
	S3StraightCutCount int           `json:"s3_straight_cut_count"`
	S3MaxStraightCutPx int           `json:"s3_max_straight_cut_px"`
	S4OpaquePx         int           `json:"s4_opaque_px"`
	S5DarkHaloPx       int           `json:"s5_dark_halo_px"`
	S5Strict           bool          `json:"s5_strict"`
	Passed             bool          `json:"passed"`
	Failures           []string      `json:"failures"`
	Advisories         []string      `json:"advisories"`
}

// WalkGaitOptions configures quantitative bipedal walk-gait anti-slide thresholds.
type WalkGaitOptions struct {
	RowIndex       int
	MaxTorsoJitter float64
	MinSpanRange   int
	MinAdjDiff     float64
	MaxHeadBob     float64
	MaxLegLumFlips int
	LumDeadzone    float64
}

// WalkGaitReport summarizes quantitative walk-cycle stability and stride-alternation checks.
type WalkGaitReport struct {
	RowIndex             int       `json:"row_index"`
	FrameCount           int       `json:"frame_count"`
	TorsoJitterPx        float64   `json:"torso_jitter_px"`
	HeadYsPx             []int     `json:"head_ys_px"`
	HeadBobRangePx       int       `json:"head_bob_range_px"`
	LegSpansPx           []int     `json:"leg_spans_px"`
	LegSpanRangePx       int       `json:"leg_span_range_px"`
	FrontMinusBackLum    []float64 `json:"front_minus_back_lum"`
	LegLumSignFlips      int       `json:"leg_lum_sign_flips"`
	AdjLegDiffs          []float64 `json:"adj_leg_diffs"`
	MeanAdjLegDiff       float64   `json:"mean_adj_leg_diff"`
	HasStrideAlternation bool      `json:"has_stride_alternation"`
	Passed               bool      `json:"passed"`
	Failures             []string  `json:"failures"`
}

// Recipe is a declarative schema-1 sequential sprite post-processing pipeline.
type Recipe struct {
	Schema int          `json:"schema"`
	Steps  []RecipeStep `json:"steps"`
}

// RecipeStep describes one operation in a declarative sprite Recipe.
type RecipeStep struct {
	Op            string   `json:"op"`
	Input         string   `json:"input,omitempty"`
	Output        string   `json:"output,omitempty"`
	Meta          string   `json:"meta,omitempty"`
	OutMeta       string   `json:"out_meta,omitempty"`
	Black         string   `json:"black,omitempty"`
	White         string   `json:"white,omitempty"`
	BaseSheet     string   `json:"base_sheet,omitempty"`
	BaseMeta      string   `json:"base_meta,omitempty"`
	Strip         string   `json:"strip,omitempty"`
	Sheet         string   `json:"sheet,omitempty"`
	Reference     string   `json:"reference,omitempty"`
	KeyColor      string   `json:"key_color,omitempty"`
	KeyLow        *float64 `json:"key_low,omitempty"`
	KeyHigh       *float64 `json:"key_high,omitempty"`
	BleedPx       *int     `json:"bleed_px,omitempty"`
	Tolerance     *float64 `json:"tolerance,omitempty"`
	EdgeContrast  *float64 `json:"edge_contrast,omitempty"`
	ErodePasses   int      `json:"erode_passes,omitempty"`
	CropTight     bool     `json:"crop_tight,omitempty"`
	Pad           int      `json:"pad,omitempty"`
	TargetHeight  int      `json:"target_height,omitempty"`
	Cols          int      `json:"cols,omitempty"`
	Rows          int      `json:"rows,omitempty"`
	AnchorMode    string   `json:"anchor_mode,omitempty"`
	RowIndex      *int     `json:"row_index,omitempty"`
	StripCols     int      `json:"strip_cols,omitempty"`
	StripRows     int      `json:"strip_rows,omitempty"`
	StripScaleRef string   `json:"strip_scale_ref,omitempty"`
	SourceRow     *int     `json:"source_row,omitempty"`
	TargetRow     *int     `json:"target_row,omitempty"`
	TargetName    string   `json:"target_name,omitempty"`
	FlipMode      string   `json:"flip_mode,omitempty"`
	Strict        bool     `json:"strict,omitempty"`
	CheckDarkHalo bool     `json:"check_dark_halo,omitempty"`
}

// RecipeReceipt records the outcome of a single executed RecipeStep.
type RecipeReceipt struct {
	Step     int      `json:"step"`
	Op       string   `json:"op"`
	Output   string   `json:"output,omitempty"`
	Meta     string   `json:"meta,omitempty"`
	Size     []int    `json:"size,omitempty"`
	Rows     int      `json:"rows,omitempty"`
	Passed   *bool    `json:"passed,omitempty"`
	Failures []string `json:"failures,omitempty"`
}

// RecipeResult summarizes the execution of an entire Recipe.
type RecipeResult struct {
	Recipe    string          `json:"recipe"`
	Steps     []RecipeReceipt `json:"steps"`
	FinalPNG  string          `json:"final_png,omitempty"`
	FinalMeta string          `json:"final_meta,omitempty"`
}

// RowFrameCount returns the valid frame count for a sheet row, honoring optional RowFrames metadata.
func RowFrameCount(meta SheetMeta, rowIdx int) int {
	cols := max(1, meta.Cols)
	if rowIdx >= 0 && rowIdx < len(meta.RowFrames) {
		return max(1, min(cols, meta.RowFrames[rowIdx]))
	}
	return cols
}

// ToNRGBA converts any image.Image into a freshly allocated zero-origin *image.NRGBA,
// preserving non-zero RGB values on transparent pixels when the input is already *image.NRGBA.
func ToNRGBA(img image.Image) *image.NRGBA {
	if img == nil {
		return image.NewNRGBA(image.Rectangle{})
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	if src, ok := img.(*image.NRGBA); ok {
		rowBytes := w * 4
		for y := 0; y < h; y++ {
			srcOff := src.PixOffset(b.Min.X, b.Min.Y+y)
			dstOff := y * out.Stride
			copy(out.Pix[dstOff:dstOff+rowBytes], src.Pix[srcOff:srcOff+rowBytes])
		}
		return out
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			off := y*out.Stride + x*4
			out.Pix[off] = c.R
			out.Pix[off+1] = c.G
			out.Pix[off+2] = c.B
			out.Pix[off+3] = c.A
		}
	}
	return out
}

// EncodePNG encodes an image to PNG bytes.
func EncodePNG(img image.Image) ([]byte, error) {
	if img == nil {
		return nil, fmt.Errorf("cannot encode nil image")
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("encode png: %w", err)
	}
	return buf.Bytes(), nil
}

// DecodePNG decodes PNG bytes into a zero-origin *image.NRGBA after checking pixel dimension bounds.
func DecodePNG(raw []byte) (*image.NRGBA, error) {
	if _, err := domain.ValidatePNGConfigBytes(raw); err != nil {
		return nil, err
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode png: %w", err)
	}
	return ToNRGBA(img), nil
}
