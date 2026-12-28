// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"image"
	"math"
)

func isChromaPixel(r, g, b uint8, keyColor string) bool {
	if keyColor == KeyColorMagenta {
		return r > 180 && b > 180 && g < 90
	}
	return g > 180 && r < 90 && b < 90
}

// ExtractChromaRegion crops a padded capture down to its flat chroma-keyed canvas if needed.
func ExtractChromaRegion(img image.Image, keyColor string) *image.NRGBA {
	rgba := ToNRGBA(img)
	w, h := rgba.Bounds().Dx(), rgba.Bounds().Dy()
	if w < 10 || h < 10 {
		return rgba
	}

	corners := [4][2]int{{4, 4}, {w - 5, 4}, {4, h - 5}, {w - 5, h - 5}}
	matches := 0
	for _, pt := range corners {
		off := pt[1]*rgba.Stride + pt[0]*4
		if isChromaPixel(rgba.Pix[off], rgba.Pix[off+1], rgba.Pix[off+2], keyColor) {
			matches++
		}
	}
	if matches >= 3 {
		return rgba
	}

	minX, minY, maxX, maxY := w, h, -1, -1
	for y := 0; y < h; y++ {
		row := y * rgba.Stride
		for x := 0; x < w; x++ {
			off := row + x*4
			if isChromaPixel(rgba.Pix[off], rgba.Pix[off+1], rgba.Pix[off+2], keyColor) {
				minX = min(minX, x)
				minY = min(minY, y)
				maxX = max(maxX, x)
				maxY = max(maxY, y)
			}
		}
	}
	if maxX <= minX || maxY <= minY {
		return rgba
	}
	x0, y0, x1, y1 := minX+2, minY+2, maxX-1, maxY-1
	if x1 <= x0 || y1 <= y0 {
		return rgba
	}
	return cropNRGBA(rgba, image.Rect(x0, y0, x1, y1))
}

// ChromaKeyAndDespill removes a green (#00FF00) or magenta (#FF00FF) chroma background
// while protecting non-key subject hues (such as cyan under green key).
func ChromaKeyAndDespill(img image.Image, keyLow, keyHigh, despillStrength float64, keyColor string) *image.NRGBA {
	src := ToNRGBA(img)
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	span := math.Max(1.0, keyHigh-keyLow)

	for y := 0; y < h; y++ {
		sRow := y * src.Stride
		dRow := y * dst.Stride
		for x := 0; x < w; x++ {
			sOff := sRow + x*4
			r, g, b := int(src.Pix[sOff]), int(src.Pix[sOff+1]), int(src.Pix[sOff+2])
			nr, ng, nb, na := chromaKeyPixel(r, g, b, keyLow, keyHigh, span, despillStrength, keyColor)
			dOff := dRow + x*4
			dst.Pix[dOff] = nr
			dst.Pix[dOff+1] = ng
			dst.Pix[dOff+2] = nb
			dst.Pix[dOff+3] = na
		}
	}
	return dst
}

func chromaKeyPixel(r, g, b int, keyLow, keyHigh, span, despillStrength float64, keyColor string) (uint8, uint8, uint8, uint8) {
	var excess float64
	if keyColor == KeyColorMagenta {
		excess = float64(min(r, b) - g)
	} else {
		excess = float64(g - max(r, b))
	}

	var alpha uint8
	switch {
	case excess <= keyLow:
		alpha = 255
	case excess >= keyHigh:
		alpha = 0
	default:
		alpha = clampUint8(math.Round(255.0 * (1.0 - (excess-keyLow)/span)))
	}
	if alpha == 0 {
		return 0, 0, 0, 0
	}
	if excess <= 8.0 {
		return clampIntUint8(r), clampIntUint8(g), clampIntUint8(b), alpha
	}
	if keyColor == KeyColorMagenta {
		shift := int(math.Round(despillStrength * excess))
		return clampIntUint8(max(g, r-shift)), clampIntUint8(g), clampIntUint8(max(g, b-shift)), alpha
	}
	maxRB := max(r, b)
	limit := int(math.Round(float64(maxRB) + (1.0-despillStrength)*float64(g-maxRB)))
	return clampIntUint8(r), clampIntUint8(min(g, limit)), clampIntUint8(b), alpha
}

type bleedUpdate struct {
	x, y    int
	r, g, b uint8
}

