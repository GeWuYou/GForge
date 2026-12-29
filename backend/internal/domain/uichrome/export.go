// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package uichrome

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

// ExportOptions configures engine-relative resource paths for compiled UI chrome exports.
type ExportOptions struct {
	GodotResPrefix string
}

// CompileExports deterministically compiles requested export targets ("png", "godot", or "all")
// for a ChromeSpec into memory-backed ExportArtifact records with SHA-256 digests.
func CompileExports(spec ChromeSpec, ramp [7]string, targets []string) ([]ExportArtifact, error) {
	return CompileExportsWithOptions(spec, ramp, targets, ExportOptions{})
}

// CompileExportsWithOptions compiles UI chrome export targets while honoring Godot res:// prefixes.
func CompileExportsWithOptions(spec ChromeSpec, ramp [7]string, targets []string, opts ExportOptions) ([]ExportArtifact, error) {
	if len(spec.Plates) == 0 {
		return nil, domain.InvalidInputError("chrome spec has no plates", nil)
	}
	orderedTargets, err := normalizeExportTargets(targets)
	if err != nil {
		return nil, err
	}

	var out []ExportArtifact
	for _, target := range orderedTargets {
		switch target {
		case TargetPNG:
			items, err := compilePNGArtifacts(spec, ramp, opts)
			if err != nil {
				return nil, err
			}
			out = append(out, items...)
		case TargetGodot:
			out = append(out, compileGodotArtifacts(spec, opts)...)
		case TargetUnity:
			items, err := compileUnityArtifacts(spec, ramp)
			if err != nil {
				return nil, err
			}
			out = append(out, items...)
		case TargetUnreal:
			items, err := compileUnrealArtifacts(spec, ramp)
			if err != nil {
				return nil, err
			}
			out = append(out, items...)
		case TargetCSS:
			out = append(out, compileCSSArtifacts(spec, ramp)...)
		}
	}
	return out, nil
}

func normalizeExportTargets(targets []string) ([]string, error) {
	if len(targets) == 0 {
		return nil, domain.InvalidInputError("at least one export target is required", nil)
	}
	seen := make(map[string]bool, 5)
	for _, t := range targets {
		switch t {
		case TargetPNG:
			seen[TargetPNG] = true
		case TargetGodot:
			seen[TargetGodot] = true
		case TargetUnity:
			seen[TargetUnity] = true
		case TargetUnreal:
			seen[TargetUnreal] = true
		case TargetCSS:
			seen[TargetCSS] = true
		case TargetAll:
			seen[TargetPNG] = true
			seen[TargetGodot] = true
			seen[TargetUnity] = true
			seen[TargetUnreal] = true
			seen[TargetCSS] = true
		default:
			return nil, domain.InvalidInputError(fmt.Sprintf("unsupported export target %q", t), nil)
		}
	}
	var ordered []string
	for _, t := range []string{TargetPNG, TargetGodot, TargetUnity, TargetUnreal, TargetCSS} {
		if seen[t] {
			ordered = append(ordered, t)
		}
	}
	return ordered, nil
}

func compilePNGArtifacts(spec ChromeSpec, ramp [7]string, opts ExportOptions) ([]ExportArtifact, error) {
	baked, err := BakeAllPlates(spec, ramp)
	if err != nil {
		return nil, err
	}
	out := make([]ExportArtifact, 0, len(baked)*2)
	for _, item := range baked {
		pngName := fmt.Sprintf("%s_%s.png", item.PlateID, item.State)
		pngRel := path.Join(spec.ID, pngName)
		out = append(out, newArtifact(TargetPNG, item.PlateID, item.State, pngRel, item.PNGBytes))

		impRel := path.Join(spec.ID, pngName+".import")
		impData := renderGodotPNGImport(godotResPath(opts.GodotResPrefix, pngRel))
		out = append(out, newArtifact(TargetPNG, item.PlateID, item.State, impRel, impData))
	}
	return out, nil
}

