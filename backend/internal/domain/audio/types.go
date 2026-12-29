// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package audio implements a pure-Go deterministic procedural + sample audio synthesis,
// 16-bit PCM WAV encoding/decoding, waveform peak extraction, and acoustic QA audit engine.
package audio

import "github.com/GeWuYou/GForge/internal/domain"

// Cue category constants matching schemas/audio-recipes.v1.schema.json.
const (
	CategoryExplosion = "explosion"
	CategoryImpact    = "impact"
	CategorySkill     = "skill"
	CategoryUI        = "ui"
	CategoryLoop      = "loop"
	CategoryAmbient   = "ambient"
)

// Layer synthesis type constants matching schemas/audio-recipes.v1.schema.json.
const (
	LayerOsc    = "osc"
	LayerFM     = "fm"
	LayerModal  = "modal"
	LayerNoise  = "noise"
	LayerPluck  = "pluck"
	LayerSample = "sample"
)

// Oscillator waveform constants.
const (
	WaveformSine     = "sine"
	WaveformSquare   = "square"
	WaveformSaw      = "saw"
	WaveformTriangle = "triangle"
)

// Pitch sweep curve constants.
const (
	CurveLinear = "linear"
	CurveSqrt   = "sqrt"
	CurveExp    = "exp"
)

// Noise color constants.
const (
	NoiseWhite   = "white"
	NoisePink    = "pink"
	NoiseCrackle = "crackle"
)

// Biquad filter type constants.
const (
	FilterLowpass  = "lowpass"
	FilterHighpass = "highpass"
	FilterBandpass = "bandpass"
)

// Default rendering and auditing constants matching audio_pipeline.py.
const (
	DefaultSampleRate         = 24000
	DefaultPeakCeilingDB      = -1.0
	DefaultAuditPeakCeilingDB = -0.95
	DefaultHighpassHz         = 40.0
	DefaultLowpassHz          = 8500.0
	DefaultResPrefix          = "res://assets/audio/sfx"
	DefaultWaveformBins       = 64
)

// CategoryRMSBand defines the target and allowed RMS loudness band (dBFS) for a cue category.
type CategoryRMSBand struct {
	TargetDB     float64 `json:"targetDb"`
	MinAllowedDB float64 `json:"minAllowedDb"`
	MaxAllowedDB float64 `json:"maxAllowedDb"`
}

// CategoryRMSDB maps each cue category to its canonical target and allowed RMS band (dBFS),
// matching gewuyou-audio-asset-pipeline/scripts/audio_pipeline.py.
var CategoryRMSDB = map[string]CategoryRMSBand{
	CategoryExplosion: {TargetDB: -20.0, MinAllowedDB: -24.5, MaxAllowedDB: -15.5},
	CategoryImpact:    {TargetDB: -23.0, MinAllowedDB: -28.5, MaxAllowedDB: -17.5},
	CategorySkill:     {TargetDB: -24.0, MinAllowedDB: -29.5, MaxAllowedDB: -18.5},
	CategoryUI:        {TargetDB: -25.0, MinAllowedDB: -32.5, MaxAllowedDB: -19.5},
	CategoryLoop:      {TargetDB: -28.0, MinAllowedDB: -34.5, MaxAllowedDB: -22.5},
	CategoryAmbient:   {TargetDB: -32.0, MinAllowedDB: -40.5, MaxAllowedDB: -25.5},
}

// AudioRecipePack is the canonical disk-persisted v1 audio recipe pack specification.
//
//nolint:revive // Preserve canonical AudioRecipePack name matching JSON schema and API contract.
type AudioRecipePack struct {
	SchemaVersion int                    `json:"schemaVersion"`
	ID            string                 `json:"id"`
	Name          string                 `json:"name"`
	SampleRate    int                    `json:"sampleRate,omitempty"`
	PeakCeilingDB *float64               `json:"peakCeilingDb,omitempty"`
	HighpassHz    *float64               `json:"highpassHz,omitempty"`
	LowpassHz     *float64               `json:"lowpassHz,omitempty"`
	ResPrefix     string                 `json:"resPrefix,omitempty"`
	Provenance    *domain.ProvenanceMeta `json:"provenance,omitempty"`
	Cues          []CueSpec              `json:"cues"`
}

