// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package mediaqa implements pure-Go quantitative QA gates for 2D VFX craft
// previews (VFX001-VFX005 + golden-frame SHA-256) and game trailer deliverables
// (TRL001-TRL005). All external media tool invocations live in internal/adapters.
package mediaqa

import "github.com/GeWuYou/GForge/internal/domain"

// VFX specimen category constants matching schemas/vfx-preview.v1.schema.json.
const (
	CategoryUnit      = "unit"
	CategoryStructure = "structure"
	CategoryVFX       = "vfx"
	CategoryIcon      = "icon"
)

// VFX quantitative craft audit gate identifiers.
const (
	GateVFX001        = "VFX001"
	GateVFX002        = "VFX002"
	GateVFX003        = "VFX003"
	GateVFX004        = "VFX004"
	GateVFX005        = "VFX005"
	GateVFXGolden     = "VFX_GOLDEN"
	GateVFXPerceptual = "VFX_PERCEPTUAL"
)

// Trailer quantitative QA gate identifiers matching audit_trailer.py.
const (
	GateTRL001 = "TRL001"
	GateTRL002 = "TRL002"
	GateTRL003 = "TRL003"
	GateTRL004 = "TRL004"
	GateTRL005 = "TRL005"
)

// Audit status constants shared by VFX and trailer QA reports.
const (
	StatusPass = "PASS"
	StatusWarn = "WARN"
	StatusFail = "FAIL"
)

// Default thresholds shared across VFX and trailer QA gates.
const (
	DefaultChatVariantMaxMB = 20.0
	DefaultMinWavPeak       = 0.005
)

// DefaultVfxBackgroundRGB is the canonical neutral dark backdrop (#12161E).
var DefaultVfxBackgroundRGB = [3]uint8{18, 22, 30}

// VfxPreviewManifest describes a v1 VFX specimen preview manifest on disk.
type VfxPreviewManifest struct {
	SchemaVersion int                    `json:"schemaVersion"`
	ID            string                 `json:"id"`
	Name          string                 `json:"name"`
	BackgroundRGB [3]uint8               `json:"backgroundRgb"`
	Provenance    *domain.ProvenanceMeta `json:"provenance,omitempty"`
	Specimens     []VfxSpecimenSpec      `json:"specimens"`
}

// VfxSpecimenSpec declares one rendered specimen PNG inside a VfxPreviewManifest.
type VfxSpecimenSpec struct {
	Key          string   `json:"key"`
	Name         string   `json:"name"`
	Category     string   `json:"category"`
	Path         string   `json:"path"`
	GoldenSHA256 string   `json:"goldenSha256,omitempty"`
	GoldenPath   string   `json:"goldenPath,omitempty"`
	MinSSIM      *float64 `json:"minSsim,omitempty"`
	MaxDeltaE    *float64 `json:"maxDeltaE,omitempty"`
}

// VfxSpecimenMetrics captures pixel-level silhouette and luminance craft metrics.
type VfxSpecimenMetrics struct {
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	TotalPixels      int     `json:"totalPixels"`
	ForegroundPixels int     `json:"foregroundPixels"`
	Coverage         float64 `json:"coverage"`
	EdgeMarginPx     int     `json:"edgeMarginPx"`
	BgLuma           float64 `json:"bgLuma"`
	MeanFgLuma       float64 `json:"meanFgLuma"`
	P10FgLuma        float64 `json:"p10FgLuma"`
	P85FgLuma        float64 `json:"p85FgLuma"`
	P90FgLuma        float64 `json:"p90FgLuma"`
	BgContrastDelta  float64 `json:"bgContrastDelta"`
	LumaSpread       float64 `json:"lumaSpread"`
	BrightAccentRate float64 `json:"brightAccentRate"`
	SHA256           string  `json:"sha256,omitempty"`
}

// VfxGateFinding reports the outcome of one VFX craft gate check.
type VfxGateFinding struct {
	Gate        string  `json:"gate"`
	SpecimenKey string  `json:"specimenKey,omitempty"`
	Severity    string  `json:"severity"`
	Passed      bool    `json:"passed"`
	Message     string  `json:"message"`
	Metric      float64 `json:"metric"`
	Threshold   float64 `json:"threshold"`
}

// VfxSpecimenReport summarizes VFX001-VFX005 and golden-hash checks for one specimen.
type VfxSpecimenReport struct {
	Key            string                `json:"key"`
	Name           string                `json:"name"`
	Category       string                `json:"category"`
	Path           string                `json:"path"`
	Passed         bool                  `json:"passed"`
	SHA256         string                `json:"sha256,omitempty"`
	GoldenMatch    *bool                 `json:"goldenMatch,omitempty"`
	PerceptualDiff *PerceptualDiffReport `json:"perceptualDiff,omitempty"`
	Metrics        VfxSpecimenMetrics    `json:"metrics"`
	Findings       []VfxGateFinding      `json:"findings"`
	Failures       []VfxGateFinding      `json:"failures"`
	Advisories     []VfxGateFinding      `json:"advisories,omitempty"`
}

