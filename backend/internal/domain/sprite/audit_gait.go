// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"fmt"
	"image"
	"math"
)

// DefaultWalkGaitOptions returns canonical bipedal anti-slide walk-gait audit thresholds.
func DefaultWalkGaitOptions() WalkGaitOptions {
	return WalkGaitOptions{
		RowIndex:       1,
		MaxTorsoJitter: 3.0,
		MinSpanRange:   25,
		MinAdjDiff:     0.40,
		MaxHeadBob:     10.0,
		MaxLegLumFlips: 2,
		LumDeadzone:    6.0,
	}
}

// MeasureRowTorsoJitter returns the max horizontal torso-centroid drift (px) across valid frames of a sheet row.
func MeasureRowTorsoJitter(sheet *image.NRGBA, meta SheetMeta, rowIdx int) float64 {
	if sheet == nil || meta.CellWidth <= 0 || meta.CellHeight <= 0 {
		return 0.0
	}
	cols := RowFrameCount(meta, rowIdx)
	cw, ch := meta.CellWidth, meta.CellHeight
	anchorRatio := meta.AnchorXRatio
	if anchorRatio == 0 {
		anchorRatio = 0.5
	}
	anchorX := float64(cw) * anchorRatio
	yStart := int(float64(ch) * 0.18)
	yEnd := max(yStart+1, int(float64(ch)*0.62))

	offsets := make([]float64, 0, cols)
	for c := 0; c < cols; c++ {
		cell := cropNRGBA(sheet, image.Rect(c*cw, rowIdx*ch, (c+1)*cw, (rowIdx+1)*ch))
		cx := anchorX
		if meanX, ok := meanOpaqueX(cell, yStart, yEnd); ok {
			cx = meanX
		}
		offsets = append(offsets, cx-anchorX)
	}
	if len(offsets) == 0 {
		return 0.0
	}
	minOff, maxOff := offsets[0], offsets[0]
	for _, v := range offsets[1:] {
		minOff = math.Min(minOff, v)
		maxOff = math.Max(maxOff, v)
	}
	return maxOff - minOff
}

type walkCellSample struct {
	cell    *image.NRGBA
	hasBody bool
	headY   int
	legY0   int
	legSpan int
	lumDiff float64
}

// AuditWalkGait runs quantitative bipedal walk-cycle checks for torso stability, head bob,
// leg stride range, adjacent-frame leg motion, anti-strobe luminance flips, and stride alternation.
func AuditWalkGait(sheetImg image.Image, meta SheetMeta, opts WalkGaitOptions) WalkGaitReport {
	opts = normalizeWalkGaitOptions(opts)
	sheet := ToNRGBA(sheetImg)
	n := RowFrameCount(meta, opts.RowIndex)
	cw, ch := meta.CellWidth, meta.CellHeight
	torsoJitterPx := MeasureRowTorsoJitter(sheet, meta, opts.RowIndex)

	samples := make([]walkCellSample, n)
	legSpans := make([]int, n)
	headYs := make([]int, 0, n)
	frontMinusBackLum := make([]float64, n)
	yMin := ch
	hasAnyLeg := false

	for c := 0; c < n; c++ {
		s := analyzeWalkCell(sheet, c, opts.RowIndex, cw, ch)
		samples[c] = s
		legSpans[c] = s.legSpan
		frontMinusBackLum[c] = s.lumDiff
		if s.hasBody {
			headYs = append(headYs, s.headY)
			if !hasAnyLeg || s.legY0 < yMin {
				yMin = s.legY0
				hasAnyLeg = true
			}
		}
	}
	if !hasAnyLeg {
		yMin = ch
	}

	legMasks := buildWalkLegMasks(samples, yMin, cw, ch)
	adjDiffs, meanAdjDiff := computeAdjLegDiffs(legMasks)
	spanRange := intSliceRange(legSpans)
	headBobRange := intSliceRange(headYs)
	legLumSignFlips := countLegLumFlips(frontMinusBackLum, opts.LumDeadzone)
	hasAlternation := detectStrideAlternation(legSpans, spanRange, opts.MinSpanRange)

	failures := collectWalkFailures(
		torsoJitterPx, headBobRange, spanRange, meanAdjDiff,
		legLumSignFlips, hasAlternation, frontMinusBackLum, legSpans, opts,
	)

	roundedAdj := make([]float64, len(adjDiffs))
	for i, d := range adjDiffs {
		roundedAdj[i] = roundTo(d, 3)
	}
	return WalkGaitReport{
		RowIndex:             opts.RowIndex,
		FrameCount:           n,
		TorsoJitterPx:        roundTo(torsoJitterPx, 2),
		HeadYsPx:             headYs,
		HeadBobRangePx:       headBobRange,
		LegSpansPx:           legSpans,
		LegSpanRangePx:       spanRange,
		FrontMinusBackLum:    frontMinusBackLum,
		LegLumSignFlips:      legLumSignFlips,
		AdjLegDiffs:          roundedAdj,
		MeanAdjLegDiff:       roundTo(meanAdjDiff, 3),
		HasStrideAlternation: hasAlternation,
		Passed:               len(failures) == 0,
		Failures:             failures,
	}
}

