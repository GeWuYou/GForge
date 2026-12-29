// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

// Supported sprite engine export targets.
const (
	TargetGodot         = "godot"
	TargetUnity         = "unity"
	TargetTexturePacker = "texturepacker"
)

// ExportArtifact represents one deterministically compiled sprite engine bundle file.
type ExportArtifact struct {
	Target  string
	RelPath string
	Data    []byte
	SHA256  string
}

// ExportOptions configures engine-relative resource paths for sprite exports.
type ExportOptions struct {
	GodotResPrefix   string
	TextureFile      string
	WorkspaceRelPath string
}

// CompileExports compiles Godot SpriteFrames (.tres), Unity .meta, and TexturePacker JSON hash atlas
// bundles deterministically for a sprite sheet.
func CompileExports(spriteID string, pngBytes []byte, meta SheetMeta, targets []string, opts ExportOptions) ([]ExportArtifact, error) {
	if strings.TrimSpace(spriteID) == "" {
		return nil, domain.InvalidInputError("sprite id is required for export", nil)
	}
	if meta.Cols <= 0 || meta.Rows <= 0 || meta.CellWidth <= 0 || meta.CellHeight <= 0 {
		return nil, domain.InvalidInputError("sprite sheet metadata must have positive cols, rows, cell_width, and cell_height", nil)
	}
	ordered, err := normalizeSpriteExportTargets(targets)
	if err != nil {
		return nil, err
	}
	texFile := strings.TrimSpace(opts.TextureFile)
	if texFile == "" {
		texFile = spriteID + ".png"
	}

	var out []ExportArtifact
	if len(pngBytes) > 0 {
		out = append(out, newSpriteArtifact("sheet", path.Join(spriteID, texFile), pngBytes))
	}
	for _, target := range ordered {
		switch target {
		case TargetGodot:
			out = append(out, compileGodotSpriteFrames(spriteID, texFile, meta, opts.GodotResPrefix))
		case TargetUnity:
			out = append(out, compileUnitySpriteMeta(spriteID, texFile, opts.WorkspaceRelPath, meta)...)
		case TargetTexturePacker:
			art, err := compileTexturePackerAtlas(spriteID, texFile, meta)
			if err != nil {
				return nil, err
			}
			out = append(out, art)
		}
	}
	return out, nil
}

func normalizeSpriteExportTargets(targets []string) ([]string, error) {
	if len(targets) == 0 {
		return []string{TargetGodot}, nil
	}
	seen := make(map[string]bool, len(targets))
	for _, raw := range targets {
		t := strings.ToLower(strings.TrimSpace(raw))
		switch t {
		case TargetGodot, TargetUnity, TargetTexturePacker:
			seen[t] = true
		case "all":
			seen[TargetGodot] = true
			seen[TargetUnity] = true
			seen[TargetTexturePacker] = true
		default:
			return nil, domain.InvalidInputError(fmt.Sprintf("unsupported sprite export target %q", raw), nil)
		}
	}
	var ordered []string
	for _, t := range []string{TargetGodot, TargetUnity, TargetTexturePacker} {
		if seen[t] {
			ordered = append(ordered, t)
		}
	}
	return ordered, nil
}

type animRow struct {
	name   string
	row    int
	frames int
}

func orderedAnimRows(meta SheetMeta) []animRow {
	rowToName := make(map[int]string, len(meta.Animations))
	for name, r := range meta.Animations {
		if existing, ok := rowToName[r]; !ok || name < existing {
			rowToName[r] = name
		}
	}
	rows := make([]animRow, 0, meta.Rows)
	for r := 0; r < meta.Rows; r++ {
		name := rowToName[r]
		if name == "" {
			name = fmt.Sprintf("row_%d", r)
		}
		rows = append(rows, animRow{
			name:   name,
			row:    r,
			frames: RowFrameCount(meta, r),
		})
	}
	return rows
}

