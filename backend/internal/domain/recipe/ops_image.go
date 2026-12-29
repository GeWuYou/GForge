// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package recipe

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
)

func execSourceImage(ctx context.Context, node RecipeNode, inDigests map[string]string, env ExecutionEnv) (nodeState, error) {
	relPath := paramString(node.Params, "path", "")
	if strings.TrimSpace(relPath) == "" {
		return nodeState{}, domain.InvalidInputError("source_image requires params.path", nil)
	}
	if env.LoadImage == nil {
		return nodeState{}, domain.InvalidInputError("ExecutionEnv.LoadImage is required for source_image", nil)
	}
	img, srcDigest, err := env.LoadImage(ctx, relPath)
	if err != nil {
		return nodeState{}, err
	}
	if img == nil {
		return nodeState{}, domain.InvalidInputError(fmt.Sprintf("loaded nil image for %q", relPath), nil)
	}
	nrgba := sprite.ToNRGBA(img)
	return nodeState{
		img:    nrgba,
		digest: ComputeNodeDigest(node, inDigests, srcDigest),
		metadata: map[string]any{
			"path":         relPath,
			"sourceDigest": srcDigest,
		},
	}, nil
}

func requireInputImage(inImgs map[string]*image.NRGBA, port string) (*image.NRGBA, error) {
	img := inImgs[port]
	if img == nil {
		return nil, domain.InvalidInputError(fmt.Sprintf("missing required input image on port %q", port), nil)
	}
	return img, nil
}

func execChromaKey(node RecipeNode, inImgs map[string]*image.NRGBA, inDigests map[string]string) (nodeState, error) {
	src, err := requireInputImage(inImgs, "in")
	if err != nil {
		return nodeState{}, err
	}
	keyColor := strings.ToLower(paramString(node.Params, "keyColor", sprite.KeyColorGreen))
	keyLow := paramFloat(node.Params, "keyLow", 24.0)
	keyHigh := paramFloat(node.Params, "keyHigh", 88.0)
	despill := paramFloat(node.Params, "despillStrength", 0.7)
	bleed := paramInt(node.Params, "alphaBleed", 2)

	out := sprite.ChromaKeyAndDespill(src, keyLow, keyHigh, despill, keyColor)
	if bleed > 0 {
		out = sprite.AlphaBleed(out, min(bleed, 16))
	}
	return nodeState{
		img:    out,
		digest: ComputeNodeDigest(node, inDigests, ""),
	}, nil
}

func execCropTrim(node RecipeNode, inImgs map[string]*image.NRGBA, inDigests map[string]string) (nodeState, error) {
	src, err := requireInputImage(inImgs, "in")
	if err != nil {
		return nodeState{}, err
	}
	cutoff := clampByteInt(paramInt(node.Params, "alphaCutoff", 8))
	pad := max(0, paramInt(node.Params, "padding", 0))

	bbox, ok := sprite.TightAlphaBBox(src, cutoff)
	if !ok {
		return nodeState{
			img:    sprite.ToNRGBA(src),
			digest: ComputeNodeDigest(node, inDigests, ""),
			metadata: map[string]any{
				"trimmed": false,
			},
		}, nil
	}
	outW := bbox.Dx() + 2*pad
	outH := bbox.Dy() + 2*pad
	if err := domain.ValidateImageDimensions(outW, outH); err != nil {
		return nodeState{}, err
	}
	dst := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	for y := range bbox.Dy() {
		sRow := (bbox.Min.Y + y) * src.Stride
		dRow := (y + pad) * dst.Stride
		copy(dst.Pix[dRow+pad*4:dRow+(pad+bbox.Dx())*4], src.Pix[sRow+bbox.Min.X*4:sRow+bbox.Max.X*4])
	}
	return nodeState{
		img:    dst,
		digest: ComputeNodeDigest(node, inDigests, ""),
		metadata: map[string]any{
			"trimmed": true,
			"cropX":   bbox.Min.X,
			"cropY":   bbox.Min.Y,
			"cropW":   bbox.Dx(),
			"cropH":   bbox.Dy(),
		},
	}, nil
}

