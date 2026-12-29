// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

func TestWave2SpriteExportsBoxesUnityIDsTrimPivotAndBoxRemap(t *testing.T) {
	// 1. ExportSprite respects ExcludedFrames, exports hitboxes/hurtboxes/colliders, and preserves existing Unity GUID + spriteID.
	meta := SheetMeta{
		Cols:           2,
		Rows:           2,
		CellWidth:      16,
		CellHeight:     16,
		BottomPadRatio: 0.1,
		AnchorXRatio:   0.5,
		AnchorMode:     AnchorModeFoot,
		Animations:     map[string]int{"idle": 0, "walk": 1},
		FPS:            10,
		ExcludedFrames: []string{"0:1"},
		Hitboxes:       []BoxRegion{{Name: "slash", Kind: "hitbox", X: 2, Y: 3, W: 8, H: 6, Frame: "1:1"}},
		Hurtboxes:      []BoxRegion{{Name: "body", Kind: "hurtbox", X: 4, Y: 4, W: 8, H: 10, Frame: "0:1"}},
		Colliders:      []BoxRegion{{Name: "feet", Kind: "collider", X: 3, Y: 12, W: 10, H: 4}},
	}
	existingMeta := []byte("fileFormatVersion: 2\nguid: 0123456789abcdef0123456789abcdef\n")
	arts, err := CompileExports("knight", nil, meta, []string{"all"}, ExportOptions{
		ExistingUnityMeta: existingMeta,
	})
	if err != nil {
		t.Fatalf("CompileExports: %v", err)
	}
	var gotGodot, gotUnity, gotTP string
	hasGodotBoxes, hasUnityBoxes := false, false
	for _, a := range arts {
		switch {
		case strings.HasSuffix(a.RelPath, "_frames.tres"):
			gotGodot = string(a.Data)
		case strings.HasSuffix(a.RelPath, ".meta"):
			gotUnity = string(a.Data)
		case strings.HasSuffix(a.RelPath, ".atlas.json"):
			gotTP = string(a.Data)
		case strings.HasSuffix(a.RelPath, "_boxes.json"):
			hasGodotBoxes = true
		case strings.HasSuffix(a.RelPath, ".boxes.json"):
			hasUnityBoxes = true
		}
	}
	if strings.Contains(gotGodot, "AtlasTexture_idle_1") || strings.Contains(gotUnity, "knight_idle_01") || strings.Contains(gotTP, "idle_01.png") {
		t.Fatal("excluded frame 0:1 should not appear in Godot, Unity, or TexturePacker exports")
	}
	if !strings.Contains(gotUnity, "guid: 0123456789abcdef0123456789abcdef") ||
		!strings.Contains(gotUnity, "internalIDToNameTable:") ||
		!strings.Contains(gotUnity, "spriteID:") {
		t.Fatalf("Unity .meta missing preserved GUID, internalIDToNameTable, or spriteID:\n%s", gotUnity)
	}
	if !hasGodotBoxes || !hasUnityBoxes || !strings.Contains(gotTP, `"hitboxes"`) {
		t.Fatalf("expected hitboxes/hurtboxes/colliders in Godot/Unity/TexturePacker exports")
	}

	// 2. ApplyFrameAdjustments remaps kept box Frame/offsets and prunes excluded-frame boxes.
	sheet := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	_, adjMeta, err := ApplyFrameAdjustments(sheet, meta, map[string][2]int{"1:1": {3, -2}}, []string{"0:1", "1:0"}, 0)
	if err != nil {
		t.Fatalf("ApplyFrameAdjustments: %v", err)
	}
	if len(adjMeta.Hurtboxes) != 0 {
		t.Fatalf("expected hurtbox on excluded frame 0:1 to be pruned, got %+v", adjMeta.Hurtboxes)
	}
	if len(adjMeta.Hitboxes) != 1 || adjMeta.Hitboxes[0].Frame != "1:0" || adjMeta.Hitboxes[0].X != 5 || adjMeta.Hitboxes[0].Y != 1 {
		t.Fatalf("expected hitbox on 1:1 to remap to 1:0 with offset (3,-2), got %+v", adjMeta.Hitboxes)
	}
	if len(adjMeta.Colliders) != 1 || adjMeta.Colliders[0].Frame != "" {
		t.Fatalf("expected sheet-wide collider preserved, got %+v", adjMeta.Colliders)
	}

	// 3. Packed atlas computes trim-compensated Unity pivot instead of fixed 0.5, 0.5.
	frameImg := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 8; y < 16; y++ {
		for x := 0; x < 8; x++ {
			frameImg.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
		}
	}
	packed, err := PackAtlasMaxRects("hero-pack", []PackInputFrame{
		{Name: "hero_idle_00", Anim: "idle", FPS: 12, PivotX: 0.5, PivotY: 0.5, HasPivot: true, Img: frameImg},
	}, DefaultPackAtlasOptions())
	if err != nil {
		t.Fatalf("PackAtlasMaxRects: %v", err)
	}
	pArts, err := CompilePackedAtlasExports(packed, []string{"godot", "unity"}, "")
	if err != nil {
		t.Fatalf("CompilePackedAtlasExports: %v", err)
	}
	for _, a := range pArts {
		if strings.HasSuffix(a.RelPath, ".meta") {
			if strings.Contains(string(a.Data), "pivot: {x: 0.5000, y: 0.5000}") {
				t.Fatalf("expected trim-compensated Unity pivot != {0.5,0.5}, got:\n%s", string(a.Data))
			}
		}
		if strings.HasSuffix(a.RelPath, ".tres") {
			if !strings.Contains(string(a.Data), `"name": &"idle"`) || !strings.Contains(string(a.Data), `"speed": 12.00`) {
				t.Fatalf("expected animation group & FPS preserved in packed Godot .tres, got:\n%s", string(a.Data))
			}
		}
	}
}
