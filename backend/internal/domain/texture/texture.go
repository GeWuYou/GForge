// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package texture implements pure-Go GPU texture export metadata, compression/VRAM savings
// estimation, and a zero-dependency VP8L lossless WebP encoder.
package texture

import (
	"fmt"
	"math"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/budgets"
)

// Supported output texture container formats.
const (
	FormatPNG  = "png"
	FormatWebP = "webp"
	FormatKTX2 = "ktx2"
)

// Supported KTX2 / Basis Universal supercompression encoding modes.
const (
	KTX2ModeETC1S = "etc1s"
	KTX2ModeUASTC = "uastc"
)

// CompressionEstimate quantifies source vs target encoded byte size and GPU VRAM impact.
type CompressionEstimate struct {
	Width             int     `json:"width"`
	Height            int     `json:"height"`
	Format            string  `json:"format"`
	KTX2Mode          string  `json:"ktx2Mode,omitempty"`
	Mipmaps           bool    `json:"mipmaps"`
	SourcePNGBytes    int64   `json:"sourcePngBytes"`
	OutputBytes       int64   `json:"outputBytes"`
	EstimatedOutput   bool    `json:"estimatedOutput"`
	DiskSavingsPct    float64 `json:"diskSavingsPct"`
	RGBA8VRAMBytes    int64   `json:"rgba8VramBytes"`
	TargetVRAMBytes   int64   `json:"targetVramBytes"`
	VRAMSavingsPct    float64 `json:"vramSavingsPct"`
	RecommendedFormat string  `json:"recommendedFormat"`
}

// NormalizeFormat validates and normalizes a texture format string (png|webp|ktx2).
func NormalizeFormat(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", FormatPNG:
		return FormatPNG, nil
	case FormatWebP:
		return FormatWebP, nil
	case FormatKTX2, "basis", "basisu":
		return FormatKTX2, nil
	default:
		return "", domain.InvalidInputError(
			fmt.Sprintf("unsupported texture format %q (expected: png|webp|ktx2)", raw), nil)
	}
}

// NormalizeKTX2Mode validates and normalizes a KTX2 encoding mode (etc1s|uastc).
func NormalizeKTX2Mode(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", KTX2ModeETC1S, "bcmp":
		return KTX2ModeETC1S, nil
	case KTX2ModeUASTC:
		return KTX2ModeUASTC, nil
	default:
		return "", domain.InvalidInputError(
			fmt.Sprintf("unsupported ktx2Mode %q (expected: etc1s|uastc)", raw), nil)
	}
}

// FileExtension returns the canonical file extension (including leading dot) for a format.
func FileExtension(format string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case FormatWebP:
		return ".webp"
	case FormatKTX2:
		return ".ktx2"
	default:
		return ".png"
	}
}

// EstimateCompression computes disk size and GPU VRAM savings for a texture format.
// When actualOutputBytes > 0 it reports exact disk savings; otherwise it estimates output size.
func EstimateCompression(w, h int, sourcePNGBytes, actualOutputBytes int64, format, ktx2Mode string, mipmaps bool) CompressionEstimate {
	normFmt, err := NormalizeFormat(format)
	if err != nil {
		normFmt = FormatPNG
	}
	normKTX2 := ""
	if normFmt == FormatKTX2 {
		if m, mErr := NormalizeKTX2Mode(ktx2Mode); mErr == nil {
			normKTX2 = m
		} else {
			normKTX2 = KTX2ModeETC1S
		}
	}

	rgba8VRAM := budgets.EstimateTextureVRAMBytes(w, h, budgets.FormatRGBA8, mipmaps)
	targetVRAMFmt := budgets.FormatRGBA8
	switch normFmt {
	case FormatKTX2:
		if normKTX2 == KTX2ModeUASTC {
			targetVRAMFmt = budgets.FormatBC7
		} else {
			targetVRAMFmt = budgets.FormatETC2
		}
	}
	targetVRAM := budgets.EstimateTextureVRAMBytes(w, h, targetVRAMFmt, mipmaps)

	outBytes := actualOutputBytes
	estimated := false
	if outBytes <= 0 {
		estimated = true
		outBytes = estimateEncodedDiskBytes(w, h, sourcePNGBytes, normFmt, normKTX2, mipmaps)
	}

	diskSavings := savingsPct(sourcePNGBytes, outBytes)
	vramSavings := savingsPct(rgba8VRAM, targetVRAM)
	rec := FormatWebP
	if w*h >= 256*256 {
		rec = FormatKTX2
	}

	return CompressionEstimate{
		Width:             w,
		Height:            h,
		Format:            normFmt,
		KTX2Mode:          normKTX2,
		Mipmaps:           mipmaps,
		SourcePNGBytes:    sourcePNGBytes,
		OutputBytes:       outBytes,
		EstimatedOutput:   estimated,
		DiskSavingsPct:    diskSavings,
		RGBA8VRAMBytes:    rgba8VRAM,
		TargetVRAMBytes:   targetVRAM,
		VRAMSavingsPct:    vramSavings,
		RecommendedFormat: rec,
	}
}

func estimateEncodedDiskBytes(w, h int, pngBytes int64, format, ktx2Mode string, mipmaps bool) int64 {
	if format == FormatPNG {
		return pngBytes
	}
	if format == FormatWebP {
		if pngBytes <= 0 {
			return int64(max(64, w*h))
		}
		return max(64, int64(math.Round(float64(pngBytes)*0.68)))
	}
	// KTX2/Basis Universal estimate: ~1.5 bpp for ETC1S or ~4.5 bpp for UASTC+zstd + 80-byte KTX2 header.
	bpp := 1.5
	if ktx2Mode == KTX2ModeUASTC {
		bpp = 4.5
	}
	pixels := float64(max(1, w) * max(1, h))
	if mipmaps {
		pixels *= budgets.MipmapFactor
	}
	return 80 + int64(math.Ceil(pixels*bpp/8.0))
}

func savingsPct(baseline, target int64) float64 {
	if baseline <= 0 {
		return 0
	}
	pct := (float64(baseline-target) / float64(baseline)) * 100.0
	return math.Round(pct*100.0) / 100.0
}
