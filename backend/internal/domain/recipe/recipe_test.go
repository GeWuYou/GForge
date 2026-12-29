// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package recipe

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strings"
	"testing"
)

func makeTestSpriteImage() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 12, 12))
	green := color.NRGBA{R: 0, G: 255, B: 0, A: 255}
	red := color.NRGBA{R: 220, G: 60, B: 40, A: 255}
	blue := color.NRGBA{R: 50, G: 100, B: 220, A: 255}
	for y := range 12 {
		for x := range 12 {
			img.SetNRGBA(x, y, green)
		}
	}
	for y := 3; y < 9; y++ {
		for x := 3; x < 9; x++ {
			if x < 6 {
				img.SetNRGBA(x, y, red)
			} else {
				img.SetNRGBA(x, y, blue)
			}
		}
	}
	return img
}

func TestValidateGraphTopologicalSortCycleAndPortErrors(t *testing.T) {
	spec := SampleRecipeGraph("hero-clean", "Hero Clean")
	order, err := ValidateGraph(spec)
	if err != nil {
		t.Fatalf("ValidateGraph sample: %v", err)
	}
	want := []string{"src", "key", "trim", "outline", "audit"}
	if !slices.Equal(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}

	// Cycle detection.
	cyclic := RecipeGraphSpec{
		SchemaVersion: 1,
		ID:            "cyc",
		Name:          "Cyclic",
		Nodes: []RecipeNode{
			{ID: "a", Op: OpFlipMirror},
			{ID: "b", Op: OpFlipMirror},
		},
		Edges: []RecipeEdge{
			{From: "a", To: "b"},
			{From: "b", To: "a"},
		},
	}
	if _, err := ValidateGraph(cyclic); err == nil || !strings.Contains(strings.ToLower(err.Error()), "cycle") {
		t.Fatalf("expected cycle error, got %v", err)
	}

	// Unknown op error.
	badOp := RecipeGraphSpec{
		SchemaVersion: 1,
		ID:            "bad-op",
		Name:          "Bad Op",
		Nodes:         []RecipeNode{{ID: "n1", Op: "magic_wand"}},
	}
	if _, err := ValidateGraph(badOp); err == nil {
		t.Fatal("expected unsupported op validation error")
	}

	// Invalid port error.
	badPort := RecipeGraphSpec{
		SchemaVersion: 1,
		ID:            "bad-port",
		Name:          "Bad Port",
		Nodes: []RecipeNode{
			{ID: "a", Op: OpSourceImage},
			{ID: "b", Op: OpCropTrim},
		},
		Edges: []RecipeEdge{{From: "a", To: "b", ToPort: "overlay"}},
	}
	if _, err := ValidateGraph(badPort); err == nil {
		t.Fatal("expected invalid port error")
	}
}

