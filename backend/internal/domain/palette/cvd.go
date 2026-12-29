// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package palette

import (
	"fmt"
	"math"
)

// CVDType identifies a color vision deficiency simulation model.
type CVDType string

// Supported color vision deficiency simulation types.
const (
	CVDDeuteranopia CVDType = "deuteranopia"
	CVDProtanopia   CVDType = "protanopia"
	CVDTritanopia   CVDType = "tritanopia"
)

// SimulateDeuteranopia simulates deuteranopia using Viénot 1999 linear-sRGB projection.
func SimulateDeuteranopia(rgb RGB) RGB {
	lin := toLinear(rgb)
	out := LinearRGB{
		R: 0.367322*lin.R + 0.860646*lin.G - 0.227968*lin.B,
		G: 0.280085*lin.R + 0.672501*lin.G + 0.047413*lin.B,
		B: -0.011820*lin.R + 0.042940*lin.G + 0.968881*lin.B,
	}
	return linearToClampedSRGB(out)
}

// SimulateProtanopia simulates protanopia using Viénot 1999 linear-sRGB projection.
func SimulateProtanopia(rgb RGB) RGB {
	lin := toLinear(rgb)
	out := LinearRGB{
		R: 0.152286*lin.R + 1.052583*lin.G - 0.204868*lin.B,
		G: 0.114503*lin.R + 0.786281*lin.G + 0.099216*lin.B,
		B: -0.003882*lin.R - 0.048116*lin.G + 1.051998*lin.B,
	}
	return linearToClampedSRGB(out)
}

// SimulateTritanopia simulates tritanopia using Brettel 1997 two-half-plane linear-sRGB projection.
func SimulateTritanopia(rgb RGB) RGB {
	lin := toLinear(rgb)
	// Separating plane normal in linear sRGB for Brettel 1997 D65 tritanopia
	// (continuous across sep == 0 where both half-plane matrices agree).
	sep := 0.45630*lin.R - 0.32617*lin.G - 0.13013*lin.B
	var out LinearRGB
	if sep >= 0 {
		out = LinearRGB{
			R: 1.01354*lin.R + 0.14268*lin.G - 0.15622*lin.B,
			G: -0.01181*lin.R + 0.87561*lin.G + 0.13619*lin.B,
			B: 0.07707*lin.R + 0.81208*lin.G + 0.11085*lin.B,
		}
	} else {
		out = LinearRGB{
			R: 0.93337*lin.R + 0.19999*lin.G - 0.13336*lin.B,
			G: 0.05809*lin.R + 0.82565*lin.G + 0.11626*lin.B,
			B: -0.37923*lin.R + 1.13825*lin.G + 0.24098*lin.B,
		}
	}
	return linearToClampedSRGB(out)
}

// SimulateCVD dispatches to the requested CVD simulation model.
func SimulateCVD(rgb RGB, kind CVDType) RGB {
	switch kind {
	case CVDDeuteranopia:
		return SimulateDeuteranopia(rgb)
	case CVDProtanopia:
		return SimulateProtanopia(rgb)
	case CVDTritanopia:
		return SimulateTritanopia(rgb)
	default:
		return rgb
	}
}

// SuggestSeparationNudge returns actionable OKLCH ΔL/ΔH guidance to separate two anchors
// when their perceptual or CVD distance falls below minDeltaE.
func SuggestSeparationNudge(a, b OklchAnchor, minDeltaE float64) string {
	deltaL := math.Abs(a.L - b.L)
	hueDiff := shortestHueDelta(a.H, b.H)
	if deltaL < minDeltaE {
		need := math.Max(0.10, minDeltaE-deltaL+0.04)
		direction := "raise"
		if a.L < b.L {
			direction = "lower"
		}
		return fmt.Sprintf(
			"Separate lightness by at least %.2f (%s first anchor L by ~%.2f) and shift hue toward a blue-vs-orange axis (current ΔH=%.0f°).",
			minDeltaE, direction, need, math.Abs(hueDiff),
		)
	}
	return fmt.Sprintf(
		"Rotate hue by ~35°-50° toward a deuteranopia/tritanopia-safe axis (blue ~245° vs warm amber/red ~30°) and keep |ΔL| >= %.2f (current ΔH=%.0f°).",
		math.Max(0.14, minDeltaE), math.Abs(hueDiff),
	)
}

func toLinear(rgb RGB) LinearRGB {
	return LinearRGB{
		R: SRGBToLinear(clamp01(rgb.R)),
		G: SRGBToLinear(clamp01(rgb.G)),
		B: SRGBToLinear(clamp01(rgb.B)),
	}
}

func shortestHueDelta(from, to float64) float64 {
	diff := math.Mod(to-from+540.0, 360.0) - 180.0
	return diff
}
