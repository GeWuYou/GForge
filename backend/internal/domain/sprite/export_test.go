// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCompileSpriteExports(t *testing.T) {
	meta := SheetMeta{
		Cols:           4,
		Rows:           2,
		CellWidth:      32,
		CellHeight:     32,
		AnchorXRatio:   0.5,
		BottomPadRatio: 0.125,
		AnchorMode:     AnchorModeFoot,
		Animations:     map[string]int{"idle": 0, "walk": 1},
		FPS:            10,
	}
	arts, err := CompileExports("hero", []byte("png-stub"), meta, []string{TargetGodot, TargetUnity, TargetTexturePacker}, ExportOptions{
		GodotResPrefix: "res://assets/sprites",
	})
	if err != nil {
		t.Fatalf("CompileExports: %v", err)
	}
	if len(arts) != 4 { // sheet + godot + unity + texturepacker
		t.Fatalf("expected 4 artifacts, got %d", len(arts))
	}
	var sawGodot, sawUnity, sawTP bool
	for _, a := range arts {
		switch a.Target {
		case TargetGodot:
			sawGodot = true
			if !strings.Contains(string(a.Data), `type="SpriteFrames"`) || !strings.Contains(string(a.Data), `AtlasTexture_walk_3`) {
				t.Fatalf("unexpected godot SpriteFrames: %s", string(a.Data))
			}
		case TargetUnity:
			sawUnity = true
			if !strings.Contains(string(a.Data), "TextureImporter:") ||
				!strings.Contains(string(a.Data), "  textureType: 8\n") ||
				!strings.Contains(string(a.Data), "hero_idle_00") {
				t.Fatalf("unexpected unity meta: %s", string(a.Data))
			}
		case TargetTexturePacker:
			sawTP = true
			var parsed map[string]any
			if err := json.Unmarshal(a.Data, &parsed); err != nil {
				t.Fatalf("invalid texturepacker json: %v", err)
			}
		}
	}
	if !sawGodot || !sawUnity || !sawTP {
		t.Fatalf("missing targets: godot=%v unity=%v tp=%v", sawGodot, sawUnity, sawTP)
	}

	// Verify Unity .meta GUID is derived from workspace-relative path (distinct paths -> distinct GUIDs).
	artsA, err := CompileExports("hero", nil, meta, []string{TargetUnity}, ExportOptions{
		WorkspaceRelPath: "exports/sprites/a/hero.png",
	})
	if err != nil {
		t.Fatalf("CompileExports A: %v", err)
	}
	artsB, err := CompileExports("hero", nil, meta, []string{TargetUnity}, ExportOptions{
		WorkspaceRelPath: "exports/sprites/b/hero.png",
	})
	if err != nil {
		t.Fatalf("CompileExports B: %v", err)
	}
	if string(artsA[0].Data) == string(artsB[0].Data) {
		t.Fatalf("expected distinct Unity GUIDs for different workspace-relative paths")
	}
}
