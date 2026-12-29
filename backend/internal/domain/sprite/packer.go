// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"math"
	"sort"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

const (
	defaultAtlasMaxDim = 2048
	minAtlasPOTDim     = 16
)

// PackInputFrame pairs a unique frame name with its source RGBA image for MaxRects packing.
type PackInputFrame struct {
	Name string
	Img  *image.NRGBA
}

// PackAtlasOptions configures 2D MaxRects-BSSF bin packing, alpha trimming, padding, and extrusion.
type PackAtlasOptions struct {
	MaxWidth   int
	MaxHeight  int
	PaddingPx  int
	ExtrudePx  int
	TrimAlpha  bool
	PowerOfTwo bool
}

// DefaultPackAtlasOptions returns production-ready defaults for 2D sprite atlas packing.
func DefaultPackAtlasOptions() PackAtlasOptions {
	return PackAtlasOptions{
		MaxWidth:   defaultAtlasMaxDim,
		MaxHeight:  defaultAtlasMaxDim,
		PaddingPx:  2,
		ExtrudePx:  1,
		TrimAlpha:  true,
		PowerOfTwo: true,
	}
}

// PackedFrame describes one frame's final placement and trim metadata inside a PackedAtlas.
type PackedFrame struct {
	Name    string `json:"name"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	W       int    `json:"w"`
	H       int    `json:"h"`
	Trimmed bool   `json:"trimmed"`
	SourceX int    `json:"sourceX"`
	SourceY int    `json:"sourceY"`
	SourceW int    `json:"sourceW"`
	SourceH int    `json:"sourceH"`
}

// PackedAtlas holds a deterministically packed 2D sprite atlas image, metadata, and PNG bytes.
type PackedAtlas struct {
	AtlasID    string        `json:"atlasId"`
	Width      int           `json:"width"`
	Height     int           `json:"height"`
	PaddingPx  int           `json:"paddingPx"`
	ExtrudePx  int           `json:"extrudePx"`
	PowerOfTwo bool          `json:"powerOfTwo"`
	Efficiency float64       `json:"efficiency"`
	Frames     []PackedFrame `json:"frames"`
	Image      *image.NRGBA  `json:"-"`
	PNGBytes   []byte        `json:"-"`
	SHA256     string        `json:"sha256"`
}

type packItem struct {
	origIdx int
	name    string
	img     *image.NRGBA
	crop    image.Rectangle
	trimmed bool
	srcW    int
	srcH    int
	slotW   int
	slotH   int
}

// PackAtlasMaxRects packs frames into a deterministic 2D atlas using the MaxRects-BSSF
// (Best Short Side Fit) algorithm with optional alpha trimming, padding, edge extrusion,
// and power-of-two sizing.
func PackAtlasMaxRects(atlasID string, frames []PackInputFrame, opts PackAtlasOptions) (PackedAtlas, error) {
	id := strings.TrimSpace(atlasID)
	if id == "" {
		return PackedAtlas{}, domain.InvalidInputError("atlasID is required", nil)
	}
	if len(frames) == 0 {
		return PackedAtlas{}, domain.InvalidInputError("at least one frame is required for atlas packing", nil)
	}
	opts = normalizePackAtlasOptions(opts)

	items, err := preparePackItems(frames, opts)
	if err != nil {
		return PackedAtlas{}, err
	}

	width, height, placements, err := chooseAtlasPlacement(items, opts)
	if err != nil {
		return PackedAtlas{}, err
	}

	canvas := renderPackedAtlasImage(width, height, items, placements, opts.ExtrudePx)
	pngBytes, err := EncodePNG(canvas)
	if err != nil {
		return PackedAtlas{}, err
	}
	sum := sha256.Sum256(pngBytes)

	outFrames := make([]PackedFrame, len(items))
	usedArea := 0
	for i, it := range items {
		pt := placements[i]
		pf := PackedFrame{
			Name:    it.name,
			X:       pt.X + opts.ExtrudePx,
			Y:       pt.Y + opts.ExtrudePx,
			W:       it.crop.Dx(),
			H:       it.crop.Dy(),
			Trimmed: it.trimmed,
			SourceX: it.crop.Min.X,
			SourceY: it.crop.Min.Y,
			SourceW: it.srcW,
			SourceH: it.srcH,
		}
		outFrames[it.origIdx] = pf
		usedArea += pf.W * pf.H
	}

	efficiency := 0.0
	if width*height > 0 {
		efficiency = roundTo(float64(usedArea)/float64(width*height), 4)
	}

	return PackedAtlas{
		AtlasID:    id,
		Width:      width,
		Height:     height,
		PaddingPx:  opts.PaddingPx,
		ExtrudePx:  opts.ExtrudePx,
		PowerOfTwo: opts.PowerOfTwo,
		Efficiency: efficiency,
		Frames:     outFrames,
		Image:      canvas,
		PNGBytes:   pngBytes,
		SHA256:     hex.EncodeToString(sum[:]),
	}, nil
}

func normalizePackAtlasOptions(opts PackAtlasOptions) PackAtlasOptions {
	if opts.MaxWidth <= 0 {
		opts.MaxWidth = defaultAtlasMaxDim
	}
	if opts.MaxHeight <= 0 {
		opts.MaxHeight = defaultAtlasMaxDim
	}
	if opts.PaddingPx < 0 {
		opts.PaddingPx = 0
	}
	if opts.ExtrudePx < 0 {
		opts.ExtrudePx = 0
	}
	return opts
}

func preparePackItems(frames []PackInputFrame, opts PackAtlasOptions) ([]packItem, error) {
	items := make([]packItem, 0, len(frames))
	seen := make(map[string]bool, len(frames))
	for i, f := range frames {
		name := strings.TrimSpace(f.Name)
		if name == "" {
			name = fmt.Sprintf("frame_%03d", i)
		}
		if seen[name] {
			return nil, domain.InvalidInputError(fmt.Sprintf("duplicate frame name %q", name), nil)
		}
		seen[name] = true
		if f.Img == nil || f.Img.Bounds().Empty() {
			return nil, domain.InvalidInputError(fmt.Sprintf("frame %q has empty image", name), nil)
		}
		norm := ToNRGBA(f.Img)
		b := norm.Bounds()
		crop := b
		trimmed := false
		if opts.TrimAlpha {
			crop, trimmed = trimAlphaBounds(norm)
		}
		slotW := crop.Dx() + 2*opts.ExtrudePx + opts.PaddingPx
		slotH := crop.Dy() + 2*opts.ExtrudePx + opts.PaddingPx
		if crop.Dx()+2*opts.ExtrudePx > opts.MaxWidth || crop.Dy()+2*opts.ExtrudePx > opts.MaxHeight {
			return nil, domain.InvalidInputError(
				fmt.Sprintf("frame %q (%dx%d + extrude %d) exceeds atlas bounds %dx%d",
					name, crop.Dx(), crop.Dy(), opts.ExtrudePx, opts.MaxWidth, opts.MaxHeight), nil)
		}
		items = append(items, packItem{
			origIdx: i,
			name:    name,
			img:     norm,
			crop:    crop,
			trimmed: trimmed,
			srcW:    b.Dx(),
			srcH:    b.Dy(),
			slotW:   slotW,
			slotH:   slotH,
		})
	}
	// Sort largest-side-first for better MaxRects-BSSF utilization with deterministic tie-breakers.
	sort.Slice(items, func(i, j int) bool {
		li, lj := max(items[i].slotW, items[i].slotH), max(items[j].slotW, items[j].slotH)
		if li != lj {
			return li > lj
		}
		ai, aj := items[i].slotW*items[i].slotH, items[j].slotW*items[j].slotH
		if ai != aj {
			return ai > aj
		}
		return items[i].name < items[j].name
	})
	return items, nil
}

func trimAlphaBounds(img *image.NRGBA) (image.Rectangle, bool) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	minX, minY := w, h
	maxX, maxY := -1, -1
	for y := range h {
		rowOff := y * img.Stride
		for x := range w {
			if img.Pix[rowOff+x*4+3] == 0 {
				continue
			}
			minX = min(minX, x)
			maxX = max(maxX, x)
			minY = min(minY, y)
			maxY = max(maxY, y)
		}
	}
	if maxX < minX || maxY < minY {
		return image.Rect(0, 0, 1, 1), w > 1 || h > 1
	}
	crop := image.Rect(minX, minY, maxX+1, maxY+1)
	trimmed := crop.Min.X > 0 || crop.Min.Y > 0 || crop.Max.X < w || crop.Max.Y < h
	return crop, trimmed
}

func chooseAtlasPlacement(items []packItem, opts PackAtlasOptions) (int, int, []image.Point, error) {
	minW, minH, totalArea := 0, 0, 0
	for _, it := range items {
		needW := it.crop.Dx() + 2*opts.ExtrudePx
		needH := it.crop.Dy() + 2*opts.ExtrudePx
		if needW > minW {
			minW = needW
		}
		if needH > minH {
			minH = needH
		}
		totalArea += it.slotW * it.slotH
	}
	if opts.PowerOfTwo {
		return choosePOTAtlas(items, minW, minH, opts)
	}
	return chooseTightAtlas(items, minW, minH, totalArea, opts)
}

func choosePOTAtlas(items []packItem, minW, minH int, opts PackAtlasOptions) (int, int, []image.Point, error) {
	type dim struct{ w, h int }
	var candidates []dim
	for w := minAtlasPOTDim; w <= opts.MaxWidth; w <<= 1 {
		if w < minW {
			continue
		}
		for h := minAtlasPOTDim; h <= opts.MaxHeight; h <<= 1 {
			if h < minH {
				continue
			}
			candidates = append(candidates, dim{w: w, h: h})
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		ai, aj := candidates[i].w*candidates[i].h, candidates[j].w*candidates[j].h
		if ai != aj {
			return ai < aj
		}
		mi, mj := max(candidates[i].w, candidates[i].h), max(candidates[j].w, candidates[j].h)
		if mi != mj {
			return mi < mj
		}
		return candidates[i].w < candidates[j].w
	})
	for _, c := range candidates {
		if pts, ok := tryMaxRectsBSSF(items, c.w, c.h, opts.PaddingPx); ok {
			return c.w, c.h, pts, nil
		}
	}
	return 0, 0, nil, domain.InvalidInputError(
		fmt.Sprintf("frames do not fit within power-of-two bounds %dx%d", opts.MaxWidth, opts.MaxHeight), nil)
}

func chooseTightAtlas(items []packItem, minW, minH, totalArea int, opts PackAtlasOptions) (int, int, []image.Point, error) {
	side := int(math.Ceil(math.Sqrt(float64(totalArea) * 1.15)))
	w := min(opts.MaxWidth, max(minW, side))
	h := min(opts.MaxHeight, max(minH, (totalArea+max(1, w)-1)/max(1, w)))

	for range 12 {
		if pts, ok := tryMaxRectsBSSF(items, w, h, opts.PaddingPx); ok {
			usedW, usedH := measureUsedExtent(items, pts, opts.ExtrudePx)
			return usedW, usedH, pts, nil
		}
		if w >= opts.MaxWidth && h >= opts.MaxHeight {
			break
		}
		if w <= h && w < opts.MaxWidth {
			w = min(opts.MaxWidth, max(w+1, int(math.Ceil(float64(w)*1.25))))
		} else {
			h = min(opts.MaxHeight, max(h+1, int(math.Ceil(float64(h)*1.25))))
		}
	}
	if pts, ok := tryMaxRectsBSSF(items, opts.MaxWidth, opts.MaxHeight, opts.PaddingPx); ok {
		usedW, usedH := measureUsedExtent(items, pts, opts.ExtrudePx)
		return usedW, usedH, pts, nil
	}
	return 0, 0, nil, domain.InvalidInputError(
		fmt.Sprintf("frames do not fit within atlas bounds %dx%d", opts.MaxWidth, opts.MaxHeight), nil)
}

func measureUsedExtent(items []packItem, pts []image.Point, extrudePx int) (int, int) {
	maxX, maxY := 1, 1
	for i, it := range items {
		rx := pts[i].X + it.crop.Dx() + 2*extrudePx
		ry := pts[i].Y + it.crop.Dy() + 2*extrudePx
		if rx > maxX {
			maxX = rx
		}
		if ry > maxY {
			maxY = ry
		}
	}
	return maxX, maxY
}

func tryMaxRectsBSSF(items []packItem, binW, binH, pad int) ([]image.Point, bool) {
	freeRects := []image.Rectangle{image.Rect(0, 0, binW+pad, binH+pad)}
	placements := make([]image.Point, len(items))

	for i, it := range items {
		bestIdx := -1
		bestShort := math.MaxInt
		bestLong := math.MaxInt
		var bestPt image.Point

		for idx, r := range freeRects {
			if r.Dx() < it.slotW || r.Dy() < it.slotH {
				continue
			}
			leftoverH := r.Dx() - it.slotW
			leftoverV := r.Dy() - it.slotH
			shortSide := min(leftoverH, leftoverV)
			longSide := max(leftoverH, leftoverV)
			if isBetterBSSF(shortSide, longSide, r.Min, bestIdx, bestShort, bestLong, bestPt) {
				bestIdx = idx
				bestShort = shortSide
				bestLong = longSide
				bestPt = r.Min
			}
		}
		if bestIdx < 0 {
			return nil, false
		}
		placements[i] = bestPt
		used := image.Rect(bestPt.X, bestPt.Y, bestPt.X+it.slotW, bestPt.Y+it.slotH)
		freeRects = splitAndPruneFreeRects(freeRects, used)
	}
	return placements, true
}

func isBetterBSSF(shortSide, longSide int, pt image.Point, bestIdx, bestShort, bestLong int, bestPt image.Point) bool {
	if bestIdx < 0 || shortSide < bestShort {
		return true
	}
	if shortSide > bestShort {
		return false
	}
	if longSide != bestLong {
		return longSide < bestLong
	}
	if pt.Y != bestPt.Y {
		return pt.Y < bestPt.Y
	}
	return pt.X < bestPt.X
}

func splitAndPruneFreeRects(freeRects []image.Rectangle, used image.Rectangle) []image.Rectangle {
	next := make([]image.Rectangle, 0, len(freeRects)+4)
	for _, r := range freeRects {
		if !r.Overlaps(used) {
			next = append(next, r)
			continue
		}
		if used.Min.X > r.Min.X {
			next = append(next, image.Rect(r.Min.X, r.Min.Y, used.Min.X, r.Max.Y))
		}
		if used.Max.X < r.Max.X {
			next = append(next, image.Rect(used.Max.X, r.Min.Y, r.Max.X, r.Max.Y))
		}
		if used.Min.Y > r.Min.Y {
			next = append(next, image.Rect(r.Min.X, r.Min.Y, r.Max.X, used.Min.Y))
		}
		if used.Max.Y < r.Max.Y {
			next = append(next, image.Rect(r.Min.X, used.Max.Y, r.Max.X, r.Max.Y))
		}
	}
	pruned := make([]image.Rectangle, 0, len(next))
	for i, a := range next {
		if a.Empty() {
			continue
		}
		contained := false
		for j, b := range next {
			if i != j && a.In(b) && (a != b || i > j) {
				contained = true
				break
			}
		}
		if !contained {
			pruned = append(pruned, a)
		}
	}
	return pruned
}

func renderPackedAtlasImage(width, height int, items []packItem, placements []image.Point, extrudePx int) *image.NRGBA {
	canvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	for i, it := range items {
		blitAndExtrudeFrame(canvas, it.img, it.crop, placements[i].X+extrudePx, placements[i].Y+extrudePx, extrudePx)
	}
	return canvas
}

func blitAndExtrudeFrame(dst, src *image.NRGBA, crop image.Rectangle, dstX, dstY, extrudePx int) {
	cw, ch := crop.Dx(), crop.Dy()
	for y := range ch {
		srcOff := src.PixOffset(crop.Min.X, crop.Min.Y+y)
		dstOff := dst.PixOffset(dstX, dstY+y)
		copy(dst.Pix[dstOff:dstOff+cw*4], src.Pix[srcOff:srcOff+cw*4])
	}
	if extrudePx <= 0 || cw == 0 || ch == 0 {
		return
	}
	for e := 1; e <= extrudePx; e++ {
		// Top and bottom extruded strips.
		for x := range cw {
			dst.SetNRGBA(dstX+x, dstY-e, dst.NRGBAAt(dstX+x, dstY))
			dst.SetNRGBA(dstX+x, dstY+ch-1+e, dst.NRGBAAt(dstX+x, dstY+ch-1))
		}
		// Left and right extruded strips.
		for y := range ch {
			dst.SetNRGBA(dstX-e, dstY+y, dst.NRGBAAt(dstX, dstY+y))
			dst.SetNRGBA(dstX+cw-1+e, dstY+y, dst.NRGBAAt(dstX+cw-1, dstY+y))
		}
	}
	// Extrude the 4 corners.
	tl := dst.NRGBAAt(dstX, dstY)
	tr := dst.NRGBAAt(dstX+cw-1, dstY)
	bl := dst.NRGBAAt(dstX, dstY+ch-1)
	br := dst.NRGBAAt(dstX+cw-1, dstY+ch-1)
	for dy := 1; dy <= extrudePx; dy++ {
		for dx := 1; dx <= extrudePx; dx++ {
			dst.SetNRGBA(dstX-dx, dstY-dy, tl)
			dst.SetNRGBA(dstX+cw-1+dx, dstY-dy, tr)
			dst.SetNRGBA(dstX-dx, dstY+ch-1+dy, bl)
			dst.SetNRGBA(dstX+cw-1+dx, dstY+ch-1+dy, br)
		}
	}
}
