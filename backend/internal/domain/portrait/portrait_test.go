// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package portrait

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSamplePortraitRigPassesAllGates(t *testing.T) {
	rig := SamplePortraitRig("", "")
	if rig.SchemaVersion != 1 {
		t.Fatalf("expected schemaVersion 1, got %d", rig.SchemaVersion)
	}
	if len(rig.Layers) != 5 {
		t.Fatalf("expected 5 layers in sample rig, got %d", len(rig.Layers))
	}

	report, err := AuditRig(rig, DefaultPhases, DefaultGrid)
	if err != nil {
		t.Fatalf("AuditRig failed: %v", err)
	}
	if !report.Passed {
		t.Fatalf("expected SamplePortraitRig to pass all gates, got report=%+v", report)
	}
	for _, key := range []string{GateA, GateB, GateC, GateF, GateU, GateS6} {
		g := report.Gates[key]
		if !g.Passed || len(g.Failures) > 0 {
			t.Fatalf("expected Gate %s to pass, got %+v", key, g)
		}
	}
	if len(report.Gates[GateG].Warnings) != 0 {
		t.Fatalf("expected 0 Gate G warnings, got %+v", report.Gates[GateG].Warnings)
	}

	raw, err := json.Marshal(rig)
	if err != nil {
		t.Fatalf("marshal SamplePortraitRig: %v", err)
	}
	rawReport, err := AuditRawJSON(raw, DefaultPhases, DefaultGrid)
	if err != nil {
		t.Fatalf("AuditRawJSON failed: %v", err)
	}
	if !rawReport.Passed || len(rawReport.Gates[GateG].Warnings) != 0 {
		t.Fatalf("expected AuditRawJSON round-trip to pass with 0 warnings, got %+v", rawReport)
	}
}

func TestGateACatchesMeshFoldStretchAndSplineInstability(t *testing.T) {
	t.Run("spline_flow flips and instability", func(t *testing.T) {
		rig := SamplePortraitRig("spline-bad", "Spline Bad")
		hair := mustFindLayer(t, &rig, "hair_front")
		hair.Sway.Mode = SwayModeSplineFlow
		hair.Sway.Amplitude = 0.28
		hair.Sway.WaveFreq = 2.5

		report, err := AuditRig(rig, DefaultPhases, DefaultGrid)
		if err != nil {
			t.Fatalf("AuditRig failed: %v", err)
		}
		if report.Passed || report.Gates[GateA].Passed {
			t.Fatalf("expected Gate A failure, got %+v", report.Gates[GateA])
		}
		if report.Gates[GateA].Metrics["hair_front"].Flips == 0 {
			t.Fatalf("expected flipped triangles > 0, got %+v", report.Gates[GateA].Metrics["hair_front"])
		}
		joined := strings.Join(report.Gates[GateA].Failures, "\n")
		if !strings.Contains(joined, "spline_flow instability") || !strings.Contains(joined, "flipped triangle") {
			t.Fatalf("expected spline_flow instability and flipped triangle failures, got:\n%s", joined)
		}
	})

	t.Run("excessive edge stretch without spline_flow", func(t *testing.T) {
		rig := SamplePortraitRig("stretch-bad", "Stretch Bad")
		hair := mustFindLayer(t, &rig, "hair_front")
		hair.Sway.Mode = SwayModeLinear
		hair.Sway.Amplitude = 0.25

		report, err := AuditRig(rig, DefaultPhases, DefaultGrid)
		if err != nil {
			t.Fatalf("AuditRig failed: %v", err)
		}
		if report.Passed || report.Gates[GateA].Passed {
			t.Fatalf("expected Gate A stretch failure, got %+v", report.Gates[GateA])
		}
		if !hasFailureSubstr(report.Gates[GateA].Failures, "edge stretch") {
			t.Fatalf("expected edge stretch failure, got %+v", report.Gates[GateA].Failures)
		}
	})
}

