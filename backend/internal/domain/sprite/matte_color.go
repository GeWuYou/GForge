// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"fmt"
	"image"
	"math"
)

type kernelTap struct {
	idx    int
	weight float64
}

func lanczos3(x float64) float64 {
	x = math.Abs(x)
	if x < 1e-8 {
		return 1.0
	}
	if x >= 3.0 {
		return 0.0
	}
	pix := math.Pi * x
	return (math.Sin(pix) / pix) * (math.Sin(pix/3.0) / (pix / 3.0))
}

func buildLanczosTaps(srcLen, dstLen int) [][]kernelTap {
	scale := float64(srcLen) / float64(dstLen)
	filterScale := math.Max(1.0, scale)
	support := 3.0 * filterScale
	taps := make([][]kernelTap, dstLen)

	for dst := 0; dst < dstLen; dst++ {
		center := (float64(dst)+0.5)*scale - 0.5
		left := int(math.Floor(center - support))
		right := int(math.Ceil(center + support))
		row := make([]kernelTap, 0, right-left+1)
		sumW := 0.0
		for i := left; i <= right; i++ {
			w := lanczos3((float64(i) - center) / filterScale)
			if w == 0 {
				continue
			}
			row = append(row, kernelTap{idx: max(0, min(srcLen-1, i)), weight: w})
			sumW += w
		}
		if sumW > 0 {
			inv := 1.0 / sumW
			for k := range row {
				row[k].weight *= inv
			}
		} else {
			row = append(row, kernelTap{idx: max(0, min(srcLen-1, int(math.Round(center)))), weight: 1.0})
		}
		taps[dst] = row
	}
	return taps
}

// ResizeLanczos resizes an NRGBA image using a separable premultiplied-alpha Lanczos-3 filter.
func ResizeLanczos(src *image.NRGBA, dstW, dstH int) *image.NRGBA {
	if src == nil || dstW <= 0 || dstH <= 0 {
		return image.NewNRGBA(image.Rectangle{})
	}
	b := src.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	if srcW == 0 || srcH == 0 {
		return image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	}
	if srcW == dstW && srcH == dstH {
		return ToNRGBA(src)
	}

	tmp := lanczosHorizPass(src, b, dstW, srcH, buildLanczosTaps(srcW, dstW))
	return lanczosVertPass(tmp, dstW, dstH, buildLanczosTaps(srcH, dstH))
}

func lanczosHorizPass(src *image.NRGBA, b image.Rectangle, dstW, srcH int, xTaps [][]kernelTap) []float64 {
	tmp := make([]float64, dstW*srcH*4)
	for y := 0; y < srcH; y++ {
		srcRow := src.PixOffset(b.Min.X, b.Min.Y+y)
		tmpRow := y * dstW * 4
		for x := 0; x < dstW; x++ {
			var pr, pg, pb, pa float64
			for _, tap := range xTaps[x] {
				off := srcRow + tap.idx*4
				wa := tap.weight * (float64(src.Pix[off+3]) / 255.0)
				pr += float64(src.Pix[off]) * wa
				pg += float64(src.Pix[off+1]) * wa
				pb += float64(src.Pix[off+2]) * wa
				pa += wa
			}
			tOff := tmpRow + x*4
			tmp[tOff] = pr
			tmp[tOff+1] = pg
			tmp[tOff+2] = pb
			tmp[tOff+3] = pa
		}
	}
	return tmp
}

func lanczosVertPass(tmp []float64, dstW, dstH int, yTaps [][]kernelTap) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	for y := 0; y < dstH; y++ {
		dstRow := y * dst.Stride
		taps := yTaps[y]
		for x := 0; x < dstW; x++ {
			var pr, pg, pb, pa float64
			for _, tap := range taps {
				tOff := (tap.idx*dstW + x) * 4
				pr += tmp[tOff] * tap.weight
				pg += tmp[tOff+1] * tap.weight
				pb += tmp[tOff+2] * tap.weight
				pa += tmp[tOff+3] * tap.weight
			}
			a := math.Max(0.0, math.Min(1.0, pa))
			if a <= 1e-6 {
				continue
			}
			dOff := dstRow + x*4
			dst.Pix[dOff] = clampUint8(math.Round(pr / a))
			dst.Pix[dOff+1] = clampUint8(math.Round(pg / a))
			dst.Pix[dOff+2] = clampUint8(math.Round(pb / a))
			dst.Pix[dOff+3] = clampUint8(math.Round(a * 255.0))
		}
	}
	return dst
}

