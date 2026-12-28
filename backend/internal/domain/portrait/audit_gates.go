// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package portrait

import (
	"fmt"
	"math"
	"strings"
)

func auditGateF(layers []LayerSpec, qa *QAConfig, phases int, canvasW, canvasH float64) GateResult {
	var failures []string
	protectedMax := make(map[string]float64)
	var protectedPoints []ProtectedPoint
	if qa != nil {
		protectedPoints = qa.ProtectedPoints
	}

	for _, layer := range layers {
		cb := layer.ChestBounce
		if cb == nil {
			continue
		}
		lid := layerID(layer)
		if math.Abs(cb.BreathSwell) > 1e-9 {
			failures = append(failures, fmt.Sprintf("%s: chestBounce.breathSwell=%g must be 0", lid, cb.BreathSwell))
		}
		if cb.RX <= 0.0 || cb.RX > 0.040+1e-9 {
			failures = append(failures, fmt.Sprintf("%s: chestBounce.rx=%g must be in (0, 0.040]", lid, cb.RX))
		}
		if cb.RY <= 0.0 || cb.RY > 0.038+1e-9 {
			failures = append(failures, fmt.Sprintf("%s: chestBounce.ry=%g must be in (0, 0.038]", lid, cb.RY))
		}
		failures = append(failures, checkProtectedPoints(lid, layer, protectedPoints, phases, canvasW, canvasH, protectedMax)...)
	}

	return GateResult{
		Name:              "Chest Breath Isolation",
		Passed:            len(failures) == 0,
		Failures:          failures,
		ProtectedPointsPx: protectedMax,
	}
}

func checkProtectedPoints(
	lid string,
	layer LayerSpec,
	points []ProtectedPoint,
	phases int,
	canvasW, canvasH float64,
	out map[string]float64,
) []string {
	var failures []string
	for _, pt := range points {
		if pt.LayerID != "" && pt.LayerID != lid {
			continue
		}
		ptName := pt.Name
		if ptName == "" {
			ptName = "protected_point"
		}
		rxPx, ryPx := pt.X*canvasW, pt.Y*canvasH
		maxDisp := 0.0
		for step := 0; step < phases; step++ {
			t := float64(step) / float64(phases)
			xPx, yPx := EvalVertex(layer, pt.X, pt.Y, t, canvasW, canvasH)
			disp := math.Hypot(xPx-rxPx, yPx-ryPx)
			if disp > maxDisp {
				maxDisp = disp
			}
		}
		out[fmt.Sprintf("%s:%s", lid, ptName)] = roundTo(maxDisp, 4)
		if maxDisp >= 0.2 {
			failures = append(failures, fmt.Sprintf("%s: protected point '%s' displaced %.4fpx >= 0.2px", lid, ptName, maxDisp))
		}
	}
	return failures
}

func auditGateU(layers []LayerSpec, canvasW, canvasH float64) GateResult {
	var failures []string
	maxDispMap := make(map[string]float64, len(layers))
	roundedDisp := make(map[string]float64, len(layers))

	for _, layer := range layers {
		lid := layerID(layer)
		disp := ComputeMaxDispPx(layer, canvasW, canvasH)
		maxDispMap[lid] = disp
		roundedDisp[lid] = roundTo(disp, 2)
	}

	for _, layer := range layers {
		if len(layer.OccludedBy) == 0 {
			continue
		}
		lid := layerID(layer)
		maxUpper := 0.0
		hasUpper := false
		for _, upperID := range layer.OccludedBy {
			disp, ok := maxDispMap[upperID]
			if !ok {
				failures = append(failures, fmt.Sprintf("%s: occludedBy references unknown layer '%s'", lid, upperID))
				continue
			}
			if !hasUpper || disp > maxUpper {
				maxUpper = disp
				hasUpper = true
			}
		}
		if hasUpper {
			required := maxUpper * 1.5
			actual := layer.UnderlapPx
			if !isFinite(actual) {
				actual = 0.0
			}
			if actual+1e-9 < required {
				failures = append(failures, fmt.Sprintf("%s: underlapPx=%.2f < required %.2f (1.5x max upper disp %.2fpx)", lid, actual, required, maxUpper))
			}
		}
	}

	return GateResult{
		Name:      "Underlap Budget",
		Passed:    len(failures) == 0,
		Failures:  failures,
		MaxDispPx: roundedDisp,
	}
}

func auditGateS6(layerByID map[string]LayerSpec, qa *QAConfig) GateResult {
	var failures []string
	if qa == nil {
		return GateResult{Name: "Accessory Host Parity", Passed: true}
	}
	for _, pair := range qa.AccessoryPairs {
		accLayer, ok := layerByID[pair.Accessory]
		if !ok {
			failures = append(failures, fmt.Sprintf("accessory '%s' not found", pair.Accessory))
			continue
		}
		hostLayer, ok := layerByID[pair.Host]
		if !ok {
			failures = append(failures, fmt.Sprintf("accessory '%s' host '%s' not found", pair.Accessory, pair.Host))
			continue
		}
		label := fmt.Sprintf("accessory '%s' vs host '%s'", pair.Accessory, pair.Host)
		failures = append(failures, checkHostParity(accLayer, hostLayer, label)...)
	}

	return GateResult{
		Name:     "Accessory Host Parity",
		Passed:   len(failures) == 0,
		Failures: failures,
	}
}

