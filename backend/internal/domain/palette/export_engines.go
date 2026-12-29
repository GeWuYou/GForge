// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package palette

import (
	"encoding/json"
	"fmt"
	"path"
	"strings"
)

type unityColor struct {
	R float64 `json:"r"`
	G float64 `json:"g"`
	B float64 `json:"b"`
	A float64 `json:"a"`
}

type unityBiomeScriptable struct {
	ID            string                  `json:"id"`
	Name          string                  `json:"name"`
	KeyLight      unityColor              `json:"keyLight"`
	ShadowTint    unityColor              `json:"shadowTint"`
	FogColor      unityColor              `json:"fogColor"`
	RimColor      unityColor              `json:"rimColor"`
	BiomeStrength float64                 `json:"biomeStrength"`
	Ramps         map[string][]unityColor `json:"ramps"`
}

type unityPaletteAsset struct {
	SchemaVersion int                    `json:"schemaVersion"`
	AssetType     string                 `json:"assetType"`
	ID            string                 `json:"id"`
	Name          string                 `json:"name"`
	StyleProfile  string                 `json:"styleProfile"`
	Biomes        []unityBiomeScriptable `json:"biomes"`
}

func compileUnityArtifacts(spec BiomeThemeSpec, synth []SynthesizedBiome) ([]ExportArtifact, error) {
	asset := unityPaletteAsset{
		SchemaVersion: 1,
		AssetType:     "GForge.BiomePaletteScriptableObject",
		ID:            spec.ID,
		Name:          spec.Name,
		StyleProfile:  spec.StyleProfile,
		Biomes:        make([]unityBiomeScriptable, 0, len(spec.Biomes)),
	}
	var hlsl strings.Builder
	hlsl.WriteString("// Generated deterministically by GForge — Unity URP Biome Palette Include\n")
	hlsl.WriteString("#ifndef GFORGE_PALETTE_" + strings.ToUpper(sanitizeIdent(spec.ID)) + "_INCLUDED\n")
	hlsl.WriteString("#define GFORGE_PALETTE_" + strings.ToUpper(sanitizeIdent(spec.ID)) + "_INCLUDED\n\n")

	for i, b := range spec.Biomes {
		keyC, err := hexToUnityColor(b.Atmosphere.KeyLight)
		if err != nil {
			return nil, err
		}
		shadC, err := hexToUnityColor(b.Atmosphere.ShadowTint)
		if err != nil {
			return nil, err
		}
		fogC, err := hexToUnityColor(b.Atmosphere.FogColor)
		if err != nil {
			return nil, err
		}
		rimC, err := hexToUnityColor(b.Atmosphere.RimColor)
		if err != nil {
			return nil, err
		}
		ramps := make(map[string][]unityColor)
		bPrefix := strings.ToUpper(sanitizeIdent(b.ID))
		fmt.Fprintf(&hlsl, "static const half4 GFORGE_%s_KEY_LIGHT = half4(%.4f, %.4f, %.4f, 1.0);\n", bPrefix, keyC.R, keyC.G, keyC.B)
		fmt.Fprintf(&hlsl, "static const half4 GFORGE_%s_SHADOW_TINT = half4(%.4f, %.4f, %.4f, 1.0);\n", bPrefix, shadC.R, shadC.G, shadC.B)
		fmt.Fprintf(&hlsl, "static const half4 GFORGE_%s_FOG_COLOR = half4(%.4f, %.4f, %.4f, 1.0);\n", bPrefix, fogC.R, fogC.G, fogC.B)

		for _, r := range b.Anchors.OrderedRoles() {
			stops := synth[i].Ramps[r.Role]
			cols := make([]unityColor, 0, len(stops))
			for _, st := range stops {
				uc, cErr := hexToUnityColor(st.Hex)
				if cErr != nil {
					return nil, cErr
				}
				cols = append(cols, uc)
			}
			ramps[r.Role] = cols
			mid := cols[len(cols)/2]
			fmt.Fprintf(&hlsl, "static const half4 GFORGE_%s_%s = half4(%.4f, %.4f, %.4f, 1.0);\n",
				bPrefix, strings.ToUpper(sanitizeIdent(r.Role)), mid.R, mid.G, mid.B)
		}
		hlsl.WriteString("\n")
		asset.Biomes = append(asset.Biomes, unityBiomeScriptable{
			ID:            b.ID,
			Name:          b.Name,
			KeyLight:      keyC,
			ShadowTint:    shadC,
			FogColor:      fogC,
			RimColor:      rimC,
			BiomeStrength: b.Atmosphere.BiomeStrength,
			Ramps:         ramps,
		})
	}
	hlsl.WriteString("#endif\n")

	rawJSON, err := json.MarshalIndent(asset, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal unity palette json: %w", err)
	}
	return []ExportArtifact{
		newArtifact(TargetUnity, "all", path.Join(spec.ID, "unity", spec.ID+".palette.asset.json"), append(rawJSON, '\n')),
		newArtifact(TargetUnity, "all", path.Join(spec.ID, "unity", spec.ID+"_URP.hlsl"), []byte(hlsl.String())),
	}, nil
}

type unrealLinearColor struct {
	R float64 `json:"R"`
	G float64 `json:"G"`
	B float64 `json:"B"`
	A float64 `json:"A"`
}