// CueSpec defines one audio cue, its playback metadata, variants, and synthesis layers.
type CueSpec struct {
	ID                   string      `json:"id"`
	Category             string      `json:"category"`
	DurationMs           float64     `json:"durationMs"`
	Variants             int         `json:"variants,omitempty"`
	Loop                 bool        `json:"loop,omitempty"`
	Seed                 *int64      `json:"seed,omitempty"`
	TargetRMSDB          *float64    `json:"targetRmsDb,omitempty"`
	FileName             string      `json:"fileName,omitempty"`
	VoiceGroup           string      `json:"voiceGroup,omitempty"`
	Priority             int         `json:"priority,omitempty"`
	MinIntervalMsec      *int        `json:"minIntervalMsec,omitempty"`
	MaxConcurrentSameCue int         `json:"maxConcurrentSameCue,omitempty"`
	GainDB               float64     `json:"gainDb,omitempty"`
	PitchJitter          *float64    `json:"pitchJitter,omitempty"`
	VolumeJitterDB       *float64    `json:"volumeJitterDb,omitempty"`
	Bus                  string      `json:"bus,omitempty"`
	Layers               []LayerSpec `json:"layers"`
}

// LayerSpec defines one procedural or sample synthesis layer inside a cue.
type LayerSpec struct {
	Type           string         `json:"type"`
	DelayMs        float64        `json:"delayMs,omitempty"`
	DurationMs     *float64       `json:"durationMs,omitempty"`
	Gain           *float64       `json:"gain,omitempty"`
	LockPitch      bool           `json:"lockPitch,omitempty"`
	Env            *EnvelopeSpec  `json:"env,omitempty"`
	Filter         *FilterSpec    `json:"filter,omitempty"`
	Waveform       string         `json:"waveform,omitempty"`
	Freq           *float64       `json:"freq,omitempty"`
	FreqStart      *float64       `json:"freqStart,omitempty"`
	FreqEnd        *float64       `json:"freqEnd,omitempty"`
	Curve          string         `json:"curve,omitempty"`
	CarrierHz      *float64       `json:"carrierHz,omitempty"`
	CarrierEndHz   *float64       `json:"carrierEndHz,omitempty"`
	ModHz          *float64       `json:"modHz,omitempty"`
	ModIndex       *float64       `json:"modIndex,omitempty"`
	ModDecayMs     *float64       `json:"modDecayMs,omitempty"`
	AttackMs       *float64       `json:"attackMs,omitempty"`
	Partials       []ModalPartial `json:"partials,omitempty"`
	Color          string         `json:"color,omitempty"`
	FlutterMs      float64        `json:"flutterMs,omitempty"`
	Damping        *float64       `json:"damping,omitempty"`
	Brightness     *float64       `json:"brightness,omitempty"`
	Source         string         `json:"source,omitempty"`
	VariantSources []string       `json:"variantSources,omitempty"`
	Speed          *float64       `json:"speed,omitempty"`
	OffsetMs       float64        `json:"offsetMs,omitempty"`
}

// EnvelopeSpec configures either exponential decay (DecayMs without Sustain) or ADSR shaping.
type EnvelopeSpec struct {
	AttackMs  *float64 `json:"attackMs,omitempty"`
	DecayMs   *float64 `json:"decayMs,omitempty"`
	Sustain   *float64 `json:"sustain,omitempty"`
	ReleaseMs *float64 `json:"releaseMs,omitempty"`
}

// FilterSpec configures a biquad lowpass, highpass, or bandpass layer filter.
type FilterSpec struct {
	Type string   `json:"type"`
	Freq float64  `json:"freq"`
	Q    *float64 `json:"q,omitempty"`
}

// ModalPartial defines one resonant sine partial for a modal synthesis layer.
type ModalPartial struct {
	Freq    float64  `json:"freq"`
	Gain    *float64 `json:"gain,omitempty"`
	DecayMs *float64 `json:"decayMs,omitempty"`
	DropHz  float64  `json:"dropHz,omitempty"`
	DelayMs float64  `json:"delayMs,omitempty"`
}

