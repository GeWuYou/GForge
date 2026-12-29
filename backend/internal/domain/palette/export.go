// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package palette

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/GeWuYou/GForge/internal/domain"
)

// ExportArtifact represents one deterministically compiled palette export file in memory.
type ExportArtifact struct {
	Target  string
	BiomeID string
	RelPath string
	Data    []byte
	SHA256  string
}

// ExportOptions configures engine-relative resource paths for compiled palette exports.
type ExportOptions struct {
	GodotResPrefix string
}

// CompileExports deterministically compiles requested export targets for a BiomeThemeSpec.
// Supported targets: lut, ramp, godot, aseprite, gframework.
func CompileExports(spec BiomeThemeSpec, targets []string) ([]ExportArtifact, error) {
	return CompileExportsWithOptions(spec, targets, ExportOptions{})
}

// CompileExportsWithOptions compiles palette export targets while honoring Godot res:// prefixes.
func CompileExportsWithOptions(spec BiomeThemeSpec, targets []string, opts ExportOptions) ([]ExportArtifact, error) {
	if len(spec.Biomes) == 0 {
		return nil, domain.InvalidInputError("biome theme spec has no biomes", nil)
	}
	orderedTargets, err := normalizeExportTargets(targets)
	if err != nil {
		return nil, err
	}

	includeLUT := slices.Contains(orderedTargets, TargetLUT)
	synthesized := SynthesizeTheme(spec)
	var out []ExportArtifact
	for _, target := range orderedTargets {
		items, err := compileTarget(spec, synthesized, target, opts, includeLUT)
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
	}
	return out, nil
}

func normalizeExportTargets(targets []string) ([]string, error) {
	if len(targets) == 0 {
		return nil, domain.InvalidInputError("at least one export target is required", nil)
	}
	seen := make(map[string]bool, len(targets))
	validOrder := []string{TargetLUT, TargetRamp, TargetGodot, TargetAseprite, TargetGFramework, TargetUnity, TargetUnreal, TargetCSS}
	for _, t := range targets {
		switch t {
		case TargetLUT, TargetRamp, TargetGodot, TargetAseprite, TargetGFramework, TargetUnity, TargetUnreal, TargetCSS:
			seen[t] = true
		default:
			return nil, domain.InvalidInputError(fmt.Sprintf("unsupported export target %q", t), nil)
		}
	}
	out := make([]string, 0, len(seen))
	for _, t := range validOrder {
		if seen[t] {
			out = append(out, t)
		}
	}
	return out, nil
}

func compileTarget(spec BiomeThemeSpec, synth []SynthesizedBiome, target string, opts ExportOptions, includeLUT bool) ([]ExportArtifact, error) {
	switch target {
	case TargetLUT:
		return compileLUTArtifacts(spec)
	case TargetRamp:
		return compileRampArtifacts(spec, synth)
	case TargetGodot:
		return compileGodotArtifacts(spec, synth, opts, includeLUT)
	case TargetAseprite:
		return compileAsepriteArtifacts(spec, synth)
	case TargetGFramework:
		return compileGFrameworkArtifacts(spec, synth)
	case TargetUnity:
		return compileUnityArtifacts(spec, synth)
	case TargetUnreal:
		return compileUnrealArtifacts(spec, synth)
	case TargetCSS:
		return compileCSSArtifacts(spec, synth)
	default:
		return nil, domain.InvalidInputError(fmt.Sprintf("unsupported export target %q", target), nil)
	}
}

func compileLUTArtifacts(spec BiomeThemeSpec) ([]ExportArtifact, error) {
	out := make([]ExportArtifact, 0, len(spec.Biomes))
	for _, biome := range spec.Biomes {
		data, err := renderBiomeLUTPNG(biome)
		if err != nil {
			return nil, err
		}
		size := normalizeLUTSize(biome.Lut.Size)
		rel := path.Join(spec.ID, fmt.Sprintf("%s_lut_%d.png", biome.ID, size))
		out = append(out, newArtifact(TargetLUT, biome.ID, rel, data))
	}
	return out, nil
}

