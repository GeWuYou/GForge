// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package tileset

import (
	"image"
	"image/color"
	"math"
)

const (
	bleedColorDeltaEThresh = 6.0
	bleedAlphaDiffThresh   = 16
)

type placedTileCell struct {
	slot TileSlot
	x    int
	y    int
	w    int
	h    int
}

type labColor struct {
	l, a, b float64
}

// AuditTilesetWithImage runs TIL001-TIL004 deterministic QA checks on spec and, when img is non-nil,
// performs real pixel-level CIELAB DeltaE seam discontinuity measurement across shared autotile edges
// and 1px border/spacing extrusion-bleed detection, feeding max measured values into TIL003.
func AuditTilesetWithImage(spec TilesetSpec, img image.Image) AuditReport {
	if img == nil {
		return AuditTileset(spec)
	}
	mode := normalizeMode(spec.AutotileMode)
	required := RequiredBitmasks(mode)
	stats := scanTilesetSlots(spec, required)

	measuredSeam, measuredBleed := measureImageSeamsAndBleed(spec, mode, img)
	stats.maxSeam = roundTo2(math.Max(stats.maxSeam, measuredSeam))
	stats.maxBleed = roundTo2(math.Max(stats.maxBleed, measuredBleed))

	findings, atlasPOT := evaluateTilesetGates(spec, mode, required, stats)
	passCount, failCount := 0, 0
	for _, f := range findings {
		if f.Passed {
			passCount++
		} else {
			failCount++
		}
	}
	return AuditReport{
		TilesetID:       spec.ID,
		AutotileMode:    mode,
		Passed:          failCount == 0,
		ExpectedSlots:   len(required),
		PresentSlots:    stats.presentRequired,
		CoveragePct:     stats.coverage,
		MissingBitmasks: stats.missing,
		AtlasIsPOT:      atlasPOT,
		MaxEdgeBleedPx:  stats.maxBleed,
		MaxSeamDeltaE:   stats.maxSeam,
		PassCount:       passCount,
		FailCount:       failCount,
		Findings:        findings,
	}
}

func measureImageSeamsAndBleed(spec TilesetSpec, mode string, img image.Image) (float64, float64) {
	if spec.TileWidth <= 0 || spec.TileHeight <= 0 || img.Bounds().Empty() {
		return 0, 0
	}
	cells := collectPlacedCells(spec, img)
	if len(cells) == 0 {
		return 0, 0
	}
	maxSeam := measureAutotileSeams(cells, mode, img)
	maxBleed := measureExtrusionAndGutterBleed(cells, spec, img)
	return maxSeam, maxBleed
}

func collectPlacedCells(spec TilesetSpec, img image.Image) []placedTileCell {
	b := img.Bounds()
	stepX := spec.TileWidth + spec.SpacingPx
	stepY := spec.TileHeight + spec.SpacingPx
	cells := make([]placedTileCell, 0, len(spec.Tiles))
	for _, slot := range spec.Tiles {
		if !slot.Present || slot.Col < 0 || slot.Row < 0 {
			continue
		}
		x := b.Min.X + spec.MarginPx + slot.Col*stepX
		y := b.Min.Y + spec.MarginPx + slot.Row*stepY
		if x < b.Min.X || y < b.Min.Y || x+spec.TileWidth > b.Max.X || y+spec.TileHeight > b.Max.Y {
			continue
		}
		cells = append(cells, placedTileCell{
			slot: slot,
			x:    x,
			y:    y,
			w:    spec.TileWidth,
			h:    spec.TileHeight,
		})
	}
	return cells
}

func measureAutotileSeams(cells []placedTileCell, mode string, img image.Image) float64 {
	bitN, bitE, bitS, bitW := BitN, BitE, BitS, BitW
	if mode == ModeWang16 {
		bitN, bitE, bitS, bitW = WangBitN, WangBitE, WangBitS, WangBitW
	}

	var hasEast, hasWest, hasSouth, hasNorth []placedTileCell
	for _, c := range cells {
		if c.slot.Bitmask&bitE != 0 {
			hasEast = append(hasEast, c)
		}
		if c.slot.Bitmask&bitW != 0 {
			hasWest = append(hasWest, c)
		}
		if c.slot.Bitmask&bitS != 0 {
			hasSouth = append(hasSouth, c)
		}
		if c.slot.Bitmask&bitN != 0 {
			hasNorth = append(hasNorth, c)
		}
	}

	maxHoriz := measureDirectionalSeam(hasEast, hasWest, mode, true, img)
	maxVert := measureDirectionalSeam(hasSouth, hasNorth, mode, false, img)
	return math.Max(maxHoriz, maxVert)
}

