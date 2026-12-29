// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package tileset

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

// CompileExports deterministically compiles Godot TileSet (.tres) and/or Unity RuleTile JSON bundles.
func CompileExports(spec TilesetSpec, targets []string) ([]ExportArtifact, error) {
	if strings.TrimSpace(spec.ID) == "" {
		return nil, domain.InvalidInputError("tileset id is required", nil)
	}
	ordered, err := normalizeExportTargets(targets)
	if err != nil {
		return nil, err
	}
	var out []ExportArtifact
	for _, target := range ordered {
		switch target {
		case TargetGodot:
			out = append(out, compileGodotTileSetTRES(spec))
		case TargetUnity:
			art, mErr := compileUnityRuleTileJSON(spec)
			if mErr != nil {
				return nil, mErr
			}
			out = append(out, art)
		}
	}
	return out, nil
}

func normalizeExportTargets(targets []string) ([]string, error) {
	if len(targets) == 0 {
		return []string{TargetGodot}, nil
	}
	seen := make(map[string]bool, len(targets))
	for _, raw := range targets {
		t := strings.ToLower(strings.TrimSpace(raw))
		switch t {
		case TargetGodot, TargetUnity:
			seen[t] = true
		case "all":
			seen[TargetGodot] = true
			seen[TargetUnity] = true
		default:
			return nil, domain.InvalidInputError(fmt.Sprintf("unsupported tileset export target %q (expected: godot|unity)", raw), nil)
		}
	}
	var ordered []string
	for _, t := range []string{TargetGodot, TargetUnity} {
		if seen[t] {
			ordered = append(ordered, t)
		}
	}
	return ordered, nil
}

func compileGodotTileSetTRES(spec TilesetSpec) ExportArtifact {
	tex := strings.TrimSpace(spec.TexturePath)
	if tex == "" {
		tex = spec.ID + ".png"
	}
	prefix := strings.TrimRight(strings.TrimSpace(spec.GodotResPrefix), "/")
	if prefix == "" {
		prefix = "res://assets/tilesets"
	}
	resPath := prefix + "/" + strings.TrimLeft(tex, "/")

	var sb strings.Builder
	sb.WriteString("[gd_resource type=\"TileSet\" load_steps=3 format=3]\n\n")
	fmt.Fprintf(&sb, "[ext_resource type=\"Texture2D\" path=\"%s\" id=\"1_atlas\"]\n\n", resPath)
	sb.WriteString("[sub_resource type=\"TileSetAtlasSource\" id=\"TileSetAtlasSource_1\"]\n")
	sb.WriteString("texture = ExtResource(\"1_atlas\")\n")
	fmt.Fprintf(&sb, "margins = Vector2i(%d, %d)\n", spec.MarginPx, spec.MarginPx)
	fmt.Fprintf(&sb, "separation = Vector2i(%d, %d)\n", spec.SpacingPx, spec.SpacingPx)
	fmt.Fprintf(&sb, "texture_region_size = Vector2i(%d, %d)\n", spec.TileWidth, spec.TileHeight)

	for _, slot := range spec.Tiles {
		if !slot.Present {
			continue
		}
		fmt.Fprintf(&sb, "%d:%d/0 = 0\n", slot.Col, slot.Row)
		fmt.Fprintf(&sb, "%d:%d/0/terrain_set = 0\n", slot.Col, slot.Row)
		fmt.Fprintf(&sb, "%d:%d/0/terrain = 0\n", slot.Col, slot.Row)
		writeGodotPeeringBits(&sb, slot)
	}

	sb.WriteString("\n[resource]\n")
	fmt.Fprintf(&sb, "tile_size = Vector2i(%d, %d)\n", spec.TileWidth, spec.TileHeight)
	sb.WriteString("terrain_set_0/mode = 0\n")
	fmt.Fprintf(&sb, "terrain_set_0/terrain_0/name = \"%s\"\n", spec.Name)
	sb.WriteString("sources/0 = SubResource(\"TileSetAtlasSource_1\")\n")

	rel := path.Join(spec.ID, spec.ID+"_tileset.tres")
	return newTilesetArtifact(TargetGodot, rel, []byte(sb.String()))
}

func writeGodotPeeringBits(sb *strings.Builder, slot TileSlot) {
	bits := []struct {
		flag int
		key  string
	}{
		{BitN, "top_side"},
		{BitNE, "top_right_corner"},
		{BitE, "right_side"},
		{BitSE, "bottom_right_corner"},
		{BitS, "bottom_side"},
		{BitSW, "bottom_left_corner"},
		{BitW, "left_side"},
		{BitNW, "top_left_corner"},
	}
	for _, b := range bits {
		if slot.Bitmask&b.flag != 0 {
			fmt.Fprintf(sb, "%d:%d/0/terrains_peering_bit/%s = 0\n", slot.Col, slot.Row, b.key)
		}
	}
}

type unityRuleTileRule struct {
	Bitmask   int    `json:"bitmask"`
	SpriteCol int    `json:"spriteCol"`
	SpriteRow int    `json:"spriteRow"`
	Label     string `json:"label"`
	Neighbors [8]int `json:"neighbors"` // N, NE, E, SE, S, SW, W, NW (1=This, 2=NotThis)
}

func compileUnityRuleTileJSON(spec TilesetSpec) (ExportArtifact, error) {
	rules := make([]unityRuleTileRule, 0, len(spec.Tiles))
	flags := [8]int{BitN, BitNE, BitE, BitSE, BitS, BitSW, BitW, BitNW}
	for _, slot := range spec.Tiles {
		if !slot.Present {
			continue
		}
		var n [8]int
		for i, fl := range flags {
			if slot.Bitmask&fl != 0 {
				n[i] = 1
			} else {
				n[i] = 2
			}
		}
		rules = append(rules, unityRuleTileRule{
			Bitmask:   slot.Bitmask,
			SpriteCol: slot.Col,
			SpriteRow: slot.Row,
			Label:     slot.Label,
			Neighbors: n,
		})
	}
	doc := map[string]any{
		"schemaVersion": 1,
		"assetType":     "GForge.UnityRuleTile",
		"id":            spec.ID,
		"name":          spec.Name,
		"autotileMode":  normalizeMode(spec.AutotileMode),
		"tileWidth":     spec.TileWidth,
		"tileHeight":    spec.TileHeight,
		"texturePath":   spec.TexturePath,
		"tilingRules":   rules,
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return ExportArtifact{}, fmt.Errorf("marshal unity ruletile json: %w", err)
	}
	rel := path.Join(spec.ID, "unity", spec.ID+".ruletile.json")
	return newTilesetArtifact(TargetUnity, rel, append(raw, '\n')), nil
}

func newTilesetArtifact(target, relPath string, data []byte) ExportArtifact {
	sum := sha256.Sum256(data)
	return ExportArtifact{
		Target:  target,
		RelPath: relPath,
		Data:    data,
		SHA256:  hex.EncodeToString(sum[:]),
	}
}