func TestGateBCatchesNonIntegerPeriodMult(t *testing.T) {
	rig := SamplePortraitRig("loop-bad", "Loop Bad")
	hair := mustFindLayer(t, &rig, "hair_front")
	hair.Sway.PeriodMult = Float64Ptr(1.5)

	report, err := AuditRig(rig, DefaultPhases, DefaultGrid)
	if err != nil {
		t.Fatalf("AuditRig failed: %v", err)
	}
	if report.Passed || report.Gates[GateB].Passed {
		t.Fatalf("expected Gate B failure, got %+v", report.Gates[GateB])
	}
	joined := strings.Join(report.Gates[GateB].Failures, "\n")
	if !strings.Contains(joined, "periodMult=1.5") || !strings.Contains(joined, "loop wrap discontinuity") {
		t.Fatalf("expected periodMult=1.5 and loop wrap discontinuity, got:\n%s", joined)
	}

	rigZero := SamplePortraitRig("loop-zero", "Loop Zero")
	mustFindLayer(t, &rigZero, "head").Motion.PeriodMult = Float64Ptr(0)
	reportZero, err := AuditRig(rigZero, DefaultPhases, DefaultGrid)
	if err != nil {
		t.Fatalf("AuditRig failed: %v", err)
	}
	if reportZero.Passed || reportZero.Gates[GateB].Passed || !hasFailureSubstr(reportZero.Gates[GateB].Failures, "motion.periodMult=0") {
		t.Fatalf("expected Gate B failure for periodMult=0, got %+v", reportZero.Gates[GateB])
	}
}

func TestGateCCatchesBlinkViolations(t *testing.T) {
	t.Run("host pendulum mismatch", func(t *testing.T) {
		rig := SamplePortraitRig("blink-drift", "Blink Drift")
		mustFindLayer(t, &rig, "blink").Motion.PendulumDeg = 0.2

		report, err := AuditRig(rig, DefaultPhases, DefaultGrid)
		if err != nil {
			t.Fatalf("AuditRig failed: %v", err)
		}
		if report.Passed || report.Gates[GateC].Passed || !hasFailureSubstr(report.Gates[GateC].Failures, "pendulumDeg") {
			t.Fatalf("expected Gate C pendulumDeg failure, got %+v", report.Gates[GateC])
		}
	})

	t.Run("bad blink duration", func(t *testing.T) {
		rig := SamplePortraitRig("blink-dur", "Blink Dur")
		mustFindLayer(t, &rig, "blink").Blink.BlinkDurationSec = 0.45

		report, err := AuditRig(rig, DefaultPhases, DefaultGrid)
		if err != nil {
			t.Fatalf("AuditRig failed: %v", err)
		}
		if report.Passed || report.Gates[GateC].Passed || !hasFailureSubstr(report.Gates[GateC].Failures, "blinkDurationSec") {
			t.Fatalf("expected Gate C blinkDurationSec failure, got %+v", report.Gates[GateC])
		}
	})
}

func TestGateFCatchesBreathSwellAndProtectedPointDisplacement(t *testing.T) {
	t.Run("non-zero breathSwell", func(t *testing.T) {
		rig := SamplePortraitRig("swell-bad", "Swell Bad")
		mustFindLayer(t, &rig, "torso").ChestBounce.BreathSwell = 0.015

		report, err := AuditRig(rig, DefaultPhases, DefaultGrid)
		if err != nil {
			t.Fatalf("AuditRig failed: %v", err)
		}
		gateF := report.Gates[GateF]
		if report.Passed || gateF.Passed {
			t.Fatalf("expected Gate F failure, got %+v", gateF)
		}
		if !hasFailureSubstr(gateF.Failures, "breathSwell") || !hasFailureSubstr(gateF.Failures, "neck") {
			t.Fatalf("expected breathSwell and protected point neck failures, got %+v", gateF.Failures)
		}
	})

	t.Run("wide ry displaces protected neck >= 0.2px", func(t *testing.T) {
		rig := SamplePortraitRig("ry-wide", "RY Wide")
		mustFindLayer(t, &rig, "torso").ChestBounce.RY = 0.12

		report, err := AuditRig(rig, DefaultPhases, DefaultGrid)
		if err != nil {
			t.Fatalf("AuditRig failed: %v", err)
		}
		gateF := report.Gates[GateF]
		if report.Passed || gateF.Passed {
			t.Fatalf("expected Gate F failure, got %+v", gateF)
		}
		if !hasFailureSubstr(gateF.Failures, "chestBounce.ry") || !hasFailureSubstr(gateF.Failures, ">= 0.2px") {
			t.Fatalf("expected chestBounce.ry and >= 0.2px failures, got %+v", gateF.Failures)
		}
	})
}

