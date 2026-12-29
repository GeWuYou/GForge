// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package budgets implements pure-Go runtime texture VRAM, dimension/POT, and audio bank
// memory budget evaluation (BUD001-BUD004) without transport or persistence dependencies.
package budgets

import (
	"fmt"
	"math"
	"strings"
)

// Runtime resource budget QA gate identifiers.
const (
	GateBUD001 = "BUD001" // Maximum texture width/height dimension guard
	GateBUD002 = "BUD002" // Power-of-two texture dimension guard
	GateBUD003 = "BUD003" // Total estimated GPU VRAM budget (MB)
	GateBUD004 = "BUD004" // Total audio bank memory budget (MB)
)

// Supported GPU texture compression formats and mipmap overhead factor.
const (
	FormatRGBA8     = "rgba8"
	FormatBC7       = "bc7"
	FormatASTC4x4   = "astc4x4"
	FormatETC2      = "etc2"
	FormatETC2RGBA  = "etc2_rgba"
	FormatKTX2ETC1S = "ktx2_etc1s"
	FormatKTX2UASTC = "ktx2_uastc"
	FormatWebP      = "webp"
	MipmapFactor    = 4.0 / 3.0
)

const bytesPerMB = 1024.0 * 1024.0

// Config declares workspace runtime resource budget limits.
type Config struct {
	MaxTextureWidth   int     `json:"maxTextureWidth" toml:"max_texture_width"`
	MaxTextureHeight  int     `json:"maxTextureHeight" toml:"max_texture_height"`
	MaxTotalVramMB    float64 `json:"maxTotalVramMb" toml:"max_total_vram_mb"`
	VRAMFormat        string  `json:"vramFormat" toml:"vram_format"`
	MaxAudioBankMB    float64 `json:"maxAudioBankMb" toml:"max_audio_bank_mb"`
	RequirePowerOfTwo bool    `json:"requirePowerOfTwo" toml:"require_power_of_two"`
}

// DefaultConfig returns sensible baseline runtime resource limits for 2D/HD-2D game projects.
func DefaultConfig() Config {
	return Config{
		MaxTextureWidth:   2048,
		MaxTextureHeight:  2048,
		MaxTotalVramMB:    256.0,
		VRAMFormat:        FormatRGBA8,
		MaxAudioBankMB:    64.0,
		RequirePowerOfTwo: false,
	}
}

