// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package tileset

import "fmt"

// SampleTilesetSpec builds a complete 47-tile blob autotile starter tileset passing TIL001-TIL004.
func SampleTilesetSpec(id, name string) TilesetSpec {
	if id == "" {
		id = "starter-terrain-blob47"
	}
	if name == "" {
		name = "Starter Meadow Terrain (47-Tile Blob)"
	}
	masks := Blob47Bitmasks()
	const cols = 8
	tiles := make([]TileSlot, 0, len(masks))
	for i, mask := range masks {
		tiles = append(tiles, TileSlot{
			Bitmask:     mask,
			Col:         i % cols,
			Row:         i / cols,
			Label:       fmt.Sprintf("blob_%03d", mask),
			Present:     true,
			EdgeBleedPx: 0.0,
			SeamDeltaE:  1.2,
		})
	}
	return TilesetSpec{
		SchemaVersion:  1,
		ID:             id,
		Name:           name,
		AutotileMode:   ModeBlob47,
		TileWidth:      16,
		TileHeight:     16,
		AtlasWidth:     256,
		AtlasHeight:    128,
		MarginPx:       2,
		SpacingPx:      2,
		ExtrudePx:      1,
		TexturePath:    id + ".png",
		GodotResPrefix: "res://assets/tilesets",
		Tiles:          tiles,
	}
}