func TestGateUCatchesInsufficientUnderlap(t *testing.T) {
	rig := SamplePortraitRig("underlap-bad", "Underlap Bad")
	mustFindLayer(t, &rig, "torso").UnderlapPx = 5

	report, err := AuditRig(rig, DefaultPhases, DefaultGrid)
	if err != nil {
		t.Fatalf("AuditRig failed: %v", err)
	}
	gateU := report.Gates[GateU]
	if report.Passed || gateU.Passed {
		t.Fatalf("expected Gate U failure, got %+v", gateU)
	}
	if !hasFailureSubstr(gateU.Failures, "torso: underlapPx=5.00 < required") {
		t.Fatalf("expected torso underlapPx failure, got %+v", gateU.Failures)
	}
}

func TestGateS6CatchesAccessoryHostDrift(t *testing.T) {
	rig := SamplePortraitRig("s6-bad", "S6 Bad")
	rig.Layers = append(rig.Layers, LayerSpec{
		ID:     "hair_pin",
		Kind:   KindPart,
		Role:   RoleAccessory,
		Bounds: []float64{0.55, 0.18, 0.61, 0.23},
		Pin:    &PinSpec{X0: 0.58, Y0: 0.36, X1: 0.58, Y1: 0.14},
		Sway:   &SwaySpec{Mode: SwayModeRigid, WaveFreq: 1.0, PeriodMult: Float64Ptr(1), StrandSpread: 1.0},
		Motion: &MotionSpec{PendulumDeg: 0.0, PeriodMult: Float64Ptr(1)},
	})
	rig.QA.AccessoryPairs = []AccessoryPair{{Accessory: "hair_pin", Host: "head"}}

	report, err := AuditRig(rig, DefaultPhases, DefaultGrid)
	if err != nil {
		t.Fatalf("AuditRig failed: %v", err)
	}
	gateS6 := report.Gates[GateS6]
	if report.Passed || gateS6.Passed {
		t.Fatalf("expected Gate S6 failure, got %+v", gateS6)
	}
	joined := strings.Join(gateS6.Failures, "\n")
	if !strings.Contains(joined, "pin root") || !strings.Contains(joined, "pendulumDeg") {
		t.Fatalf("expected pin root and pendulumDeg failures, got:\n%s", joined)
	}
}

func TestGateGAdvisoryWarningsRemainNonBlocking(t *testing.T) {
	rig := SamplePortraitRig("advisory-warn", "Advisory Warn")
	rig.Camera = &CameraConfig{Enabled: true}
	mustFindLayer(t, &rig, "head").Motion.PendulumDeg = 2.0
	mustFindLayer(t, &rig, "blink").Motion.PendulumDeg = 2.0

	report, err := AuditRig(rig, DefaultPhases, DefaultGrid)
	if err != nil {
		t.Fatalf("AuditRig failed: %v", err)
	}
	if !report.Passed {
		t.Fatalf("expected advisory Gate G warnings not to fail overall report, got %+v", report)
	}
	warnings := report.Gates[GateG].Warnings
	joined := strings.Join(warnings, "\n")
	if !strings.Contains(joined, "camera.enabled") || !strings.Contains(joined, "pendulumDeg") {
		t.Fatalf("expected camera.enabled and head pendulumDeg warnings, got:\n%s", joined)
	}
}

