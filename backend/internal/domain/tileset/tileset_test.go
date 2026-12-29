// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package tileset

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBlob47AndWang16AuditAndExport(t *testing.T) {
	if masks := Blob47Bitmasks(); len(masks) != 47 {
		t.Fatalf("expected exactly 47 canonical blob bitmasks, got %d", len(masks))
	}
	if masks := Wang16Bitmasks(); len(masks) != 16 {
		t.Fatalf("expected 16 Wang bitmasks, got %d", len(masks))
	}

	spec := SampleTilesetSpec("meadow-tiles", "Meadow Terrain")
	report := AuditTileset(spec)
	if !report.Passed || report.FailCount != 0 || report.PresentSlots != 47 || !report.AtlasIsPOT {
		t.Fatalf("sample tileset should pass all gates: %+v", report)
	}

	// Remove one tile and make atlas non-POT to trigger TIL001 and TIL002.
	spec.Tiles[0].Present = false
	spec.AtlasWidth = 300
	spec.ExtrudePx = 0
	spec.SpacingPx = 0
	bad := AuditTileset(spec)
	if bad.Passed || bad.FailCount < 3 || len(bad.MissingBitmasks) != 1 {
		t.Fatalf("expected TIL001/TIL002/TIL003 failures, got %+v", bad)
	}

	arts, err := CompileExports(SampleTilesetSpec("meadow-tiles", "Meadow Terrain"), []string{TargetGodot, TargetUnity})
	if err != nil {
		t.Fatalf("CompileExports: %v", err)
	}
	if len(arts) != 2 {
		t.Fatalf("expected 2 tileset artifacts, got %d", len(arts))
	}
	if !strings.Contains(string(arts[0].Data), `type="TileSet"`) {
		t.Fatalf("unexpected godot TileSet output: %s", string(arts[0].Data))
	}
	if !strings.Contains(string(arts[1].Data), `"GForge.UnityRuleTile"`) {
		t.Fatalf("unexpected unity RuleTile output: %s", string(arts[1].Data))
	}
}

func TestWang16BitmaskUnityDontCareAndTresEscaping(t *testing.T) {
	// 1. Wang16 dedicated 4-bit N/E/S/W mapping + terrain_set_0/mode = 2 (MATCH_SIDES) + string escaping.
	wangSpec := TilesetSpec{
		SchemaVersion: 1,
		ID:            "wang-road",
		Name:          "Road \"Alpha\"\nLine2",
		AutotileMode:  ModeWang16,
		TileWidth:     16,
		TileHeight:    16,
		AtlasWidth:    128,
		AtlasHeight:   128,
		ExtrudePx:     1,
		Tiles: []TileSlot{
			{Bitmask: WangBitE | WangBitW, Col: 1, Row: 0, Present: true, Label: "EW"},
		},
	}
	wangArts, err := CompileExports(wangSpec, []string{TargetGodot, TargetUnity})
	if err != nil {
		t.Fatalf("CompileExports wang16: %v", err)
	}
	tres := string(wangArts[0].Data)
	if !strings.Contains(tres, "terrain_set_0/mode = 2\n") {
		t.Fatalf("expected wang16 Godot terrain_set_0/mode = 2, got:\n%s", tres)
	}
	if !strings.Contains(tres, "1:0/0/terrains_peering_bit/right_side = 0") ||
		!strings.Contains(tres, "1:0/0/terrains_peering_bit/left_side = 0") {
		t.Fatalf("expected wang16 E|W peering bits right_side & left_side, got:\n%s", tres)
	}
	if strings.Contains(tres, "top_right_corner") || strings.Contains(tres, "bottom_right_corner") {
		t.Fatalf("wang16 must not map E/W bits onto blob47 corners:\n%s", tres)
	}
	if !strings.Contains(tres, `terrain_set_0/terrain_0/name = "Road \"Alpha\"\nLine2"`) {
		t.Fatalf("expected escaped terrain name in .tres, got:\n%s", tres)
	}

	// 2. Unity blob47 inactive diagonals must be DontCare (0), not NotThis (2).
	blobSpec := SampleTilesetSpec("blob-test", "Blob")
	blobSpec.Tiles = []TileSlot{
		// Only N active -> all 4 diagonals (NE, SE, SW, NW) have an inactive adjacent cardinal and must be 0 (DontCare).
		{Bitmask: BitN, Col: 0, Row: 0, Present: true},
		// N + E active without NE -> NE must be 2 (NotThis), while SE/SW/NW must be 0 (DontCare).
		{Bitmask: BitN | BitE, Col: 1, Row: 0, Present: true},
	}
	blobArts, err := CompileExports(blobSpec, []string{TargetUnity})
	if err != nil {
		t.Fatalf("CompileExports blob47 unity: %v", err)
	}
	var doc struct {
		TilingRules []struct {
			Bitmask   int    `json:"bitmask"`
			Neighbors [8]int `json:"neighbors"`
		} `json:"tilingRules"`
	}
	if err := json.Unmarshal(blobArts[0].Data, &doc); err != nil {
		t.Fatalf("unmarshal unity ruletile: %v", err)
	}
	// BitN -> [N=1, NE=0, E=2, SE=0, S=2, SW=0, W=2, NW=0]
	wantN := [8]int{1, 0, 2, 0, 2, 0, 2, 0}
	if doc.TilingRules[0].Neighbors != wantN {
		t.Fatalf("blob47 BitN neighbors = %v, want %v", doc.TilingRules[0].Neighbors, wantN)
	}
	// BitN|BitE -> [N=1, NE=2, E=1, SE=0, S=2, SW=0, W=2, NW=0]
	wantNE := [8]int{1, 2, 1, 0, 2, 0, 2, 0}
	if doc.TilingRules[1].Neighbors != wantNE {
		t.Fatalf("blob47 BitN|BitE neighbors = %v, want %v", doc.TilingRules[1].Neighbors, wantNE)
	}
}
