// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package tileset

import (
	"image"
	"image/color"
	"testing"
)

func fillRect(img *image.NRGBA, x, y, w, h int, c color.NRGBA) {
	for dy := range h {
		for dx := range w {
			img.SetNRGBA(x+dx, y+dy, c)
		}
	}
}

func TestAuditTilesetWithImageNilFallback(t *testing.T) {
	spec := SampleTilesetSpec("meadow", "Meadow")
	a := AuditTileset(spec)
	b := AuditTilesetWithImage(spec, nil)
	if a.Passed != b.Passed || a.PassCount != b.PassCount || a.FailCount != b.FailCount {
		t.Fatalf("nil image fallback mismatch: %+v vs %+v", a, b)
	}
}

func TestAuditTilesetWithImageCleanAndSeamDefect(t *testing.T) {
	spec := TilesetSpec{
		SchemaVersion: 1,
		ID:            "wang-seam",
		Name:          "Wang Seam Test",
		AutotileMode:  ModeWang16,
		TileWidth:     16,
		TileHeight:    16,
		AtlasWidth:    128,
		AtlasHeight:   128,
		MarginPx:      2,
		SpacingPx:     2,
		ExtrudePx:     1,
		Tiles:         make([]TileSlot, 0, 16),
	}
	img := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	grass := color.NRGBA{R: 76, G: 148, B: 68, A: 255}

	for i, mask := range Wang16Bitmasks() {
		col := i % 4
		row := i / 4
		spec.Tiles = append(spec.Tiles, TileSlot{Bitmask: mask, Col: col, Row: row, Present: true})
		cx := spec.MarginPx + col*(spec.TileWidth+spec.SpacingPx)
		cy := spec.MarginPx + row*(spec.TileHeight+spec.SpacingPx)
		// Fill tile plus 1px clean extrusion ring.
		fillRect(img, cx-1, cy-1, spec.TileWidth+2, spec.TileHeight+2, grass)
	}

	cleanRep := AuditTilesetWithImage(spec, img)
	if !cleanRep.Passed || cleanRep.MaxSeamDeltaE > 0.1 || cleanRep.MaxEdgeBleedPx > 0.01 {
		t.Fatalf("expected clean tileset image to pass TIL003, got %+v", cleanRep)
	}

	// Introduce severe seam discontinuity on east edge of WangBitE tile (mask=2 -> idx=2, col=2, row=0).
	cx := spec.MarginPx + 2*(spec.TileWidth+spec.SpacingPx)
	cy := spec.MarginPx
	brightRed := color.NRGBA{R: 240, G: 25, B: 25, A: 255}
	for dy := range spec.TileHeight {
		img.SetNRGBA(cx+spec.TileWidth-1, cy+dy, brightRed)
		img.SetNRGBA(cx+spec.TileWidth, cy+dy, brightRed) // keep extrusion matching so only seam fails
	}

	seamRep := AuditTilesetWithImage(spec, img)
	if seamRep.Passed || seamRep.MaxSeamDeltaE <= 20.0 {
		t.Fatalf("expected high measured seam DeltaE failing TIL003, got passed=%v deltaE=%.2f", seamRep.Passed, seamRep.MaxSeamDeltaE)
	}
}

