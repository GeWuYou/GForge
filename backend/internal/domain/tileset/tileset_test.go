// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package tileset

import (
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