func compileGodotArtifacts(spec ChromeSpec, opts ExportOptions) []ExportArtifact {
	totalStates := 0
	for _, plate := range spec.Plates {
		totalStates += len(plate.States)
	}
	out := make([]ExportArtifact, 0, totalStates+1)
	for _, plate := range spec.Plates {
		for _, state := range plate.States {
			rel := path.Join(spec.ID, fmt.Sprintf("%s_%s.tres", plate.ID, state))
			data := renderStyleBoxTextureTRES(spec.ID, plate, state, opts.GodotResPrefix)
			out = append(out, newArtifact(TargetGodot, plate.ID, state, rel, data))
		}
	}
	themeRel := path.Join(spec.ID, fmt.Sprintf("%s_theme.tres", spec.ID))
	themeData := renderGodotThemeTRES(spec, opts.GodotResPrefix)
	out = append(out, newArtifact(TargetGodot, "all", "all", themeRel, themeData))
	return out
}

func godotResPath(prefix, rel string) string {
	cleanPrefix := strings.Trim(strings.TrimPrefix(strings.TrimSpace(prefix), "res://"), "/")
	cleanRel := strings.TrimLeft(path.Clean(strings.ReplaceAll(rel, "\\", "/")), "/")
	if cleanPrefix == "" || cleanPrefix == "." {
		return "res://" + cleanRel
	}
	return "res://" + path.Join(cleanPrefix, cleanRel)
}

func renderGodotPNGImport(sourceResPath string) []byte {
	var sb strings.Builder
	sb.WriteString("[remap]\n\n")
	sb.WriteString("importer=\"texture\"\n")
	sb.WriteString("type=\"CompressedTexture2D\"\n")
	sb.WriteString("metadata={\n")
	sb.WriteString("\"vram_texture\": false\n")
	sb.WriteString("}\n\n")
	sb.WriteString("[deps]\n\n")
	fmt.Fprintf(&sb, "source_file=\"%s\"\n\n", sourceResPath)
	sb.WriteString("[params]\n\n")
	sb.WriteString("compress/mode=0\n")
	sb.WriteString("compress/high_quality=false\n")
	sb.WriteString("compress/lossy_quality=0.7\n")
	sb.WriteString("compress/hdr_compression=1\n")
	sb.WriteString("compress/normal_map=0\n")
	sb.WriteString("compress/channel_pack=0\n")
	sb.WriteString("mipmaps/generate=false\n")
	sb.WriteString("mipmaps/limit=-1\n")
	sb.WriteString("roughness/mode=0\n")
	sb.WriteString("roughness/src_normal=\"\"\n")
	sb.WriteString("process/fix_alpha_border=true\n")
	sb.WriteString("process/premult_alpha=false\n")
	sb.WriteString("process/normal_map_invert_y=false\n")
	sb.WriteString("process/hdr_as_srgb=false\n")
	sb.WriteString("process/hdr_clamp_exposure=false\n")
	sb.WriteString("process/size_limit=0\n")
	sb.WriteString("detect_3d/compress_to=0\n")
	return []byte(sb.String())
}

func renderStyleBoxTextureTRES(specID string, plate PlateSpec, state, resPrefix string) []byte {
	texRel := path.Join(specID, fmt.Sprintf("%s_%s.png", plate.ID, state))
	var sb strings.Builder
	sb.WriteString("[gd_resource type=\"StyleBoxTexture\" load_steps=2 format=3]\n\n")
	fmt.Fprintf(&sb, "[ext_resource type=\"Texture2D\" path=\"%s\" id=\"1_tex\"]\n\n", godotResPath(resPrefix, texRel))
	sb.WriteString("[resource]\n")
	fmt.Fprintf(&sb, "content_margin_left = %.1f\n", float64(plate.ContentMargins.Left))
	fmt.Fprintf(&sb, "content_margin_top = %.1f\n", float64(plate.ContentMargins.Top))
	fmt.Fprintf(&sb, "content_margin_right = %.1f\n", float64(plate.ContentMargins.Right))
	fmt.Fprintf(&sb, "content_margin_bottom = %.1f\n", float64(plate.ContentMargins.Bottom))
	sb.WriteString("texture = ExtResource(\"1_tex\")\n")
	fmt.Fprintf(&sb, "texture_margin_left = %.1f\n", float64(plate.Margins.Left))
	fmt.Fprintf(&sb, "texture_margin_top = %.1f\n", float64(plate.Margins.Top))
	fmt.Fprintf(&sb, "texture_margin_right = %.1f\n", float64(plate.Margins.Right))
	fmt.Fprintf(&sb, "texture_margin_bottom = %.1f\n", float64(plate.Margins.Bottom))
	sb.WriteString("axis_stretch_horizontal = 0\n")
	sb.WriteString("axis_stretch_vertical = 0\n")
	return []byte(sb.String())
}

