// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"fmt"
	"image"
	"math"
	"sort"
)

type anchoredFrame struct {
	img     *image.NRGBA
	anchorX float64
}

// AnchorXOfFrame computes the horizontal alignment pivot: torso/pelvis center-of-mass for
// upright grounded rows, or horizontal center otherwise.
func AnchorXOfFrame(frame *image.NRGBA, rowIdx, rows int, anchorMode string) float64 {
	if frame == nil {
		return 0
	}
	w, h := frame.Bounds().Dx(), frame.Bounds().Dy()
	if anchorMode == AnchorModeCenter || rowIdx >= max(1, rows-1) || h < 8 {
		return float64(w) * 0.5
	}
	yStart := int(float64(h) * 0.18)
	yEnd := max(yStart+1, int(float64(h)*0.62))
	if cx, ok := meanOpaqueX(frame, yStart, yEnd); ok {
		return cx
	}
	if cx, ok := meanOpaqueX(frame, 0, h); ok {
		return cx
	}
	return float64(w) * 0.5
}

func meanOpaqueX(frame *image.NRGBA, yStart, yEnd int) (float64, bool) {
	b := frame.Bounds()
	w, h := b.Dx(), b.Dy()
	yStart = max(0, min(h, yStart))
	yEnd = max(0, min(h, yEnd))
	totalX, count := 0, 0
	for y := yStart; y < yEnd; y++ {
		row := frame.PixOffset(b.Min.X, b.Min.Y+y)
		for x := 0; x < w; x++ {
			if frame.Pix[row+x*4+3] > 28 {
				totalX += x
				count++
			}
		}
	}
	if count == 0 {
		return 0, false
	}
	return float64(totalX) / float64(count), true
}

// EstimateCoreBodyHeight estimates upright torso-to-foot height ignoring thin weapon/effect spikes.
func EstimateCoreBodyHeight(frame *image.NRGBA) int {
	if frame == nil {
		return 1
	}
	b := frame.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return 1
	}
	rowWidths, maxW := measureRowOpaqueWidths(frame, b, w, h)
	if maxW <= 0 {
		return max(1, h)
	}
	minCoreW := max(4, int(math.Round(float64(maxW)*0.22)))
	firstY, lastY := -1, -1
	for y, rw := range rowWidths {
		if rw < minCoreW {
			continue
		}
		if firstY < 0 {
			firstY = y
		}
		lastY = y
	}
	if firstY < 0 {
		return max(1, h)
	}
	return max(1, lastY-firstY+1)
}

func measureRowOpaqueWidths(frame *image.NRGBA, b image.Rectangle, w, h int) ([]int, int) {
	rowWidths := make([]int, h)
	maxW := 0
	for y := 0; y < h; y++ {
		row := frame.PixOffset(b.Min.X, b.Min.Y+y)
		first, last := -1, -1
		for x := 0; x < w; x++ {
			if frame.Pix[row+x*4+3] <= 28 {
				continue
			}
			if first < 0 {
				first = x
			}
			last = x
		}
		if first < 0 {
			continue
		}
		rw := last - first + 1
		rowWidths[y] = rw
		if rw > maxW {
			maxW = rw
		}
	}
	return rowWidths, maxW
}

// ProcessSprite chroma-keys, crops, resizes, pads, and alpha-bleeds a single static sprite.
func ProcessSprite(raw image.Image, opts ProcessSpriteOptions) (*image.NRGBA, error) {
	if raw == nil {
		return nil, fmt.Errorf("cannot process nil sprite image")
	}
	if opts.KeyColor == "" {
		opts.KeyColor = KeyColorGreen
	}
	if opts.KeyHigh <= opts.KeyLow {
		opts.KeyLow = 28.0
		opts.KeyHigh = 95.0
	}
	if opts.DespillStrength <= 0 {
		opts.DespillStrength = 1.0
	}
	if opts.TargetHeight <= 0 {
		opts.TargetHeight = 128
	}
	if opts.Pad < 0 {
		opts.Pad = 0
	}

	region := ExtractChromaRegion(raw, opts.KeyColor)
	rgba := ChromaKeyAndDespill(region, opts.KeyLow, opts.KeyHigh, opts.DespillStrength, opts.KeyColor)
	rgba = RemoveIsolatedCornerWatermark(rgba, 0.08)

	bbox, ok := TightAlphaBBox(rgba, 18)
	if !ok {
		return nil, fmt.Errorf("no opaque foreground pixels found in sprite")
	}
	cropped := cropNRGBA(rgba, bbox)
	cw, ch := cropped.Bounds().Dx(), cropped.Bounds().Dy()
	scale := float64(opts.TargetHeight) / float64(ch)
	newW := max(1, int(math.Round(float64(cw)*scale)))
	newH := max(1, int(math.Round(float64(ch)*scale)))
	resized := ResizeLanczos(cropped, newW, newH)

	canvas := image.NewNRGBA(image.Rect(0, 0, newW+opts.Pad*2, newH+opts.Pad*2))
	pasteNRGBA(canvas, resized, opts.Pad, opts.Pad)
	if opts.BleedPx > 0 {
		canvas = AlphaBleed(canvas, opts.BleedPx)
	}
	return canvas, nil
}