func renderBiomeLUTPNG(biome BiomeSpec) ([]byte, error) {
	size := normalizeLUTSize(biome.Lut.Size)
	shadowRGB, err := ParseHex(biome.Atmosphere.ShadowTint)
	if err != nil {
		return nil, err
	}
	keyRGB, err := ParseHex(biome.Atmosphere.KeyLight)
	if err != nil {
		return nil, err
	}
	fogRGB, err := ParseHex(biome.Atmosphere.FogColor)
	if err != nil {
		return nil, err
	}

	shadowLab := LinearSRGBToOKLab(toLinear(shadowRGB))
	keyLab := LinearSRGBToOKLab(toLinear(keyRGB))
	fogLab := LinearSRGBToOKLab(toLinear(fogRGB))
	img := image.NewNRGBA(image.Rect(0, 0, size*size, size))
	denom := float64(size - 1)

	for bIdx := range size {
		bf := float64(bIdx) / denom
		xOffset := bIdx * size
		for gIdx := range size {
			gf := float64(gIdx) / denom
			for rIdx := range size {
				rf := float64(rIdx) / denom
				graded := gradeLUTSample(RGB{R: rf, G: gf, B: bf}, biome, shadowLab, keyLab, fogLab)
				img.SetNRGBA(xOffset+rIdx, gIdx, color.NRGBA{
					R: clampByte(graded.R),
					G: clampByte(graded.G),
					B: clampByte(graded.B),
					A: 255,
				})
			}
		}
	}
	return encodeDeterministicPNG(img)
}

func gradeLUTSample(in RGB, biome BiomeSpec, shadowLab, keyLab, fogLab OKLab) RGB {
	lab := LinearSRGBToOKLab(toLinear(in))
	// Apply contrast around perceptual mid-lightness.
	lab.L = clamp01(0.5 + (lab.L-0.5)*biome.Lut.Contrast)

	// Apply saturation in OKLCH.
	lch := OKLabToOKLCH(lab)
	lch.C = math.Max(0, lch.C*biome.Lut.Saturation)
	graded := OKLCHToOKLab(lch)

	// Shadow cool tint weighted by (1-L)^2 and highlight warm tint weighted by L^2.
	shadowWeight := (1.0 - graded.L) * (1.0 - graded.L) * biome.Lut.ShadowCoolShift * 0.45
	highlightWeight := graded.L * graded.L * biome.Lut.HighlightWarmShift * 0.45
	graded.A += (shadowLab.A-graded.A)*shadowWeight + (keyLab.A-graded.A)*highlightWeight
	graded.B += (shadowLab.B-graded.B)*shadowWeight + (keyLab.B-graded.B)*highlightWeight

	// Subtle global atmospheric biome blend.
	atmo := clampRange(biome.Atmosphere.BiomeStrength, 0, 1) * 0.14
	graded.A += (fogLab.A - graded.A) * atmo
	graded.B += (fogLab.B - graded.B) * atmo

	return OKLCHToSRGB(OKLabToOKLCH(graded))
}

func compileRampArtifacts(spec BiomeThemeSpec, synth []SynthesizedBiome) ([]ExportArtifact, error) {
	out := make([]ExportArtifact, 0, len(spec.Biomes))
	for i, biome := range spec.Biomes {
		roles := biome.Anchors.OrderedRoles()
		maxCols := 1
		for _, r := range roles {
			if stops := len(synth[i].Ramps[r.Role]); stops > maxCols {
				maxCols = stops
			}
		}
		img := image.NewNRGBA(image.Rect(0, 0, maxCols, len(roles)))
		for row, r := range roles {
			stops := synth[i].Ramps[r.Role]
			for col := range maxCols {
				srcIdx := 0
				if len(stops) > 1 && maxCols > 1 {
					srcIdx = int(math.Round(float64(col) * float64(len(stops)-1) / float64(maxCols-1)))
				}
				rgb, err := ParseHex(stops[srcIdx].Hex)
				if err != nil {
					return nil, err
				}
				img.SetNRGBA(col, row, color.NRGBA{
					R: clampByte(rgb.R),
					G: clampByte(rgb.G),
					B: clampByte(rgb.B),
					A: 255,
				})
			}
		}
		data, err := encodeDeterministicPNG(img)
		if err != nil {
			return nil, err
		}
		rel := path.Join(spec.ID, fmt.Sprintf("%s_ramp.png", biome.ID))
		out = append(out, newArtifact(TargetRamp, biome.ID, rel, data))
	}
	return out, nil
}

func compileGodotArtifacts(spec BiomeThemeSpec, synth []SynthesizedBiome, opts ExportOptions, includeLUT bool) ([]ExportArtifact, error) {
	out := make([]ExportArtifact, 0, len(spec.Biomes)+1)
	for _, biome := range spec.Biomes {
		envData, err := renderGodotEnvironmentTRES(spec.ID, biome, opts.GodotResPrefix, includeLUT)
		if err != nil {
			return nil, err
		}
		rel := path.Join(spec.ID, fmt.Sprintf("%s_environment.tres", biome.ID))
		out = append(out, newArtifact(TargetGodot, biome.ID, rel, envData))
	}
	themeData, err := renderGodotThemeColorsTRES(spec, synth)
	if err != nil {
		return nil, err
	}
	themeRel := path.Join(spec.ID, fmt.Sprintf("%s_theme_colors.tres", spec.ID))
	out = append(out, newArtifact(TargetGodot, "all", themeRel, themeData))
	return out, nil
}