// VfxAuditReport aggregates VFX craft audit results across an entire manifest.
type VfxAuditReport struct {
	ManifestID    string              `json:"manifestId"`
	Passed        bool                `json:"passed"`
	PassCount     int                 `json:"passCount"`
	FailCount     int                 `json:"failCount"`
	AdvisoryCount int                 `json:"advisoryCount"`
	Specimens     []VfxSpecimenReport `json:"specimens"`
	Findings      []VfxGateFinding    `json:"findings"`
}

// TrailerManifest describes a v1 trailer deliverables manifest on disk.
type TrailerManifest struct {
	SchemaVersion     int                               `json:"schemaVersion"`
	ID                string                            `json:"id"`
	Name              string                            `json:"name"`
	TargetDurationSec *float64                          `json:"targetDurationSec,omitempty"`
	RawDir            string                            `json:"rawDir,omitempty"`
	Provenance        *domain.ProvenanceMeta            `json:"provenance,omitempty"`
	Deliverables      map[string]TrailerDeliverableSpec `json:"deliverables"`
}

// TrailerDeliverableSpec declares expected properties for one trailer output variant.
type TrailerDeliverableSpec struct {
	Path        string   `json:"path"`
	Width       *int     `json:"width,omitempty"`
	Height      *int     `json:"height,omitempty"`
	FPS         *float64 `json:"fps,omitempty"`
	DurationSec *float64 `json:"durationSec,omitempty"`
	MaxMB       *float64 `json:"maxMb,omitempty"`
}

// VideoStreamInfo holds probed video stream properties for a trailer deliverable.
type VideoStreamInfo struct {
	Codec  string  `json:"codec"`
	PixFmt string  `json:"pixFmt"`
	Width  int     `json:"width"`
	Height int     `json:"height"`
	FPS    float64 `json:"fps"`
}

// AudioStreamInfo holds probed audio stream properties and loudness stats.
type AudioStreamInfo struct {
	Codec        string   `json:"codec"`
	SampleRate   int      `json:"sampleRate"`
	Channels     int      `json:"channels"`
	MeanVolumeDB *float64 `json:"meanVolumeDb,omitempty"`
	MaxVolumeDB  *float64 `json:"maxVolumeDb,omitempty"`
}

// ProbedMedia holds ffprobe and optional ffmpeg volumedetect output for one media file.
type ProbedMedia struct {
	Path        string           `json:"path"`
	SizeBytes   int64            `json:"sizeBytes"`
	SizeMB      float64          `json:"sizeMb"`
	DurationSec float64          `json:"durationSec"`
	Video       *VideoStreamInfo `json:"video,omitempty"`
	Audio       *AudioStreamInfo `json:"audio,omitempty"`
}

// DeliverableEvalOptions configures TRL001-TRL004 evaluation thresholds.
type DeliverableEvalOptions struct {
	ExpectedWidth    *int
	ExpectedHeight   *int
	ExpectedFPS      *float64
	ExpectedDuration *float64
	DurationTol      float64
	MaxMB            *float64
	MinMeanDB        float64
	MaxMeanDB        float64
	MaxPeakDB        float64
	CheckVolume      bool
}

// RawShotMeta models a raw capture shot_meta.json file evaluated by TRL005.
type RawShotMeta struct {
	ShotID           string  `json:"shot_id"`
	Locale           string  `json:"locale"`
	TargetFrames     int     `json:"target_frames"`
	CapturedPNGCount int     `json:"captured_png_count"`
	WavSampleRate    int     `json:"wav_sample_rate"`
	WavPeak          float64 `json:"wav_peak"`
	AllowSilent      bool    `json:"allow_silent,omitempty"`
}

// TrailerFinding represents one TRL001-TRL005 failure finding.
type TrailerFinding struct {
	Gate    string `json:"gate"`
	Target  string `json:"target"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

// TrailerAuditReport summarizes TRL001-TRL005 evaluation across deliverables and raw shots.
type TrailerAuditReport struct {
	ManifestID          string                 `json:"manifestId,omitempty"`
	Status              string                 `json:"status"`
	Passed              bool                   `json:"passed"`
	DeliverablesChecked int                    `json:"deliverablesChecked"`
	RawShotsChecked     int                    `json:"rawShotsChecked"`
	FailureCount        int                    `json:"failureCount"`
	Deliverables        map[string]ProbedMedia `json:"deliverables"`
	Findings            []TrailerFinding       `json:"findings"`
}