// AlphaBleed iteratively extends opaque edge RGB into adjacent alpha==0 pixels
// to eliminate dark bilinear filtering halos.
func AlphaBleed(rgba *image.NRGBA, iterations int) *image.NRGBA {
	out := ToNRGBA(rgba)
	if iterations <= 0 {
		return out
	}
	w, h := out.Bounds().Dx(), out.Bounds().Dy()
	if w == 0 || h == 0 {
		return out
	}
	known := make([]bool, w*h)
	for y := 0; y < h; y++ {
		row := y * out.Stride
		kRow := y * w
		for x := 0; x < w; x++ {
			known[kRow+x] = out.Pix[row+x*4+3] > 0
		}
	}

	for iter := 0; iter < iterations; iter++ {
		updates := collectBleedUpdates(out, known, w, h)
		if len(updates) == 0 {
			break
		}
		for _, u := range updates {
			off := u.y*out.Stride + u.x*4
			out.Pix[off] = u.r
			out.Pix[off+1] = u.g
			out.Pix[off+2] = u.b
			out.Pix[off+3] = 0
			known[u.y*w+u.x] = true
		}
	}
	return out
}

func collectBleedUpdates(img *image.NRGBA, known []bool, w, h int) []bleedUpdate {
	var updates []bleedUpdate
	for y := 0; y < h; y++ {
		kRow := y * w
		for x := 0; x < w; x++ {
			if known[kRow+x] {
				continue
			}
			r, g, b, ok := averageKnownNeighbors(img, known, x, y, w, h)
			if ok {
				updates = append(updates, bleedUpdate{x: x, y: y, r: r, g: g, b: b})
			}
		}
	}
	return updates
}

func averageKnownNeighbors(img *image.NRGBA, known []bool, x, y, w, h int) (uint8, uint8, uint8, bool) {
	var sr, sg, sb, cnt int
	for dy := -1; dy <= 1; dy++ {
		ny := y + dy
		if ny < 0 || ny >= h {
			continue
		}
		kRow := ny * w
		pRow := ny * img.Stride
		for dx := -1; dx <= 1; dx++ {
			if dx == 0 && dy == 0 {
				continue
			}
			nx := x + dx
			if nx < 0 || nx >= w || !known[kRow+nx] {
				continue
			}
			off := pRow + nx*4
			sr += int(img.Pix[off])
			sg += int(img.Pix[off+1])
			sb += int(img.Pix[off+2])
			cnt++
		}
	}
	if cnt == 0 {
		return 0, 0, 0, false
	}
	fCnt := float64(cnt)
	return clampUint8(math.Round(float64(sr) / fCnt)),
		clampUint8(math.Round(float64(sg) / fCnt)),
		clampUint8(math.Round(float64(sb) / fCnt)),
		true
}

// RemoveIsolatedCornerWatermark clears small disconnected pixels in the bottom-right corner
// when that region is isolated from the main silhouette.
func RemoveIsolatedCornerWatermark(rgba *image.NRGBA, cornerFrac float64) *image.NRGBA {
	out := ToNRGBA(rgba)
	w, h := out.Bounds().Dx(), out.Bounds().Dy()
	if w == 0 || h == 0 {
		return out
	}
	if cornerFrac <= 0 {
		cornerFrac = 0.08
	}
	cw := max(1, int(float64(w)*cornerFrac))
	ch := max(1, int(float64(h)*cornerFrac))
	x0 := w - cw
	y0 := h - ch
	if isCornerConnected(out, x0, y0, w, h) {
		return out
	}
	for y := y0; y < h; y++ {
		row := y * out.Stride
		for x := x0; x < w; x++ {
			off := row + x*4
			out.Pix[off] = 0
			out.Pix[off+1] = 0
			out.Pix[off+2] = 0
			out.Pix[off+3] = 0
		}
	}
	return out
}

func isCornerConnected(img *image.NRGBA, x0, y0, w, h int) bool {
	if y0-2 >= 0 {
		row := (y0 - 2) * img.Stride
		for x := max(0, x0-2); x < w; x++ {
			if img.Pix[row+x*4+3] > 20 {
				return true
			}
		}
	}
	if x0-2 >= 0 {
		for y := max(0, y0-2); y < h; y++ {
			if img.Pix[y*img.Stride+(x0-2)*4+3] > 20 {
				return true
			}
		}
	}
	return false
}

