// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

func resolveLayerGroupVisibility(doc *AsepriteFile) {
	type groupState struct {
		level   uint16
		visible bool
	}
	var stack []groupState
	for i := range doc.Layers {
		lvl := doc.Layers[i].ChildLevel
		for len(stack) > 0 && stack[len(stack)-1].level >= lvl {
			stack = stack[:len(stack)-1]
		}
		parentVis := true
		if len(stack) > 0 {
			parentVis = stack[len(stack)-1].visible
		}
		effective := doc.Layers[i].Visible && parentVis
		doc.Layers[i].Visible = effective
		if doc.Layers[i].LayerType == 1 {
			stack = append(stack, groupState{level: lvl, visible: effective})
		}
	}
}

func compositeAseFrames(doc *AsepriteFile) error {
	for fi := range doc.Frames {
		doc.Frames[fi].Image = compositeOneAseFrame(doc, doc.Frames[fi].Cels)
	}
	return nil
}

func compositeOneAseFrame(doc *AsepriteFile, rawCels []AsepriteCel) *image.NRGBA {
	canvas := image.NewNRGBA(image.Rect(0, 0, doc.Width, doc.Height))
	cels := append([]AsepriteCel(nil), rawCels...)
	sort.SliceStable(cels, func(i, j int) bool {
		oi := cels[i].LayerIndex + int(cels[i].ZIndex)
		oj := cels[j].LayerIndex + int(cels[j].ZIndex)
		if oi != oj {
			return oi < oj
		}
		return cels[i].LayerIndex < cels[j].LayerIndex
	})
	for _, cel := range cels {
		compositeOneAseCel(canvas, doc, cel)
	}
	return canvas
}

func compositeOneAseCel(canvas *image.NRGBA, doc *AsepriteFile, cel AsepriteCel) {
	if cel.LayerIndex < 0 || cel.LayerIndex >= len(doc.Layers) {
		return
	}
	layer := doc.Layers[cel.LayerIndex]
	if !layer.Visible || layer.LayerType != 0 {
		return
	}
	resolved := cel
	if cel.CelType == 1 {
		var ok bool
		resolved, ok = lookupLinkedCel(doc, cel.LinkedTo, cel.LayerIndex)
		if !ok {
			return
		}
		resolved.Opacity = cel.Opacity
	}
	if len(resolved.RawPixels) == 0 || resolved.Width <= 0 || resolved.Height <= 0 {
		return
	}
	effOpacity := (int(layer.Opacity) * int(resolved.Opacity)) / 255
	if effOpacity <= 0 {
		return
	}
	isBackground := (layer.Flags & 0x08) != 0
	blendAseCel(canvas, doc, resolved, effOpacity, isBackground)
}

func lookupLinkedCel(doc *AsepriteFile, frameIdx, layerIdx int) (AsepriteCel, bool) {
	if frameIdx < 0 || frameIdx >= len(doc.Frames) {
		return AsepriteCel{}, false
	}
	for _, c := range doc.Frames[frameIdx].Cels {
		if c.LayerIndex == layerIdx && c.CelType != 1 {
			return c, true
		}
	}
	return AsepriteCel{}, false
}

func blendAseCel(dst *image.NRGBA, doc *AsepriteFile, cel AsepriteCel, effOpacity int, isBackground bool) {
	bpp := int(doc.ColorDepth / 8)
	for sy := range cel.Height {
		dy := cel.Y + sy
		if dy < 0 || dy >= doc.Height {
			continue
		}
		for sx := range cel.Width {
			dx := cel.X + sx
			if dx < 0 || dx >= doc.Width {
				continue
			}
			src := readAsePixel(cel.RawPixels, (sy*cel.Width+sx)*bpp, doc.ColorDepth, doc.Palette, doc.TransparentIndex, isBackground)
			if src.A == 0 {
				continue
			}
			scaledA := (int(src.A) * effOpacity) / 255
			if scaledA <= 0 {
				continue
			}
			if scaledA > 255 {
				scaledA = 255
			}
			src.A = uint8(scaledA)
			dst.SetNRGBA(dx, dy, blendSourceOver(dst.NRGBAAt(dx, dy), src))
		}
	}
}