// SampleLoader resolves a sample source specification (e.g. "hit.wav" or "pack.zip::hit.wav")
// into normalized mono float64 samples in [-1, 1] at sampleRate.
type SampleLoader func(sourceSpec string, sampleRate int) ([]float64, error)

// RenderedVariant holds one deterministically synthesized WAV variant, its digest, and waveform peaks.
type RenderedVariant struct {
	CueID        string    `json:"cueId"`
	VariantIndex int       `json:"variantIndex"`
	Filename     string    `json:"filename"`
	WAVBytes     []byte    `json:"wavBytes,omitempty"`
	SHA256       string    `json:"sha256"`
	DurationMs   float64   `json:"durationMs"`
	Waveform     []float64 `json:"waveform"`
}

// AudioManifest is the engine-facing manifest generated alongside rendered WAV variants.
//
//nolint:revive // Preserve canonical AudioManifest name matching audio_pipeline.py and API contract.
type AudioManifest struct {
	SchemaVersion int           `json:"schemaVersion"`
	SampleRate    int           `json:"sampleRate"`
	Cues          []ManifestCue `json:"cues"`
}

// ManifestCue describes runtime playback parameters and variant resource paths for one cue.
type ManifestCue struct {
	CueID                string   `json:"cueId"`
	Category             string   `json:"category"`
	Loop                 bool     `json:"loop"`
	Variants             []string `json:"variants"`
	VoiceGroup           string   `json:"voiceGroup"`
	Priority             int      `json:"priority"`
	MinIntervalMsec      int      `json:"minIntervalMsec"`
	MaxConcurrentSameCue int      `json:"maxConcurrentSameCue"`
	GainDB               float64  `json:"gainDb"`
	PitchJitter          float64  `json:"pitchJitter"`
	VolumeJitterDB       float64  `json:"volumeJitterDb"`
	Bus                  string   `json:"bus"`
}

// AuditMetrics captures acoustic QA measurements and gate failures for one rendered WAV clip.
type AuditMetrics struct {
	File           string   `json:"file"`
	CueID          string   `json:"cueId"`
	Category       string   `json:"category"`
	SampleRate     int      `json:"sampleRate"`
	Channels       int      `json:"channels"`
	DurationMs     float64  `json:"durationMs"`
	DCOffset       float64  `json:"dcOffset"`
	PeakDB         float64  `json:"peakDb"`
	RMSDB          float64  `json:"rmsDb"`
	IntegratedLUFS float64  `json:"integratedLufs"`
	TruePeakDBTP   float64  `json:"truePeakDbtp"`
	StartEdge      float64  `json:"startEdge"`
	EndEdge        float64  `json:"endEdge"`
	LoopSeamDelta  *float64 `json:"loopSeamDelta,omitempty"`
	PeakTimeMs     float64  `json:"peakTimeMs"`
	BeatDeltaMs    *float64 `json:"beatDeltaMs,omitempty"`
	Passed         bool     `json:"passed"`
	Issues         []string `json:"issues"`
}

// PackAuditReport summarizes acoustic QA evaluation across all rendered variants of an AudioRecipePack.
type PackAuditReport struct {
	PackID    string         `json:"packId"`
	Passed    bool           `json:"passed"`
	PassCount int            `json:"passCount"`
	FailCount int            `json:"failCount"`
	Results   []AuditMetrics `json:"results"`
}

// Float64Ptr returns a pointer to v for optional numeric specification fields.
func Float64Ptr(v float64) *float64 { return &v }

// IntPtr returns a pointer to v for optional integer specification fields.
func IntPtr(v int) *int { return &v }

// Int64Ptr returns a pointer to v for optional 64-bit integer specification fields.
func Int64Ptr(v int64) *int64 { return &v }

func floatOr(p *float64, fallback float64) float64 {
	if p == nil {
		return fallback
	}
	return *p
}

func intOr(p *int, fallback int) int {
	if p == nil {
		return fallback
	}
	return *p
}
