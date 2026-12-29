// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package portrait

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

// Supported portrait rig export targets.
const (
	TargetGodot  = "godot"
	TargetUnity  = "unity"
	TargetUnreal = "unreal"
)

// ExportArtifact represents one deterministically compiled portrait rig bundle file.
type ExportArtifact struct {
	Target  string
	RelPath string
	Data    []byte
	SHA256  string
}

// ExportOptions configures engine-relative paths and layer image encoding preference.
type ExportOptions struct {
	GodotResPrefix string
	LayerFormat    string // webp | png (default webp)
}

type layerBundleEntry struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	Role        string    `json:"role"`
	ZDepth      int       `json:"zDepth"`
	TextureFile string    `json:"textureFile"`
	FallbackPNG string    `json:"fallbackPng"`
	Bounds      []float64 `json:"bounds,omitempty"`
	UnderlapPx  float64   `json:"underlapPx"`
	HasPin      bool      `json:"hasPin"`
	SwayMode    string    `json:"swayMode,omitempty"`
}

type layerBundleManifest struct {
	SchemaVersion int                `json:"schemaVersion"`
	RigID         string             `json:"rigId"`
	Name          string             `json:"name"`
	CanvasWidth   int                `json:"canvasWidth"`
	CanvasHeight  int                `json:"canvasHeight"`
	LayerFormat   string             `json:"layerFormat"`
	Layers        []layerBundleEntry `json:"layers"`
}

// CompileExports compiles Godot .tres layered rig resources + WebP/PNG layer bundle manifests,
// as well as Unity/Unreal layered rig manifests.
func CompileExports(spec RigSpec, targets []string, opts ExportOptions) ([]ExportArtifact, error) {
	if strings.TrimSpace(spec.ID) == "" {
		return nil, domain.InvalidInputError("portrait rig spec id is required for export", nil)
	}
	if len(spec.Layers) == 0 {
		return nil, domain.InvalidInputError("portrait rig spec has no layers", nil)
	}
	ordered, err := normalizePortraitTargets(targets)
	if err != nil {
		return nil, err
	}
	layerFmt := strings.ToLower(strings.TrimSpace(opts.LayerFormat))
	if layerFmt != "png" {
		layerFmt = "webp"
	}

	sortedLayers := append([]LayerSpec(nil), spec.Layers...)
	sort.SliceStable(sortedLayers, func(i, j int) bool {
		if sortedLayers[i].ZDepth != sortedLayers[j].ZDepth {
			return sortedLayers[i].ZDepth < sortedLayers[j].ZDepth
		}
		return sortedLayers[i].ID < sortedLayers[j].ID
	})

	manifestArt, err := compileLayerBundleManifest(spec, sortedLayers, layerFmt)
	if err != nil {
		return nil, err
	}
	out := []ExportArtifact{manifestArt}

	for _, target := range ordered {
		switch target {
		case TargetGodot:
			out = append(out, compileGodotPortraitTRES(spec, sortedLayers, layerFmt, opts.GodotResPrefix))
		case TargetUnity:
			art, err := compileUnityPortraitManifest(spec, sortedLayers, layerFmt)
			if err != nil {
				return nil, err
			}
			out = append(out, art)
		case TargetUnreal:
			art, err := compileUnrealPortraitTable(spec, sortedLayers, layerFmt)
			if err != nil {
				return nil, err
			}
			out = append(out, art)
		}
	}
	return out, nil
}

func normalizePortraitTargets(targets []string) ([]string, error) {
	if len(targets) == 0 {
		return []string{TargetGodot}, nil
	}
	seen := make(map[string]bool, len(targets))
	for _, raw := range targets {
		t := strings.ToLower(strings.TrimSpace(raw))
		switch t {
		case TargetGodot, TargetUnity, TargetUnreal:
			seen[t] = true
		case "all":
			seen[TargetGodot] = true
			seen[TargetUnity] = true
			seen[TargetUnreal] = true
		default:
			return nil, domain.InvalidInputError(fmt.Sprintf("unsupported portrait export target %q", raw), nil)
		}
	}
	var ordered []string
	for _, t := range []string{TargetGodot, TargetUnity, TargetUnreal} {
		if seen[t] {
			ordered = append(ordered, t)
		}
	}
	return ordered, nil
}

func compileLayerBundleManifest(spec RigSpec, layers []LayerSpec, layerFmt string) (ExportArtifact, error) {
	entries := make([]layerBundleEntry, 0, len(layers))
	for _, l := range layers {
		swayMode := ""
		if l.Sway != nil {
			swayMode = l.Sway.Mode
		}
		entries = append(entries, layerBundleEntry{
			ID:          l.ID,
			Kind:        l.Kind,
			Role:        l.Role,
			ZDepth:      l.ZDepth,
			TextureFile: fmt.Sprintf("layers/%s.%s", l.ID, layerFmt),
			FallbackPNG: fmt.Sprintf("layers/%s.png", l.ID),
			Bounds:      l.Bounds,
			UnderlapPx:  l.UnderlapPx,
			HasPin:      l.Pin != nil,
			SwayMode:    swayMode,
		})
	}
	doc := layerBundleManifest{
		SchemaVersion: 1,
		RigID:         spec.ID,
		Name:          spec.Name,
		CanvasWidth:   spec.CanvasWidth,
		CanvasHeight:  spec.CanvasHeight,
		LayerFormat:   layerFmt,
		Layers:        entries,
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return ExportArtifact{}, fmt.Errorf("marshal portrait layer bundle manifest: %w", err)
	}
	rel := path.Join(spec.ID, spec.ID+"_layers_manifest.json")
	return newPortraitArtifact("bundle", rel, append(raw, '\n')), nil
}