func normalizeWalkGaitOptions(opts WalkGaitOptions) WalkGaitOptions {
	if opts.MaxTorsoJitter <= 0 && opts.MinSpanRange <= 0 && opts.MinAdjDiff <= 0 &&
		opts.MaxHeadBob <= 0 && opts.LumDeadzone <= 0 {
		def := DefaultWalkGaitOptions()
		def.RowIndex = opts.RowIndex
		return def
	}
	if opts.LumDeadzone <= 0 {
		opts.LumDeadzone = 6.0
	}
	return opts
}

func analyzeWalkCell(sheet *image.NRGBA, col, rowIdx, cw, ch int) walkCellSample {
	cell := cropNRGBA(sheet, image.Rect(col*cw, rowIdx*ch, (col+1)*cw, (rowIdx+1)*ch))
	bbox, ok := TightAlphaBBox(cell, 0)
	if !ok {
		return walkCellSample{}
	}
	legY0 := bbox.Min.Y + int(float64(bbox.Dy())*0.62)
	legCrop := cropNRGBA(cell, image.Rect(0, legY0, cw, bbox.Max.Y))
	legSpan := 0
	if lb, hasLeg := TightAlphaBBox(legCrop, 0); hasLeg {
		legSpan = lb.Dx()
	}

	cx := 0.5 * float64(bbox.Min.X+bbox.Max.X)
	lumDiff := measureFrontMinusBackLum(cell, legY0, bbox.Max.Y, cw, cx)
	return walkCellSample{
		cell:    cell,
		hasBody: true,
		headY:   bbox.Min.Y,
		legY0:   legY0,
		legSpan: legSpan,
		lumDiff: roundTo(lumDiff, 1),
	}
}

func measureFrontMinusBackLum(cell *image.NRGBA, legY0, y1, cw int, cx float64) float64 {
	var backSum, frontSum float64
	var backCnt, frontCnt int
	for y := legY0; y < y1; y++ {
		row := y * cell.Stride
		for x := 0; x < cw; x++ {
			off := row + x*4
			if cell.Pix[off+3] <= 40 {
				continue
			}
			lum := 0.299*float64(cell.Pix[off]) + 0.587*float64(cell.Pix[off+1]) + 0.114*float64(cell.Pix[off+2])
			fx := float64(x)
			if fx < cx-4.0 {
				backSum += lum
				backCnt++
			} else if fx > cx+4.0 {
				frontSum += lum
				frontCnt++
			}
		}
	}
	if backCnt == 0 || frontCnt == 0 {
		return 0.0
	}
	return (frontSum / float64(frontCnt)) - (backSum / float64(backCnt))
}

func buildWalkLegMasks(samples []walkCellSample, yMin, cw, ch int) [][]bool {
	maskLen := max(0, ch-yMin) * cw
	masks := make([][]bool, len(samples))
	for i, s := range samples {
		mask := make([]bool, maskLen)
		if !s.hasBody || s.cell == nil {
			masks[i] = mask
			continue
		}
		for y := yMin; y < ch; y++ {
			if y < s.legY0 {
				continue
			}
			pRow := y * s.cell.Stride
			mRow := (y - yMin) * cw
			for x := 0; x < cw; x++ {
				mask[mRow+x] = s.cell.Pix[pRow+x*4+3] > 32
			}
		}
		masks[i] = mask
	}
	return masks
}