func readAsePixel(buf []byte, off int, depth uint16, pal []color.NRGBA, transIdx uint8, isBackground bool) color.NRGBA {
	switch depth {
	case 32:
		return color.NRGBA{R: buf[off], G: buf[off+1], B: buf[off+2], A: buf[off+3]}
	case 16:
		v, a := buf[off], buf[off+1]
		return color.NRGBA{R: v, G: v, B: v, A: a}
	case 8:
		idx := buf[off]
		if !isBackground && idx == transIdx {
			return color.NRGBA{}
		}
		if int(idx) < len(pal) {
			return pal[idx]
		}
		return color.NRGBA{R: idx, G: idx, B: idx, A: 255}
	default:
		return color.NRGBA{}
	}
}

func blendSourceOver(dst, src color.NRGBA) color.NRGBA {
	if src.A == 255 || dst.A == 0 {
		return src
	}
	sa := float64(src.A) / 255.0
	da := float64(dst.A) / 255.0
	outA := sa + da*(1.0-sa)
	if outA <= 0 {
		return color.NRGBA{}
	}
	blend := func(sc, dc uint8) uint8 {
		v := (float64(sc)*sa + float64(dc)*da*(1.0-sa)) / outA
		return uint8(math.Round(math.Max(0, math.Min(255, v))))
	}
	return color.NRGBA{
		R: blend(src.R, dst.R),
		G: blend(src.G, dst.G),
		B: blend(src.B, dst.B),
		A: uint8(math.Round(outA * 255.0)),
	}
}

// AsepriteImportOptions configures converting a parsed AsepriteFile into an aligned SheetMeta + PNG.
type AsepriteImportOptions struct {
	BleedPx    int
	AnchorMode string
}

type aseRowPlan struct {
	name      string
	frameIdxs []int
}

func buildAseRowPlans(doc AsepriteFile) []aseRowPlan {
	if len(doc.Tags) == 0 {
		idxs := make([]int, len(doc.Frames))
		for i := range doc.Frames {
			idxs[i] = i
		}
		return []aseRowPlan{{name: "default", frameIdxs: idxs}}
	}
	plans := make([]aseRowPlan, 0, len(doc.Tags))
	usedNames := make(map[string]int, len(doc.Tags))
	for i, tag := range doc.Tags {
		from := max(0, min(len(doc.Frames)-1, tag.From))
		to := max(from, min(len(doc.Frames)-1, tag.To))
		name := strings.TrimSpace(tag.Name)
		if name == "" {
			name = fmt.Sprintf("tag_%d", i)
		}
		if cnt := usedNames[name]; cnt > 0 {
			name = fmt.Sprintf("%s_%d", name, cnt)
		}
		usedNames[name]++
		idxs := make([]int, 0, to-from+1)
		for f := from; f <= to; f++ {
			idxs = append(idxs, f)
		}
		plans = append(plans, aseRowPlan{name: name, frameIdxs: idxs})
	}
	return plans
}