func paletteGodotResPath(prefix, rel string) string {
	cleanPrefix := strings.Trim(strings.TrimPrefix(strings.TrimSpace(prefix), "res://"), "/")
	cleanRel := strings.TrimLeft(path.Clean(strings.ReplaceAll(rel, "\\", "/")), "/")
	if cleanPrefix == "" || cleanPrefix == "." {
		return "res://" + cleanRel
	}
	return "res://" + path.Join(cleanPrefix, cleanRel)
}

func renderGodotEnvironmentTRES(specID string, biome BiomeSpec, resPrefix string, includeLUT bool) ([]byte, error) {
	fog, err := ParseHex(biome.Atmosphere.FogColor)
	if err != nil {
		return nil, err
	}
	ambient, err := ParseHex(biome.Atmosphere.ShadowTint)
	if err != nil {
		return nil, err
	}
	size := normalizeLUTSize(biome.Lut.Size)
	lutRel := path.Join(specID, fmt.Sprintf("%s_lut_%d.png", biome.ID, size))

	var sb strings.Builder
	if includeLUT {
		sb.WriteString("[gd_resource type=\"Environment\" load_steps=2 format=3]\n\n")
		fmt.Fprintf(&sb, "[ext_resource type=\"Texture2D\" path=\"%s\" id=\"1_lut\"]\n\n", paletteGodotResPath(resPrefix, lutRel))
	} else {
		sb.WriteString("[gd_resource type=\"Environment\" format=3]\n\n")
	}
	sb.WriteString("[resource]\n")
	sb.WriteString("background_mode = 1\n")
	fmt.Fprintf(&sb, "background_color = Color(%.4f, %.4f, %.4f, 1.0)\n", fog.R, fog.G, fog.B)
	sb.WriteString("ambient_light_source = 2\n")
	fmt.Fprintf(&sb, "ambient_light_color = Color(%.4f, %.4f, %.4f, 1.0)\n", ambient.R, ambient.G, ambient.B)
	sb.WriteString("fog_enabled = true\n")
	fmt.Fprintf(&sb, "fog_light_color = Color(%.4f, %.4f, %.4f, 1.0)\n", fog.R, fog.G, fog.B)
	sb.WriteString("adjustment_enabled = true\n")
	fmt.Fprintf(&sb, "adjustment_contrast = %.4f\n", biome.Lut.Contrast)
	fmt.Fprintf(&sb, "adjustment_saturation = %.4f\n", biome.Lut.Saturation)
	if includeLUT {
		sb.WriteString("adjustment_color_correction = ExtResource(\"1_lut\")\n")
	}
	return []byte(sb.String()), nil
}

func renderGodotThemeColorsTRES(spec BiomeThemeSpec, synth []SynthesizedBiome) ([]byte, error) {
	var sb strings.Builder
	sb.WriteString("[gd_resource type=\"Theme\" format=3]\n\n")
	sb.WriteString("[resource]\n")
	for i, biome := range spec.Biomes {
		roles := biome.Anchors.OrderedRoles()
		for _, r := range roles {
			stops := synth[i].Ramps[r.Role]
			mid := stops[len(stops)/2]
			rgb, err := ParseHex(mid.Hex)
			if err != nil {
				return nil, err
			}
			token := fmt.Sprintf("%s_%s", biome.ID, r.Role)
			fmt.Fprintf(&sb, "Palette/colors/%s = Color(%.4f, %.4f, %.4f, 1.0)\n", token, rgb.R, rgb.G, rgb.B)
		}
	}
	return []byte(sb.String()), nil
}