// TextureAssetInput describes one texture or atlas asset for VRAM and dimension budgeting.
type TextureAssetInput struct {
	Domain     string `json:"domain"`
	ID         string `json:"id"`
	Path       string `json:"path"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	HasMipmaps bool   `json:"hasMipmaps"`
}

// AudioAssetInput describes one audio clip asset for runtime audio bank budgeting.
type AudioAssetInput struct {
	Domain     string  `json:"domain"`
	ID         string  `json:"id"`
	Path       string  `json:"path"`
	Bytes      int64   `json:"bytes"`
	SampleRate int     `json:"sampleRate"`
	Channels   int     `json:"channels"`
	DurationMs float64 `json:"durationMs"`
}

// AssetEstimate records the computed memory footprint for one evaluated texture or audio asset.
type AssetEstimate struct {
	Domain         string  `json:"domain"`
	ID             string  `json:"id"`
	Path           string  `json:"path"`
	Kind           string  `json:"kind"` // texture | audio
	Width          int     `json:"width,omitempty"`
	Height         int     `json:"height,omitempty"`
	IsPOT          bool    `json:"isPot,omitempty"`
	EstimatedBytes int64   `json:"estimatedBytes"`
	EstimatedMB    float64 `json:"estimatedMb"`
}

// Finding represents one BUD001-BUD004 check outcome.
type Finding struct {
	Gate      string  `json:"gate"`
	Severity  string  `json:"severity"` // error | warning
	Domain    string  `json:"domain,omitempty"`
	TargetID  string  `json:"targetId,omitempty"`
	Path      string  `json:"path,omitempty"`
	Message   string  `json:"message"`
	Metric    float64 `json:"metric"`
	Threshold float64 `json:"threshold"`
	Passed    bool    `json:"passed"`
}

// Report aggregates per-asset estimates, total VRAM/audio utilization, and BUD001-BUD004 gates.
type Report struct {
	WorkspaceSlug       string          `json:"workspaceSlug"`
	VRAMFormat          string          `json:"vramFormat"`
	Passed              bool            `json:"passed"`
	TotalVramBytes      int64           `json:"totalVramBytes"`
	TotalVramMB         float64         `json:"totalVramMb"`
	MaxTotalVramMB      float64         `json:"maxTotalVramMb"`
	VramUtilizationPct  float64         `json:"vramUtilizationPct"`
	TotalAudioBytes     int64           `json:"totalAudioBytes"`
	TotalAudioMB        float64         `json:"totalAudioMb"`
	MaxAudioBankMB      float64         `json:"maxAudioBankMb"`
	AudioUtilizationPct float64         `json:"audioUtilizationPct"`
	TextureCount        int             `json:"textureCount"`
	AudioCount          int             `json:"audioCount"`
	PassCount           int             `json:"passCount"`
	FailCount           int             `json:"failCount"`
	Assets              []AssetEstimate `json:"assets"`
	Findings            []Finding       `json:"findings"`
}

// NormalizeVRAMFormat canonicalizes a GPU texture format string, defaulting to rgba8.
func NormalizeVRAMFormat(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case FormatBC7:
		return FormatBC7
	case FormatASTC4x4, "astc_4x4", "astc":
		return FormatASTC4x4
	case FormatETC2RGBA:
		return FormatETC2RGBA
	case FormatETC2, "etc2_rgb":
		return FormatETC2
	case FormatKTX2ETC1S, "ktx2", "etc1s":
		return FormatKTX2ETC1S
	case FormatKTX2UASTC, "uastc":
		return FormatKTX2UASTC
	case FormatWebP:
		return FormatWebP
	default:
		return FormatRGBA8
	}
}

// BitsPerPixel returns the effective GPU bits-per-pixel for a normalized VRAM format.
func BitsPerPixel(format string) float64 {
	switch NormalizeVRAMFormat(format) {
	case FormatBC7, FormatASTC4x4, FormatETC2RGBA, FormatKTX2UASTC:
		return 8.0
	case FormatETC2, FormatKTX2ETC1S:
		return 4.0
	default:
		return 32.0
	}
}

// EstimateTextureVRAMBytes calculates the estimated GPU VRAM allocation in bytes for a texture
// of dimensions w x h under format, accounting for 4x4 block alignment on compressed formats
// and the 4/3 mipmap chain multiplier when mipmaps is enabled.
func EstimateTextureVRAMBytes(w, h int, format string, mipmaps bool) int64 {
	if w <= 0 || h <= 0 {
		return 0
	}
	norm := NormalizeVRAMFormat(format)
	bw, bh := w, h
	if norm != FormatRGBA8 && norm != FormatWebP {
		bw = ((w + 3) / 4) * 4
		bh = ((h + 3) / 4) * 4
	}
	bytes := float64(bw) * float64(bh) * BitsPerPixel(norm) / 8.0
	if mipmaps {
		bytes *= MipmapFactor
	}
	return int64(math.Ceil(bytes))
}

// Evaluate computes VRAM and audio bank footprints and checks BUD001-BUD004 gates deterministically.
func Evaluate(workspaceSlug string, cfg Config, textures []TextureAssetInput, audios []AudioAssetInput) Report {
	vramFmt := NormalizeVRAMFormat(cfg.VRAMFormat)
	assets := make([]AssetEstimate, 0, len(textures)+len(audios))
	findings := make([]Finding, 0, 8)

	texAssets, texFindings, totalVramBytes := evaluateTextures(cfg, vramFmt, textures)
	assets = append(assets, texAssets...)
	findings = append(findings, texFindings...)

	audAssets, totalAudioBytes := evaluateAudios(audios)
	assets = append(assets, audAssets...)

	totalVramMB := round4(float64(totalVramBytes) / bytesPerMB)
	totalAudioMB := round4(float64(totalAudioBytes) / bytesPerMB)
	findings = append(findings,
		evaluateTotalBudgetGate(GateBUD003, "GPU VRAM", totalVramMB, cfg.MaxTotalVramMB),
		evaluateTotalBudgetGate(GateBUD004, "audio bank memory", totalAudioMB, cfg.MaxAudioBankMB),
	)

	passCount, failCount := countFindingResults(findings)
	return Report{
		WorkspaceSlug:       workspaceSlug,
		VRAMFormat:          vramFmt,
		Passed:              failCount == 0,
		TotalVramBytes:      totalVramBytes,
		TotalVramMB:         totalVramMB,
		MaxTotalVramMB:      cfg.MaxTotalVramMB,
		VramUtilizationPct:  utilizationPct(totalVramMB, cfg.MaxTotalVramMB),
		TotalAudioBytes:     totalAudioBytes,
		TotalAudioMB:        totalAudioMB,
		MaxAudioBankMB:      cfg.MaxAudioBankMB,
		AudioUtilizationPct: utilizationPct(totalAudioMB, cfg.MaxAudioBankMB),
		TextureCount:        len(textures),
		AudioCount:          len(audios),
		PassCount:           passCount,
		FailCount:           failCount,
		Assets:              assets,
		Findings:            findings,
	}
}

func evaluateTextures(cfg Config, vramFmt string, textures []TextureAssetInput) ([]AssetEstimate, []Finding, int64) {
	assets := make([]AssetEstimate, 0, len(textures))
	findings := make([]Finding, 0, 2)
	var totalVramBytes int64
	dimFails, potFails := 0, 0

	for _, t := range textures {
		isPOT := isPowerOfTwo(t.Width) && isPowerOfTwo(t.Height)
		vramBytes := EstimateTextureVRAMBytes(t.Width, t.Height, vramFmt, t.HasMipmaps)
		totalVramBytes += vramBytes
		assets = append(assets, AssetEstimate{
			Domain:         t.Domain,
			ID:             t.ID,
			Path:           t.Path,
			Kind:           "texture",
			Width:          t.Width,
			Height:         t.Height,
			IsPOT:          isPOT,
			EstimatedBytes: vramBytes,
			EstimatedMB:    round4(float64(vramBytes) / bytesPerMB),
		})
		if f, failed := checkTextureDims(cfg, t); failed {
			dimFails++
			findings = append(findings, f)
		}
		if cfg.RequirePowerOfTwo && !isPOT {
			potFails++
			findings = append(findings, Finding{
				Gate:      GateBUD002,
				Severity:  "error",
				Domain:    t.Domain,
				TargetID:  t.ID,
				Path:      t.Path,
				Message:   fmt.Sprintf("texture %s (%dx%d) is not power-of-two", t.Path, t.Width, t.Height),
				Metric:    float64(max(t.Width, t.Height)),
				Threshold: 1,
				Passed:    false,
			})
		}
	}

	if dimFails == 0 {
		findings = append(findings, Finding{
			Gate:      GateBUD001,
			Severity:  "error",
			Message:   fmt.Sprintf("all %d texture(s) satisfy max dimension cap (%dx%d)", len(textures), cfg.MaxTextureWidth, cfg.MaxTextureHeight),
			Metric:    float64(len(textures)),
			Threshold: float64(max(cfg.MaxTextureWidth, cfg.MaxTextureHeight)),
			Passed:    true,
		})
	}
	if potFails == 0 {
		msg := fmt.Sprintf("all %d texture(s) are power-of-two", len(textures))
		if !cfg.RequirePowerOfTwo {
			msg = "power-of-two texture enforcement disabled"
		}
		findings = append(findings, Finding{
			Gate:     GateBUD002,
			Severity: "error",
			Message:  msg,
			Passed:   true,
		})
	}
	return assets, findings, totalVramBytes
}

func evaluateAudios(audios []AudioAssetInput) ([]AssetEstimate, int64) {
	assets := make([]AssetEstimate, 0, len(audios))
	var totalAudioBytes int64
	for _, a := range audios {
		est := estimateAudioBytes(a)
		totalAudioBytes += est
		assets = append(assets, AssetEstimate{
			Domain:         a.Domain,
			ID:             a.ID,
			Path:           a.Path,
			Kind:           "audio",
			EstimatedBytes: est,
			EstimatedMB:    round4(float64(est) / bytesPerMB),
		})
	}
	return assets, totalAudioBytes
}

func countFindingResults(findings []Finding) (passCount, failCount int) {
	for _, f := range findings {
		if f.Passed {
			passCount++
		} else {
			failCount++
		}
	}
	return passCount, failCount
}

func checkTextureDims(cfg Config, t TextureAssetInput) (Finding, bool) {
	overW := cfg.MaxTextureWidth > 0 && t.Width > cfg.MaxTextureWidth
	overH := cfg.MaxTextureHeight > 0 && t.Height > cfg.MaxTextureHeight
	if !overW && !overH {
		return Finding{}, false
	}
	return Finding{
		Gate:      GateBUD001,
		Severity:  "error",
		Domain:    t.Domain,
		TargetID:  t.ID,
		Path:      t.Path,
		Message:   fmt.Sprintf("texture %s (%dx%d) exceeds max dimension cap %dx%d", t.Path, t.Width, t.Height, cfg.MaxTextureWidth, cfg.MaxTextureHeight),
		Metric:    float64(max(t.Width, t.Height)),
		Threshold: float64(max(cfg.MaxTextureWidth, cfg.MaxTextureHeight)),
		Passed:    false,
	}, true
}

func evaluateTotalBudgetGate(gate, label string, usedMB, maxMB float64) Finding {
	passed := maxMB <= 0 || usedMB <= maxMB
	msg := fmt.Sprintf("total %s %.4f MB within limit %.2f MB", label, usedMB, maxMB)
	if maxMB <= 0 {
		msg = fmt.Sprintf("total %s %.4f MB (no budget cap configured)", label, usedMB)
	} else if !passed {
		msg = fmt.Sprintf("total %s %.4f MB exceeds budget cap %.2f MB", label, usedMB, maxMB)
	}
	return Finding{
		Gate:      gate,
		Severity:  "error",
		Domain:    "workspace",
		Message:   msg,
		Metric:    usedMB,
		Threshold: maxMB,
		Passed:    passed,
	}
}

func estimateAudioBytes(a AudioAssetInput) int64 {
	if a.Bytes > 0 {
		return a.Bytes
	}
	if a.SampleRate > 0 && a.DurationMs > 0 {
		ch := max(1, a.Channels)
		return int64(math.Ceil(float64(a.SampleRate) * (a.DurationMs / 1000.0) * float64(ch) * 2.0))
	}
	return 0
}

func utilizationPct(used, limit float64) float64 {
	if limit <= 0 {
		return 0
	}
	return round2(used * 100.0 / limit)
}

func isPowerOfTwo(v int) bool {
	return v > 0 && (v&(v-1)) == 0
}

func round2(v float64) float64 {
	return math.Round(v*100.0) / 100.0
}

func round4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
