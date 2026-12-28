// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"fmt"
	"image"
	"math"
)

func isBgOrDark(r, g, b uint8, keyColor string) bool {
	if isChromaPixel(r, g, b, keyColor) {
		return true
	}
	var excess int
	if keyColor == KeyColorMagenta {
		excess = min(int(r), int(b)) - int(g)
	} else {
		excess = int(g) - max(int(r), int(b))
	}
	return excess > 30 || (r < 60 && g < 60 && b < 60)
}

func isGutterCol(img *image.NRGBA, x, w, h int, keyColor string) bool {
	if x < 0 || x >= w {
		return false
	}
	bgCnt := 0
	for y := 0; y < h; y++ {
		off := y*img.Stride + x*4
		if isBgOrDark(img.Pix[off], img.Pix[off+1], img.Pix[off+2], keyColor) {
			bgCnt++
		}
	}
	return float64(bgCnt) >= float64(h)*0.90
}

func isGutterRow(img *image.NRGBA, y, w, h int, keyColor string) bool {
	if y < 0 || y >= h {
		return false
	}
	bgCnt := 0
	row := y * img.Stride
	for x := 0; x < w; x++ {
		off := row + x*4
		if isBgOrDark(img.Pix[off], img.Pix[off+1], img.Pix[off+2], keyColor) {
			bgCnt++
		}
	}
	return float64(bgCnt) >= float64(w)*0.90
}

func clearDividerColumn(img *image.NRGBA, x, w, h int, keyColor string, fill [4]uint8) {
	darkCnt, bgCnt := 0, 0
	for y := 0; y < h; y++ {
		off := y*img.Stride + x*4
		r, g, b := img.Pix[off], img.Pix[off+1], img.Pix[off+2]
		if max(r, max(g, b)) < 60 {
			darkCnt++
		}
		if isBgOrDark(r, g, b, keyColor) {
			bgCnt++
		}
	}
	if float64(darkCnt) < float64(h)*0.50 || float64(bgCnt) < float64(h)*0.85 {
		return
	}
	if !isGutterCol(img, x-3, w, h, keyColor) && !isGutterCol(img, x+3, w, h, keyColor) {
		return
	}
	for y := 0; y < h; y++ {
		off := y*img.Stride + x*4
		r, g, b := img.Pix[off], img.Pix[off+1], img.Pix[off+2]
		if max(r, max(g, b)) < 75 || isBgOrDark(r, g, b, keyColor) {
			copy(img.Pix[off:off+4], fill[:])
		}
	}
}

func clearDividerRow(img *image.NRGBA, y, w, h int, keyColor string, fill [4]uint8) {
	darkCnt, bgCnt := 0, 0
	row := y * img.Stride
	for x := 0; x < w; x++ {
		off := row + x*4
		r, g, b := img.Pix[off], img.Pix[off+1], img.Pix[off+2]
		if max(r, max(g, b)) < 60 {
			darkCnt++
		}
		if isBgOrDark(r, g, b, keyColor) {
			bgCnt++
		}
	}
	if float64(darkCnt) < float64(w)*0.50 || float64(bgCnt) < float64(w)*0.85 {
		return
	}
	if !isGutterRow(img, y-3, w, h, keyColor) && !isGutterRow(img, y+3, w, h, keyColor) {
		return
	}
	for x := 0; x < w; x++ {
		off := row + x*4
		r, g, b := img.Pix[off], img.Pix[off+1], img.Pix[off+2]
		if max(r, max(g, b)) < 75 || isBgOrDark(r, g, b, keyColor) {
			copy(img.Pix[off:off+4], fill[:])
		}
	}
}

// ClearStrictGridDividers erases thin 1-4px dark divider lines in gutters near exact grid
// boundaries before chroma-keying.
func ClearStrictGridDividers(raw *image.NRGBA, cols, rows int, keyColor string) *image.NRGBA {
	out := ToNRGBA(raw)
	w, h := out.Bounds().Dx(), out.Bounds().Dy()
	if w == 0 || h == 0 {
		return out
	}
	fill := [4]uint8{0, 255, 0, 255}
	if keyColor == KeyColorMagenta {
		fill = [4]uint8{255, 0, 255, 255}
	}

	for c := 1; c < cols; c++ {
		tx := int(math.Round(float64(w*c) / float64(cols)))
		for x := max(0, tx-6); x < min(w, tx+7); x++ {
			clearDividerColumn(out, x, w, h, keyColor, fill)
		}
	}
	for r := 1; r < rows; r++ {
		ty := int(math.Round(float64(h*r) / float64(rows)))
		for y := max(0, ty-6); y < min(h, ty+7); y++ {
			clearDividerRow(out, y, w, h, keyColor, fill)
		}
	}
	return out
}