func tilesCompatibleAcrossSeam(aMask, bMask int, mode string, horizontal bool) bool {
	if mode == ModeWang16 {
		if horizontal {
			return (aMask&WangBitN != 0) == (bMask&WangBitN != 0) &&
				(aMask&WangBitS != 0) == (bMask&WangBitS != 0)
		}
		return (aMask&WangBitW != 0) == (bMask&WangBitW != 0) &&
			(aMask&WangBitE != 0) == (bMask&WangBitE != 0)
	}
	if horizontal {
		// E-W seam: cardinal N/S AND diagonal corner bits NE<->NW, SE<->SW must agree.
		return (aMask&BitN != 0) == (bMask&BitN != 0) &&
			(aMask&BitS != 0) == (bMask&BitS != 0) &&
			(aMask&BitNE != 0) == (bMask&BitNW != 0) &&
			(aMask&BitSE != 0) == (bMask&BitSW != 0)
	}
	// S-N seam: cardinal W/E AND diagonal corner bits SW<->NW, SE<->NE must agree.
	return (aMask&BitW != 0) == (bMask&BitW != 0) &&
		(aMask&BitE != 0) == (bMask&BitE != 0) &&
		(aMask&BitSW != 0) == (bMask&BitNW != 0) &&
		(aMask&BitSE != 0) == (bMask&BitNE != 0)
}

func measureDirectionalSeam(first, second []placedTileCell, mode string, horizontal bool, img image.Image) float64 {
	if len(first) == 0 || len(second) == 0 {
		return 0
	}
	maxCompat := 0.0
	compatFound := false
	maxAny := 0.0

	for _, a := range first {
		for _, b := range second {
			compat := tilesCompatibleAcrossSeam(a.slot.Bitmask, b.slot.Bitmask, mode, horizontal)
			if mode == ModeBlob47 && !compat {
				continue
			}
			var de float64
			if horizontal {
				de = compareVerticalEdge(a, b, img)
			} else {
				de = compareHorizontalEdge(a, b, img)
			}
			if de > maxAny {
				maxAny = de
			}
			if compat {
				compatFound = true
				if de > maxCompat {
					maxCompat = de
				}
			}
		}
	}
	if compatFound {
		return maxCompat
	}
	return maxAny
}

func compareVerticalEdge(left, right placedTileCell, img image.Image) float64 {
	h := min(left.h, right.h)
	if h <= 0 {
		return 0
	}
	var sum float64
	for dy := range h {
		c1 := pixelNRGBA(img, left.x+left.w-1, left.y+dy)
		c2 := pixelNRGBA(img, right.x, right.y+dy)
		sum += pixelSeamDeltaE(c1, c2)
	}
	return sum / float64(h)
}

func compareHorizontalEdge(top, bottom placedTileCell, img image.Image) float64 {
	w := min(top.w, bottom.w)
	if w <= 0 {
		return 0
	}
	var sum float64
	for dx := range w {
		c1 := pixelNRGBA(img, top.x+dx, top.y+top.h-1)
		c2 := pixelNRGBA(img, bottom.x+dx, bottom.y)
		sum += pixelSeamDeltaE(c1, c2)
	}
	return sum / float64(w)
}

func measureExtrusionAndGutterBleed(cells []placedTileCell, spec TilesetSpec, img image.Image) float64 {
	b := img.Bounds()
	maxBleed := 0.0
	// Avoid comparing adjacent tile pixels when ExtrudePx is declared without room in SpacingPx/MarginPx.
	hasOuterMargin := spec.MarginPx >= max(1, spec.ExtrudePx)
	hasInnerSpace := spec.SpacingPx >= max(1, 2*spec.ExtrudePx)
	for _, c := range cells {
		topHasStrip := (c.slot.Row == 0 && hasOuterMargin) || (c.slot.Row > 0 && hasInnerSpace)
		bottomHasStrip := hasInnerSpace || hasOuterMargin
		leftHasStrip := (c.slot.Col == 0 && hasOuterMargin) || (c.slot.Col > 0 && hasInnerSpace)
		rightHasStrip := hasInnerSpace || hasOuterMargin

		if topHasStrip && c.y-1 >= b.Min.Y {
			maxBleed = math.Max(maxBleed, measureHorizontalStripBleed(c.x, c.y, c.y-1, c.w, spec.ExtrudePx > 0, img))
		}
		if bottomHasStrip && c.y+c.h < b.Max.Y {
			maxBleed = math.Max(maxBleed, measureHorizontalStripBleed(c.x, c.y+c.h-1, c.y+c.h, c.w, spec.ExtrudePx > 0, img))
		}
		if leftHasStrip && c.x-1 >= b.Min.X {
			maxBleed = math.Max(maxBleed, measureVerticalStripBleed(c.y, c.x, c.x-1, c.h, spec.ExtrudePx > 0, img))
		}
		if rightHasStrip && c.x+c.w < b.Max.X {
			maxBleed = math.Max(maxBleed, measureVerticalStripBleed(c.y, c.x+c.w-1, c.x+c.w, c.h, spec.ExtrudePx > 0, img))
		}
	}
	return maxBleed
}