func compileGodotPortraitTRES(spec RigSpec, layers []LayerSpec, layerFmt, resPrefix string) ExportArtifact {
	var sb strings.Builder
	fmt.Fprintf(&sb, "[gd_resource type=\"Resource\" load_steps=%d format=3]\n\n", len(layers)+1)
	for i, l := range layers {
		texRel := path.Join(spec.ID, "layers", fmt.Sprintf("%s.%s", l.ID, layerFmt))
		fmt.Fprintf(&sb, "[ext_resource type=\"Texture2D\" path=\"%s\" id=\"%d_%s\"]\n",
			portraitGodotResPath(resPrefix, texRel), i+1, l.ID)
	}
	sb.WriteString("\n[resource]\n")
	fmt.Fprintf(&sb, "resource_name = \"%s\"\n", spec.Name)
	fmt.Fprintf(&sb, "metadata/rig_id = \"%s\"\n", spec.ID)
	fmt.Fprintf(&sb, "metadata/canvas_size = Vector2i(%d, %d)\n", spec.CanvasWidth, spec.CanvasHeight)
	sb.WriteString("metadata/layers = [\n")
	for i, l := range layers {
		swayMode := SwayModeRigid
		swayAmp := 0.0
		if l.Sway != nil {
			swayMode = l.Sway.Mode
			swayAmp = l.Sway.Amplitude
		}
		fmt.Fprintf(&sb, "  {\"id\": \"%s\", \"role\": \"%s\", \"z_depth\": %d, \"underlap_px\": %.2f, \"sway_mode\": \"%s\", \"sway_amp\": %.4f, \"texture\": ExtResource(\"%d_%s\")}",
			l.ID, l.Role, l.ZDepth, l.UnderlapPx, swayMode, swayAmp, i+1, l.ID)
		if i+1 < len(layers) {
			sb.WriteString(",")
		}
		sb.WriteString("\n")
	}
	sb.WriteString("]\n")
	rel := path.Join(spec.ID, spec.ID+"_rig.tres")
	return newPortraitArtifact(TargetGodot, rel, []byte(sb.String()))
}

func compileUnityPortraitManifest(spec RigSpec, layers []LayerSpec, layerFmt string) (ExportArtifact, error) {
	doc := map[string]any{
		"schemaVersion": 1,
		"assetType":     "GForge.LayeredPortraitRigScriptableObject",
		"rigId":         spec.ID,
		"name":          spec.Name,
		"canvasWidth":   spec.CanvasWidth,
		"canvasHeight":  spec.CanvasHeight,
		"layerFormat":   layerFmt,
		"layers":        layers,
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return ExportArtifact{}, err
	}
	rel := path.Join(spec.ID, "unity", spec.ID+".portrait.asset.json")
	return newPortraitArtifact(TargetUnity, rel, append(raw, '\n')), nil
}

func compileUnrealPortraitTable(spec RigSpec, layers []LayerSpec, layerFmt string) (ExportArtifact, error) {
	rows := make([]map[string]any, 0, len(layers))
	for _, l := range layers {
		swayMode := SwayModeRigid
		if l.Sway != nil {
			swayMode = l.Sway.Mode
		}
		rows = append(rows, map[string]any{
			"Name":        l.ID,
			"Role":        l.Role,
			"ZDepth":      l.ZDepth,
			"TexturePath": fmt.Sprintf("/Game/Portraits/%s/layers/%s.%s", spec.ID, l.ID, layerFmt),
			"UnderlapPx":  l.UnderlapPx,
			"SwayMode":    swayMode,
		})
	}
	raw, err := json.MarshalIndent(rows, "", "  ")
	if err != nil {
		return ExportArtifact{}, err
	}
	rel := path.Join(spec.ID, "unreal", fmt.Sprintf("DT_%s_PortraitLayers.json", spec.ID))
	return newPortraitArtifact(TargetUnreal, rel, append(raw, '\n')), nil
}

func portraitGodotResPath(prefix, rel string) string {
	cleanPrefix := strings.Trim(strings.TrimPrefix(strings.TrimSpace(prefix), "res://"), "/")
	cleanRel := strings.TrimLeft(path.Clean(strings.ReplaceAll(rel, "\\", "/")), "/")
	if cleanPrefix == "" || cleanPrefix == "." {
		return "res://" + cleanRel
	}
	return "res://" + path.Join(cleanPrefix, cleanRel)
}

func newPortraitArtifact(target, relPath string, data []byte) ExportArtifact {
	sum := sha256.Sum256(data)
	return ExportArtifact{
		Target:  target,
		RelPath: relPath,
		Data:    data,
		SHA256:  hex.EncodeToString(sum[:]),
	}
}