func execResize(node RecipeNode, inImgs map[string]*image.NRGBA, inDigests map[string]string, bilinear bool) (nodeState, error) {
	src, err := requireInputImage(inImgs, "in")
	if err != nil {
		return nodeState{}, err
	}
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	tw := paramInt(node.Params, "width", 0)
	th := paramInt(node.Params, "height", 0)
	scale := paramFloat(node.Params, "scale", 0)
	if tw <= 0 && th <= 0 {
		if scale <= 0 {
			scale = 1.0
		}
		tw = max(1, int(math.Round(float64(sw)*scale)))
		th = max(1, int(math.Round(float64(sh)*scale)))
	} else if tw <= 0 {
		tw = max(1, int(math.Round(float64(sw)*float64(th)/float64(sh))))
	} else if th <= 0 {
		th = max(1, int(math.Round(float64(sh)*float64(tw)/float64(sw))))
	}
	if err := domain.ValidateImageDimensions(tw, th); err != nil {
		return nodeState{}, err
	}

	var dst *image.NRGBA
	if bilinear {
		dst = resizeBilinearNRGBA(src, tw, th)
	} else {
		dst = resizeNearestNRGBA(src, tw, th)
	}
	return nodeState{
		img:    dst,
		digest: ComputeNodeDigest(node, inDigests, ""),
	}, nil
}

func resizeNearestNRGBA(src *image.NRGBA, tw, th int) *image.NRGBA {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, tw, th))
	for y := range th {
		sy := min(sh-1, y*sh/th)
		sRow := sy * src.Stride
		dRow := y * dst.Stride
		for x := range tw {
			sx := min(sw-1, x*sw/tw)
			sOff := sRow + sx*4
			dOff := dRow + x*4
			dst.Pix[dOff] = src.Pix[sOff]
			dst.Pix[dOff+1] = src.Pix[sOff+1]
			dst.Pix[dOff+2] = src.Pix[sOff+2]
			dst.Pix[dOff+3] = src.Pix[sOff+3]
		}
	}
	return dst
}

func resizeBilinearNRGBA(src *image.NRGBA, tw, th int) *image.NRGBA {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, tw, th))
	xRatio := float64(sw) / float64(tw)
	yRatio := float64(sh) / float64(th)

	for y := range th {
		fy := (float64(y)+0.5)*yRatio - 0.5
		y0 := max(0, min(sh-1, int(math.Floor(fy))))
		y1 := min(sh-1, y0+1)
		wy := max(0.0, min(1.0, fy-float64(y0)))
		for x := range tw {
			fx := (float64(x)+0.5)*xRatio - 0.5
			x0 := max(0, min(sw-1, int(math.Floor(fx))))
			x1 := min(sw-1, x0+1)
			wx := max(0.0, min(1.0, fx-float64(x0)))
			dst.SetNRGBA(x, y, samplePremulBilinear(src, x0, y0, x1, y1, wx, wy))
		}
	}
	return dst
}

func samplePremulBilinear(src *image.NRGBA, x0, y0, x1, y1 int, wx, wy float64) color.NRGBA {
	weights := [4]float64{(1 - wx) * (1 - wy), wx * (1 - wy), (1 - wx) * wy, wx * wy}
	coords := [4][2]int{{x0, y0}, {x1, y0}, {x0, y1}, {x1, y1}}
	var pr, pg, pb, pa float64
	for i, pt := range coords {
		off := pt[1]*src.Stride + pt[0]*4
		a := float64(src.Pix[off+3]) / 255.0
		w := weights[i]
		pr += float64(src.Pix[off]) * a * w
		pg += float64(src.Pix[off+1]) * a * w
		pb += float64(src.Pix[off+2]) * a * w
		pa += a * w
	}
	if pa <= 1e-6 {
		return color.NRGBA{}
	}
	return color.NRGBA{
		R: clampByteFloat(pr / pa),
		G: clampByteFloat(pg / pa),
		B: clampByteFloat(pb / pa),
		A: clampByteFloat(pa * 255.0),
	}
}