func measureHorizontalStripBleed(startX, edgeY, stripY, length int, expectExtrude bool, img image.Image) float64 {
	if length <= 0 {
		return 0
	}
	bad := 0
	for dx := range length {
		edgePx := pixelNRGBA(img, startX+dx, edgeY)
		stripPx := pixelNRGBA(img, startX+dx, stripY)
		if isBleedPixel(edgePx, stripPx, expectExtrude) {
			bad++
		}
	}
	return float64(bad) / float64(length)
}

func measureVerticalStripBleed(startY, edgeX, stripX, length int, expectExtrude bool, img image.Image) float64 {
	if length <= 0 {
		return 0
	}
	bad := 0
	for dy := range length {
		edgePx := pixelNRGBA(img, edgeX, startY+dy)
		stripPx := pixelNRGBA(img, stripX, startY+dy)
		if isBleedPixel(edgePx, stripPx, expectExtrude) {
			bad++
		}
	}
	return float64(bad) / float64(length)
}

func isBleedPixel(edgePx, stripPx color.NRGBA, expectExtrude bool) bool {
	if expectExtrude {
		if absInt(int(stripPx.A)-int(edgePx.A)) > bleedAlphaDiffThresh {
			return true
		}
		if edgePx.A == 0 && stripPx.A == 0 {
			return false
		}
		return cielabDeltaE(edgePx, stripPx) > bleedColorDeltaEThresh
	}
	// Spacing gutter without extrusion: transparent gutter is clean; semi-transparent fringe
	// or color contamination that does not match the adjacent tile edge counts as bleed.
	if stripPx.A == 0 {
		return false
	}
	if stripPx.A < 255 {
		return true
	}
	if edgePx.A == 0 {
		return true
	}
	return cielabDeltaE(edgePx, stripPx) > bleedColorDeltaEThresh
}

func pixelNRGBA(img image.Image, x, y int) color.NRGBA {
	if nrgba, ok := img.(*image.NRGBA); ok {
		return nrgba.NRGBAAt(x, y)
	}
	return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
}

func pixelSeamDeltaE(c1, c2 color.NRGBA) float64 {
	if c1.A == 0 && c2.A == 0 {
		return 0
	}
	colorDE := cielabDeltaE(c1, c2)
	alphaPenalty := math.Abs(float64(c1.A)-float64(c2.A)) / 255.0 * 100.0
	return math.Hypot(colorDE, alphaPenalty)
}

func cielabDeltaE(c1, c2 color.NRGBA) float64 {
	l1 := srgbToLab(c1.R, c1.G, c1.B)
	l2 := srgbToLab(c2.R, c2.G, c2.B)
	dl := l1.l - l2.l
	da := l1.a - l2.a
	db := l1.b - l2.b
	return math.Sqrt(dl*dl + da*da + db*db)
}

func srgbToLab(r, g, b uint8) labColor {
	rl := srgbChannelToLinear(float64(r) / 255.0)
	gl := srgbChannelToLinear(float64(g) / 255.0)
	bl := srgbChannelToLinear(float64(b) / 255.0)

	// sRGB to CIE XYZ (D65 reference white: Xn=0.95047, Yn=1.0, Zn=1.08883).
	x := (0.4124564*rl + 0.3575761*gl + 0.1804375*bl) / 0.95047
	y := 0.2126729*rl + 0.7151522*gl + 0.0721750*bl
	z := (0.0193339*rl + 0.1191920*gl + 0.9503041*bl) / 1.08883

	fx := labF(x)
	fy := labF(y)
	fz := labF(z)
	return labColor{
		l: 116.0*fy - 16.0,
		a: 500.0 * (fx - fy),
		b: 200.0 * (fy - fz),
	}
}

func srgbChannelToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func labF(t float64) float64 {
	const epsilon = 216.0 / 24389.0
	const kappa = 24389.0 / 27.0
	if t > epsilon {
		return math.Cbrt(t)
	}
	return (kappa*t + 16.0) / 116.0
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func roundTo2(v float64) float64 {
	return math.Round(v*100.0) / 100.0
}
