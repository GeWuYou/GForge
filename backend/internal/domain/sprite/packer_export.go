// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"fmt"
	"image"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

const atlasTargetJSON = "json"

// ExtractSheetFrames slices an aligned sprite sheet into individual named PackInputFrames,
// honoring RowFrames counts and skipping ExcludedFrames ("row:col").
func ExtractSheetFrames(img *image.NRGBA, meta SheetMeta, prefix string) []PackInputFrame {
	return ExtractSheetFramesWithChannels(img, nil, meta, prefix)
}

// ExtractSheetFramesWithChannels slices an aligned sprite sheet and optional synced companion
// channel sheets (normal, emission, specular, mask) into PackInputFrames using identical cells.
func ExtractSheetFramesWithChannels(img *image.NRGBA, channels map[string]*image.NRGBA, meta SheetMeta, prefix string) []PackInputFrame {
	if img == nil || meta.Cols <= 0 || meta.Rows <= 0 || meta.CellWidth <= 0 || meta.CellHeight <= 0 {
		return nil
	}
	excluded := make(map[string]bool, len(meta.ExcludedFrames))
	for _, key := range meta.ExcludedFrames {
		excluded[strings.TrimSpace(key)] = true
	}
	cleanPrefix := strings.TrimSpace(prefix)
	anims := orderedAnimRows(meta)
	pivotX := meta.AnchorXRatio
	if pivotX <= 0 || pivotX >= 1 {
		pivotX = 0.5
	}
	pivotYTopLeft := 1.0 - meta.BottomPadRatio
	if meta.AnchorMode == AnchorModeCenter {
		pivotYTopLeft = 0.5
	}
	b := img.Bounds()
	var out []PackInputFrame

	for _, a := range anims {
		for f := range a.frames {
			if excluded[fmt.Sprintf("%d:%d", a.row, f)] {
				continue
			}
			sx := f * meta.CellWidth
			sy := a.row * meta.CellHeight
			if sx+meta.CellWidth > b.Dx() || sy+meta.CellHeight > b.Dy() {
				continue
			}
			cell := extractSheetCell(img, sx, sy, meta.CellWidth, meta.CellHeight)
			cellChannels := extractSheetCellChannels(channels, sx, sy, meta.CellWidth, meta.CellHeight)
			name, animGroup := formatExtractedFrameName(cleanPrefix, a.name, f)
			out = append(out, PackInputFrame{
				Name:     name,
				Anim:     animGroup,
				FPS:      meta.FPS,
				PivotX:   pivotX,
				PivotY:   pivotYTopLeft,
				HasPivot: true,
				Img:      cell,
				Channels: cellChannels,
			})
		}
	}
	return out
}

func extractSheetCellChannels(channels map[string]*image.NRGBA, sx, sy, cw, ch int) map[string]*image.NRGBA {
	if len(channels) == 0 {
		return nil
	}
	out := make(map[string]*image.NRGBA, len(channels))
	for chName, chImg := range channels {
		if chImg == nil {
			continue
		}
		cb := chImg.Bounds()
		if sx+cw <= cb.Dx() && sy+ch <= cb.Dy() {
			out[chName] = extractSheetCell(chImg, sx, sy, cw, ch)
		}
	}
	return out
}

func formatExtractedFrameName(prefix, anim string, frameIdx int) (string, string) {
	if prefix == "" {
		return fmt.Sprintf("%s_%02d", anim, frameIdx), anim
	}
	return fmt.Sprintf("%s_%s_%02d", prefix, anim, frameIdx), fmt.Sprintf("%s_%s", prefix, anim)
}

func extractSheetCell(img *image.NRGBA, sx, sy, cw, ch int) *image.NRGBA {
	b := img.Bounds()
	cell := image.NewNRGBA(image.Rect(0, 0, cw, ch))
	for y := range ch {
		srcOff := img.PixOffset(b.Min.X+sx, b.Min.Y+sy+y)
		dstOff := y * cell.Stride
		copy(cell.Pix[dstOff:dstOff+cw*4], img.Pix[srcOff:srcOff+cw*4])
	}
	return cell
}

// CompilePackedAtlasExports compiles the packed atlas PNG page(s), companion channel PNG(s),
// and requested engine manifests ("json", "godot", "unity", or "all").
func CompilePackedAtlasExports(atlas PackedAtlas, targets []string, resPrefix string) ([]ExportArtifact, error) {
	if strings.TrimSpace(atlas.AtlasID) == "" {
		return nil, domain.InvalidInputError("packed atlas id is required", nil)
	}
	ordered, err := normalizePackedAtlasTargets(targets)
	if err != nil {
		return nil, err
	}
	pages, err := resolvePackedPages(atlas)
	if err != nil {
		return nil, err
	}
	out, err := compilePackedAtlasPagesArtifacts(atlas, pages)
	if err != nil {
		return nil, err
	}
	for _, t := range ordered {
		switch t {
		case atlasTargetJSON:
			art, mErr := compilePackedAtlasJSONMulti(atlas, pages)
			if mErr != nil {
				return nil, mErr
			}
			out = append(out, art)
		case TargetGodot:
			out = append(out, compilePackedAtlasGodotMulti(atlas, pages, resPrefix))
		case TargetUnity:
			out = append(out, compilePackedAtlasUnityMulti(atlas, pages)...)
		}
	}
	return out, nil
}

func normalizePackedAtlasTargets(targets []string) ([]string, error) {
	if len(targets) == 0 {
		return []string{atlasTargetJSON}, nil
	}
	seen := make(map[string]bool, len(targets))
	for _, raw := range targets {
		t := strings.ToLower(strings.TrimSpace(raw))
		switch t {
		case atlasTargetJSON, TargetGodot, TargetUnity:
			seen[t] = true
		case "all":
			seen[atlasTargetJSON] = true
			seen[TargetGodot] = true
			seen[TargetUnity] = true
		default:
			return nil, domain.InvalidInputError(fmt.Sprintf("unsupported packed atlas target %q (expected: json|godot|unity|all)", raw), nil)
		}
	}
	var ordered []string
	for _, t := range []string{atlasTargetJSON, TargetGodot, TargetUnity} {
		if seen[t] {
			ordered = append(ordered, t)
		}
	}
	return ordered, nil
}

func packedFrameTopLeftPivot(f PackedFrame) (float64, float64) {
	if f.HasPivot {
		return f.PivotX, f.PivotY
	}
	return 0.5, 0.5
}

func packedFrameTrimCompensatedUnityPivot(f PackedFrame) (float64, float64) {
	srcPX, srcPY := packedFrameTopLeftPivot(f)
	srcW := float64(max(1, f.SourceW))
	srcH := float64(max(1, f.SourceH))
	w := float64(max(1, f.W))
	h := float64(max(1, f.H))

	px := srcPX * srcW
	py := srcPY * srcH
	unityX := (px - float64(f.SourceX)) / w
	// Unity pivot Y is bottom-up inside the trimmed rect [SourceY, SourceY+H].
	unityY := (float64(f.SourceY+f.H) - py) / h
	return unityX, unityY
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