type unrealPaletteRow struct {
	Name          string            `json:"Name"`
	DisplayName   string            `json:"DisplayName"`
	BiomeStrength float64           `json:"BiomeStrength"`
	KeyLight      unrealLinearColor `json:"KeyLight"`
	ShadowTint    unrealLinearColor `json:"ShadowTint"`
	FogColor      unrealLinearColor `json:"FogColor"`
	RimColor      unrealLinearColor `json:"RimColor"`
	GroundHex     string            `json:"GroundHex"`
	FoliageHex    string            `json:"FoliageHex"`
	StructuralHex string            `json:"StructuralHex"`
	Interactive   string            `json:"InteractiveHex"`
	HazardHex     string            `json:"HazardHex"`
	UISurfaceHex  string            `json:"UISurfaceHex"`
	UITextHex     string            `json:"UITextHex"`
}

func compileUnrealArtifacts(spec BiomeThemeSpec, synth []SynthesizedBiome) ([]ExportArtifact, error) {
	rows := make([]unrealPaletteRow, 0, len(spec.Biomes))
	for i, b := range spec.Biomes {
		keyL, err := hexToUnrealLinear(b.Atmosphere.KeyLight)
		if err != nil {
			return nil, err
		}
		shadL, err := hexToUnrealLinear(b.Atmosphere.ShadowTint)
		if err != nil {
			return nil, err
		}
		fogL, err := hexToUnrealLinear(b.Atmosphere.FogColor)
		if err != nil {
			return nil, err
		}
		rimL, err := hexToUnrealLinear(b.Atmosphere.RimColor)
		if err != nil {
			return nil, err
		}
		midHex := func(role string) string {
			stops := synth[i].Ramps[role]
			if len(stops) == 0 {
				return "#000000"
			}
			return stops[len(stops)/2].Hex
		}
		rows = append(rows, unrealPaletteRow{
			Name:          b.ID,
			DisplayName:   b.Name,
			BiomeStrength: b.Atmosphere.BiomeStrength,
			KeyLight:      keyL,
			ShadowTint:    shadL,
			FogColor:      fogL,
			RimColor:      rimL,
			GroundHex:     midHex(RoleGround),
			FoliageHex:    midHex(RoleFoliage),
			StructuralHex: midHex(RoleStructural),
			Interactive:   midHex(RoleInteractive),
			HazardHex:     midHex(RoleHazard),
			UISurfaceHex:  midHex(RoleUISurface),
			UITextHex:     midHex(RoleUIText),
		})
	}
	rawJSON, err := json.MarshalIndent(rows, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal unreal datatable: %w", err)
	}
	rel := path.Join(spec.ID, "unreal", fmt.Sprintf("DT_%s_Palette.json", sanitizeIdent(spec.ID)))
	return []ExportArtifact{newArtifact(TargetUnreal, "all", rel, append(rawJSON, '\n'))}, nil
}

func compileCSSArtifacts(spec BiomeThemeSpec, synth []SynthesizedBiome) ([]ExportArtifact, error) {
	var sb strings.Builder
	fmt.Fprintf(&sb, "/* Generated deterministically by GForge — Palette %s (%s) */\n", spec.ID, spec.Name)
	sb.WriteString(":root {\n")
	for i, b := range spec.Biomes {
		bKey := sanitizeCSSIdent(b.ID)
		fmt.Fprintf(&sb, "  /* Biome: %s */\n", b.Name)
		fmt.Fprintf(&sb, "  --gf-%s-key-light: %s;\n", bKey, b.Atmosphere.KeyLight)
		fmt.Fprintf(&sb, "  --gf-%s-shadow-tint: %s;\n", bKey, b.Atmosphere.ShadowTint)
		fmt.Fprintf(&sb, "  --gf-%s-fog-color: %s;\n", bKey, b.Atmosphere.FogColor)
		fmt.Fprintf(&sb, "  --gf-%s-rim-color: %s;\n", bKey, b.Atmosphere.RimColor)
		for _, r := range b.Anchors.OrderedRoles() {
			rKey := sanitizeCSSIdent(r.Role)
			stops := synth[i].Ramps[r.Role]
			for _, st := range stops {
				fmt.Fprintf(&sb, "  --gf-%s-%s-%d: %s;\n", bKey, rKey, st.Index, st.Hex)
			}
			if len(stops) > 0 {
				mid := stops[len(stops)/2]
				fmt.Fprintf(&sb, "  --gf-%s-%s: %s;\n", bKey, rKey, mid.Hex)
			}
		}
	}
	sb.WriteString("}\n")
	rel := path.Join(spec.ID, "css", spec.ID+"_tokens.css")
	return []ExportArtifact{newArtifact(TargetCSS, "all", rel, []byte(sb.String()))}, nil
}

func hexToUnityColor(hexStr string) (unityColor, error) {
	rgb, err := ParseHex(hexStr)
	if err != nil {
		return unityColor{}, err
	}
	return unityColor{R: round4(rgb.R), G: round4(rgb.G), B: round4(rgb.B), A: 1.0}, nil
}

func hexToUnrealLinear(hexStr string) (unrealLinearColor, error) {
	rgb, err := ParseHex(hexStr)
	if err != nil {
		return unrealLinearColor{}, err
	}
	lin := toLinear(rgb)
	return unrealLinearColor{R: round4(lin.R), G: round4(lin.G), B: round4(lin.B), A: 1.0}, nil
}

func round4(v float64) float64 {
	return float64(int(v*10000+0.5)) / 10000
}

func sanitizeIdent(s string) string {
	var sb strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
		} else {
			sb.WriteByte('_')
		}
	}
	if sb.Len() == 0 {
		return "palette"
	}
	return sb.String()
}

func sanitizeCSSIdent(s string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
		} else {
			sb.WriteByte('-')
		}
	}
	return strings.Trim(sb.String(), "-")
}
