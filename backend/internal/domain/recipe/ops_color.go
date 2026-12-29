// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package recipe

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/palette"
)

// bayer4x4 is the normalized 4x4 Bayer ordered dithering threshold matrix in [-0.5, +0.5].
var bayer4x4 = [4][4]float64{
	{-0.46875, +0.03125, -0.34375, +0.15625},
	{+0.28125, -0.21875, +0.40625, -0.09375},
	{-0.28125, +0.21875, -0.40625, +0.09375},
	{+0.46875, -0.03125, +0.34375, -0.15625},
}

type paletteTargetEntry struct {
	lab  palette.OKLab
	rgba color.NRGBA
}

func execPaletteRemap(
	ctx context.Context,
	node RecipeNode,
	inImgs map[string]*image.NRGBA,
	inDigests map[string]string,
	env ExecutionEnv,
) (nodeState, error) {
	src, err := requireInputImage(inImgs, "in")
	if err != nil {
		return nodeState{}, err
	}
	hexList, err := resolveRemapHexColors(ctx, node.Params, env)
	if err != nil {
		return nodeState{}, err
	}
	if len(hexList) == 0 {
		return nodeState{}, domain.InvalidInputError("palette_remap requires params.colors or params.paletteId", nil)
	}

	targets := make([]paletteTargetEntry, 0, len(hexList))
	for _, h := range hexList {
		rgb, pErr := palette.ParseHex(h)
		if pErr != nil {
			return nodeState{}, pErr
		}
		lin := palette.LinearRGB{
			R: palette.SRGBToLinear(rgb.R),
			G: palette.SRGBToLinear(rgb.G),
			B: palette.SRGBToLinear(rgb.B),
		}
		targets = append(targets, paletteTargetEntry{
			lab: palette.LinearSRGBToOKLab(lin),
			rgba: color.NRGBA{
				R: clampByteFloat(rgb.R * 255.0),
				G: clampByteFloat(rgb.G * 255.0),
				B: clampByteFloat(rgb.B * 255.0),
				A: 255,
			},
		})
	}

	ditherMode := strings.ToLower(paramString(node.Params, "dither", "none"))
	useBayer := ditherMode == "bayer4"
	ditherStrength := max(0.0, min(0.5, paramFloat(node.Params, "ditherStrength", 0.08)))

	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := src.NRGBAAt(x, y)
			if c.A == 0 {
				continue
			}
			lin := palette.LinearRGB{
				R: palette.SRGBToLinear(float64(c.R) / 255.0),
				G: palette.SRGBToLinear(float64(c.G) / 255.0),
				B: palette.SRGBToLinear(float64(c.B) / 255.0),
			}
			lab := palette.LinearSRGBToOKLab(lin)
			if useBayer {
				lab.L = max(0.0, min(1.0, lab.L+bayer4x4[y&3][x&3]*ditherStrength))
			}
			matched := nearestPaletteEntry(lab, targets)
			dst.SetNRGBA(x, y, color.NRGBA{R: matched.R, G: matched.G, B: matched.B, A: c.A})
		}
	}

	palSum := sha256.Sum256([]byte(strings.Join(hexList, ",")))
	return nodeState{
		img:    dst,
		digest: ComputeNodeDigest(node, inDigests, hex.EncodeToString(palSum[:])),
		metadata: map[string]any{
			"colorCount": len(targets),
			"dither":     ditherMode,
		},
	}, nil
}

func resolveRemapHexColors(ctx context.Context, params map[string]any, env ExecutionEnv) ([]string, error) {
	if raw, ok := params["colors"]; ok {
		switch list := raw.(type) {
		case []string:
			if len(list) > 0 {
				return list, nil
			}
		case []any:
			out := make([]string, 0, len(list))
			for _, item := range list {
				if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
					out = append(out, strings.TrimSpace(s))
				}
			}
			if len(out) > 0 {
				return out, nil
			}
		}
	}
	palID := paramString(params, "paletteId", "")
	if palID != "" && env.LoadPalette != nil {
		return env.LoadPalette(ctx, palID)
	}
	return nil, nil
}

func nearestPaletteEntry(lab palette.OKLab, entries []paletteTargetEntry) color.NRGBA {
	best := entries[0].rgba
	bestD := math.MaxFloat64
	for _, e := range entries {
		if d := palette.OKLabDistance(lab, e.lab); d < bestD {
			bestD = d
			best = e.rgba
		}
	}
	return best
}

func execColorAdjust(node RecipeNode, inImgs map[string]*image.NRGBA, inDigests map[string]string) (nodeState, error) {
	src, err := requireInputImage(inImgs, "in")
	if err != nil {
		return nodeState{}, err
	}
	hueShift := paramFloat(node.Params, "hueShiftDeg", 0.0)
	satMult := paramFloat(node.Params, "satMult", 1.0)
	if satMult < 0 {
		satMult = 0
	}
	lightShift := paramFloat(node.Params, "lightShift", 0.0)
	contrast := paramFloat(node.Params, "contrast", 1.0)
	if contrast <= 0 {
		contrast = 1.0
	}

	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := src.NRGBAAt(x, y)
			if c.A == 0 {
				continue
			}
			lch := palette.RGBToOKLCH(palette.RGB{
				R: float64(c.R) / 255.0,
				G: float64(c.G) / 255.0,
				B: float64(c.B) / 255.0,
			})
			l := max(0.0, min(1.0, 0.5+(lch.L-0.5)*contrast+lightShift))
			ch := max(0.0, lch.C*satMult)
			hue := math.Mod(lch.H+hueShift, 360.0)
			if hue < 0 {
				hue += 360.0
			}
			outRGB := palette.OKLCHToSRGB(palette.OKLCH{L: l, C: ch, H: hue})
			dst.SetNRGBA(x, y, color.NRGBA{
				R: clampByteFloat(outRGB.R * 255.0),
				G: clampByteFloat(outRGB.G * 255.0),
				B: clampByteFloat(outRGB.B * 255.0),
				A: c.A,
			})
		}
	}
	return nodeState{
		img:    dst,
		digest: ComputeNodeDigest(node, inDigests, ""),
	}, nil
}

func paramString(params map[string]any, key, def string) string {
	if params == nil {
		return def
	}
	if v, ok := params[key].(string); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func paramInt(params map[string]any, key string, def int) int {
	if params == nil {
		return def
	}
	v, ok := params[key]
	if !ok {
		return def
	}
	return anyToInt(v, def)
}

func paramFloat(params map[string]any, key string, def float64) float64 {
	if params == nil {
		return def
	}
	v, ok := params[key]
	if !ok {
		return def
	}
	switch t := v.(type) {
	case float64:
		return t
	case float32:
		return float64(t)
	case int:
		return float64(t)
	case int64:
		return float64(t)
	default:
		return def
	}
}

func paramBool(params map[string]any, key string, def bool) bool {
	if params == nil {
		return def
	}
	v, ok := params[key]
	if !ok {
		return def
	}
	return anyToBool(v, def)
}

func anyToInt(v any, def int) int {
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(math.Round(t))
	default:
		return def
	}
}

func anyToBool(v any, def bool) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	return def
}

func clampByteInt(v int) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v) //nolint:gosec // G115: strictly clamped to [0, 255]
}

func clampByteFloat(v float64) uint8 {
	return clampByteInt(int(math.Round(v)))
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
