// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package portrait

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"

	"github.com/GeWuYou/GForge/internal/domain"
)

// AuditRig evaluates all hard portrait QA gates (A, B, C, F, U, S6) and advisory Gate G
// on rig with exact mathematical parity to audit_portrait_rig.py.
func AuditRig(rig RigSpec, phases, grid int) (RigAuditReport, error) {
	if phases == 0 {
		phases = DefaultPhases
	}
	if grid == 0 {
		grid = DefaultGrid
	}
	if phases < 1 || grid < 1 {
		return RigAuditReport{}, domain.InvalidInputError("phases and grid must be >= 1", nil)
	}
	if rig.Layers == nil {
		return RigAuditReport{}, domain.InvalidInputError("rig.layers must be a list", nil)
	}

	canvasW := float64(rig.CanvasWidth)
	if rig.CanvasWidth <= 0 {
		canvasW = DefaultCanvas
	}
	canvasH := float64(rig.CanvasHeight)
	if rig.CanvasHeight <= 0 {
		canvasH = DefaultCanvas
	}

	layerByID := indexLayers(rig.Layers)

	gates := map[string]GateResult{
		GateA:  auditGateA(rig.Layers, phases, grid, canvasW, canvasH),
		GateB:  auditGateB(rig.Layers, grid, canvasW, canvasH),
		GateC:  auditGateC(rig.Layers, layerByID),
		GateF:  auditGateF(rig.Layers, rig.QA, phases, canvasW, canvasH),
		GateU:  auditGateU(rig.Layers, canvasW, canvasH),
		GateS6: auditGateS6(layerByID, rig.QA),
		GateG:  auditGateG(rig),
	}

	passed := gates[GateA].Passed &&
		gates[GateB].Passed &&
		gates[GateC].Passed &&
		gates[GateF].Passed &&
		gates[GateU].Passed &&
		gates[GateS6].Passed

	return RigAuditReport{
		Passed: passed,
		Canvas: CanvasSize{
			Width:  int(canvasW),
			Height: int(canvasH),
		},
		Phases:     phases,
		Grid:       grid,
		LayerCount: len(rig.Layers),
		Gates:      gates,
	}, nil
}

// AuditRawJSON parses a raw portrait_rig.json document and evaluates AuditRig on it.
func AuditRawJSON(raw []byte, phases, grid int) (RigAuditReport, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return RigAuditReport{}, domain.InvalidInputError("portrait_rig.json root must be a JSON object", nil)
	}
	var rig RigSpec
	if err := json.Unmarshal(trimmed, &rig); err != nil {
		return RigAuditReport{}, domain.InvalidInputError(fmt.Sprintf("parse portrait rig JSON: %v", err), nil)
	}
	return AuditRig(rig, phases, grid)
}

func indexLayers(layers []LayerSpec) map[string]LayerSpec {
	byID := make(map[string]LayerSpec, len(layers))
	for idx, layer := range layers {
		if layer.ID != "" {
			byID[layer.ID] = layer
		} else {
			byID[fmt.Sprintf("layer_%d", idx)] = layer
		}
	}
	return byID
}

func layerID(layer LayerSpec) string {
	if layer.ID != "" {
		return layer.ID
	}
	return "<unnamed>"
}

func auditGateA(layers []LayerSpec, phases, grid int, canvasW, canvasH float64) GateResult {
	var failures []string
	metrics := make(map[string]LayerMeshMetrics)

	for _, layer := range layers {
		if layer.Kind == KindBackground {
			continue
		}
		lid := layerID(layer)
		mode := effectiveSwayMode(layer.Sway)
		if !isValidSwayMode(mode) {
			failures = append(failures, fmt.Sprintf("%s: invalid sway.mode '%s'", lid, mode))
			continue
		}

		bounds := layerBounds(layer)
		if bounds[2] <= bounds[0] || bounds[3] <= bounds[1] {
			failures = append(failures, fmt.Sprintf("%s: invalid bounds %v", lid, bounds))
			continue
		}

		if mode == SwayModeSplineFlow && layer.Sway != nil {
			instability := math.Abs(layer.Sway.Amplitude) * 2.0 * math.Pi * math.Abs(layer.Sway.WaveFreq)
			if instability >= 0.30 {
				failures = append(failures, fmt.Sprintf("%s: spline_flow instability amplitude*2*pi*waveFreq=%.4f >= 0.30", lid, instability))
			}
		}

		m := evaluateLayerMesh(layer, bounds, phases, grid, canvasW, canvasH)
		metrics[lid] = m
		if m.Flips > 0 {
			failures = append(failures, fmt.Sprintf("%s: detected %d flipped triangle(s) across %d phases", lid, m.Flips, phases))
		}
		if m.MinStretch < 0.65 || m.MaxStretch > 1.35 {
			failures = append(failures, fmt.Sprintf("%s: edge stretch [%.4f, %.4f] outside [0.65, 1.35]", lid, m.MinStretch, m.MaxStretch))
		}
	}

	return GateResult{
		Name:     "Mesh Fold & Stretch",
		Passed:   len(failures) == 0,
		Failures: failures,
		Metrics:  metrics,
	}
}

