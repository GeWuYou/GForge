// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"fmt"
	"image"
	"math"
	"sort"
	"strings"
)

// SpliceSpritesheetRow replaces one action row in an existing sprite sheet with a sliced
// single-action multi-frame strip while preserving all other rows.
func SpliceSpritesheetRow(
	baseImg image.Image,
	baseMeta SheetMeta,
	stripImg image.Image,
	opts SpliceRowOptions,
) (*image.NRGBA, SheetMeta, error) {
	if baseImg == nil || stripImg == nil {
		return nil, SheetMeta{}, fmt.Errorf("splice requires non-nil base and strip images")
	}
	opts = normalizeSpliceOptions(opts)
	if opts.RowIndex < 0 || opts.RowIndex >= baseMeta.Rows {
		return nil, SheetMeta{}, fmt.Errorf("row_index=%d out of bounds for rows=%d", opts.RowIndex, baseMeta.Rows)
	}

	effAnchor := opts.AnchorMode
	if effAnchor == "" {
		effAnchor = baseMeta.AnchorMode
	}
	if effAnchor == "" {
		effAnchor = AnchorModeFoot
	}
	effStandingH := opts.TargetStandingHeight
	if effStandingH <= 0 {
		ratio := baseMeta.StandingHeightRatio
		if ratio <= 0 {
			ratio = 1.0
		}
		effStandingH = max(1, int(math.Round(float64(baseMeta.CellHeight)*ratio)))
	}

	stripFrames, err := SliceChromaGrid(stripImg, opts.StripCols, opts.StripRows, opts.KeyLow, opts.KeyHigh, opts.KeyColor)
	if err != nil {
		return nil, SheetMeta{}, err
	}
	scale := computeStripScale(stripFrames, effStandingH, opts.RowIndex, opts.StripScaleRef, opts.StripHeightMult)

	newRow := make([]anchoredFrame, len(stripFrames))
	for i, im := range stripFrames {
		nw := max(1, int(math.Round(float64(im.Bounds().Dx())*scale)))
		nh := max(1, int(math.Round(float64(im.Bounds().Dy())*scale)))
		res := ResizeLanczos(im, nw, nh)
		newRow[i] = anchoredFrame{img: res, anchorX: AnchorXOfFrame(res, opts.RowIndex, baseMeta.Rows, effAnchor)}
	}

	baseRGBA := ToNRGBA(baseImg)
	allRows, err := mergeSplicedRows(baseRGBA, baseMeta, opts.RowIndex, newRow, effAnchor)
	if err != nil {
		return nil, SheetMeta{}, err
	}

	sheet, meta := packSheetRows(allRows, effStandingH, effAnchor, opts.PadX, opts.PadTop, opts.PadBottom, opts.BleedPx)
	if len(baseMeta.Animations) > 0 {
		meta.Animations = cloneAnimations(baseMeta.Animations)
	}
	return sheet, meta, nil
}