// FindValleySplit finds the center of the lowest-density gap near target within [target-radius, target+radius].
func FindValleySplit(counts []int, target, radius int) int {
	n := len(counts)
	if n <= 2 {
		return max(0, min(n-1, target))
	}
	lo := max(1, target-radius)
	hi := min(n-2, target+radius)
	if lo > hi {
		return max(1, min(n-1, target))
	}
	minVal := counts[lo]
	for i := lo + 1; i <= hi; i++ {
		if counts[i] < minVal {
			minVal = counts[i]
		}
	}
	bestStart, bestLen := lo, 0
	curStart := -1
	for i := lo; i <= hi; i++ {
		if counts[i] <= minVal+2 {
			if curStart < 0 {
				curStart = i
			}
			continue
		}
		if curStart >= 0 {
			if i-curStart > bestLen {
				bestLen = i - curStart
				bestStart = curStart
			}
			curStart = -1
		}
	}
	if curStart >= 0 && (hi+1-curStart) > bestLen {
		bestLen = hi + 1 - curStart
		bestStart = curStart
	}
	if bestLen > 0 {
		return bestStart + bestLen/2
	}
	return target
}

// SliceChromaGrid chroma-keys a grid image, clears strict gutter dividers, and slices
// row-major tight-cropped frames along lowest-density valleys.
func SliceChromaGrid(raw image.Image, cols, rows int, keyLow, keyHigh float64, keyColor string) ([]*image.NRGBA, error) {
	if raw == nil {
		return nil, fmt.Errorf("cannot slice nil image")
	}
	if cols < 1 || rows < 1 {
		return nil, fmt.Errorf("invalid grid dimensions: cols=%d rows=%d", cols, rows)
	}
	cleaned := ClearStrictGridDividers(ToNRGBA(raw), cols, rows, keyColor)
	rgba := ChromaKeyAndDespill(cleaned, keyLow, keyHigh, 1.0, keyColor)
	rgba = RemoveIsolatedCornerWatermark(rgba, 0.08)
	w, h := rgba.Bounds().Dx(), rgba.Bounds().Dy()

	rowCounts := make([]int, h)
	for y := 0; y < h; y++ {
		row := y * rgba.Stride
		for x := 0; x < w; x++ {
			if rgba.Pix[row+x*4+3] > 28 {
				rowCounts[y]++
			}
		}
	}
	ySplits := make([]int, 0, rows+1)
	ySplits = append(ySplits, 0)
	yRadius := max(4, int(float64(h)*0.08))
	for r := 1; r < rows; r++ {
		ySplits = append(ySplits, FindValleySplit(rowCounts, int(math.Round(float64(h*r)/float64(rows))), yRadius))
	}
	ySplits = append(ySplits, h)

	frames := make([]*image.NRGBA, 0, cols*rows)
	xRadius := max(4, int(float64(w)*0.07))
	for r := 0; r < rows; r++ {
		rowFrames, err := sliceChromaRow(rgba, ySplits[r], ySplits[r+1], r, cols, w, xRadius)
		if err != nil {
			return nil, err
		}
		frames = append(frames, rowFrames...)
	}
	return frames, nil
}

func sliceChromaRow(rgba *image.NRGBA, y0, y1, rowIdx, cols, w, xRadius int) ([]*image.NRGBA, error) {
	colCounts := make([]int, w)
	for y := y0; y < y1; y++ {
		row := y * rgba.Stride
		for x := 0; x < w; x++ {
			if rgba.Pix[row+x*4+3] > 28 {
				colCounts[x]++
			}
		}
	}
	xSplits := make([]int, 0, cols+1)
	xSplits = append(xSplits, 0)
	for c := 1; c < cols; c++ {
		xSplits = append(xSplits, FindValleySplit(colCounts, int(math.Round(float64(w*c)/float64(cols))), xRadius))
	}
	xSplits = append(xSplits, w)

	out := make([]*image.NRGBA, 0, cols)
	for c := 0; c < cols; c++ {
		cell := cropNRGBA(rgba, image.Rect(xSplits[c], y0, xSplits[c+1], y1))
		cell = StripBorderSpecks(cell, 24)
		bbox, ok := TightAlphaBBox(cell, 24)
		if !ok {
			return nil, fmt.Errorf("empty frame at row=%d col=%d", rowIdx, c)
		}
		out = append(out, cropNRGBA(cell, bbox))
	}
	return out, nil
}
