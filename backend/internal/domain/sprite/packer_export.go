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
			if cleanPrefix != "" {
				name = fmt.Sprintf("%s_%s_%02d", cleanPrefix, a.name, f)
			}
			out = append(out, PackInputFrame{Name: name, Img: cell})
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
		frames[f.Name] = tpFrame{
			Frame:            tpRect{X: f.X, Y: f.Y, W: f.W, H: f.H},
			Rotated:          false,
			Trimmed:          f.Trimmed,
			SpriteSourceSize: tpRect{X: f.SourceX, Y: f.SourceY, W: f.W, H: f.H},
			SourceSize:       tpSize{W: f.SourceW, H: f.SourceH},
			Pivot:            tpPivot{X: 0.5, Y: 0.5},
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
	sb.WriteString("[resource]\nanimations = [{\n\"frames\": [")
	for i := range atlas.Frames {
		if i > 0 {
			sb.WriteString(", ")
		}
		fmt.Fprintf(&sb, "{\"duration\": 1.0, \"texture\": SubResource(\"AtlasTexture_%d\")}", i)
	}
	fmt.Fprintf(&sb, "],\n\"loop\": true,\n\"name\": &\"%s\",\n\"speed\": 8.0\n}]\n", escapeSpriteGodotString(atlas.AtlasID))
	return newSpriteArtifact(TargetGodot, path.Join(atlas.AtlasID, atlas.AtlasID+"_atlas.tres"), []byte(sb.String()))
}

func compilePackedAtlasUnity(atlas PackedAtlas, texFile string) ExportArtifact {
	guidBytes := sha256.Sum256([]byte("gforge-unity-packed-atlas:" + path.Join(atlas.AtlasID, texFile)))
	guid := hex.EncodeToString(guidBytes[:16])

	var sb strings.Builder
	sb.WriteString("fileFormatVersion: 2\n")
	fmt.Fprintf(&sb, "guid: %s\n", guid)
	sb.WriteString("TextureImporter:\n")
	sb.WriteString("  textureType: 8\n")
	sb.WriteString("  spriteMode: 2\n")
	sb.WriteString("  spritePixelsToUnits: 100\n")
	sb.WriteString("  filterMode: 0\n")
	sb.WriteString("  textureCompression: 0\n")
	sb.WriteString("  spriteSheet:\n")
	sb.WriteString("    sprites:\n")
	for _, f := range atlas.Frames {
		unityY := max(0, atlas.Height-(f.Y+f.H))
		fmt.Fprintf(&sb, "    - name: %s\n", f.Name)
		sb.WriteString("      rect:\n")
		fmt.Fprintf(&sb, "        x: %d\n        y: %d\n        width: %d\n        height: %d\n", f.X, unityY, f.W, f.H)
		sb.WriteString("      alignment: 9\n")
		sb.WriteString("      pivot: {x: 0.5000, y: 0.5000}\n")
	}
	return newSpriteArtifact(TargetUnity, path.Join(atlas.AtlasID, texFile+".meta"), []byte(sb.String()))
}