func compileAsepriteArtifacts(spec BiomeThemeSpec, synth []SynthesizedBiome) ([]ExportArtifact, error) {
	cols := 0
	for i, biome := range spec.Biomes {
		for _, r := range biome.Anchors.OrderedRoles() {
			if n := len(synth[i].Ramps[r.Role]); n > cols {
				cols = n
			}
		}
	}
	if cols <= 0 {
		cols = 5
	}
	var sb strings.Builder
	sb.WriteString("GIMP Palette\n")
	fmt.Fprintf(&sb, "Name: %s\n", spec.Name)
	fmt.Fprintf(&sb, "Columns: %d\n", cols)
	sb.WriteString("# Generated deterministically by GForge\n")

	for i, biome := range spec.Biomes {
		for _, r := range biome.Anchors.OrderedRoles() {
			for _, stop := range synth[i].Ramps[r.Role] {
				rgb, err := ParseHex(stop.Hex)
				if err != nil {
					return nil, err
				}
				fmt.Fprintf(
					&sb,
					"%3d %3d %3d\t%s/%s/%d\n",
					clampByte(rgb.R),
					clampByte(rgb.G),
					clampByte(rgb.B),
					biome.ID,
					r.Role,
					stop.Index,
				)
			}
		}
	}
	rel := path.Join(spec.ID, fmt.Sprintf("%s.gpl", spec.ID))
	return []ExportArtifact{newArtifact(TargetAseprite, "all", rel, []byte(sb.String()))}, nil
}

type gframeworkExportDoc struct {
	SchemaVersion int                     `yaml:"schemaVersion"`
	ID            string                  `yaml:"id"`
	Name          string                  `yaml:"name"`
	StyleProfile  string                  `yaml:"styleProfile"`
	Biomes        []gframeworkBiomeExport `yaml:"biomes"`
}

type gframeworkBiomeExport struct {
	ID             string                       `yaml:"id"`
	Name           string                       `yaml:"name"`
	ShaderUniforms gframeworkShaderUniformsSpec `yaml:"shaderUniforms"`
	Ramps          []gframeworkRoleRamp         `yaml:"ramps"`
}

type gframeworkShaderUniformsSpec struct {
	BiomeColor    string  `yaml:"biome_color"`
	BiomeStrength float64 `yaml:"biome_strength"`
	RimColor      string  `yaml:"rim_color"`
	KeyLight      string  `yaml:"key_light"`
	ShadowTint    string  `yaml:"shadow_tint"`
	FogColor      string  `yaml:"fog_color"`
}

type gframeworkRoleRamp struct {
	Role  string   `yaml:"role"`
	Stops []string `yaml:"stops"`
}

func compileGFrameworkArtifacts(spec BiomeThemeSpec, synth []SynthesizedBiome) ([]ExportArtifact, error) {
	doc := gframeworkExportDoc{
		SchemaVersion: spec.SchemaVersion,
		ID:            spec.ID,
		Name:          spec.Name,
		StyleProfile:  spec.StyleProfile,
		Biomes:        make([]gframeworkBiomeExport, 0, len(spec.Biomes)),
	}
	for i, biome := range spec.Biomes {
		roles := biome.Anchors.OrderedRoles()
		ramps := make([]gframeworkRoleRamp, 0, len(roles))
		for _, r := range roles {
			stops := synth[i].Ramps[r.Role]
			hexes := make([]string, len(stops))
			for j, st := range stops {
				hexes[j] = st.Hex
			}
			ramps = append(ramps, gframeworkRoleRamp{Role: r.Role, Stops: hexes})
		}
		groundStops := synth[i].Ramps[RoleGround]
		biomeColor := groundStops[len(groundStops)/2].Hex
		doc.Biomes = append(doc.Biomes, gframeworkBiomeExport{
			ID:   biome.ID,
			Name: biome.Name,
			ShaderUniforms: gframeworkShaderUniformsSpec{
				BiomeColor:    biomeColor,
				BiomeStrength: biome.Atmosphere.BiomeStrength,
				RimColor:      biome.Atmosphere.RimColor,
				KeyLight:      biome.Atmosphere.KeyLight,
				ShadowTint:    biome.Atmosphere.ShadowTint,
				FogColor:      biome.Atmosphere.FogColor,
			},
			Ramps: ramps,
		})
	}
	data, err := yaml.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("marshal gframework yaml: %w", err)
	}
	rel := path.Join(spec.ID, fmt.Sprintf("%s.biome_themes.yaml", spec.ID))
	return []ExportArtifact{newArtifact(TargetGFramework, "all", rel, data)}, nil
}

func encodeDeterministicPNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("encode png: %w", err)
	}
	return buf.Bytes(), nil
}

func newArtifact(target, biomeID, relPath string, data []byte) ExportArtifact {
	sum := sha256.Sum256(data)
	return ExportArtifact{
		Target:  target,
		BiomeID: biomeID,
		RelPath: relPath,
		Data:    data,
		SHA256:  hex.EncodeToString(sum[:]),
	}
}

func normalizeLUTSize(size int) int {
	switch size {
	case 16, 32, 64:
		return size
	default:
		return 32
	}
}
