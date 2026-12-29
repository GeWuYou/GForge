// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"path"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

const atlasTargetJSON = "json"

// ExtractSheetFrames slices an aligned sprite sheet into individual named PackInputFrames,
// honoring RowFrames counts and skipping ExcludedFrames ("row:col").
func ExtractSheetFrames(img *image.NRGBA, meta SheetMeta, prefix string) []PackInputFrame {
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
			cell := image.NewNRGBA(image.Rect(0, 0, meta.CellWidth, meta.CellHeight))
			for y := range meta.CellHeight {
				srcOff := img.PixOffset(b.Min.X+sx, b.Min.Y+sy+y)
				dstOff := y * cell.Stride
				copy(cell.Pix[dstOff:dstOff+meta.CellWidth*4], img.Pix[srcOff:srcOff+meta.CellWidth*4])
			}
			name := fmt.Sprintf("%s_%02d", a.name, f)
			animGroup := a.name
			if cleanPrefix != "" {
				name = fmt.Sprintf("%s_%s_%02d", cleanPrefix, a.name, f)
				animGroup = fmt.Sprintf("%s_%s", cleanPrefix, a.name)
			}
			out = append(out, PackInputFrame{
				Name:     name,
				Anim:     animGroup,
				FPS:      meta.FPS,
				PivotX:   pivotX,
				PivotY:   pivotYTopLeft,
				HasPivot: true,
				Img:      cell,
			})
		}
	}
	return out
}