func compileGodotSpriteFrames(spriteID, texFile string, meta SheetMeta, resPrefix string) ExportArtifact {
	anims := orderedAnimRows(meta)
	totalFrames := 0
	for _, a := range anims {
		totalFrames += a.frames
	}
	fps := meta.FPS
	if fps <= 0 {
		fps = 8.0
	}

	texRel := path.Join(spriteID, texFile)
	resPath := spriteGodotResPath(resPrefix, texRel)

	var sb strings.Builder
	fmt.Fprintf(&sb, "[gd_resource type=\"SpriteFrames\" load_steps=%d format=3]\n\n", totalFrames+2)
	fmt.Fprintf(&sb, "[ext_resource type=\"Texture2D\" path=\"%s\" id=\"1_sheet\"]\n\n", escapeSpriteGodotString(resPath))

	for _, a := range anims {
		for f := 0; f < a.frames; f++ {
			subID := fmt.Sprintf("AtlasTexture_%s_%d", a.name, f)
			fmt.Fprintf(&sb, "[sub_resource type=\"AtlasTexture\" id=\"%s\"]\n", escapeSpriteGodotString(subID))
			sb.WriteString("atlas = ExtResource(\"1_sheet\")\n")
			fmt.Fprintf(&sb, "region = Rect2(%d, %d, %d, %d)\n\n",
				f*meta.CellWidth, a.row*meta.CellHeight, meta.CellWidth, meta.CellHeight)
		}
	}

	sb.WriteString("[resource]\nanimations = [")
	for i, a := range anims {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString("{\n\"frames\": [")
		for f := 0; f < a.frames; f++ {
			if f > 0 {
				sb.WriteString(", ")
			}
			fmt.Fprintf(&sb, "{\"duration\": 1.0, \"texture\": SubResource(\"AtlasTexture_%s_%d\")}", escapeSpriteGodotString(a.name), f)
		}
		loop := a.name != "death" && a.name != "attack"
		fmt.Fprintf(&sb, "],\n\"loop\": %t,\n\"name\": &\"%s\",\n\"speed\": %.2f\n}", loop, escapeSpriteGodotString(a.name), fps)
	}
	sb.WriteString("]\n")

	rel := path.Join(spriteID, spriteID+"_frames.tres")
	return newSpriteArtifact(TargetGodot, rel, []byte(sb.String()))
}

