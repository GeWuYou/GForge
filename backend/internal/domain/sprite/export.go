// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"crypto/sha256"
	"encoding/binary"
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
	GodotResPrefix    string
	TextureFile       string
	WorkspaceRelPath  string
	ExistingUnityMeta []byte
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
			out = append(out, compileGodotSpriteFrames(spriteID, texFile, meta, opts.GodotResPrefix)...)
		case TargetUnity:
			out = append(out, compileUnitySpriteMeta(spriteID, texFile, opts.WorkspaceRelPath, opts.ExistingUnityMeta, meta)...)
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

func excludedFrameSet(meta SheetMeta) map[string]bool {
	excluded := make(map[string]bool, len(meta.ExcludedFrames))
	for _, key := range meta.ExcludedFrames {
		if trimmed := strings.TrimSpace(key); trimmed != "" {
			excluded[trimmed] = true
		}
	}
	return excluded
}

func hasBoxRegions(meta SheetMeta) bool {
	return len(meta.Hitboxes) > 0 || len(meta.Hurtboxes) > 0 || len(meta.Colliders) > 0
}

func compileBoxesSidecar(target, spriteID, filename string, meta SheetMeta) (ExportArtifact, bool) {
	if !hasBoxRegions(meta) {
		return ExportArtifact{}, false
	}
	doc := map[string]any{
		"schemaVersion": 1,
		"spriteId":      spriteID,
		"cellWidth":     meta.CellWidth,
		"cellHeight":    meta.CellHeight,
		"hitboxes":      meta.Hitboxes,
		"hurtboxes":     meta.Hurtboxes,
		"colliders":     meta.Colliders,
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return ExportArtifact{}, false
	}
	return newSpriteArtifact(target, path.Join(spriteID, filename), append(raw, '\n')), true
}

type keptAnimRow struct {
	animRow
	keptFrames []int
}

func collectKeptAnimRows(meta SheetMeta) ([]keptAnimRow, int) {
	anims := orderedAnimRows(meta)
	excluded := excludedFrameSet(meta)
	rows := make([]keptAnimRow, 0, len(anims))
	total := 0
	for _, a := range anims {
		var kept []int
		for f := 0; f < a.frames; f++ {
			if !excluded[fmt.Sprintf("%d:%d", a.row, f)] {
				kept = append(kept, f)
			}
		}
		if len(kept) > 0 {
			rows = append(rows, keptAnimRow{animRow: a, keptFrames: kept})
			total += len(kept)
		}
	}
	return rows, total
}

func compileGodotSpriteFrames(spriteID, texFile string, meta SheetMeta, resPrefix string) []ExportArtifact {
	rows, totalFrames := collectKeptAnimRows(meta)
	fps := meta.FPS
	if fps <= 0 {
		fps = 8.0
	}

	texRel := path.Join(spriteID, texFile)
	resPath := spriteGodotResPath(resPrefix, texRel)

	var sb strings.Builder
	fmt.Fprintf(&sb, "[gd_resource type=\"SpriteFrames\" load_steps=%d format=3]\n\n", totalFrames+2)
	fmt.Fprintf(&sb, "[ext_resource type=\"Texture2D\" path=\"%s\" id=\"1_sheet\"]\n\n", escapeSpriteGodotString(resPath))

	for _, a := range rows {
		for _, f := range a.keptFrames {
			subID := fmt.Sprintf("AtlasTexture_%s_%d", a.name, f)
			fmt.Fprintf(&sb, "[sub_resource type=\"AtlasTexture\" id=\"%s\"]\n", escapeSpriteGodotString(subID))
			sb.WriteString("atlas = ExtResource(\"1_sheet\")\n")
			fmt.Fprintf(&sb, "region = Rect2(%d, %d, %d, %d)\n\n",
				f*meta.CellWidth, a.row*meta.CellHeight, meta.CellWidth, meta.CellHeight)
		}
	}

	sb.WriteString("[resource]\nanimations = [")
	for i, a := range rows {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString("{\n\"frames\": [")
		for fi, f := range a.keptFrames {
			if fi > 0 {
				sb.WriteString(", ")
			}
			dur := godotFrameDurationFactor(meta, a.row, f, fps)
			fmt.Fprintf(&sb, "{\"duration\": %.3g, \"texture\": SubResource(\"AtlasTexture_%s_%d\")}", dur, escapeSpriteGodotString(a.name), f)
		}
		loop := a.name != "death" && a.name != "attack"
		fmt.Fprintf(&sb, "],\n\"loop\": %t,\n\"name\": &\"%s\",\n\"speed\": %.2f\n}", loop, escapeSpriteGodotString(a.name), fps)
	}
	sb.WriteString("]\n")

	rel := path.Join(spriteID, spriteID+"_frames.tres")
	out := []ExportArtifact{newSpriteArtifact(TargetGodot, rel, []byte(sb.String()))}
	if sidecar, ok := compileBoxesSidecar(TargetGodot, spriteID, spriteID+"_boxes.json", meta); ok {
		out = append(out, sidecar)
	}
	if evSidecar, ok := compileEventsSidecar(TargetGodot, spriteID, spriteID+"_events.json", meta); ok {
		out = append(out, evSidecar)
	}
	return out
}

