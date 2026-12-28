// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package uichrome

import (
	"image"
	"image/color"
	"math"
)

const lanczosRadius = 3.0

type resampleTap struct {
	index  int
	weight float64
}

type premulPixel struct {
	r float64
	g float64
	b float64
	a float64
}

// ResizeLanczos resizes src to dstW x dstH using a separable Lanczos-3 (a=3) filter
// in premultiplied-alpha space so transparent borders never pick up dark fringes.
func ResizeLanczos(src *image.NRGBA, dstW, dstH int) *image.NRGBA {
	if dstW <= 0 || dstH <= 0 {
		return image.NewNRGBA(image.Rect(0, 0, 0, 0))
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	if src == nil {
		return dst
	}
	bounds := src.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return dst
	}

	xTaps := buildLanczosTaps(srcW, dstW)
	yTaps := buildLanczosTaps(srcH, dstH)

	horiz := resampleHorizontal(src, bounds, dstW, xTaps)
	resampleVertical(horiz, dstW, dstH, yTaps, dst)
	return dst
}

func resampleHorizontal(src *image.NRGBA, bounds image.Rectangle, dstW int, xTaps [][]resampleTap) []premulPixel {
	srcH := bounds.Dy()
	horiz := make([]premulPixel, dstW*srcH)
	for sy := range srcH {
		rowOff := sy * dstW
		srcY := bounds.Min.Y + sy
		for dx := range dstW {
			var acc premulPixel
			for _, tap := range xTaps[dx] {
				px := src.NRGBAAt(bounds.Min.X+tap.index, srcY)
				a := float64(px.A) / 255.0
				w := tap.weight
				wa := w * a
				acc.r += (float64(px.R) / 255.0) * wa
				acc.g += (float64(px.G) / 255.0) * wa
				acc.b += (float64(px.B) / 255.0) * wa
				acc.a += wa
			}
			horiz[rowOff+dx] = acc
		}
	}
	return horiz
}

func resampleVertical(horiz []premulPixel, dstW, dstH int, yTaps [][]resampleTap, dst *image.NRGBA) {
	for dy := range dstH {
		taps := yTaps[dy]
		for dx := range dstW {
			var acc premulPixel
			for _, tap := range taps {
				p := horiz[tap.index*dstW+dx]
				w := tap.weight
				acc.r += p.r * w
				acc.g += p.g * w
				acc.b += p.b * w
				acc.a += p.a * w
			}
			dst.SetNRGBA(dx, dy, unpremultiplyToNRGBA(acc))
		}
	}
}

func unpremultiplyToNRGBA(p premulPixel) color.NRGBA {
	a := clamp01(p.a)
	if a <= 1e-6 {
		return color.NRGBA{R: 0, G: 0, B: 0, A: 0}
	}
	return color.NRGBA{
		R: clampByte(p.r / a),
		G: clampByte(p.g / a),
		B: clampByte(p.b / a),
		A: clampByte(a),
	}
}

func buildLanczosTaps(srcLen, dstLen int) [][]resampleTap {
	scale := float64(srcLen) / float64(dstLen)
	filterScale := math.Max(1.0, scale)
	support := lanczosRadius * filterScale
	rows := make([][]resampleTap, dstLen)

	for dstIdx := range dstLen {
		center := (float64(dstIdx)+0.5)*scale - 0.5
		left := int(math.Ceil(center - support))
		right := int(math.Floor(center + support))
		if left < 0 {
			left = 0
		}
		if right >= srcLen {
			right = srcLen - 1
		}
		rows[dstIdx] = computeTapRow(left, right, center, filterScale)
	}
	return rows
}

func computeTapRow(left, right int, center, filterScale float64) []resampleTap {
	if right < left {
		clamped := max(left, 0)
		return []resampleTap{{index: clamped, weight: 1.0}}
	}
	taps := make([]resampleTap, 0, right-left+1)
	sumW := 0.0
	for sx := left; sx <= right; sx++ {
		w := lanczos3((float64(sx) - center) / filterScale)
		if w == 0 {
			continue
		}
		taps = append(taps, resampleTap{index: sx, weight: w})
		sumW += w
	}
	if len(taps) == 0 || math.Abs(sumW) < 1e-12 {
		nearest := max(int(math.Round(center)), left)
		nearest = min(nearest, right)
		return []resampleTap{{index: nearest, weight: 1.0}}
	}
	inv := 1.0 / sumW
	for i := range taps {
		taps[i].weight *= inv
	}
	return taps
}

func lanczos3(x float64) float64 {
	x = math.Abs(x)
	if x < 1e-9 {
		return 1.0
	}
	if x >= lanczosRadius {
		return 0.0
	}
	px := math.Pi * x
	return (math.Sin(px) / px) * (math.Sin(px/lanczosRadius) / (px / lanczosRadius))
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clampByte(v float64) uint8 {
	n := int(math.Round(clamp01(v) * 255.0))
	if n < 0 {
		return 0
	}
	if n > 255 {
		return 255
	}
	return uint8(n)
}