func execOutline(node RecipeNode, inImgs map[string]*image.NRGBA, inDigests map[string]string) (nodeState, error) {
	src, err := requireInputImage(inImgs, "in")
	if err != nil {
		return nodeState{}, err
	}
	hexStr := paramString(node.Params, "color", "#14141C")
	rgb, err := palette.ParseHex(hexStr)
	if err != nil {
		return nodeState{}, err
	}
	outlineColor := color.NRGBA{
		R: clampByteFloat(rgb.R * 255.0),
		G: clampByteFloat(rgb.G * 255.0),
		B: clampByteFloat(rgb.B * 255.0),
		A: 255,
	}
	thickness := max(1, min(16, paramInt(node.Params, "thickness", 1)))
	cutoff := clampByteInt(paramInt(node.Params, "alphaCutoff", 16))
	eightConn := paramInt(node.Params, "connectivity", 8) != 4

	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dst := sprite.ToNRGBA(src)
	rSq := thickness * thickness
	for y := range h {
		for x := range w {
			if src.Pix[y*src.Stride+x*4+3] >= cutoff {
				continue
			}
			if hasOpaqueWithinRadius(src, x, y, w, h, thickness, rSq, cutoff, eightConn) {
				dst.SetNRGBA(x, y, outlineColor)
			}
		}
	}
	return nodeState{
		img:    dst,
		digest: ComputeNodeDigest(node, inDigests, ""),
	}, nil
}

func hasOpaqueWithinRadius(src *image.NRGBA, cx, cy, w, h, rad, rSq int, cutoff uint8, eightConn bool) bool {
	for dy := -rad; dy <= rad; dy++ {
		ny := cy + dy
		if ny < 0 || ny >= h {
			continue
		}
		row := ny * src.Stride
		for dx := -rad; dx <= rad; dx++ {
			if dx == 0 && dy == 0 {
				continue
			}
			if !eightConn && absInt(dx)+absInt(dy) > rad {
				continue
			}
			if eightConn && dx*dx+dy*dy > rSq {
				continue
			}
			nx := cx + dx
			if nx >= 0 && nx < w && src.Pix[row+nx*4+3] >= cutoff {
				return true
			}
		}
	}
	return false
}

func execComposite(node RecipeNode, inImgs map[string]*image.NRGBA, inDigests map[string]string) (nodeState, error) {
	base, err := requireInputImage(inImgs, "base")
	if err != nil {
		return nodeState{}, err
	}
	overlay, err := requireInputImage(inImgs, "overlay")
	if err != nil {
		return nodeState{}, err
	}
	mode := strings.ToLower(paramString(node.Params, "mode", "over"))
	switch mode {
	case "over", "multiply", "add":
	default:
		return nodeState{}, domain.InvalidInputError(fmt.Sprintf("unsupported composite mode %q (expected: over|multiply|add)", mode), nil)
	}
	opacity := max(0.0, min(1.0, paramFloat(node.Params, "opacity", 1.0)))
	offX := paramInt(node.Params, "offsetX", 0)
	offY := paramInt(node.Params, "offsetY", 0)

	bw, bh := base.Bounds().Dx(), base.Bounds().Dy()
	ow, oh := overlay.Bounds().Dx(), overlay.Bounds().Dy()
	dst := sprite.ToNRGBA(base)

	for oy := range oh {
		dy := oy + offY
		if dy < 0 || dy >= bh {
			continue
		}
		for ox := range ow {
			dx := ox + offX
			if dx < 0 || dx >= bw {
				continue
			}
			bCol := dst.NRGBAAt(dx, dy)
			oCol := overlay.NRGBAAt(ox, oy)
			dst.SetNRGBA(dx, dy, blendPixel(bCol, oCol, mode, opacity))
		}
	}
	return nodeState{
		img:    dst,
		digest: ComputeNodeDigest(node, inDigests, ""),
	}, nil
}

func blendPixel(dst, src color.NRGBA, mode string, opacity float64) color.NRGBA {
	sa := (float64(src.A) / 255.0) * opacity
	if sa <= 0 {
		return dst
	}
	da := float64(dst.A) / 255.0
	sr, sg, sb := float64(src.R)/255.0, float64(src.G)/255.0, float64(src.B)/255.0
	dr, dg, db := float64(dst.R)/255.0, float64(dst.G)/255.0, float64(dst.B)/255.0

	var br, bg, bb float64
	switch mode {
	case "multiply":
		br, bg, bb = dr*sr, dg*sg, db*sb
	case "add":
		br, bg, bb = min(1.0, dr+sr), min(1.0, dg+sg), min(1.0, db+sb)
	default:
		br, bg, bb = sr, sg, sb
	}

	outA := sa + da*(1.0-sa)
	if outA <= 1e-6 {
		return color.NRGBA{}
	}
	outR := (br*sa + dr*da*(1.0-sa)) / outA
	outG := (bg*sa + dg*da*(1.0-sa)) / outA
	outB := (bb*sa + db*da*(1.0-sa)) / outA
	return color.NRGBA{
		R: clampByteFloat(outR * 255.0),
		G: clampByteFloat(outG * 255.0),
		B: clampByteFloat(outB * 255.0),
		A: clampByteFloat(outA * 255.0),
	}
}