func normalizeSpliceOptions(opts SpliceRowOptions) SpliceRowOptions {
	if opts.StripCols <= 0 {
		opts.StripCols = 4
	}
	if opts.StripRows <= 0 {
		opts.StripRows = 2
	}
	if opts.StripScaleRef == "" {
		opts.StripScaleRef = ScaleRefAuto
	}
	if opts.StripHeightMult <= 0 {
		opts.StripHeightMult = 1.0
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

func computeStripScale(stripFrames []*image.NRGBA, standingH, rowIdx int, scaleRef string, mult float64) float64 {
	bboxHeights := make([]int, len(stripFrames))
	for i, im := range stripFrames {
		bboxHeights[i] = im.Bounds().Dy()
	}
	sort.Ints(bboxHeights)
	hBBoxRef := bboxHeights[len(bboxHeights)/2]
	bboxScale := float64(standingH) / float64(max(1, hBBoxRef))

	useBodyRef := scaleRef == ScaleRefBody || (scaleRef == ScaleRefAuto && rowIdx >= 2)
	if !useBodyRef {
		return bboxScale * mult
	}
	bodyHeights := make([]int, len(stripFrames))
	for i, im := range stripFrames {
		bodyHeights[i] = EstimateCoreBodyHeight(im)
	}
	sort.Ints(bodyHeights)
	hBodyRef := bodyHeights[len(bodyHeights)/2]
	rawScale := float64(standingH) / float64(max(1, hBodyRef))
	return math.Max(bboxScale*0.85, math.Min(bboxScale*1.28, rawScale)) * mult
}

func mergeSplicedRows(
	baseRGBA *image.NRGBA,
	baseMeta SheetMeta,
	rowIndex int,
	newRow []anchoredFrame,
	anchorMode string,
) ([][]anchoredFrame, error) {
	oldCW, oldCH := baseMeta.CellWidth, baseMeta.CellHeight
	allRows := make([][]anchoredFrame, baseMeta.Rows)
	for r := 0; r < baseMeta.Rows; r++ {
		if r == rowIndex {
			allRows[r] = newRow
			continue
		}
		nFrames := RowFrameCount(baseMeta, r)
		var preserved []anchoredFrame
		for c := 0; c < nFrames; c++ {
			cell := cropNRGBA(baseRGBA, image.Rect(c*oldCW, r*oldCH, (c+1)*oldCW, (r+1)*oldCH))
			bbox, ok := TightAlphaBBox(cell, 24)
			if !ok {
				continue
			}
			cropped := cropNRGBA(cell, bbox)
			preserved = append(preserved, anchoredFrame{
				img:     cropped,
				anchorX: AnchorXOfFrame(cropped, r, baseMeta.Rows, anchorMode),
			})
		}
		if len(preserved) == 0 {
			return nil, fmt.Errorf("no non-empty existing frames preserved at row=%d", r)
		}
		allRows[r] = preserved
	}
	return allRows, nil
}

// MirrorSpritesheetRow mirrors one row horizontally or vertically while preserving the
// horizontal anchor pivot across asymmetric cells.
func MirrorSpritesheetRow(
	sheetImg image.Image,
	meta SheetMeta,
	opts MirrorRowOptions,
) (*image.NRGBA, SheetMeta, error) {
	if sheetImg == nil {
		return nil, SheetMeta{}, fmt.Errorf("cannot mirror row on nil sheet")
	}
	if opts.SourceRow < 0 || opts.SourceRow >= meta.Rows {
		return nil, SheetMeta{}, fmt.Errorf("source_row=%d out of bounds for rows=%d", opts.SourceRow, meta.Rows)
	}
	if opts.FlipMode == "" {
		opts.FlipMode = FlipModeHorizontal
	}

	sheet := ToNRGBA(sheetImg)
	cols, rows, cw, ch := meta.Cols, meta.Rows, meta.CellWidth, meta.CellHeight
	rowFrames := make([]int, rows)
	for r := 0; r < rows; r++ {
		rowFrames[r] = RowFrameCount(meta, r)
	}
	srcCount := rowFrames[opts.SourceRow]
	anchorRatio := meta.AnchorXRatio
	if anchorRatio == 0 {
		anchorRatio = 0.5
	}
	anchorPx := float64(cw) * anchorRatio

	mirrored := make([]*image.NRGBA, srcCount)
	for c := 0; c < srcCount; c++ {
		cell := cropNRGBA(sheet, image.Rect(c*cw, opts.SourceRow*ch, (c+1)*cw, (opts.SourceRow+1)*ch))
		mirrored[c] = mirrorCell(cell, opts.FlipMode, anchorPx)
	}

	destRow, newRows, newRF, err := resolveMirrorDest(rows, rowFrames, srcCount, opts.TargetRow)
	if err != nil {
		return nil, SheetMeta{}, err
	}

	outSheet := image.NewNRGBA(image.Rect(0, 0, cols*cw, newRows*ch))
	for r := 0; r < rows; r++ {
		if r == destRow {
			continue
		}
		strip := cropNRGBA(sheet, image.Rect(0, r*ch, cols*cw, (r+1)*ch))
		pasteNRGBA(outSheet, strip, 0, r*ch)
	}
	for c, mCell := range mirrored {
		pasteNRGBA(outSheet, mCell, c*cw, destRow*ch)
	}
	if opts.BleedPx > 0 {
		outSheet = AlphaBleed(outSheet, opts.BleedPx)
	}

	outMeta := meta
	outMeta.Rows = newRows
	outMeta.Cols = cols
	outMeta.RowFrames = nil
	if hasVariableRowFrames(newRF, cols) {
		outMeta.RowFrames = newRF
	}
	outMeta.Animations = cloneAnimations(meta.Animations)
	if opts.TargetName != "" {
		outMeta.Animations[opts.TargetName] = destRow
	}
	return outSheet, outMeta, nil
}

func mirrorCell(cell *image.NRGBA, flipMode string, anchorPx float64) *image.NRGBA {
	cw, ch := cell.Bounds().Dx(), cell.Bounds().Dy()
	if flipMode == FlipModeVertical {
		return flipVerticalNRGBA(cell)
	}
	flipped := flipHorizontalNRGBA(cell)
	dx := int(math.Round(2.0*anchorPx - float64(cw-1)))
	if dx == 0 {
		return flipped
	}
	aligned := image.NewNRGBA(image.Rect(0, 0, cw, ch))
	pasteNRGBA(aligned, flipped, dx, 0)
	return aligned
}

func resolveMirrorDest(rows int, rowFrames []int, srcCount int, targetRow *int) (int, int, []int, error) {
	if targetRow == nil {
		newRF := append(append([]int(nil), rowFrames...), srcCount)
		return rows, rows + 1, newRF, nil
	}
	if *targetRow < 0 || *targetRow >= rows {
		return 0, 0, nil, fmt.Errorf("target_row=%d out of bounds for rows=%d", *targetRow, rows)
	}
	newRF := append([]int(nil), rowFrames...)
	newRF[*targetRow] = srcCount
	return *targetRow, rows, newRF, nil
}

// PackFrames packs individual frame images into an aligned sprite sheet with optional chroma-keying.
func PackFrames(frames []image.Image, opts PackFramesOptions) (*image.NRGBA, SheetMeta, error) {
	if len(frames) == 0 {
		return nil, SheetMeta{}, fmt.Errorf("no frame images supplied to PackFrames")
	}
	opts = normalizePackOptions(opts)

	cropped := make([]*image.NRGBA, 0, len(frames))
	for idx, im := range frames {
		if im == nil {
			return nil, SheetMeta{}, fmt.Errorf("nil frame image at index %d", idx)
		}
		var rgba *image.NRGBA
		if opts.ChromaKey == KeyColorGreen || opts.ChromaKey == KeyColorMagenta {
			rgba = ChromaKeyAndDespill(im, opts.KeyLow, opts.KeyHigh, 1.0, opts.ChromaKey)
			rgba = RemoveIsolatedCornerWatermark(rgba, 0.08)
			rgba = StripBorderSpecks(rgba, 24)
		} else {
			rgba = ToNRGBA(im)
		}
		bbox, ok := TightAlphaBBox(rgba, 18)
		if !ok {
			return nil, SheetMeta{}, fmt.Errorf("frame %d has no opaque foreground pixels", idx)
		}
		cropped = append(cropped, cropNRGBA(rgba, bbox))
	}

	heights := make([]int, len(cropped))
	for i, im := range cropped {
		heights[i] = im.Bounds().Dy()
	}
	sort.Ints(heights)
	hRef := heights[len(heights)/2]
	scale := float64(opts.TargetStandingHeight) / float64(max(1, hRef))

	perRow := len(cropped)
	if opts.ColsPerRow > 0 {
		perRow = opts.ColsPerRow
	}
	rowsCount := (len(cropped) + perRow - 1) / perRow
	scaledRows := make([][]anchoredFrame, 0, rowsCount)

	for r := 0; r < rowsCount; r++ {
		start := r * perRow
		end := min(len(cropped), start+perRow)
		row := make([]anchoredFrame, 0, end-start)
		for _, im := range cropped[start:end] {
			nw := max(1, int(math.Round(float64(im.Bounds().Dx())*scale)))
			nh := max(1, int(math.Round(float64(im.Bounds().Dy())*scale)))
			res := ResizeLanczos(im, nw, nh)
			row = append(row, anchoredFrame{img: res, anchorX: AnchorXOfFrame(res, r, rowsCount, opts.AnchorMode)})
		}
		scaledRows = append(scaledRows, row)
	}

	sheet, meta := packSheetRows(
		scaledRows, opts.TargetStandingHeight, opts.AnchorMode,
		opts.PadX, opts.PadTop, opts.PadBottom, opts.BleedPx,
	)
	if rowsCount == 1 {
		meta.Animations = map[string]int{opts.RowName: 0}
	}
	return sheet, meta, nil
}

func normalizePackOptions(opts PackFramesOptions) PackFramesOptions {
	if opts.TargetStandingHeight <= 0 {
		opts.TargetStandingHeight = 128
	}
	if opts.AnchorMode == "" {
		opts.AnchorMode = AnchorModeFoot
	}
	if opts.ChromaKey == "" {
		opts.ChromaKey = KeyColorNone
	}
	if opts.KeyHigh <= opts.KeyLow {
		opts.KeyLow = 34.0
		opts.KeyHigh = 96.0
	}
	if opts.RowName == "" {
		opts.RowName = "action"
	}
	if !opts.ZeroPad && opts.PadX == 0 && opts.PadTop == 0 && opts.PadBottom == 0 {
		opts.PadX = 8
		opts.PadTop = 8
		opts.PadBottom = 6
	}
	return opts
}

// ApplyFrameAdjustments nudges individual frames by (dx, dy) inside their cell, compacts out
// excluded frames per row updating RowFrames, and re-runs AlphaBleed.
func ApplyFrameAdjustments(
	sheetImg image.Image,
	meta SheetMeta,
	offsets map[string][2]int,
	excluded []string,
	bleedPx int,
) (*image.NRGBA, SheetMeta, error) {
	if sheetImg == nil {
		return nil, SheetMeta{}, fmt.Errorf("cannot apply frame adjustments to nil sheet")
	}
	if meta.Cols < 1 || meta.Rows < 1 || meta.CellWidth < 1 || meta.CellHeight < 1 {
		return nil, SheetMeta{}, fmt.Errorf("invalid sheet metadata dimensions")
	}
	sheet := ToNRGBA(sheetImg)
	cw, ch := meta.CellWidth, meta.CellHeight

	exclSet := make(map[string]struct{}, len(excluded))
	for _, k := range excluded {
		exclSet[k] = struct{}{}
	}

	keptRows := make([][]*image.NRGBA, meta.Rows)
	newRowFrames := make([]int, meta.Rows)
	frameMap := make(map[string]string)
	newCols := 1
	for r := 0; r < meta.Rows; r++ {
		rowCount := RowFrameCount(meta, r)
		var kept []*image.NRGBA
		for c := 0; c < rowCount; c++ {
			key := fmt.Sprintf("%d:%d", r, c)
			if _, drop := exclSet[key]; drop {
				continue
			}
			cell := cropNRGBA(sheet, image.Rect(c*cw, r*ch, (c+1)*cw, (r+1)*ch))
			if delta, ok := offsets[key]; ok && (delta[0] != 0 || delta[1] != 0) {
				shifted := image.NewNRGBA(image.Rect(0, 0, cw, ch))
				pasteNRGBA(shifted, cell, delta[0], delta[1])
				cell = shifted
			}
			newCol := len(kept)
			frameMap[key] = fmt.Sprintf("%d:%d", r, newCol)
			kept = append(kept, cell)
		}
		if len(kept) == 0 {
			return nil, SheetMeta{}, fmt.Errorf("row %d has no remaining frames after exclusions", r)
		}
		keptRows[r] = kept
		newRowFrames[r] = len(kept)
		if len(kept) > newCols {
			newCols = len(kept)
		}
	}

	outSheet := image.NewNRGBA(image.Rect(0, 0, newCols*cw, meta.Rows*ch))
	for r, row := range keptRows {
		for c, cell := range row {
			pasteNRGBA(outSheet, cell, c*cw, r*ch)
		}
	}
	if bleedPx > 0 {
		outSheet = AlphaBleed(outSheet, bleedPx)
	}

	outMeta := meta
	outMeta.Cols = newCols
	outMeta.RowFrames = nil
	if hasVariableRowFrames(newRowFrames, newCols) {
		outMeta.RowFrames = newRowFrames
	}
	outMeta.Animations = cloneAnimations(meta.Animations)
	outMeta.Hitboxes = remapBoxRegions(meta.Hitboxes, frameMap, offsets)
	outMeta.Hurtboxes = remapBoxRegions(meta.Hurtboxes, frameMap, offsets)
	outMeta.Colliders = remapBoxRegions(meta.Colliders, frameMap, offsets)
	outMeta.FrameDurationsMs = remapFrameDurations(meta.FrameDurationsMs, frameMap)
	outMeta.FrameEvents = remapFrameEvents(meta.FrameEvents, frameMap)
	outMeta.Offsets = nil
	outMeta.ExcludedFrames = nil
	return outSheet, outMeta, nil
}

func remapBoxRegions(boxes []BoxRegion, frameMap map[string]string, offsets map[string][2]int) []BoxRegion {
	if len(boxes) == 0 {
		return nil
	}
	out := make([]BoxRegion, 0, len(boxes))
	for _, b := range boxes {
		key := strings.TrimSpace(b.Frame)
		if key == "" {
			out = append(out, b)
			continue
		}
		newKey, kept := frameMap[key]
		if !kept {
			continue
		}
		b.Frame = newKey
		if delta, ok := offsets[key]; ok {
			b.X += delta[0]
			b.Y += delta[1]
		}
		out = append(out, b)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func flipHorizontalNRGBA(src *image.NRGBA) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		sRow := y * src.Stride
		dRow := y * out.Stride
		for x := 0; x < w; x++ {
			sOff := sRow + (w-1-x)*4
			dOff := dRow + x*4
			copy(out.Pix[dOff:dOff+4], src.Pix[sOff:sOff+4])
		}
	}
	return out
}

func flipVerticalNRGBA(src *image.NRGBA) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	rowBytes := w * 4
	for y := 0; y < h; y++ {
		sOff := (h - 1 - y) * src.Stride
		dOff := y * out.Stride
		copy(out.Pix[dOff:dOff+rowBytes], src.Pix[sOff:sOff+rowBytes])
	}
	return out
}

func cloneAnimations(in map[string]int) map[string]int {
	out := make(map[string]int, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