// DoubleBackgroundMatte recovers exact semi-transparent RGBA from identical pure-black and
// pure-white background renders.
func DoubleBackgroundMatte(blackImg, whiteImg image.Image, opts DoubleBgMatteOptions) (*image.NRGBA, error) {
	if blackImg == nil || whiteImg == nil {
		return nil, fmt.Errorf("double background matte requires both black and white images")
	}
	bRGBA := ToNRGBA(blackImg)
	wRGBA := ToNRGBA(whiteImg)
	w, h := bRGBA.Bounds().Dx(), bRGBA.Bounds().Dy()
	if w != wRGBA.Bounds().Dx() || h != wRGBA.Bounds().Dy() {
		return nil, fmt.Errorf(
			"dimension mismatch: black=%dx%d vs white=%dx%d",
			w, h, wRGBA.Bounds().Dx(), wRGBA.Bounds().Dy(),
		)
	}
	if opts.Tolerance == 0 && opts.EdgeContrast == 0 {
		opts.Tolerance = 50.0
		opts.EdgeContrast = 50.0
	}

	out := recoverDoubleBgImage(bRGBA, wRGBA, w, h, 0.5+opts.Tolerance/100.0, 0.5+opts.EdgeContrast/100.0)
	if opts.FrontierErodePasses > 0 {
		out = ShaveAlphaFrontier(out, opts.FrontierErodePasses, 10, 24)
	}
	if opts.CropTight {
		cropped, err := cropAndPadMatte(out, opts.Pad)
		if err != nil {
			return nil, err
		}
		out = cropped
	}
	if opts.BleedPx > 0 {
		out = AlphaBleed(out, opts.BleedPx)
	}
	return out, nil
}

func recoverDoubleBgImage(bRGBA, wRGBA *image.NRGBA, w, h int, tolScale, gamma float64) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		bRow := y * bRGBA.Stride
		wRow := y * wRGBA.Stride
		dRow := y * out.Stride
		for x := 0; x < w; x++ {
			rb, gb, bb := bRGBA.Pix[bRow+x*4], bRGBA.Pix[bRow+x*4+1], bRGBA.Pix[bRow+x*4+2]
			rw, gw, bw := wRGBA.Pix[wRow+x*4], wRGBA.Pix[wRow+x*4+1], wRGBA.Pix[wRow+x*4+2]
			r, g, b, a := recoverMattePixel(rb, gb, bb, rw, gw, bw, tolScale, gamma)
			dOff := dRow + x*4
			out.Pix[dOff] = r
			out.Pix[dOff+1] = g
			out.Pix[dOff+2] = b
			out.Pix[dOff+3] = a
		}
	}
	return out
}

func cropAndPadMatte(img *image.NRGBA, pad int) (*image.NRGBA, error) {
	bbox, ok := TightAlphaBBox(img, 8)
	if !ok {
		return nil, fmt.Errorf("no opaque foreground pixels recovered from double-background matte")
	}
	cropped := cropNRGBA(img, bbox)
	if pad <= 0 {
		return cropped, nil
	}
	canvas := image.NewNRGBA(image.Rect(0, 0, cropped.Bounds().Dx()+pad*2, cropped.Bounds().Dy()+pad*2))
	pasteNRGBA(canvas, cropped, pad, pad)
	return canvas, nil
}

func recoverMattePixel(rb, gb, bb, rw, gw, bw uint8, tolScale, gamma float64) (uint8, uint8, uint8, uint8) {
	diff := float64((int(rw)-int(rb))+(int(gw)-int(gb))+(int(bw)-int(bb))) / 3.0
	alphaF := math.Max(0.0, math.Min(255.0, 255.0-diff*tolScale))
	if alphaF <= 0.0 {
		return 0, 0, 0, 0
	}
	alpha := int(math.Round(255.0 * math.Pow(alphaF/255.0, gamma)))
	if alpha <= 0 {
		return 0, 0, 0, 0
	}
	inv := 255.0 / float64(alpha)
	return clampUint8(math.Round(float64(rb) * inv)),
		clampUint8(math.Round(float64(gb) * inv)),
		clampUint8(math.Round(float64(bb) * inv)),
		clampIntUint8(alpha)
}

// RecolorFaction remaps cyan glow accents and subtly tints armor toward teamRGB.
func RecolorFaction(rgba *image.NRGBA, teamRGB [3]uint8) *image.NRGBA {
	src := ToNRGBA(rgba)
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))

	tr := float64(teamRGB[0]) / 255.0
	tg := float64(teamRGB[1]) / 255.0
	tb := float64(teamRGB[2]) / 255.0
	teamH, teamS, _ := rgbToHSV(tr, tg, tb)
	steel := [3]float64{
		0.14*0.55 + tr*0.45,
		0.17*0.55 + tg*0.45,
		0.22*0.55 + tb*0.45,
	}

	for y := 0; y < h; y++ {
		sRow := y * src.Stride
		dRow := y * out.Stride
		for x := 0; x < w; x++ {
			sOff := sRow + x*4
			a := src.Pix[sOff+3]
			if a == 0 {
				continue
			}
			nr, ng, nb := recolorFactionPixel(
				float64(src.Pix[sOff])/255.0,
				float64(src.Pix[sOff+1])/255.0,
				float64(src.Pix[sOff+2])/255.0,
				teamH, teamS, steel,
			)
			dOff := dRow + x*4
			out.Pix[dOff] = clampUint8(math.Round(nr * 255.0))
			out.Pix[dOff+1] = clampUint8(math.Round(ng * 255.0))
			out.Pix[dOff+2] = clampUint8(math.Round(nb * 255.0))
			out.Pix[dOff+3] = a
		}
	}
	return out
}

