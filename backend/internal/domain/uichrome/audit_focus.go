// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package uichrome

import (
	"fmt"
	"image"
)

const maxFocusCenterOpacity = 0.05

// auditFocusHollowUIB006 verifies that a baked focus ring keeps its center band hollow
// (mean normalized alpha <= 0.05) so focus chrome never fills or muddies button surfaces.
func auditFocusHollowUIB006(img image.Image, plateID, state string) GateFinding {
	if img == nil {
		return GateFinding{
			Gate:      GateUIB006,
			PlateID:   plateID,
			State:     state,
			Passed:    false,
			Message:   "Focus plate image is nil",
			Metric:    1.0,
			Threshold: maxFocusCenterOpacity,
		}
	}
	bounds := img.Bounds()
	w := bounds.Dx()
	h := bounds.Dy()
	x0, x1 := midBand(w)
	y0, y1 := midBand(h)

	totalAlpha := 0.0
	count := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			px := nrgbaAt(img, bounds, x, y)
			totalAlpha += float64(px.A) / 255.0
			count++
		}
	}
	meanAlpha := 0.0
	if count > 0 {
		meanAlpha = roundTo(totalAlpha/float64(count), 4)
	}
	if meanAlpha > maxFocusCenterOpacity {
		return GateFinding{
			Gate:      GateUIB006,
			PlateID:   plateID,
			State:     state,
			Passed:    false,
			Message:   fmt.Sprintf("Focus state center opacity %.3f > %.2f (focus chrome must remain hollow)", meanAlpha, maxFocusCenterOpacity),
			Metric:    meanAlpha,
			Threshold: maxFocusCenterOpacity,
		}
	}
	return GateFinding{
		Gate:      GateUIB006,
		PlateID:   plateID,
		State:     state,
		Passed:    true,
		Message:   fmt.Sprintf("Hollow focus ring center opacity passed (%.4f <= %.2f)", meanAlpha, maxFocusCenterOpacity),
		Metric:    meanAlpha,
		Threshold: maxFocusCenterOpacity,
	}
}