func TestAuditTilesetWithImageDetectsExtrusionAndGutterBleed(t *testing.T) {
	// 1. ExtrudePx > 0 with missing (transparent) extrusion strip triggers edge bleed > 0.5.
	spec := TilesetSpec{
		SchemaVersion: 1,
		ID:            "bleed-extrude",
		Name:          "Extrude Bleed",
		AutotileMode:  ModeWang16,
		TileWidth:     16,
		TileHeight:    16,
		AtlasWidth:    128,
		AtlasHeight:   128,
		MarginPx:      2,
		SpacingPx:     2,
		ExtrudePx:     1,
		Tiles:         make([]TileSlot, 0, 16),
	}
	img := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	stone := color.NRGBA{R: 120, G: 124, B: 132, A: 255}
	for i, mask := range Wang16Bitmasks() {
		col := i % 4
		row := i / 4
		spec.Tiles = append(spec.Tiles, TileSlot{Bitmask: mask, Col: col, Row: row, Present: true})
		cx := spec.MarginPx + col*(spec.TileWidth+spec.SpacingPx)
		cy := spec.MarginPx + row*(spec.TileHeight+spec.SpacingPx)
		// Deliberately omit 1px extrusion so adjacent border strip is transparent (A=0).
		fillRect(img, cx, cy, spec.TileWidth, spec.TileHeight, stone)
	}
	rep := AuditTilesetWithImage(spec, img)
	if rep.Passed || rep.MaxEdgeBleedPx < 0.99 {
		t.Fatalf("expected missing extrusion to fail TIL003 with maxEdgeBleedPx~1.0, got passed=%v bleed=%.2f", rep.Passed, rep.MaxEdgeBleedPx)
	}

	// 2. ExtrudePx == 0 with SpacingPx == 2: clean transparent gutter passes, magenta bleed fails.
	spec.ExtrudePx = 0
	cleanGutter := AuditTilesetWithImage(spec, img)
	if !cleanGutter.Passed || cleanGutter.MaxEdgeBleedPx > 0.01 {
		t.Fatalf("expected clean transparent gutter to pass, got %+v", cleanGutter)
	}

	// Contaminate 1px gutter next to tile (0,0) with semi-transparent magenta fringe.
	cx0 := spec.MarginPx
	cy0 := spec.MarginPx
	for dx := range spec.TileWidth {
		img.SetNRGBA(cx0+dx, cy0-1, color.NRGBA{R: 255, G: 0, B: 255, A: 140})
	}
	fringeRep := AuditTilesetWithImage(spec, img)
	if fringeRep.Passed || fringeRep.MaxEdgeBleedPx < 0.99 {
		t.Fatalf("expected semi-transparent gutter fringe to fail TIL003, got passed=%v bleed=%.2f", fringeRep.Passed, fringeRep.MaxEdgeBleedPx)
	}
}

func TestWave2TilesetBlob47DiagonalCompatibilityAndBounds(t *testing.T) {
	// 1. Blob47 diagonal corner mismatch must NOT compare impossible neighbor placements.
	if tilesCompatibleAcrossSeam(BitN|BitE|BitS, BitN|BitW|BitS|BitNW, ModeBlob47, true) {
		t.Fatal("expected BitNE=0 vs BitNW=1 E-W pair to be incompatible in Blob47")
	}
	if !tilesCompatibleAcrossSeam(BitN|BitE|BitNE|BitS, BitN|BitW|BitNW|BitS, ModeBlob47, true) {
		t.Fatal("expected BitNE=1 vs BitNW=1 E-W pair to be compatible in Blob47")
	}

	// 2. Out-of-bounds present tile fails TIL002, and !Present tile metrics are ignored.
	spec := SampleTilesetSpec("bounds-check", "Bounds Check")
	spec.Tiles = append(spec.Tiles, TileSlot{
		Bitmask: 255, Col: 50, Row: 50, Present: false, EdgeBleedPx: 99.0, SeamDeltaE: 99.0,
	})
	rep := AuditTileset(spec)
	if !rep.Passed || rep.MaxEdgeBleedPx > 0.1 {
		t.Fatalf("expected !Present tile metrics/coords to be ignored, got %+v", rep)
	}

	spec.Tiles[0].Col = 30 // overflows 256px atlas width
	oobRep := AuditTileset(spec)
	if oobRep.Passed {
		t.Fatalf("expected out-of-bounds present tile to fail TIL002, got %+v", oobRep)
	}

	// 3. ExtrudePx > 0 with insufficient SpacingPx (< 2*ExtrudePx) fails TIL002 & TIL003.
	spec2 := SampleTilesetSpec("bad-extrude", "Bad Extrude")
	spec2.ExtrudePx = 2
	spec2.SpacingPx = 2 // need >= 4
	extRep := AuditTileset(spec2)
	if extRep.Passed {
		t.Fatalf("expected SpacingPx < 2*ExtrudePx to fail audit, got %+v", extRep)
	}
}