func evaluateLayerMesh(
	layer LayerSpec,
	bounds [4]float64,
	phases, grid int,
	canvasW, canvasH float64,
) LayerMeshMetrics {
	mesh := BuildGridMesh(bounds, grid, canvasW, canvasH)
	pts := make([][2]float64, len(mesh.UVs))
	totalFlips := 0
	minStretch := math.Inf(1)
	maxStretch := 0.0

	for step := 0; step < phases; step++ {
		t := float64(step) / float64(phases)
		for i, uv := range mesh.UVs {
			x, y := EvalVertex(layer, uv.U, uv.V, t, canvasW, canvasH)
			pts[i] = [2]float64{x, y}
		}
		totalFlips += countFlippedTriangles(mesh.Triangles, pts)
		stepMin, stepMax := measureEdgeStretch(mesh.Edges, pts)
		if stepMin < minStretch {
			minStretch = stepMin
		}
		if stepMax > maxStretch {
			maxStretch = stepMax
		}
	}

	if math.IsInf(minStretch, 1) {
		minStretch = 1.0
		maxStretch = 1.0
	}
	return LayerMeshMetrics{
		Flips:      totalFlips,
		MinStretch: roundTo(minStretch, 4),
		MaxStretch: roundTo(maxStretch, 4),
	}
}

func countFlippedTriangles(triangles []MeshTriangle, pts [][2]float64) int {
	flips := 0
	for _, tri := range triangles {
		xa, ya := pts[tri.A][0], pts[tri.A][1]
		xb, yb := pts[tri.B][0], pts[tri.B][1]
		xc, yc := pts[tri.C][0], pts[tri.C][1]
		signedArea2 := (xb-xa)*(yc-ya) - (yb-ya)*(xc-xa)
		if signedArea2 <= 0.0 {
			flips++
		}
	}
	return flips
}

func measureEdgeStretch(edges []MeshEdge, pts [][2]float64) (float64, float64) {
	minStretch := math.Inf(1)
	maxStretch := 0.0
	for _, edge := range edges {
		if edge.RestLen <= 1e-9 {
			continue
		}
		xa, ya := pts[edge.A][0], pts[edge.A][1]
		xb, yb := pts[edge.B][0], pts[edge.B][1]
		ratio := math.Hypot(xb-xa, yb-ya) / edge.RestLen
		if ratio < minStretch {
			minStretch = ratio
		}
		if ratio > maxStretch {
			maxStretch = ratio
		}
	}
	return minStretch, maxStretch
}

func auditGateB(layers []LayerSpec, grid int, canvasW, canvasH float64) GateResult {
	var failures []string
	wrapGrid := min(grid, 4)

	for _, layer := range layers {
		lid := layerID(layer)
		failures = append(failures, checkLayerPeriodMults(lid, layer)...)

		if layer.Kind == KindBackground {
			continue
		}
		bounds := layerBounds(layer)
		if bounds[2] <= bounds[0] || bounds[3] <= bounds[1] {
			continue
		}
		mesh := BuildGridMesh(bounds, wrapGrid, canvasW, canvasH)
		maxWrapErr := 0.0
		for _, uv := range mesh.UVs {
			x0, y0 := EvalVertex(layer, uv.U, uv.V, 0.0, canvasW, canvasH)
			x1, y1 := EvalVertex(layer, uv.U, uv.V, 1.0, canvasW, canvasH)
			err := math.Hypot(x1-x0, y1-y0)
			if err > maxWrapErr {
				maxWrapErr = err
			}
		}
		if maxWrapErr > 1e-5 {
			failures = append(failures, fmt.Sprintf("%s: loop wrap discontinuity %.6fpx > 1e-5", lid, maxWrapErr))
		}
	}

	return GateResult{
		Name:     "Seamless Loop",
		Passed:   len(failures) == 0,
		Failures: failures,
	}
}