func auditGateG(rig RigSpec) GateResult {
	var warnings []string
	if rig.Camera != nil && rig.Camera.Enabled {
		warnings = append(warnings, "camera.enabled is true; disable global camera sway to prevent seasick UI drift")
	}

	partCount := 0
	for _, layer := range rig.Layers {
		if layer.Kind != KindBackground {
			partCount++
		}
	}
	if partCount > 24 {
		warnings = append(warnings, fmt.Sprintf("non-background layer count is %d > 24 recommended cap", partCount))
	}

	for _, layer := range rig.Layers {
		lid := layerID(layer)
		isCore := layer.Role == RoleBody || layer.Role == RoleHead || layer.Role == RoleWeapon || strings.HasPrefix(layer.Role, "weapon")
		if isCore && layer.Motion != nil && layer.Motion.FloatEnabled {
			warnings = append(warnings, fmt.Sprintf("%s: floatEnabled is true on core role '%s'", lid, layer.Role))
		}
		if layer.Role == RoleHead && layer.Motion != nil && math.Abs(layer.Motion.PendulumDeg) > 1.5+1e-9 {
			warnings = append(warnings, fmt.Sprintf("%s: head pendulumDeg=%g exceeds 1.5 deg advisory cap", lid, layer.Motion.PendulumDeg))
		}
	}

	return GateResult{
		Name:     "Advisory Stability",
		Passed:   true,
		Warnings: warnings,
	}
}

func checkHostParity(child, host LayerSpec, label string) []string {
	var issues []string
	cx0, cy0 := pinRoot(child)
	hx0, hy0 := pinRoot(host)
	if math.Abs(cx0-hx0) > eps || math.Abs(cy0-hy0) > eps {
		issues = append(issues, fmt.Sprintf("%s: pin root (%.4f, %.4f) != host (%.4f, %.4f)", label, cx0, cy0, hx0, hy0))
	}

	issues = append(issues, checkMotionParity(child.Motion, host.Motion, label)...)
	issues = append(issues, checkParentPivotParity(child.ParentPivot, host.ParentPivot, label)...)
	return issues
}

func checkMotionParity(cm, hm *MotionSpec, label string) []string {
	var issues []string
	cPend, cPhase, cPM := motionFields(cm)
	hPend, hPhase, hPM := motionFields(hm)

	if math.Abs(cPend-hPend) > eps {
		issues = append(issues, fmt.Sprintf("%s: motion.pendulumDeg %g != host %g", label, cPend, hPend))
	}
	if math.Abs(cPhase-hPhase) > eps {
		issues = append(issues, fmt.Sprintf("%s: motion.phaseOffset %g != host %g", label, cPhase, hPhase))
	}
	if cPM != hPM {
		issues = append(issues, fmt.Sprintf("%s: motion.periodMult %g != host %g", label, cPM, hPM))
	}
	return issues
}

func checkParentPivotParity(cpp, hpp *ParentPivotSpec, label string) []string {
	if (cpp == nil) != (hpp == nil) {
		return []string{fmt.Sprintf("%s: parentPivot presence differs from host", label)}
	}
	if cpp == nil || hpp == nil {
		return nil
	}

	var issues []string
	if math.Abs(cpp.X-hpp.X) > eps {
		issues = append(issues, fmt.Sprintf("%s: parentPivot.x %g != host %g", label, cpp.X, hpp.X))
	}
	if math.Abs(cpp.Y-hpp.Y) > eps {
		issues = append(issues, fmt.Sprintf("%s: parentPivot.y %g != host %g", label, cpp.Y, hpp.Y))
	}
	if math.Abs(cpp.PendulumDeg-hpp.PendulumDeg) > eps {
		issues = append(issues, fmt.Sprintf("%s: parentPivot.pendulumDeg %g != host %g", label, cpp.PendulumDeg, hpp.PendulumDeg))
	}
	if math.Abs(cpp.PhaseOffset-hpp.PhaseOffset) > eps {
		issues = append(issues, fmt.Sprintf("%s: parentPivot.phaseOffset %g != host %g", label, cpp.PhaseOffset, hpp.PhaseOffset))
	}
	cPM := effectivePeriodMult(cpp.PeriodMult)
	hPM := effectivePeriodMult(hpp.PeriodMult)
	if cPM != hPM {
		issues = append(issues, fmt.Sprintf("%s: parentPivot.periodMult %g != host %g", label, cPM, hPM))
	}
	return issues
}

func motionFields(m *MotionSpec) (float64, float64, float64) {
	if m == nil {
		return 0.0, 0.0, 1.0
	}
	return m.PendulumDeg, m.PhaseOffset, effectivePeriodMult(m.PeriodMult)
}