// CompilePackedAtlasExports compiles the packed atlas PNG plus requested engine manifests
// ("json", "godot", "unity", or "all").
func CompilePackedAtlasExports(atlas PackedAtlas, targets []string, resPrefix string) ([]ExportArtifact, error) {
	if strings.TrimSpace(atlas.AtlasID) == "" {
		return nil, domain.InvalidInputError("packed atlas id is required", nil)
	}
	ordered, err := normalizePackedAtlasTargets(targets)
	if err != nil {
		return nil, err
	}
	pngBytes := atlas.PNGBytes
	if len(pngBytes) == 0 && atlas.Image != nil {
		pngBytes, err = EncodePNG(atlas.Image)
		if err != nil {
			return nil, err
		}
	}
	texFile := atlas.AtlasID + "_atlas.png"
	out := []ExportArtifact{
		newSpriteArtifact("atlas", path.Join(atlas.AtlasID, texFile), pngBytes),
	}
	for _, t := range ordered {
		switch t {
		case atlasTargetJSON:
			art, mErr := compilePackedAtlasJSON(atlas, texFile)
			if mErr != nil {
				return nil, mErr
			}
			out = append(out, art)
		case TargetGodot:
			out = append(out, compilePackedAtlasGodot(atlas, texFile, resPrefix))
		case TargetUnity:
			out = append(out, compilePackedAtlasUnity(atlas, texFile))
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

func compilePackedAtlasJSON(atlas PackedAtlas, texFile string) (ExportArtifact, error) {
	frames := make(map[string]tpFrame, len(atlas.Frames))
	for _, f := range atlas.Frames {
		px, py := packedFrameTopLeftPivot(f)
		frames[f.Name] = tpFrame{
			Frame:            tpRect{X: f.X, Y: f.Y, W: f.W, H: f.H},
			Rotated:          false,
			Trimmed:          f.Trimmed,
			SpriteSourceSize: tpRect{X: f.SourceX, Y: f.SourceY, W: f.W, H: f.H},
			SourceSize:       tpSize{W: f.SourceW, H: f.SourceH},
			Pivot:            tpPivot{X: roundTo(px, 4), Y: roundTo(py, 4)},
		}
	}
	doc := map[string]any{
		"frames": frames,
		"meta": map[string]any{
			"app":        "GForge",
			"version":    "1.0",
			"image":      texFile,
			"format":     "RGBA8888",
			"size":       tpSize{W: atlas.Width, H: atlas.Height},
			"paddingPx":  atlas.PaddingPx,
			"extrudePx":  atlas.ExtrudePx,
			"powerOfTwo": atlas.PowerOfTwo,
			"efficiency": atlas.Efficiency,
		},
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return ExportArtifact{}, fmt.Errorf("marshal packed atlas json: %w", err)
	}
	return newSpriteArtifact(atlasTargetJSON, path.Join(atlas.AtlasID, atlas.AtlasID+"_atlas.json"), append(raw, '\n')), nil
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

func compilePackedAtlasGodot(atlas PackedAtlas, texFile, resPrefix string) ExportArtifact {
	texRel := path.Join(atlas.AtlasID, texFile)
	resPath := spriteGodotResPath(resPrefix, texRel)

	var sb strings.Builder
	fmt.Fprintf(&sb, "[gd_resource type=\"SpriteFrames\" load_steps=%d format=3]\n\n", len(atlas.Frames)+2)
	fmt.Fprintf(&sb, "[ext_resource type=\"Texture2D\" path=\"%s\" id=\"1_atlas\"]\n\n", escapeSpriteGodotString(resPath))
	for i, f := range atlas.Frames {
		subID := fmt.Sprintf("AtlasTexture_%d", i)
		fmt.Fprintf(&sb, "[sub_resource type=\"AtlasTexture\" id=\"%s\"]\n", subID)
		sb.WriteString("atlas = ExtResource(\"1_atlas\")\n")
		fmt.Fprintf(&sb, "region = Rect2(%d, %d, %d, %d)\n", f.X, f.Y, f.W, f.H)
		if f.Trimmed {
			fmt.Fprintf(&sb, "margin = Rect2(%d, %d, %d, %d)\n", f.SourceX, f.SourceY, f.SourceW-f.W, f.SourceH-f.H)
		}
		sb.WriteByte('\n')
	}

	type animGroup struct {
		name    string
		fps     float64
		indices []int
	}
	var groups []animGroup
	groupIdx := make(map[string]int)
	for i, f := range atlas.Frames {
		gName := strings.TrimSpace(f.Anim)
		if gName == "" {
			gName = atlas.AtlasID
		}
		idx, ok := groupIdx[gName]
		if !ok {
			fps := f.FPS
			if fps <= 0 {
				fps = 8.0
			}
			idx = len(groups)
			groupIdx[gName] = idx
			groups = append(groups, animGroup{name: gName, fps: fps})
		}
		groups[idx].indices = append(groups[idx].indices, i)
	}

	sb.WriteString("[resource]\nanimations = [")
	for gi, g := range groups {
		if gi > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString("{\n\"frames\": [")
		for fi, frameIdx := range g.indices {
			if fi > 0 {
				sb.WriteString(", ")
			}
			fmt.Fprintf(&sb, "{\"duration\": 1.0, \"texture\": SubResource(\"AtlasTexture_%d\")}", frameIdx)
		}
		lower := strings.ToLower(g.name)
		loop := !strings.HasSuffix(lower, "death") && !strings.HasSuffix(lower, "attack")
		fmt.Fprintf(&sb, "],\n\"loop\": %t,\n\"name\": &\"%s\",\n\"speed\": %.2f\n}", loop, escapeSpriteGodotString(g.name), g.fps)
	}
	sb.WriteString("]\n")
	return newSpriteArtifact(TargetGodot, path.Join(atlas.AtlasID, atlas.AtlasID+"_atlas.tres"), []byte(sb.String()))
}

func compilePackedAtlasUnity(atlas PackedAtlas, texFile string) ExportArtifact {
	seedKey := "gforge-unity-packed-atlas:" + path.Join(atlas.AtlasID, texFile)
	guidBytes := sha256.Sum256([]byte(seedKey))
	guid := hex.EncodeToString(guidBytes[:16])

	var sb strings.Builder
	sb.WriteString("fileFormatVersion: 2\n")
	fmt.Fprintf(&sb, "guid: %s\n", guid)
	sb.WriteString("TextureImporter:\n")
	sb.WriteString("  internalIDToNameTable:\n")
	for _, f := range atlas.Frames {
		fmt.Fprintf(&sb, "  - first:\n      213: %d\n    second: %s\n", deterministicUnityInternalID(seedKey, f.Name), f.Name)
	}
	sb.WriteString("  textureType: 8\n")
	sb.WriteString("  spriteMode: 2\n")
	sb.WriteString("  spritePixelsToUnits: 100\n")
	sb.WriteString("  filterMode: 0\n")
	sb.WriteString("  textureCompression: 0\n")
	sb.WriteString("  spriteSheet:\n")
	sb.WriteString("    sprites:\n")
	for _, f := range atlas.Frames {
		unityY := max(0, atlas.Height-(f.Y+f.H))
		pivX, pivY := packedFrameTrimCompensatedUnityPivot(f)
		fmt.Fprintf(&sb, "    - serializedVersion: 2\n")
		fmt.Fprintf(&sb, "      name: %s\n", f.Name)
		sb.WriteString("      rect:\n")
		fmt.Fprintf(&sb, "        x: %d\n        y: %d\n        width: %d\n        height: %d\n", f.X, unityY, f.W, f.H)
		sb.WriteString("      alignment: 9\n")
		fmt.Fprintf(&sb, "      pivot: {x: %.4f, y: %.4f}\n", pivX, pivY)
		fmt.Fprintf(&sb, "      spriteID: %s\n", deterministicUnitySpriteID(seedKey, f.Name))
		fmt.Fprintf(&sb, "      internalID: %d\n", deterministicUnityInternalID(seedKey, f.Name))
	}
	return newSpriteArtifact(TargetUnity, path.Join(atlas.AtlasID, texFile+".meta"), []byte(sb.String()))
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
