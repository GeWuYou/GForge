// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package palette

import (
	"math"
	"strings"
	"testing"
)

func TestSimulateTritanopiaContinuityAcrossSeparatingPlane(t *testing.T) {
	// Test points right across the Brettel separating plane:
	// sep = 0.45630*lin.R - 0.32617*lin.G - 0.13013*lin.B == 0.
	// Pick R and B in [0.15, 0.85], solve for G on the plane, and perturb G by +/- eps.
	const eps = 1e-4
	for _, r := range []float64{0.2, 0.45, 0.7} {
		for _, b := range []float64{0.15, 0.4, 0.75} {
			gPlane := (0.45630*r - 0.13013*b) / 0.32617
			if gPlane <= 0.05 || gPlane >= 0.95 {
				continue
			}
			plus := RGB{R: LinearToSRGB(r), G: LinearToSRGB(gPlane - eps), B: LinearToSRGB(b)}
			minus := RGB{R: LinearToSRGB(r), G: LinearToSRGB(gPlane + eps), B: LinearToSRGB(b)}
			simPlus := SimulateTritanopia(plus)
			simMinus := SimulateTritanopia(minus)
			dR := math.Abs(simPlus.R - simMinus.R)
			dG := math.Abs(simPlus.G - simMinus.G)
			dB := math.Abs(simPlus.B - simMinus.B)
			if dR > 0.01 || dG > 0.01 || dB > 0.01 {
				t.Fatalf("SimulateTritanopia discontinuity across sep=0 at (R=%.2f,G=%.4f,B=%.2f): plus=%+v minus=%+v",
					r, gPlane, b, simPlus, simMinus)
			}
		}
	}
}

func TestPaletteCompileExportsGodotPrefixAndDynamicGplColumns(t *testing.T) {
	spec := SampleThemeSpec("sample", "Sample Theme")
	spec.Biomes[0].Anchors.Ground.RampStops = 7

	// Export without LUT -> .tres must not emit dangling ExtResource("1_lut").
	artifacts, err := CompileExportsWithOptions(spec, []string{"godot", "aseprite"}, ExportOptions{
		GodotResPrefix: "res://assets/palettes/sample",
	})
	if err != nil {
		t.Fatalf("CompileExportsWithOptions: %v", err)
	}
	var gotTres, gotGpl string
	for _, a := range artifacts {
		switch {
		case strings.HasSuffix(a.RelPath, ".tres"):
			gotTres = string(a.Data)
		case strings.HasSuffix(a.RelPath, ".gpl"):
			gotGpl = string(a.Data)
		}
	}
	if strings.Contains(gotTres, `ExtResource("1_lut")`) {
		t.Fatalf("expected .tres without lut target to omit ExtResource(1_lut), got:\n%s", gotTres)
	}
	if !strings.Contains(gotGpl, "Columns: 7") {
		t.Fatalf("expected dynamic Columns: 7 in .gpl, got:\n%s", gotGpl)
	}

	// Export with LUT -> *_environment.tres uses res:// prefix instead of dangling ./.
	withLut, err := CompileExportsWithOptions(spec, []string{"lut", "godot"}, ExportOptions{
		GodotResPrefix: "res://assets/palettes",
	})
	if err != nil {
		t.Fatalf("CompileExportsWithOptions with lut: %v", err)
	}
	checkedEnv := false
	for _, a := range withLut {
		if strings.HasSuffix(a.RelPath, "_environment.tres") {
			checkedEnv = true
			body := string(a.Data)
			if !strings.Contains(body, `path="res://assets/palettes/sample/`) {
				t.Fatalf("expected GodotResPrefix in %s, got:\n%s", a.RelPath, body)
			}
			if strings.Contains(body, `path="./`) {
				t.Fatalf("unexpected dangling ./ path in %s:\n%s", a.RelPath, body)
			}
		}
	}
	if !checkedEnv {
		t.Fatalf("expected at least one _environment.tres artifact")
	}
}