func escapeSpriteGodotString(raw string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`).Replace(raw)
}

func deterministicUnitySpriteID(seedKey, name string) string {
	sum := sha256.Sum256([]byte("spriteID:" + seedKey + ":" + name))
	return hex.EncodeToString(sum[:16])
}

func deterministicUnityInternalID(seedKey, name string) int64 {
	sum := sha256.Sum256([]byte("internalID:" + seedKey + ":" + name))
	v := int64(binary.LittleEndian.Uint64(sum[:8]) & 0x7FFFFFFFFFFFFFFF)
	if v == 0 {
		return 1
	}
	return v
}

// ExtractUnityMetaGUID extracts an existing 32-hex guid from a Unity .meta file if present.
func ExtractUnityMetaGUID(raw []byte) string {
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "guid:") {
			val := strings.TrimSpace(strings.TrimPrefix(trimmed, "guid:"))
			if len(val) == 32 {
				return val
			}
		}
	}
	return ""
}

func compileUnitySpriteMeta(spriteID, texFile, workspaceRelPath string, existingMeta []byte, meta SheetMeta) []ExportArtifact {
	anims := orderedAnimRows(meta)
	excluded := excludedFrameSet(meta)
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
	seedKey := "gforge-unity-sprite:" + guidPath
	guid := ExtractUnityMetaGUID(existingMeta)
	if guid == "" {
		guidBytes := sha256.Sum256([]byte(seedKey))
		guid = hex.EncodeToString(guidBytes[:16])
	}

	type unitySpriteEntry struct {
		name       string
		x, y, w, h int
		spriteID   string
		internalID int64
	}
	var entries []unitySpriteEntry
	for _, a := range anims {
		for f := 0; f < a.frames; f++ {
			if excluded[fmt.Sprintf("%d:%d", a.row, f)] {
				continue
			}
			name := fmt.Sprintf("%s_%s_%02d", spriteID, a.name, f)
			entries = append(entries, unitySpriteEntry{
				name:       name,
				x:          f * meta.CellWidth,
				y:          sheetH - (a.row+1)*meta.CellHeight,
				w:          meta.CellWidth,
				h:          meta.CellHeight,
				spriteID:   deterministicUnitySpriteID(seedKey, name),
				internalID: deterministicUnityInternalID(seedKey, name),
			})
		}
	}

	var sb strings.Builder
	sb.WriteString("fileFormatVersion: 2\n")
	fmt.Fprintf(&sb, "guid: %s\n", guid)
	sb.WriteString("TextureImporter:\n")
	sb.WriteString("  internalIDToNameTable:\n")
	for _, e := range entries {
		fmt.Fprintf(&sb, "  - first:\n      213: %d\n    second: %s\n", e.internalID, e.name)
	}
	sb.WriteString("  textureType: 8\n")
	sb.WriteString("  spriteMode: 2\n")
	sb.WriteString("  spritePixelsToUnits: 100\n")
	sb.WriteString("  filterMode: 0\n")
	sb.WriteString("  textureCompression: 0\n")
	sb.WriteString("  spriteSheet:\n")
	sb.WriteString("    sprites:\n")
	for _, e := range entries {
		sb.WriteString("    - serializedVersion: 2\n")
		fmt.Fprintf(&sb, "      name: %s\n", e.name)
		sb.WriteString("      rect:\n")
		fmt.Fprintf(&sb, "        x: %d\n        y: %d\n        width: %d\n        height: %d\n", e.x, e.y, e.w, e.h)
		sb.WriteString("      alignment: 9\n")
		fmt.Fprintf(&sb, "      pivot: {x: %.4f, y: %.4f}\n", pivotX, pivotY)
		fmt.Fprintf(&sb, "      spriteID: %s\n", e.spriteID)
		fmt.Fprintf(&sb, "      internalID: %d\n", e.internalID)
	}
	metaRel := path.Join(spriteID, texFile+".meta")
	out := []ExportArtifact{newSpriteArtifact(TargetUnity, metaRel, []byte(sb.String()))}
	if sidecar, ok := compileBoxesSidecar(TargetUnity, spriteID, spriteID+".boxes.json", meta); ok {
		out = append(out, sidecar)
	}
	if evSidecar, ok := compileEventsSidecar(TargetUnity, spriteID, spriteID+".events.json", meta); ok {
		out = append(out, evSidecar)
	}
	return out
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
	Duration         int     `json:"duration,omitempty"`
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
		App              string         `json:"app"`
		Version          string         `json:"version"`
		Image            string         `json:"image"`
		Format           string         `json:"format"`
		Size             tpSize         `json:"size"`
		Scale            string         `json:"scale"`
		FrameTags        []tpFrameTag   `json:"frameTags"`
		FrameDurationsMs map[string]int `json:"frameDurationsMs,omitempty"`
		FrameEvents      []FrameEvent   `json:"frameEvents,omitempty"`
		Hitboxes         []BoxRegion    `json:"hitboxes,omitempty"`
		Hurtboxes        []BoxRegion    `json:"hurtboxes,omitempty"`
		Colliders        []BoxRegion    `json:"colliders,omitempty"`
	} `json:"meta"`
}

func compileTexturePackerAtlas(spriteID, texFile string, meta SheetMeta) (ExportArtifact, error) {
	anims := orderedAnimRows(meta)
	excluded := excludedFrameSet(meta)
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
	atlas.Meta.FrameDurationsMs = meta.FrameDurationsMs
	atlas.Meta.FrameEvents = meta.FrameEvents
	atlas.Meta.Hitboxes = meta.Hitboxes
	atlas.Meta.Hurtboxes = meta.Hurtboxes
	atlas.Meta.Colliders = meta.Colliders

	idx := 0
	for _, a := range anims {
		startIdx := idx
		for f := 0; f < a.frames; f++ {
			if excluded[fmt.Sprintf("%d:%d", a.row, f)] {
				continue
			}
			key := fmt.Sprintf("%s/%s_%02d.png", spriteID, a.name, f)
			atlas.Frames[key] = tpFrame{
				Frame:            tpRect{X: f * meta.CellWidth, Y: a.row * meta.CellHeight, W: meta.CellWidth, H: meta.CellHeight},
				Rotated:          false,
				Trimmed:          false,
				SpriteSourceSize: tpRect{X: 0, Y: 0, W: meta.CellWidth, H: meta.CellHeight},
				SourceSize:       tpSize{W: meta.CellWidth, H: meta.CellHeight},
				Pivot:            tpPivot{X: roundTo(pivotX, 4), Y: roundTo(pivotY, 4)},
				Duration:         frameDurationMsFor(meta, a.row, f),
			}
			idx++
		}
		if idx > startIdx {
			atlas.Meta.FrameTags = append(atlas.Meta.FrameTags, tpFrameTag{
				Name:      a.name,
				From:      startIdx,
				To:        idx - 1,
				Direction: "forward",
			})
		}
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