func TestExecuteGraphAllOpsNonDestructiveAndTargetSubgraph(t *testing.T) {
	src := makeTestSpriteImage()
	origPix := append([]byte(nil), src.Pix...)

	overlay := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := 2; y < 6; y++ {
		for x := 2; x < 6; x++ {
			overlay.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 100, A: 180})
		}
	}

	env := ExecutionEnv{
		LoadImage: func(_ context.Context, relPath string) (image.Image, string, error) {
			if relPath == "overlay.png" {
				return overlay, "digest-overlay", nil
			}
			return src, "digest-src", nil
		},
		LoadPalette: func(_ context.Context, _ string) ([]string, error) {
			return []string{"#202030", "#E04030", "#4080E0", "#F0E070"}, nil
		},
	}

	spec := RecipeGraphSpec{
		SchemaVersion: 1,
		ID:            "full-pipeline",
		Name:          "Full All-Ops Pipeline",
		Nodes: []RecipeNode{
			{ID: "src", Op: OpSourceImage, Params: map[string]any{"path": "hero.png"}},
			{ID: "ov", Op: OpSourceImage, Params: map[string]any{"path": "overlay.png"}},
			{ID: "key", Op: OpChromaKey, Params: map[string]any{"keyColor": "green", "alphaBleed": 1}},
			{ID: "trim", Op: OpCropTrim, Params: map[string]any{"alphaCutoff": 16, "padding": 1}},
			{ID: "up", Op: OpResizeNearest, Params: map[string]any{"scale": 2.0}},
			{ID: "smooth", Op: OpResizeBilinear, Params: map[string]any{"width": 12, "height": 12}},
			{ID: "out", Op: OpOutline, Params: map[string]any{"color": "#111122", "thickness": 1}},
			{ID: "adj", Op: OpColorAdjust, Params: map[string]any{"hueShiftDeg": 20.0, "satMult": 1.1, "lightShift": 0.02}},
			{ID: "remap", Op: OpPaletteRemap, Params: map[string]any{"paletteId": "p1", "dither": "bayer4"}},
			{ID: "comp", Op: OpComposite, Params: map[string]any{"mode": "over", "opacity": 0.8}},
			{ID: "flip", Op: OpFlipMirror, Params: map[string]any{"horizontal": true}},
			{ID: "grid", Op: OpSpritesheetGrid, Params: map[string]any{"cols": 2, "rows": 1, "cellWidth": 8, "cellHeight": 8, "padding": 1}},
			{ID: "audit", Op: OpAuditLayers},
		},
		Edges: []RecipeEdge{
			{From: "src", To: "key"},
			{From: "key", To: "trim"},
			{From: "trim", To: "up"},
			{From: "up", To: "smooth"},
			{From: "smooth", To: "out"},
			{From: "out", To: "adj"},
			{From: "adj", To: "remap"},
			{From: "remap", To: "comp", ToPort: "base"},
			{From: "ov", To: "comp", ToPort: "overlay"},
			{From: "comp", To: "flip"},
			{From: "flip", To: "grid"},
			{From: "grid", To: "audit"},
		},
		Outputs: []RecipeOutput{
			{NodeID: "grid", Name: "sheet.png", Format: "png"},
			{NodeID: "audit", Name: "audit.json", Format: "json"},
		},
	}

	// 1. Dry-run executes no transforms and skips all nodes with deterministic digests.
	dryRep, err := ExecuteGraph(context.Background(), spec, ExecutionEnv{}, ExecuteOptions{DryRun: true})
	if err != nil || !dryRep.DryRun || len(dryRep.NodeResults) != len(spec.Nodes) {
		t.Fatalf("dry-run failed: err=%v rep=%+v", err, dryRep)
	}
	for _, nr := range dryRep.NodeResults {
		if !nr.Skipped || len(nr.Digest) != 64 {
			t.Fatalf("expected skipped node with sha256 digest, got %+v", nr)
		}
	}

	// 2. Full execution produces PNG and JSON outputs and NEVER mutates src image pixels.
	rep, err := ExecuteGraph(context.Background(), spec, env, ExecuteOptions{})
	if err != nil {
		t.Fatalf("ExecuteGraph full: %v", err)
	}
	if len(rep.Outputs) != 2 {
		t.Fatalf("expected 2 outputs, got %d", len(rep.Outputs))
	}
	if !bytes.Equal(src.Pix, origPix) {
		t.Fatal("ExecuteGraph mutated source image pixels")
	}
	sheetImg, err := png.Decode(bytes.NewReader(rep.Outputs[0].Data))
	if err != nil {
		t.Fatalf("decode grid png output: %v", err)
	}
	if sheetImg.Bounds().Dx() != 20 || sheetImg.Bounds().Dy() != 10 {
		t.Fatalf("expected 2x1 grid of (8+2)x(8+2) = 20x10, got %v", sheetImg.Bounds())
	}
	if !strings.Contains(string(rep.Outputs[1].Data), "s4_opaque_px") {
		t.Fatalf("expected layer audit json output, got %s", string(rep.Outputs[1].Data))
	}

	// 3. Targeted subgraph execution stops at "trim" and skips unrelated nodes like "ov", "grid", "audit".
	subRep, err := ExecuteGraph(context.Background(), spec, env, ExecuteOptions{TargetNodeID: "trim"})
	if err != nil {
		t.Fatalf("ExecuteGraph target=trim: %v", err)
	}
	wantSub := []string{"src", "key", "trim"}
	if !slices.Equal(subRep.TopologicalOrder, wantSub) {
		t.Fatalf("subgraph order = %v, want %v", subRep.TopologicalOrder, wantSub)
	}
	if len(subRep.Outputs) != 1 || subRep.Outputs[0].NodeID != "trim" {
		t.Fatalf("expected single trim output, got %+v", subRep.Outputs)
	}
	trimImg, err := png.Decode(bytes.NewReader(subRep.Outputs[0].Data))
	if err != nil {
		t.Fatal(err)
	}
	// 6x6 red/blue box + 1px padding on all sides = 8x8.
	if trimImg.Bounds().Dx() != 8 || trimImg.Bounds().Dy() != 8 {
		t.Fatalf("expected trimmed 8x8 image, got %v", trimImg.Bounds())
	}
}