func computeAdjLegDiffs(masks [][]bool) ([]float64, float64) {
	n := len(masks)
	diffs := make([]float64, n)
	sum := 0.0
	for i := 0; i < n; i++ {
		m1 := masks[i]
		m2 := masks[(i+1)%n]
		inter, union := 0, 0
		for j := range m1 {
			if m1[j] && m2[j] {
				inter++
			}
			if m1[j] || m2[j] {
				union++
			}
		}
		iou := 1.0
		if union > 0 {
			iou = float64(inter) / float64(union)
		}
		diffs[i] = 1.0 - iou
		sum += diffs[i]
	}
	return diffs, sum / float64(max(1, n))
}

func countLegLumFlips(lums []float64, deadzone float64) int {
	var nonzero []int
	for _, v := range lums {
		if v >= deadzone {
			nonzero = append(nonzero, 1)
		} else if v <= -deadzone {
			nonzero = append(nonzero, -1)
		}
	}
	if len(nonzero) < 2 {
		return 0
	}
	flips := 0
	for i := range nonzero {
		if nonzero[i] != nonzero[(i+1)%len(nonzero)] {
			flips++
		}
	}
	return flips
}

func detectStrideAlternation(legSpans []int, spanRange, minSpanRange int) bool {
	if len(legSpans) < 4 || spanRange < minSpanRange {
		return false
	}
	lo, hi := legSpans[0], legSpans[0]
	for _, s := range legSpans[1:] {
		lo = min(lo, s)
		hi = max(hi, s)
	}
	mid := 0.5 * float64(lo+hi)
	margin := 0.15 * float64(hi-lo)

	var runs []byte
	for _, s := range legSpans {
		fs := float64(s)
		var tag byte
		if fs >= mid+margin {
			tag = 'W'
		} else if fs <= mid-margin {
			tag = 'N'
		} else {
			continue
		}
		if len(runs) == 0 || runs[len(runs)-1] != tag {
			runs = append(runs, tag)
		}
	}
	if len(runs) >= 2 && runs[0] == runs[len(runs)-1] {
		runs = runs[:len(runs)-1]
	}
	wCnt, nCnt := 0, 0
	for _, r := range runs {
		if r == 'W' {
			wCnt++
		} else {
			nCnt++
		}
	}
	return wCnt >= 2 && nCnt >= 2
}

func collectWalkFailures(
	torsoJitterPx float64,
	headBobRange, spanRange int,
	meanAdjDiff float64,
	legLumSignFlips int,
	hasAlternation bool,
	frontMinusBackLum []float64,
	legSpans []int,
	opts WalkGaitOptions,
) []string {
	failures := []string{}
	if torsoJitterPx > opts.MaxTorsoJitter {
		failures = append(failures, fmt.Sprintf("torso_jitter_px=%.2f > %.2f", torsoJitterPx, opts.MaxTorsoJitter))
	}
	if float64(headBobRange) > opts.MaxHeadBob {
		failures = append(failures, fmt.Sprintf("head_bob_range_px=%d > %.1f", headBobRange, opts.MaxHeadBob))
	}
	if spanRange < opts.MinSpanRange {
		failures = append(failures, fmt.Sprintf("leg_span_range_px=%d < %d", spanRange, opts.MinSpanRange))
	}
	if meanAdjDiff < opts.MinAdjDiff {
		failures = append(failures, fmt.Sprintf("mean_adj_leg_diff=%.3f < %.3f", meanAdjDiff, opts.MinAdjDiff))
	}
	if legLumSignFlips > opts.MaxLegLumFlips {
		failures = append(failures, fmt.Sprintf("leg_lum_sign_flips=%d > %d (lum=%v)", legLumSignFlips, opts.MaxLegLumFlips, frontMinusBackLum))
	}
	if !hasAlternation {
		failures = append(failures, fmt.Sprintf("missing_wide_narrow_stride_alternation(spans=%v)", legSpans))
	}
	return failures
}

func intSliceRange(vals []int) int {
	if len(vals) == 0 {
		return 0
	}
	lo, hi := vals[0], vals[0]
	for _, v := range vals[1:] {
		lo = min(lo, v)
		hi = max(hi, v)
	}
	return hi - lo
}