func execFlipMirror(node RecipeNode, inImgs map[string]*image.NRGBA, inDigests map[string]string) (nodeState, error) {
	src, err := requireInputImage(inImgs, "in")
	if err != nil {
		return nodeState{}, err
	}
	flipH := paramBool(node.Params, "horizontal", true)
	flipV := paramBool(node.Params, "vertical", false)
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		sy := y
		if flipV {
			sy = h - 1 - y
		}
		for x := range w {
			sx := x
			if flipH {
				sx = w - 1 - x
			}
			dst.SetNRGBA(x, y, src.NRGBAAt(sx, sy))
		}
	}
	return nodeState{
		img:    dst,
		digest: ComputeNodeDigest(node, inDigests, ""),
	}, nil
}

func execSpritesheetGrid(node RecipeNode, inImgs map[string]*image.NRGBA, inDigests map[string]string) (nodeState, error) {
	src, err := requireInputImage(inImgs, "in")
	if err != nil {
		return nodeState{}, err
	}
	cols := max(1, paramInt(node.Params, "cols", 1))
	rows := max(1, paramInt(node.Params, "rows", 1))
	pad := max(0, paramInt(node.Params, "padding", 0))
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	cellW := paramInt(node.Params, "cellWidth", max(1, sw/cols))
	cellH := paramInt(node.Params, "cellHeight", max(1, sh/rows))

	outW := cols * (cellW + 2*pad)
	outH := rows * (cellH + 2*pad)
	if err := domain.ValidateImageDimensions(outW, outH); err != nil {
		return nodeState{}, err
	}
	srcCellW := max(1, sw/cols)
	srcCellH := max(1, sh/rows)
	dst := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	for r := range rows {
		for c := range cols {
			dx0 := c*(cellW+2*pad) + pad + max(0, (cellW-srcCellW)/2)
			dy0 := r*(cellH+2*pad) + pad + max(0, (cellH-srcCellH)/2)
			copyW := min(cellW, srcCellW)
			copyH := min(cellH, srcCellH)
			sx0 := c * srcCellW
			sy0 := r * srcCellH
			for y := range copyH {
				for x := range copyW {
					if sx0+x < sw && sy0+y < sh {
						dst.SetNRGBA(dx0+x, dy0+y, src.NRGBAAt(sx0+x, sy0+y))
					}
				}
			}
		}
	}
	return nodeState{
		img:    dst,
		digest: ComputeNodeDigest(node, inDigests, ""),
		metadata: map[string]any{
			"cols":       cols,
			"rows":       rows,
			"cellWidth":  cellW,
			"cellHeight": cellH,
			"frameCount": cols * rows,
		},
	}, nil
}

func execAuditLayers(node RecipeNode, inImgs map[string]*image.NRGBA, inDigests map[string]string) (nodeState, error) {
	src, err := requireInputImage(inImgs, "in")
	if err != nil {
		return nodeState{}, err
	}
	opts := sprite.DefaultLayerAuditOptions()
	if v, ok := node.Params["maxBlackCore"]; ok {
		opts.MaxBlackCore = anyToInt(v, opts.MaxBlackCore)
	}
	if v, ok := node.Params["maxOrphanPx"]; ok {
		opts.MaxOrphanPx = anyToInt(v, opts.MaxOrphanPx)
	}
	if v, ok := node.Params["checkDarkHalo"]; ok {
		opts.CheckDarkHalo = anyToBool(v, opts.CheckDarkHalo)
	}
	rep, err := sprite.AuditLayerIntegrity(src, nil, opts)
	if err != nil {
		return nodeState{}, err
	}
	raw, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return nodeState{}, err
	}
	return nodeState{
		img:        sprite.ToNRGBA(src),
		digest:     ComputeNodeDigest(node, inDigests, ""),
		reportJSON: append(raw, '\n'),
		auditFail:  !rep.Passed,
		metadata: map[string]any{
			"passed":        rep.Passed,
			"s1BlackCorePx": rep.S1BlackCorePx,
			"s2OrphanPx":    rep.S2OrphanPx,
			"s4OpaquePx":    rep.S4OpaquePx,
			"s5DarkHaloPx":  rep.S5DarkHaloPx,
			"failures":      rep.Failures,
		},
	}, nil
}