func TestAuditRawJSONPythonParityRig(t *testing.T) {
	const pyRigJSON = `{
		"canvasWidth": 1024,
		"canvasHeight": 1024,
		"camera": {"enabled": false},
		"layers": [
			{
				"id": "backdrop",
				"kind": "background",
				"role": "background",
				"bounds": [0.0, 0.0, 1.0, 1.0],
				"sway": {"mode": "rigid", "amplitude": 0.0, "periodMult": 1},
				"motion": {"pendulumDeg": 0.0, "periodMult": 1, "phaseOffset": 0.0, "floatEnabled": false}
			},
			{
				"id": "hair_back",
				"kind": "part",
				"role": "hair_back",
				"bounds": [0.22, 0.16, 0.78, 0.88],
				"pin": {"x0": 0.50, "y0": 0.22, "x1": 0.50, "y1": 0.86, "fixedRadius": 0.08, "influenceRadius": 0.62},
				"sway": {"mode": "strand_flow", "amplitude": 0.014, "waveFreq": 1.1, "periodMult": 1, "phaseOffset": 0.0, "directionDeg": 0.0, "irregularity": 0.25, "strandSpread": 1.2},
				"motion": {"pendulumDeg": 0.0, "periodMult": 1, "phaseOffset": 0.0, "floatEnabled": false},
				"occludedBy": ["body", "head"],
				"underlapPx": 24
			},
			{
				"id": "twintail_left",
				"kind": "part",
				"role": "twintail",
				"bounds": [0.14, 0.20, 0.42, 0.84],
				"pin": {"x0": 0.38, "y0": 0.24, "x1": 0.22, "y1": 0.82, "fixedRadius": 0.05, "influenceRadius": 0.58},
				"sway": {"mode": "spline_flow", "amplitude": 0.014, "waveFreq": 1.5, "periodMult": 2, "phaseOffset": 0.4, "directionDeg": 0.0},
				"motion": {"pendulumDeg": 0.5, "periodMult": 2, "phaseOffset": 0.4, "floatEnabled": false},
				"parentPivot": {"x": 0.50, "y": 0.36, "pendulumDeg": 1.0, "periodMult": 1, "phaseOffset": 0.0}
			},
			{
				"id": "body",
				"kind": "part",
				"role": "body",
				"bounds": [0.30, 0.36, 0.70, 0.96],
				"pin": {"x0": 0.50, "y0": 0.92, "x1": 0.50, "y1": 0.36, "fixedRadius": 0.0, "influenceRadius": 0.0},
				"sway": {"mode": "rigid", "amplitude": 0.0, "periodMult": 1, "phaseOffset": 0.0},
				"motion": {"pendulumDeg": 0.0, "periodMult": 1, "phaseOffset": 0.0, "floatEnabled": false},
				"chestBounce": {"cx": 0.50, "cy": 0.48, "rx": 0.036, "ry": 0.034, "breathLift": 0.005, "jiggleAmp": 0.0015, "breathSwell": 0.0, "periodMult": 1},
				"occludedBy": ["head"],
				"underlapPx": 18
			},
			{
				"id": "head",
				"kind": "part",
				"role": "head",
				"bounds": [0.38, 0.14, 0.62, 0.38],
				"pin": {"x0": 0.50, "y0": 0.36, "x1": 0.50, "y1": 0.14, "fixedRadius": 0.0, "influenceRadius": 0.0},
				"sway": {"mode": "rigid", "amplitude": 0.0, "periodMult": 1, "phaseOffset": 0.0},
				"motion": {"pendulumDeg": 1.0, "periodMult": 1, "phaseOffset": 0.0, "floatEnabled": false},
				"occludedBy": ["bang_front"],
				"underlapPx": 36
			},
			{
				"id": "blink",
				"kind": "blink",
				"role": "blink",
				"bounds": [0.42, 0.22, 0.58, 0.29],
				"pin": {"x0": 0.50, "y0": 0.36, "x1": 0.50, "y1": 0.14, "fixedRadius": 0.0, "influenceRadius": 0.0},
				"sway": {"mode": "rigid", "amplitude": 0.0, "periodMult": 1, "phaseOffset": 0.0},
				"motion": {"pendulumDeg": 1.0, "periodMult": 1, "phaseOffset": 0.0, "floatEnabled": false},
				"blink": {
					"headLayerId": "head",
					"eyeEllipses": [
						{"cx": 0.46, "cy": 0.255, "rx": 0.024, "ry": 0.014},
						{"cx": 0.54, "cy": 0.255, "rx": 0.024, "ry": 0.014}
					],
					"blinkDurationSec": 0.14
				}
			},
			{
				"id": "bang_front",
				"kind": "part",
				"role": "bang",
				"bounds": [0.40, 0.16, 0.60, 0.30],
				"pin": {"x0": 0.50, "y0": 0.16, "x1": 0.50, "y1": 0.30, "fixedRadius": 0.03, "influenceRadius": 0.14},
				"sway": {"mode": "linear", "amplitude": 0.010, "waveFreq": 1.0, "periodMult": 2, "phaseOffset": 0.3, "directionDeg": 0.0},
				"motion": {"pendulumDeg": 0.6, "periodMult": 2, "phaseOffset": 0.3, "floatEnabled": false},
				"parentPivot": {"x": 0.50, "y": 0.36, "pendulumDeg": 1.0, "periodMult": 1, "phaseOffset": 0.0}
			},
			{
				"id": "hair_pin",
				"kind": "part",
				"role": "accessory",
				"bounds": [0.55, 0.18, 0.61, 0.23],
				"pin": {"x0": 0.50, "y0": 0.36, "x1": 0.50, "y1": 0.14, "fixedRadius": 0.0, "influenceRadius": 0.0},
				"sway": {"mode": "rigid", "amplitude": 0.0, "periodMult": 1, "phaseOffset": 0.0},
				"motion": {"pendulumDeg": 1.0, "periodMult": 1, "phaseOffset": 0.0, "floatEnabled": false}
			}
		],
		"qa": {
			"protectedPoints": [
				{"name": "left_shoulder", "x": 0.36, "y": 0.42},
				{"name": "right_shoulder", "x": 0.64, "y": 0.42}
			],
			"accessoryPairs": [
				{"accessory": "hair_pin", "host": "head"}
			]
		}
	}`

	report, err := AuditRawJSON([]byte(pyRigJSON), 12, 12)
	if err != nil {
		t.Fatalf("AuditRawJSON failed: %v", err)
	}
	if !report.Passed {
		t.Fatalf("expected Python reference rig to pass all gates, got %+v", report)
	}
	if len(report.Gates[GateG].Warnings) != 0 {
		t.Fatalf("expected 0 advisory warnings on Python reference rig, got %+v", report.Gates[GateG].Warnings)
	}
	if math.Abs(report.Gates[GateU].MaxDispPx["backdrop"]) > 1e-9 {
		t.Fatalf("expected backdrop maxDispPx == 0, got %g", report.Gates[GateU].MaxDispPx["backdrop"])
	}

	wantMetrics := map[string]LayerMeshMetrics{
		"bang_front":    {Flips: 0, MinStretch: 0.87, MaxStretch: 1.13},
		"body":          {Flips: 0, MinStretch: 0.9161, MaxStretch: 1.0755},
		"hair_back":     {Flips: 0, MinStretch: 0.8795, MaxStretch: 1.0956},
		"twintail_left": {Flips: 0, MinStretch: 0.8943, MaxStretch: 1.1057},
	}
	for id, want := range wantMetrics {
		got := report.Gates[GateA].Metrics[id]
		if got != want {
			t.Fatalf("Gate A Python parity mismatch for %s: got %+v, want %+v", id, got, want)
		}
	}

	wantProtected := map[string]float64{
		"body:left_shoulder":  0.0007,
		"body:right_shoulder": 0.0007,
	}
	for k, want := range wantProtected {
		if got := report.Gates[GateF].ProtectedPointsPx[k]; got != want {
			t.Fatalf("Gate F Python parity mismatch for %s: got %g, want %g", k, got, want)
		}
	}

	wantDisp := map[string]float64{
		"backdrop":      0.0,
		"bang_front":    16.08,
		"blink":         2.88,
		"body":          6.66,
		"hair_back":     15.59,
		"hair_pin":      3.77,
		"head":          4.48,
		"twintail_left": 30.83,
	}
	for id, want := range wantDisp {
		if got := report.Gates[GateU].MaxDispPx[id]; got != want {
			t.Fatalf("Gate U Python parity mismatch for %s: got %g, want %g", id, got, want)
		}
	}
}