// AsepriteToSpriteSheet converts a parsed AsepriteFile into an aligned GForge sprite sheet,
// preserving animation tags as rows, per-frame durationMs, slices (hitboxes/hurtboxes/colliders/pivot),
// and applying optional alpha bleed.
func AsepriteToSpriteSheet(doc AsepriteFile, opts AsepriteImportOptions) (*image.NRGBA, SheetMeta, error) {
	if len(doc.Frames) == 0 || doc.Width <= 0 || doc.Height <= 0 {
		return nil, SheetMeta{}, domain.InvalidInputError("aseprite file has no frames", nil)
	}
	plans := buildAseRowPlans(doc)

	cols := 1
	rowFrames := make([]int, len(plans))
	anims := make(map[string]int, len(plans))
	for r, p := range plans {
		rowFrames[r] = len(p.frameIdxs)
		if len(p.frameIdxs) > cols {
			cols = len(p.frameIdxs)
		}
		anims[p.name] = r
	}

	cw, ch := doc.Width, doc.Height
	sheet := image.NewNRGBA(image.Rect(0, 0, cols*cw, len(plans)*ch))
	durations := make(map[string]int)
	frameKeyBySource := make(map[int][]string)
	var sumMs, countMs int

	for r, p := range plans {
		for c, srcIdx := range p.frameIdxs {
			pasteNRGBA(sheet, doc.Frames[srcIdx].Image, c*cw, r*ch)
			key := fmt.Sprintf("%d:%d", r, c)
			if ms := doc.Frames[srcIdx].DurationMs; ms > 0 {
				durations[key] = ms
				sumMs += ms
				countMs++
			}
			frameKeyBySource[srcIdx] = append(frameKeyBySource[srcIdx], key)
		}
	}
	if opts.BleedPx > 0 {
		sheet = AlphaBleed(sheet, opts.BleedPx)
	}

	fps := 8.0
	if countMs > 0 && sumMs > 0 {
		fps = math.Round((1000.0/(float64(sumMs)/float64(countMs)))*100.0) / 100.0
	}
	anchorMode := resolveAseAnchorMode(opts.AnchorMode, len(plans), cols)

	meta := SheetMeta{
		Cols:             cols,
		Rows:             len(plans),
		CellWidth:        cw,
		CellHeight:       ch,
		BottomPadRatio:   0,
		AnchorXRatio:     0.5,
		AnchorMode:       anchorMode,
		Animations:       anims,
		FPS:              fps,
		FrameDurationsMs: durations,
	}
	if hasVariableRowFrames(rowFrames, cols) {
		meta.RowFrames = rowFrames
	}
	applyAseSlicesToMeta(&meta, doc.Slices, cw, ch, frameKeyBySource)
	return sheet, meta, nil
}

func resolveAseAnchorMode(explicit string, rows, cols int) string {
	if am := strings.TrimSpace(explicit); am != "" {
		return am
	}
	if rows == 1 && cols == 1 {
		return AnchorModeCenter
	}
	return AnchorModeFoot
}

func applyAseSlicesToMeta(meta *SheetMeta, slices []AsepriteSlice, cw, ch int, frameKeyBySource map[int][]string) {
	for _, sl := range slices {
		lower := strings.ToLower(sl.Name)
		kind := classifySliceKind(lower)
		for _, k := range sl.Keys {
			if k.HasPivot && k.W > 0 && k.H > 0 {
				meta.AnchorXRatio = roundTo(math.Max(0, math.Min(1, float64(k.X+k.PivotX)/float64(cw))), 4)
				meta.BottomPadRatio = roundTo(math.Max(0, math.Min(1, float64(ch-(k.Y+k.PivotY))/float64(ch))), 4)
			}
			if kind == "" || k.W <= 0 || k.H <= 0 {
				continue
			}
			targets := frameKeyBySource[k.Frame]
			if len(targets) == 0 {
				targets = []string{""}
			}
			appendSliceBox(meta, sl.Name, kind, k, targets)
		}
	}
}

func appendSliceBox(meta *SheetMeta, name, kind string, k AsepriteSliceKey, targets []string) {
	for _, fk := range targets {
		box := BoxRegion{Name: name, Kind: kind, X: k.X, Y: k.Y, W: k.W, H: k.H, Frame: fk}
		switch kind {
		case "hitbox":
			meta.Hitboxes = append(meta.Hitboxes, box)
		case "hurtbox":
			meta.Hurtboxes = append(meta.Hurtboxes, box)
		case "collider":
			meta.Colliders = append(meta.Colliders, box)
		}
	}
}

func classifySliceKind(lowerName string) string {
	switch {
	case strings.Contains(lowerName, "hurt"):
		return "hurtbox"
	case strings.Contains(lowerName, "hit"), strings.Contains(lowerName, "attack"):
		return "hitbox"
	case strings.Contains(lowerName, "col"), strings.Contains(lowerName, "body"), strings.Contains(lowerName, "feet"):
		return "collider"
	default:
		return ""
	}
}
