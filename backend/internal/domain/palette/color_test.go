// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package palette

import (
	"math"
	"testing"
)

func TestOKLCHRoundTripAndGamutMapping(t *testing.T) {
	samples := []string{"#000000", "#FFFFFF", "#FF3B30", "#34C759", "#007AFF", "#8E44AD", "#D4A373"}
	for _, hex := range samples {
		rgb, err := ParseHex(hex)
		if err != nil {
			t.Fatalf("ParseHex(%s) failed: %v", hex, err)
		}
		lch := RGBToOKLCH(rgb)
		back := OKLCHToSRGB(lch)
		if got := FormatHex(back); got != hex {
			t.Fatalf("round-trip %s -> OKLCH%+v -> %s", hex, lch, got)
		}
	}

	// Out-of-gamut high chroma must map strictly into [0, 1] while preserving L and H.
	extreme := OKLCH{L: 0.72, C: 0.39, H: 145}
	mapped := OKLCHToSRGB(extreme)
	if mapped.R < 0 || mapped.R > 1 || mapped.G < 0 || mapped.G > 1 || mapped.B < 0 || mapped.B > 1 {
		t.Fatalf("mapped RGB out of [0,1]: %+v", mapped)
	}
	actual := RGBToOKLCH(mapped)
	if math.Abs(actual.L-extreme.L) > 0.01 {
		t.Fatalf("gamut mapping drifted lightness: got %.4f want %.4f", actual.L, extreme.L)
	}
	if math.Abs(shortestHueDelta(actual.H, extreme.H)) > 2.0 {
		t.Fatalf("gamut mapping drifted hue: got %.2f want %.2f", actual.H, extreme.H)
	}
}

func TestParseHexRejectsInvalid(t *testing.T) {
	for _, bad := range []string{"", "FFFFFF", "#FFF", "#GGGGGG", "#1234567"} {
		if _, err := ParseHex(bad); err == nil {
			t.Fatalf("expected error for invalid hex %q", bad)
		}
	}
}

func TestContrastWCAGAndAPCA(t *testing.T) {
	black := RGB{R: 0, G: 0, B: 0}
	white := RGB{R: 1, G: 1, B: 1}

	wcag := WCAGContrast(black, white)
	if math.Abs(wcag-21.0) > 0.01 {
		t.Fatalf("expected 21:1 WCAG contrast, got %.3f", wcag)
	}
	lcDarkOnLight := APCALc(black, white)
	if lcDarkOnLight < 100 || lcDarkOnLight > 108 {
		t.Fatalf("expected APCA Lc ~106 for black on white, got %.2f", lcDarkOnLight)
	}
	lcLightOnDark := APCALc(white, black)
	if lcLightOnDark > -100 || lcLightOnDark < -110 {
		t.Fatalf("expected APCA Lc ~-107 for white on black, got %.2f", lcLightOnDark)
	}
	if same := APCALc(white, white); same != 0 {
		t.Fatalf("expected 0 APCA Lc for identical colors, got %.2f", same)
	}
}

func TestCVDSimulationRedGreenCollapseAndBlueYellowPreserve(t *testing.T) {
	red, _ := ParseHex("#D93829")
	green, _ := ParseHex("#3AA64B")
	blue, _ := ParseHex("#1D6FE2")

	// Normal red vs green distance should shrink sharply under deuteranopia/protanopia.
	normalRG := OKLabDistance(LinearSRGBToOKLab(toLinear(red)), LinearSRGBToOKLab(toLinear(green)))
	deutRG := OKLabDistance(
		LinearSRGBToOKLab(toLinear(SimulateDeuteranopia(red))),
		LinearSRGBToOKLab(toLinear(SimulateDeuteranopia(green))),
	)
	if deutRG >= normalRG*0.65 {
		t.Fatalf("expected deuteranopia to reduce red-green separation: normal=%.3f deut=%.3f", normalRG, deutRG)
	}

	// Blue vs red should stay clearly distinguishable under deuteranopia & tritanopia.
	deutBR := OKLabDistance(
		LinearSRGBToOKLab(toLinear(SimulateDeuteranopia(blue))),
		LinearSRGBToOKLab(toLinear(SimulateDeuteranopia(red))),
	)
	if deutBR < 0.15 {
		t.Fatalf("expected blue vs red to remain separated in deuteranopia: got %.3f", deutBR)
	}
	tritBR := OKLabDistance(
		LinearSRGBToOKLab(toLinear(SimulateTritanopia(blue))),
		LinearSRGBToOKLab(toLinear(SimulateTritanopia(red))),
	)
	if tritBR < 0.15 {
		t.Fatalf("expected blue vs red to remain separated in tritanopia: got %.3f", tritBR)
	}
}

func TestSynthesizeAnchorRampStopCountsAndOrdering(t *testing.T) {
	for _, stops := range []int{3, 5, 7, 9} {
		ramp := SynthesizeAnchorRamp(OklchAnchor{L: 0.56, C: 0.16, H: 140, RampStops: stops})
		if len(ramp) != stops {
			t.Fatalf("expected %d stops, got %d", stops, len(ramp))
		}
		for i := 1; i < len(ramp); i++ {
			if ramp[i].L <= ramp[i-1].L {
				t.Fatalf("expected monotonic lightness for %d stops: stop %d (%.4f) <= stop %d (%.4f)",
					stops, i, ramp[i].L, i-1, ramp[i-1].L)
			}
		}
		if ramp[0].DeuteranopiaHex == "" || ramp[0].ProtanopiaHex == "" || ramp[0].TritanopiaHex == "" {
			t.Fatalf("expected populated CVD hexes on stop 0: %+v", ramp[0])
		}
	}
}