func TestSchemaFilesIdenticalAndValidJSON(t *testing.T) {
	rootSchema, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "schemas", "portrait-rig.v1.schema.json"))
	if err != nil {
		t.Fatalf("read root schema: %v", err)
	}
	embedSchema, err := os.ReadFile(filepath.Join("..", "..", "schemas", "files", "portrait-rig.v1.schema.json"))
	if err != nil {
		t.Fatalf("read embedded schema: %v", err)
	}
	if !bytes.Equal(rootSchema, embedSchema) {
		t.Fatal("root and embedded portrait-rig.v1.schema.json files differ")
	}

	var parsed map[string]any
	if err := json.Unmarshal(rootSchema, &parsed); err != nil {
		t.Fatalf("portrait-rig.v1.schema.json is not valid JSON: %v", err)
	}
	if parsed["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
		t.Fatalf("unexpected $schema: %v", parsed["$schema"])
	}
}

func mustFindLayer(t *testing.T, rig *RigSpec, id string) *LayerSpec {
	t.Helper()
	for i := range rig.Layers {
		if rig.Layers[i].ID == id {
			return &rig.Layers[i]
		}
	}
	t.Fatalf("layer %q not found", id)
	return nil
}

func hasFailureSubstr(failures []string, substr string) bool {
	for _, msg := range failures {
		if strings.Contains(msg, substr) {
			return true
		}
	}
	return false
}
