// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package palette

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func TestSampleThemePassesAllGates(t *testing.T) {
	spec := SampleThemeSpec("starter", "Starter Biomes")
	report := AuditTheme(spec)
	if !report.Passed {
		for _, f := range report.Findings {
			if !f.Passed {
				t.Errorf("gate failed: %s [%s] %s: %s (remediation: %s)",
					f.Code, f.BiomeID, f.Pair, f.Message, f.Remediation)
			}
		}
		t.Fatalf("expected SampleThemeSpec to pass all PAL001-PAL004 gates (failed=%d)", report.FailCount)
	}
	if report.PassCount == 0 {
		t.Fatal("expected non-zero passing gate findings")
	}
}

func TestAuditDetectsGateFailures(t *testing.T) {
	spec := SampleThemeSpec("failing", "Failing Biomes")
	// Break PAL001 (figure-ground), PAL002 (UI contrast), PAL003 (CVD), and PAL004 (ground chroma + budget sum).
	spec.Biomes[0].Anchors.Interactive = spec.Biomes[0].Anchors.Ground
	spec.Biomes[0].Anchors.Hazard = spec.Biomes[0].Anchors.Ground
	spec.Biomes[0].Anchors.UIText = spec.Biomes[0].Anchors.UISurface
	spec.Biomes[0].Anchors.Ground.C = 0.28
	spec.Biomes[0].Anchors.UISurface.C = 0.16
	spec.Budget.GroundRatio = 0.70
	spec.Budget.StructuralRatio = 0.30
	spec.Budget.AccentMaxRatio = 0.20

	report := AuditTheme(spec)
	if report.Passed {
		t.Fatal("expected failing palette to fail audit")
	}
	failedCodes := make(map[string]int)
	for _, f := range report.Findings {
		if !f.Passed {
			failedCodes[f.Code]++
			if f.Remediation == "" {
				t.Errorf("expected non-empty remediation for failed finding %s %s", f.Code, f.Pair)
			}
		}
	}
	for _, code := range []string{GatePAL001, GatePAL002, GatePAL003, GatePAL004} {
		if failedCodes[code] == 0 {
			t.Errorf("expected at least one failed finding for %s", code)
		}
	}
}

func TestExtractFromImageBytesDeterministicAndGateReady(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			switch {
			case y < 38:
				img.SetNRGBA(x, y, color.NRGBA{R: 185, G: 215, B: 155, A: 255}) // bright meadow ground
			case y < 52:
				img.SetNRGBA(x, y, color.NRGBA{R: 120, G: 165, B: 110, A: 255}) // foliage
			case x < 32:
				img.SetNRGBA(x, y, color.NRGBA{R: 42, G: 112, B: 230, A: 255}) // interactive blue
			default:
				img.SetNRGBA(x, y, color.NRGBA{R: 210, G: 55, B: 45, A: 255}) // hazard crimson
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode synthetic png: %v", err)
	}

	res1, biome1, err := ExtractFromImageBytes("meadow", "Meadow", "ref.png", buf.Bytes(), 6)
	if err != nil {
		t.Fatalf("ExtractFromImageBytes #1 failed: %v", err)
	}
	res2, biome2, err := ExtractFromImageBytes("meadow", "Meadow", "ref.png", buf.Bytes(), 6)
	if err != nil {
		t.Fatalf("ExtractFromImageBytes #2 failed: %v", err)
	}
	if len(res1.Clusters) == 0 || len(res1.Clusters) != len(res2.Clusters) {
		t.Fatalf("unexpected cluster lengths: %d vs %d", len(res1.Clusters), len(res2.Clusters))
	}
	for i := range res1.Clusters {
		if res1.Clusters[i] != res2.Clusters[i] {
			t.Fatalf("non-deterministic cluster %d: %+v vs %+v", i, res1.Clusters[i], res2.Clusters[i])
		}
	}
	if biome1.Anchors != biome2.Anchors {
		t.Fatalf("non-deterministic suggested biome anchors")
	}

	spec := BiomeThemeSpec{
		SchemaVersion: 1,
		ID:            "extracted",
		Name:          "Extracted",
		StyleProfile:  res1.KeyProfile,
		Budget:        DefaultBudget(),
		Biomes:        []BiomeSpec{biome1},
	}
	report := AuditTheme(spec)
	if !report.Passed {
		for _, f := range report.Findings {
			if !f.Passed {
				t.Errorf("extracted biome failed gate %s (%s): %s", f.Code, f.Pair, f.Message)
			}
		}
		t.Fatal("expected extracted suggested BiomeSpec to pass PAL001-PAL004")
	}
}

func TestCompileExportsAllTargetsDeterministic(t *testing.T) {
	spec := SampleThemeSpec("starter", "Starter Biomes")
	targets := []string{TargetLUT, TargetRamp, TargetGodot, TargetAseprite, TargetGFramework}

	run1, err := CompileExports(spec, targets)
	if err != nil {
		t.Fatalf("CompileExports #1 failed: %v", err)
	}
	run2, err := CompileExports(spec, targets)
	if err != nil {
		t.Fatalf("CompileExports #2 failed: %v", err)
	}
	if len(run1) != len(run2) {
		t.Fatalf("artifact count mismatch: %d vs %d", len(run1), len(run2))
	}

	seenTargets := make(map[string]int)
	for i := range run1 {
		if run1[i].RelPath != run2[i].RelPath || run1[i].SHA256 != run2[i].SHA256 {
			t.Fatalf("non-deterministic export %s: %s vs %s", run1[i].RelPath, run1[i].SHA256, run2[i].SHA256)
		}
		seenTargets[run1[i].Target]++
		switch run1[i].Target {
		case TargetLUT:
			img, err := png.Decode(bytes.NewReader(run1[i].Data))
			if err != nil {
				t.Fatalf("decode LUT png %s: %v", run1[i].RelPath, err)
			}
			if b := img.Bounds(); b.Dx() != 1024 || b.Dy() != 32 {
				t.Fatalf("unexpected LUT dimensions for %s: %dx%d", run1[i].RelPath, b.Dx(), b.Dy())
			}
		case TargetRamp:
			img, err := png.Decode(bytes.NewReader(run1[i].Data))
			if err != nil {
				t.Fatalf("decode ramp png %s: %v", run1[i].RelPath, err)
			}
			if b := img.Bounds(); b.Dy() != 7 || b.Dx() != 5 {
				t.Fatalf("unexpected ramp dimensions for %s: %dx%d", run1[i].RelPath, b.Dx(), b.Dy())
			}
		case TargetGodot:
			text := string(run1[i].Data)
			if !strings.HasPrefix(text, "[gd_resource ") {
				t.Fatalf("invalid Godot .tres header in %s", run1[i].RelPath)
			}
		case TargetAseprite:
			if !strings.HasPrefix(string(run1[i].Data), "GIMP Palette\n") {
				t.Fatalf("invalid .gpl header in %s", run1[i].RelPath)
			}
		case TargetGFramework:
			text := string(run1[i].Data)
			if !strings.Contains(text, "biome_color:") || !strings.Contains(text, "biome_strength:") || !strings.Contains(text, "rim_color:") {
				t.Fatalf("missing expected shader uniforms in %s", run1[i].RelPath)
			}
		}
	}
	for _, tgt := range targets {
		if seenTargets[tgt] == 0 {
			t.Errorf("expected exported artifacts for target %s", tgt)
		}
	}
}