func escapeSpriteGodotString(raw string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`).Replace(raw)
}

func compileUnitySpriteMeta(spriteID, texFile, workspaceRelPath string, meta SheetMeta) []ExportArtifact {
	anims := orderedAnimRows(meta)
	sheetH := meta.Rows * meta.CellHeight
	pivotX := meta.AnchorXRatio
	if pivotX <= 0 || pivotX >= 1 {
		pivotX = 0.5
	}
	pivotY := meta.BottomPadRatio
	if meta.AnchorMode == AnchorModeCenter {
		pivotY = 0.5
	}
	guidPath := strings.TrimLeft(path.Clean(strings.ReplaceAll(strings.TrimSpace(workspaceRelPath), "\\", "/")), "/")
	if guidPath == "" || guidPath == "." {
		guidPath = path.Join(spriteID, texFile)
	}
	guidBytes := sha256.Sum256([]byte("gforge-unity-sprite:" + guidPath))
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
	for _, a := range anims {
		for f := 0; f < a.frames; f++ {
			x := f * meta.CellWidth
			// Unity sprite rects use bottom-left origin.
			y := sheetH - (a.row+1)*meta.CellHeight
			fmt.Fprintf(&sb, "    - name: %s_%s_%02d\n", spriteID, a.name, f)
			sb.WriteString("      rect:\n")
			fmt.Fprintf(&sb, "        x: %d\n        y: %d\n        width: %d\n        height: %d\n",
				x, y, meta.CellWidth, meta.CellHeight)
			sb.WriteString("      alignment: 9\n")
			fmt.Fprintf(&sb, "      pivot: {x: %.4f, y: %.4f}\n", pivotX, pivotY)
		}
	}
	metaRel := path.Join(spriteID, texFile+".meta")
	return []ExportArtifact{newSpriteArtifact(TargetUnity, metaRel, []byte(sb.String()))}
}

type tpRect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

type tpSize struct {
	W int `json:"w"`
	H int `json:"h"`
}

type tpPivot struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type tpFrame struct {
	Frame            tpRect  `json:"frame"`
	Rotated          bool    `json:"rotated"`
	Trimmed          bool    `json:"trimmed"`
	SpriteSourceSize tpRect  `json:"spriteSourceSize"`
	SourceSize       tpSize  `json:"sourceSize"`
	Pivot            tpPivot `json:"pivot"`
}

type tpFrameTag struct {
	Name      string `json:"name"`
	From      int    `json:"from"`
	To        int    `json:"to"`
	Direction string `json:"direction"`
}

type tpAtlas struct {
	Frames map[string]tpFrame `json:"frames"`
	Meta   struct {
		App       string       `json:"app"`
		Version   string       `json:"version"`
		Image     string       `json:"image"`
		Format    string       `json:"format"`
		Size      tpSize       `json:"size"`
		Scale     string       `json:"scale"`
		FrameTags []tpFrameTag `json:"frameTags"`
	} `json:"meta"`
}

func compileTexturePackerAtlas(spriteID, texFile string, meta SheetMeta) (ExportArtifact, error) {
	anims := orderedAnimRows(meta)
	pivotX := meta.AnchorXRatio
	if pivotX <= 0 || pivotX >= 1 {
		pivotX = 0.5
	}
	pivotY := 1.0 - meta.BottomPadRatio
	if meta.AnchorMode == AnchorModeCenter {
		pivotY = 0.5
	}

	var atlas tpAtlas
	atlas.Frames = make(map[string]tpFrame)
	atlas.Meta.App = "GForge"
	atlas.Meta.Version = "1.0"
	atlas.Meta.Image = texFile
	atlas.Meta.Format = "RGBA8888"
	atlas.Meta.Size = tpSize{W: meta.Cols * meta.CellWidth, H: meta.Rows * meta.CellHeight}
	atlas.Meta.Scale = "1"

	idx := 0
	for _, a := range anims {
		startIdx := idx
		for f := 0; f < a.frames; f++ {
			key := fmt.Sprintf("%s/%s_%02d.png", spriteID, a.name, f)
			atlas.Frames[key] = tpFrame{
				Frame:            tpRect{X: f * meta.CellWidth, Y: a.row * meta.CellHeight, W: meta.CellWidth, H: meta.CellHeight},
				Rotated:          false,
				Trimmed:          false,
				SpriteSourceSize: tpRect{X: 0, Y: 0, W: meta.CellWidth, H: meta.CellHeight},
				SourceSize:       tpSize{W: meta.CellWidth, H: meta.CellHeight},
				Pivot:            tpPivot{X: roundTo(pivotX, 4), Y: roundTo(pivotY, 4)},
			}
			idx++
		}
		atlas.Meta.FrameTags = append(atlas.Meta.FrameTags, tpFrameTag{
			Name:      a.name,
			From:      startIdx,
			To:        max(startIdx, idx-1),
			Direction: "forward",
		})
	}
	sort.Slice(atlas.Meta.FrameTags, func(i, j int) bool {
		return atlas.Meta.FrameTags[i].From < atlas.Meta.FrameTags[j].From
	})

	raw, err := json.MarshalIndent(atlas, "", "  ")
	if err != nil {
		return ExportArtifact{}, fmt.Errorf("marshal texturepacker atlas: %w", err)
	}
	rel := path.Join(spriteID, spriteID+".atlas.json")
	return newSpriteArtifact(TargetTexturePacker, rel, append(raw, '\n')), nil
}

func spriteGodotResPath(prefix, rel string) string {
	cleanPrefix := strings.Trim(strings.TrimPrefix(strings.TrimSpace(prefix), "res://"), "/")
	cleanRel := strings.TrimLeft(path.Clean(strings.ReplaceAll(rel, "\\", "/")), "/")
	if cleanPrefix == "" || cleanPrefix == "." {
		return "res://" + cleanRel
	}
	return "res://" + path.Join(cleanPrefix, cleanRel)
}

func newSpriteArtifact(target, relPath string, data []byte) ExportArtifact {
	sum := sha256.Sum256(data)
	return ExportArtifact{
		Target:  target,
		RelPath: relPath,
		Data:    data,
		SHA256:  hex.EncodeToString(sum[:]),
	}
}
