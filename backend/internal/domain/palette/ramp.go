// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package palette

import "math"

const (
	shadowTargetHue    = 255.0
	highlightTargetHue = 85.0
)

// SynthesizeAnchorRamp expands a single OKLCH anchor into 3, 5, 7, or 9 Hue-Shifted Ramp stops
// with cool blue-violet shadow rotation (255 deg), warm ivory highlight rotation (85 deg),
// highlight chroma taper, and per-stop CVD hex previews.
func SynthesizeAnchorRamp(anchor OklchAnchor) []RampStop {
	stops := normalizeRampStops(anchor.RampStops)
	mid := (stops - 1) / 2
	out := make([]RampStop, stops)

	baseL := clamp01(anchor.L)
	baseC := math.Max(0, anchor.C)
	baseH := normalizeHue(anchor.H)

	for i := range stops {
		t := float64(i-mid) / float64(mid)
		stopColor := synthesizeStopOKLCH(baseL, baseC, baseH, t)
		rgb := OKLCHToSRGB(stopColor)
		actual := RGBToOKLCH(rgb)

		out[i] = RampStop{
			Index:           i,
			Hex:             FormatHex(rgb),
			L:               roundTo(actual.L, 4),
			C:               roundTo(actual.C, 4),
			H:               roundTo(actual.H, 2),
			DeuteranopiaHex: FormatHex(SimulateDeuteranopia(rgb)),
			ProtanopiaHex:   FormatHex(SimulateProtanopia(rgb)),
			TritanopiaHex:   FormatHex(SimulateTritanopia(rgb)),
		}
	}
	return out
}

// SynthesizeTheme generates Hue-Shifted Ramps for every biome and all 7 canonical roles.
func SynthesizeTheme(spec BiomeThemeSpec) []SynthesizedBiome {
	result := make([]SynthesizedBiome, 0, len(spec.Biomes))
	for _, biome := range spec.Biomes {
		roles := biome.Anchors.OrderedRoles()
		ramps := make(map[string][]RampStop, len(roles))
		for _, item := range roles {
			ramps[item.Role] = SynthesizeAnchorRamp(item.Anchor)
		}
		result = append(result, SynthesizedBiome{
			BiomeID: biome.ID,
			Ramps:   ramps,
		})
	}
	return result
}

func synthesizeStopOKLCH(baseL, baseC, baseH, t float64) OKLCH {
	if math.Abs(t) < 1e-9 {
		return OKLCH{L: baseL, C: baseC, H: baseH}
	}

	var l, c, h float64
	if t < 0 {
		absT := -t
		span := math.Min(0.28, baseL*0.55)
		l = clampRange(baseL-absT*span, 0.06, 0.97)
		c = baseC * (1.0 - 0.12*absT)
		hueWeight := chromaHueWeight(baseC)
		h = rotateHueToward(baseH, shadowTargetHue, 24.0*absT*hueWeight)
	} else {
		span := math.Min(0.24, (1.0-baseL)*0.65)
		l = clampRange(baseL+t*span, 0.06, 0.97)
		c = baseC * (1.0 - 0.35*t*t)
		hueWeight := chromaHueWeight(baseC)
		h = rotateHueToward(baseH, highlightTargetHue, 20.0*t*hueWeight)
	}
	return OKLCH{L: l, C: math.Max(0, c), H: normalizeHue(h)}
}

func normalizeRampStops(n int) int {
	switch n {
	case 3, 5, 7, 9:
		return n
	default:
		return 5
	}
}

func chromaHueWeight(c float64) float64 {
	if c <= 0.015 {
		return 0.25
	}
	return 1.0
}

func rotateHueToward(current, target, maxDegrees float64) float64 {
	delta := shortestHueDelta(current, target)
	if math.Abs(delta) <= maxDegrees {
		return normalizeHue(target)
	}
	if delta > 0 {
		return normalizeHue(current + maxDegrees)
	}
	return normalizeHue(current - maxDegrees)
}

func clampRange(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