// TightAlphaBBox returns the tight bounding rectangle of pixels with alpha > alphaCutoff.
func TightAlphaBBox(rgba *image.NRGBA, alphaCutoff uint8) (image.Rectangle, bool) {
	if rgba == nil {
		return image.Rectangle{}, false
	}
	b := rgba.Bounds()
	w, h := b.Dx(), b.Dy()
	minX, minY, maxX, maxY := w, h, -1, -1
	for y := 0; y < h; y++ {
		row := rgba.PixOffset(b.Min.X, b.Min.Y+y)
		for x := 0; x < w; x++ {
			if rgba.Pix[row+x*4+3] > alphaCutoff {
				minX = min(minX, x)
				minY = min(minY, y)
				maxX = max(maxX, x)
				maxY = max(maxY, y)
			}
		}
	}
	if maxX < minX || maxY < minY {
		return image.Rectangle{}, false
	}
	return image.Rect(minX, minY, maxX+1, maxY+1), true
}

// StripBorderSpecks clears isolated pixels that have <= 1 opaque 8-neighbor above alphaCutoff.
func StripBorderSpecks(cell *image.NRGBA, alphaCutoff uint8) *image.NRGBA {
	out := ToNRGBA(cell)
	w, h := out.Bounds().Dx(), out.Bounds().Dy()
	var toClear [][2]int
	for y := 0; y < h; y++ {
		row := y * out.Stride
		for x := 0; x < w; x++ {
			if out.Pix[row+x*4+3] <= alphaCutoff {
				continue
			}
			if countOpaqueNeighbors(out, x, y, w, h, alphaCutoff) <= 1 {
				toClear = append(toClear, [2]int{x, y})
			}
		}
	}
	for _, pt := range toClear {
		off := pt[1]*out.Stride + pt[0]*4
		out.Pix[off] = 0
		out.Pix[off+1] = 0
		out.Pix[off+2] = 0
		out.Pix[off+3] = 0
	}
	return out
}

func countOpaqueNeighbors(img *image.NRGBA, x, y, w, h int, alphaCutoff uint8) int {
	cnt := 0
	for dy := -1; dy <= 1; dy++ {
		ny := y + dy
		if ny < 0 || ny >= h {
			continue
		}
		row := ny * img.Stride
		for dx := -1; dx <= 1; dx++ {
			if dx == 0 && dy == 0 {
				continue
			}
			nx := x + dx
			if nx >= 0 && nx < w && img.Pix[row+nx*4+3] > alphaCutoff {
				cnt++
			}
		}
	}
	return cnt
}

// ShaveAlphaFrontier reduces alpha only on outermost frontier pixels adjacent to background
// without blurring interior regions.
func ShaveAlphaFrontier(rgba *image.NRGBA, passes int, bgAlpha, shaveStep uint8) *image.NRGBA {
	out := ToNRGBA(rgba)
	if passes <= 0 {
		return out
	}
	w, h := out.Bounds().Dx(), out.Bounds().Dy()
	for pass := 0; pass < passes; pass++ {
		frontier := collectAlphaFrontier(out, w, h, bgAlpha)
		if len(frontier) == 0 {
			break
		}
		for _, pt := range frontier {
			off := pt[1]*out.Stride + pt[0]*4
			na := int(out.Pix[off+3]) - int(shaveStep)
			if na <= 0 {
				out.Pix[off] = 0
				out.Pix[off+1] = 0
				out.Pix[off+2] = 0
				out.Pix[off+3] = 0
			} else {
				out.Pix[off+3] = clampIntUint8(na)
			}
		}
	}
	return out
}

func collectAlphaFrontier(img *image.NRGBA, w, h int, bgAlpha uint8) [][2]int {
	var frontier [][2]int
	for y := 0; y < h; y++ {
		row := y * img.Stride
		for x := 0; x < w; x++ {
			if img.Pix[row+x*4+3] <= bgAlpha {
				continue
			}
			if isFrontierPixel(img, x, y, w, h, bgAlpha) {
				frontier = append(frontier, [2]int{x, y})
			}
		}
	}
	return frontier
}

func isFrontierPixel(img *image.NRGBA, x, y, w, h int, bgAlpha uint8) bool {
	if x == 0 || x == w-1 || y == 0 || y == h-1 {
		return true
	}
	if img.Pix[y*img.Stride+(x-1)*4+3] <= bgAlpha {
		return true
	}
	if img.Pix[y*img.Stride+(x+1)*4+3] <= bgAlpha {
		return true
	}
	if img.Pix[(y-1)*img.Stride+x*4+3] <= bgAlpha {
		return true
	}
	return img.Pix[(y+1)*img.Stride+x*4+3] <= bgAlpha
}