// ProcessSpritesheet slices a chroma-keyed sprite sheet along valleys, normalizes upright
// height and torso anchors, and emits the aligned sheet with canonical SheetMeta.
func ProcessSpritesheet(raw image.Image, opts ProcessSheetOptions) (*image.NRGBA, SheetMeta, error) {
	opts = normalizeSheetOptions(opts)
	flatFrames, err := SliceChromaGrid(raw, opts.Cols, opts.Rows, opts.KeyLow, opts.KeyHigh, opts.KeyColor)
	if err != nil {
		return nil, SheetMeta{}, err
	}

	uprightRows := 1
	if opts.Rows > 1 {
		uprightRows = max(1, min(2, opts.Rows-1))
	}
	heights := make([]int, 0, uprightRows*opts.Cols)
	for r := 0; r < uprightRows; r++ {
		for c := 0; c < opts.Cols; c++ {
			heights = append(heights, flatFrames[r*opts.Cols+c].Bounds().Dy())
		}
	}
	sort.Ints(heights)
	hRef := heights[len(heights)/2]
	scale := float64(opts.TargetStandingHeight) / float64(max(1, hRef))

	scaledRows := make([][]anchoredFrame, opts.Rows)
	for r := 0; r < opts.Rows; r++ {
		row := make([]anchoredFrame, opts.Cols)
		for c := 0; c < opts.Cols; c++ {
			im := flatFrames[r*opts.Cols+c]
			nw := max(1, int(math.Round(float64(im.Bounds().Dx())*scale)))
			nh := max(1, int(math.Round(float64(im.Bounds().Dy())*scale)))
			res := ResizeLanczos(im, nw, nh)
			row[c] = anchoredFrame{img: res, anchorX: AnchorXOfFrame(res, r, opts.Rows, opts.AnchorMode)}
		}
		scaledRows[r] = row
	}
	sheet, meta := packSheetRows(
		scaledRows, opts.TargetStandingHeight, opts.AnchorMode,
		opts.PadX, opts.PadTop, opts.PadBottom, opts.BleedPx,
	)
	return sheet, meta, nil
}

func normalizeSheetOptions(opts ProcessSheetOptions) ProcessSheetOptions {
	if opts.TargetStandingHeight <= 0 {
		opts.TargetStandingHeight = 144
	}
	if opts.Cols <= 0 {
		opts.Cols = 4
	}
	if opts.Rows <= 0 {
		opts.Rows = 4
	}
	if opts.AnchorMode == "" {
		opts.AnchorMode = AnchorModeFoot
	}
	if !opts.ZeroPad && opts.PadX == 0 && opts.PadTop == 0 && opts.PadBottom == 0 {
		opts.PadX = 8
		opts.PadTop = 8
		opts.PadBottom = 6
	}
	if opts.KeyHigh <= opts.KeyLow {
		opts.KeyLow = 34.0
		opts.KeyHigh = 96.0
	}
	if opts.KeyColor == "" {
		opts.KeyColor = KeyColorGreen
	}
	return opts
}

func packSheetRows(
	scaledRows [][]anchoredFrame,
	targetStandingHeight int,
	anchorMode string,
	padX, padTop, padBottom, bleedPx int,
) (*image.NRGBA, SheetMeta) {
	rows := len(scaledRows)
	rowFrames := make([]int, rows)
	cols := 1
	maxLeft, maxRight := 0.0, 0.0
	maxH := 0

	for r, row := range scaledRows {
		rowFrames[r] = len(row)
		if len(row) > cols {
			cols = len(row)
		}
		for _, cell := range row {
			nw := float64(cell.img.Bounds().Dx())
			nh := cell.img.Bounds().Dy()
			maxLeft = math.Max(maxLeft, cell.anchorX)
			maxRight = math.Max(maxRight, nw-cell.anchorX)
			maxH = max(maxH, nh)
		}
	}

	anchorOffsetX := int(math.Ceil(maxLeft)) + padX
	cellW := anchorOffsetX + int(math.Ceil(maxRight)) + padX
	cellH := maxH + padTop + padBottom
	sheet := image.NewNRGBA(image.Rect(0, 0, cellW*cols, cellH*rows))

	for r, row := range scaledRows {
		for c, cell := range row {
			fh := cell.img.Bounds().Dy()
			dx := c*cellW + int(math.Round(float64(anchorOffsetX)-cell.anchorX))
			dy := r*cellH + (cellH - padBottom - fh)
			if anchorMode == AnchorModeCenter {
				dy = r*cellH + (cellH-fh)/2
			}
			pasteNRGBA(sheet, cell.img, dx, dy)
		}
	}
	if bleedPx > 0 {
		sheet = AlphaBleed(sheet, bleedPx)
	}

	bottomPadRatio := 0.0
	if anchorMode != AnchorModeCenter && cellH > 0 {
		bottomPadRatio = roundTo(float64(padBottom)/float64(cellH), 6)
	}
	meta := SheetMeta{
		Cols:                cols,
		Rows:                rows,
		CellWidth:           cellW,
		CellHeight:          cellH,
		StandingHeightRatio: roundTo(float64(targetStandingHeight)/float64(max(1, cellH)), 6),
		BottomPadRatio:      bottomPadRatio,
		AnchorXRatio:        roundTo(float64(anchorOffsetX)/float64(max(1, cellW)), 6),
		AnchorMode:          anchorMode,
		Animations:          map[string]int{},
	}
	if rows >= 4 {
		meta.Animations = map[string]int{"idle": 0, "walk": 1, "attack": 2, "death": 3}
	}
	if hasVariableRowFrames(rowFrames, cols) {
		meta.RowFrames = rowFrames
	}
	return sheet, meta
}

func hasVariableRowFrames(rowFrames []int, cols int) bool {
	for _, n := range rowFrames {
		if n != cols {
			return true
		}
	}
	return false
}

func roundTo(v float64, decimals int) float64 {
	p := math.Pow10(decimals)
	return math.Round(v*p) / p
}