func checkLayerPeriodMults(lid string, layer LayerSpec) []string {
	type pmEntry struct {
		block string
		pm    *float64
	}
	var entries []pmEntry
	if layer.Sway != nil {
		entries = append(entries, pmEntry{block: "sway", pm: layer.Sway.PeriodMult})
	}
	if layer.Motion != nil {
		entries = append(entries, pmEntry{block: "motion", pm: layer.Motion.PeriodMult})
	}
	if layer.ChestBounce != nil {
		entries = append(entries, pmEntry{block: "chestBounce", pm: layer.ChestBounce.PeriodMult})
	}
	if layer.ParentPivot != nil {
		entries = append(entries, pmEntry{block: "parentPivot", pm: layer.ParentPivot.PeriodMult})
	}
	if layer.Pulse != nil {
		entries = append(entries, pmEntry{block: "pulse", pm: layer.Pulse.PeriodMult})
	}

	var failures []string
	for _, entry := range entries {
		if entry.pm != nil && !isPositiveInt(*entry.pm) {
			failures = append(failures, fmt.Sprintf("%s: %s.periodMult=%g must be a positive integer", lid, entry.block, *entry.pm))
		}
	}
	return failures
}

func auditGateC(layers []LayerSpec, layerByID map[string]LayerSpec) GateResult {
	var failures []string
	defaultHead, hasDefaultHead := findDefaultHead(layers)

	for _, layer := range layers {
		if layer.Kind != KindBlink {
			continue
		}
		lid := layerID(layer)
		if effectiveSwayMode(layer.Sway) != SwayModeRigid {
			failures = append(failures, fmt.Sprintf("%s: blink sway.mode must be 'rigid'", lid))
		}
		if layer.Sway != nil && math.Abs(layer.Sway.Amplitude) > eps {
			failures = append(failures, fmt.Sprintf("%s: blink sway.amplitude must be 0", lid))
		}
		if layer.Blink == nil {
			failures = append(failures, fmt.Sprintf("%s: missing blink configuration block", lid))
			continue
		}
		failures = append(failures, auditBlinkConfig(lid, layer, layerByID, defaultHead, hasDefaultHead)...)
	}

	return GateResult{
		Name:     "Blink Lock",
		Passed:   len(failures) == 0,
		Failures: failures,
	}
}

func findDefaultHead(layers []LayerSpec) (LayerSpec, bool) {
	for _, layer := range layers {
		if layer.Role == RoleHead {
			return layer, true
		}
	}
	return LayerSpec{}, false
}

func auditBlinkConfig(
	lid string,
	layer LayerSpec,
	layerByID map[string]LayerSpec,
	defaultHead LayerSpec,
	hasDefaultHead bool,
) []string {
	var failures []string
	cfg := layer.Blink

	if len(cfg.EyeEllipses) == 0 {
		failures = append(failures, fmt.Sprintf("%s: blink.eyeEllipses must be a non-empty list", lid))
	}
	dur := cfg.BlinkDurationSec
	if !isFinite(dur) || dur < 0.08 || dur > 0.30 {
		failures = append(failures, fmt.Sprintf("%s: blink.blinkDurationSec=%g must be within [0.08, 0.30]", lid, dur))
	}

	var headLayer LayerSpec
	found := false
	if cfg.HeadLayerID != "" {
		headLayer, found = layerByID[cfg.HeadLayerID]
	} else if hasDefaultHead {
		headLayer = defaultHead
		found = true
	}

	if !found {
		target := cfg.HeadLayerID
		if target == "" {
			target = "role=head"
		}
		failures = append(failures, fmt.Sprintf("%s: target head layer '%s' not found", lid, target))
		return failures
	}
	return append(failures, checkHostParity(layer, headLayer, fmt.Sprintf("blink '%s' vs head '%s'", lid, headLayer.ID))...)
}