type themeExtRef struct {
	plate PlateSpec
	state string
	resID string
}

func renderGodotThemeTRES(spec ChromeSpec, resPrefix string) []byte {
	var refs []themeExtRef
	idx := 1
	for _, plate := range spec.Plates {
		for _, state := range plate.States {
			refs = append(refs, themeExtRef{
				plate: plate,
				state: state,
				resID: fmt.Sprintf("%d_%s_%s", idx, plate.ID, state),
			})
			idx++
		}
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "[gd_resource type=\"Theme\" load_steps=%d format=3]\n\n", len(refs)+1)
	for _, ref := range refs {
		styleRel := path.Join(spec.ID, fmt.Sprintf("%s_%s.tres", ref.plate.ID, ref.state))
		fmt.Fprintf(
			&sb,
			"[ext_resource type=\"StyleBox\" path=\"%s\" id=\"%s\"]\n",
			godotResPath(resPrefix, styleRel),
			ref.resID,
		)
	}
	sb.WriteString("\n[resource]\n")
	writeThemeMappings(&sb, spec.Plates, refs)
	return []byte(sb.String())
}

func writeThemeMappings(sb *strings.Builder, plates []PlateSpec, refs []themeExtRef) {
	refByKey := make(map[string]string, len(refs))
	for _, ref := range refs {
		refByKey[ref.plate.ID+"/"+ref.state] = ref.resID
	}

	wroteDefaultButton := false
	wroteDefaultPanel := false
	for _, plate := range plates {
		baseType := godotBaseType(plate.Kind)
		variation := toPascalCase(plate.ID)
		fmt.Fprintf(sb, "%s/base_type = &\"%s\"\n", variation, baseType)

		for _, state := range plate.States {
			resID := refByKey[plate.ID+"/"+state]
			styleKey := godotStyleKey(plate.Kind, state)
			fmt.Fprintf(sb, "%s/styles/%s = ExtResource(\"%s\")\n", variation, styleKey, resID)
			if plate.Kind == KindButton && !wroteDefaultButton {
				fmt.Fprintf(sb, "Button/styles/%s = ExtResource(\"%s\")\n", styleKey, resID)
			}
			if plate.Kind == KindPanelElevated && state == StateNormal && !wroteDefaultPanel {
				fmt.Fprintf(sb, "PanelContainer/styles/panel = ExtResource(\"%s\")\n", resID)
				wroteDefaultPanel = true
			}
		}
		if plate.Kind == KindButton {
			wroteDefaultButton = true
		}
	}
}

func godotBaseType(kind string) string {
	switch kind {
	case KindButton:
		return "Button"
	case KindTab:
		return "TabBar"
	default:
		return "PanelContainer"
	}
}

func godotStyleKey(kind, state string) string {
	switch kind {
	case KindButton:
		return state
	case KindTab:
		switch state {
		case StateHover:
			return "tab_hovered"
		case StatePressed:
			return "tab_selected"
		case StateDisabled:
			return "tab_disabled"
		default:
			return "tab_unselected"
		}
	default:
		if state == StateNormal {
			return "panel"
		}
		return "panel_" + state
	}
}

func toPascalCase(id string) string {
	parts := strings.FieldsFunc(id, func(r rune) bool {
		return r == '_' || r == '-'
	})
	var sb strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		sb.WriteString(strings.ToUpper(p[:1]))
		if len(p) > 1 {
			sb.WriteString(p[1:])
		}
	}
	if sb.Len() == 0 {
		return "ChromePlate"
	}
	return sb.String()
}

func newArtifact(target, plateID, state, relPath string, data []byte) ExportArtifact {
	sum := sha256.Sum256(data)
	return ExportArtifact{
		Target:  target,
		PlateID: plateID,
		State:   state,
		RelPath: relPath,
		Data:    data,
		SHA256:  hex.EncodeToString(sum[:]),
	}
}