func recolorFactionPixel(r, g, b, teamH, teamS float64, steel [3]float64) (float64, float64, float64) {
	hv, sv, vv := rgbToHSV(r, g, b)
	glowW := 0.0
	if hv >= 0.42 && hv <= 0.64 && sv >= 0.22 && vv >= 0.20 {
		hueW := math.Max(0.0, math.Min(1.0, 1.35-math.Abs(hv-0.52)/0.12))
		satW := math.Max(0.0, math.Min(1.0, (sv-0.20)/0.30))
		glowW = hueW * satW
	} else if vv > 0.82 && (b+g) > (2.0*r+0.16) {
		glowW = 0.85
	}

	nr, ng, nb := r, g, b
	if glowW > 0.01 {
		newS := sv*(1.0-glowW) + math.Max(sv, teamS*0.96)*glowW
		newV := math.Min(1.0, vv*(1.0+0.10*glowW))
		rr, gg, bb := hsvToRGB(teamH, newS, newV)
		nr = r*(1.0-glowW) + rr*glowW
		ng = g*(1.0-glowW) + gg*glowW
		nb = b*(1.0-glowW) + bb*glowW
	}

	armorW := 1.0 - glowW
	if armorW > 0.01 {
		baseTint := 0.26
		if vv < 0.35 {
			baseTint = 0.14
		}
		tintAmt := baseTint * armorW
		nr = nr*(1.0-tintAmt) + steel[0]*tintAmt
		ng = ng*(1.0-tintAmt) + steel[1]*tintAmt
		nb = nb*(1.0-tintAmt) + steel[2]*tintAmt
	}
	return nr, ng, nb
}

func rgbToHSV(r, g, b float64) (float64, float64, float64) {
	maxC := math.Max(r, math.Max(g, b))
	minC := math.Min(r, math.Min(g, b))
	v := maxC
	if minC == maxC {
		return 0, 0, v
	}
	diff := maxC - minC
	s := diff / maxC
	var h float64
	switch maxC {
	case r:
		h = (g - b) / diff
	case g:
		h = 2.0 + (b-r)/diff
	default:
		h = 4.0 + (r-g)/diff
	}
	h = math.Mod(h/6.0, 1.0)
	if h < 0 {
		h += 1.0
	}
	return h, s, v
}

func hsvToRGB(h, s, v float64) (float64, float64, float64) {
	if s == 0 {
		return v, v, v
	}
	i := int(math.Floor(h * 6.0))
	f := h*6.0 - float64(i)
	p := v * (1.0 - s)
	q := v * (1.0 - s*f)
	t := v * (1.0 - s*(1.0-f))
	switch i % 6 {
	case 0:
		return v, t, p
	case 1:
		return q, v, p
	case 2:
		return p, v, t
	case 3:
		return p, q, v
	case 4:
		return t, p, v
	default:
		return v, p, q
	}
}

func clampUint8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v)
}

func clampIntUint8(v int) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v)
}

func cropNRGBA(src *image.NRGBA, rect image.Rectangle) *image.NRGBA {
	b := src.Bounds()
	r := rect.Add(b.Min).Intersect(b)
	w, h := r.Dx(), r.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	rowBytes := w * 4
	for y := 0; y < h; y++ {
		sOff := src.PixOffset(r.Min.X, r.Min.Y+y)
		dOff := y * out.Stride
		copy(out.Pix[dOff:dOff+rowBytes], src.Pix[sOff:sOff+rowBytes])
	}
	return out
}

func pasteNRGBA(dst, src *image.NRGBA, dx, dy int) {
	db := dst.Bounds()
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	dw, dh := db.Dx(), db.Dy()
	for y := 0; y < sh; y++ {
		ty := dy + y
		if ty < 0 || ty >= dh {
			continue
		}
		sRow := src.PixOffset(sb.Min.X, sb.Min.Y+y)
		dRow := dst.PixOffset(db.Min.X, db.Min.Y+ty)
		for x := 0; x < sw; x++ {
			tx := dx + x
			if tx < 0 || tx >= dw {
				continue
			}
			copy(dst.Pix[dRow+tx*4:dRow+tx*4+4], src.Pix[sRow+x*4:sRow+x*4+4])
		}
	}
}
