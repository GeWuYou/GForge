// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package palette

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

func resolveSwapSkins(spec BiomeThemeSpec, explicit []SwapSkinSpec) []SwapSkinSpec {
	if len(explicit) > 0 {
		out := make([]SwapSkinSpec, len(explicit))
		for i, s := range explicit {
			if strings.TrimSpace(s.ID) == "" {
				s.ID = fmt.Sprintf("skin-%d", i+1)
			}
			if strings.TrimSpace(s.Name) == "" {
				s.Name = s.ID
			}
			out[i] = s
		}
		return out
	}
	out := make([]SwapSkinSpec, 0, len(spec.Biomes))
	for _, b := range spec.Biomes {
		name := b.Name
		if strings.TrimSpace(name) == "" {
			name = b.ID
		}
		out = append(out, SwapSkinSpec{
			ID:      b.ID,
			Name:    name,
			BiomeID: b.ID,
		})
	}
	return out
}

func buildSwapRows(spec BiomeThemeSpec, basePalette []indexedColor, skins []SwapSkinSpec) ([]SwapSkinRow, [][]color.NRGBA, error) {
	biomeByID := make(map[string]BiomeSpec, len(spec.Biomes))
	for _, b := range spec.Biomes {
		biomeByID[b.ID] = b
	}
	var refBiome *BiomeSpec
	if len(spec.Biomes) > 0 {
		refBiome = &spec.Biomes[0]
	}

	rows := make([]SwapSkinRow, 0, 1+len(skins))
	rowRGBs := make([][]color.NRGBA, 0, 1+len(skins))

	baseHex := make([]string, len(basePalette))
	baseRGBA := make([]color.NRGBA, len(basePalette))
	for i, c := range basePalette {
		baseHex[i] = c.hex
		baseRGBA[i] = color.NRGBA{R: c.key.r, G: c.key.g, B: c.key.b, A: 255}
	}
	rows = append(rows, SwapSkinRow{RowIndex: 0, ID: "base", Name: "Base", Colors: baseHex})
	rowRGBs = append(rowRGBs, baseRGBA)

	for sIdx, skin := range skins {
		remapNorm, err := normalizeSkinRemap(skin.Remap)
		if err != nil {
			return nil, nil, err
		}
		var targetBiome *BiomeSpec
		if strings.TrimSpace(skin.BiomeID) != "" {
			b, ok := biomeByID[skin.BiomeID]
			if !ok {
				return nil, nil, domain.InvalidInputError(fmt.Sprintf("unknown biomeId %q in swap skin %q", skin.BiomeID, skin.ID), nil)
			}
			targetBiome = &b
		}
		hexRow := make([]string, len(basePalette))
		rgbaRow := make([]color.NRGBA, len(basePalette))
		for i, c := range basePalette {
			mapped, mErr := mapBaseColorForSkin(c, skin, remapNorm, refBiome, targetBiome)
			if mErr != nil {
				return nil, nil, mErr
			}
			hexRow[i] = FormatHex(mapped)
			rgbaRow[i] = color.NRGBA{R: clampByte(mapped.R), G: clampByte(mapped.G), B: clampByte(mapped.B), A: 255}
		}
		rows = append(rows, SwapSkinRow{
			RowIndex: sIdx + 1,
			ID:       skin.ID,
			Name:     skin.Name,
			BiomeID:  skin.BiomeID,
			Colors:   hexRow,
		})
		rowRGBs = append(rowRGBs, rgbaRow)
	}
	return rows, rowRGBs, nil
}

func normalizeSkinRemap(raw map[string]string) (map[string]RGB, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	out := make(map[string]RGB, len(raw))
	for fromHex, toHex := range raw {
		fromRGB, err := ParseHex(fromHex)
		if err != nil {
			return nil, err
		}
		toRGB, err := ParseHex(toHex)
		if err != nil {
			return nil, err
		}
		out[FormatHex(fromRGB)] = toRGB
	}
	return out, nil
}

func mapBaseColorForSkin(
	base indexedColor,
	skin SwapSkinSpec,
	remap map[string]RGB,
	refBiome, targetBiome *BiomeSpec,
) (RGB, error) {
	if exact, ok := remap[base.hex]; ok {
		return exact, nil
	}
	cur := base.rgb
	if targetBiome != nil {
		graded, err := applyBiomeSwapTransform(cur, refBiome, *targetBiome)
		if err != nil {
			return RGB{}, err
		}
		cur = graded
	}
	if skin.HueShiftDeg != 0 || skin.SatMult != 0 || skin.LightShift != 0 {
		lch := RGBToOKLCH(cur)
		satMult := skin.SatMult
		if satMult <= 0 {
			satMult = 1.0
		}
		lch.L = clamp01(lch.L + skin.LightShift)
		lch.C = math.Max(0, lch.C*satMult)
		lch.H = normalizeHue(lch.H + skin.HueShiftDeg)
		cur = OKLCHToSRGB(lch)
	}
	return cur, nil
}

func applyBiomeSwapTransform(in RGB, refBiome *BiomeSpec, target BiomeSpec) (RGB, error) {
	shadowRGB, err := ParseHex(target.Atmosphere.ShadowTint)
	if err != nil {
		return RGB{}, err
	}
	keyRGB, err := ParseHex(target.Atmosphere.KeyLight)
	if err != nil {
		return RGB{}, err
	}
	fogRGB, err := ParseHex(target.Atmosphere.FogColor)
	if err != nil {
		return RGB{}, err
	}
	cur := in
	if refBiome != nil && refBiome.ID != target.ID {
		cur = transferBiomeAnchorDelta(cur, *refBiome, target)
	}
	return gradeLUTSample(
		cur,
		target,
		LinearSRGBToOKLab(toLinear(shadowRGB)),
		LinearSRGBToOKLab(toLinear(keyRGB)),
		LinearSRGBToOKLab(toLinear(fogRGB)),
	), nil
}

func transferBiomeAnchorDelta(in RGB, refBiome, targetBiome BiomeSpec) RGB {
	lch := RGBToOKLCH(in)
	lab := OKLCHToOKLab(lch)
	refRoles := refBiome.Anchors.OrderedRoles()
	tgtRoles := targetBiome.Anchors.OrderedRoles()
	bestIdx := 0
	bestD := math.MaxFloat64
	for i, r := range refRoles {
		aLab := OKLCHToOKLab(OKLCH{L: r.Anchor.L, C: r.Anchor.C, H: r.Anchor.H})
		if d := OKLabDistance(lab, aLab); d < bestD {
			bestD = d
			bestIdx = i
		}
	}
	srcA := refRoles[bestIdx].Anchor
	dstA := tgtRoles[bestIdx].Anchor
	weight := math.Exp(-bestD * 3.0)
	dh := shortestHueDelta(srcA.H, dstA.H)
	next := OKLCH{
		L: clamp01(lch.L + (dstA.L-srcA.L)*0.5*weight),
		C: math.Max(0, lch.C+(dstA.C-srcA.C)*0.5*weight),
		H: normalizeHue(lch.H + dh*weight),
	}
	return OKLCHToSRGB(next)
}

func renderSwapLUTImage(rows [][]color.NRGBA) *image.NRGBA {
	h := len(rows)
	w := len(rows[0])
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y, row := range rows {
		for x, c := range row {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func renderBakedSkinImage(srcImg image.Image, indexGrid []int, skinRow []color.NRGBA, alphaCutoff uint8) *image.NRGBA {
	b := srcImg.Bounds()
	w, h := b.Dx(), b.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			idx := indexGrid[y*w+x]
			if idx < 0 || idx >= len(skinRow) {
				continue
			}
			orig := color.NRGBAModel.Convert(srcImg.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			if orig.A < alphaCutoff {
				continue
			}
			c := skinRow[idx]
			c.A = orig.A
			out.SetNRGBA(x, y, c)
		}
	}
	return out
}

func renderGodotPaletteSwapShader(assetID string, lutWidth, lutHeight int) []byte {
	src := fmt.Sprintf(`// Generated deterministically by GForge — Godot 4 Runtime Palette-Swap LUT Shader (%s)
shader_type canvas_item;

uniform sampler2D swap_lut : filter_nearest, repeat_disable;
uniform int skin_index : hint_range(0, %d) = 0;
uniform int lut_width = %d;
uniform int lut_height = %d;

void fragment() {
	vec4 indexed = texture(TEXTURE, UV);
	if (indexed.a <= 0.001) {
		discard;
	}
	float color_idx = floor(indexed.r * 255.0 + 0.5);
	float u = (clamp(color_idx, 0.0, float(max(lut_width - 1, 0))) + 0.5) / float(max(lut_width, 1));
	float row = clamp(float(skin_index), 0.0, float(max(lut_height - 1, 0)));
	float v = (row + 0.5) / float(max(lut_height, 1));
	vec4 swapped = texture(swap_lut, vec2(u, v));
	COLOR = vec4(swapped.rgb * COLOR.rgb, indexed.a * COLOR.a);
}
`, assetID, max(0, lutHeight-1), max(1, lutWidth), max(1, lutHeight))
	return []byte(src)
}

func renderUnityPaletteSwapShader(assetID string, lutWidth, lutHeight int) []byte {
	ident := sanitizeIdent(assetID)
	src := fmt.Sprintf(`// Generated deterministically by GForge — Unity URP 2D Runtime Palette-Swap LUT Shader (%s)
Shader "GForge/PaletteSwap/%s"
{
    Properties
    {
        [PerRendererData] _MainTex ("Indexed Sprite", 2D) = "white" {}
        _SwapLUT ("Swap LUT (Point/Clamp)", 2D) = "white" {}
        _SkinIndex ("Skin Row Index", Float) = 0
        _LutWidth ("LUT Width", Float) = %d
        _LutHeight ("LUT Height", Float) = %d
        _Color ("Tint", Color) = (1,1,1,1)
    }
    SubShader
    {
        Tags { "Queue"="Transparent" "RenderType"="Transparent" "RenderPipeline"="UniversalPipeline" }
        Blend SrcAlpha OneMinusSrcAlpha
        Cull Off
        ZWrite Off

        Pass
        {
            HLSLPROGRAM
            #pragma vertex vert
            #pragma fragment frag
            #include "Packages/com.unity.render-pipelines.universal/ShaderLibrary/Core.hlsl"

            TEXTURE2D(_MainTex);
            SAMPLER(sampler_MainTex);
            TEXTURE2D(_SwapLUT);
            SAMPLER(sampler_PointClamp);

            CBUFFER_START(UnityPerMaterial)
                float4 _Color;
                float _SkinIndex;
                float _LutWidth;
                float _LutHeight;
            CBUFFER_END

            struct Attributes
            {
                float4 positionOS : POSITION;
                float2 uv : TEXCOORD0;
                float4 color : COLOR;
            };

            struct Varyings
            {
                float4 positionHCS : SV_POSITION;
                float2 uv : TEXCOORD0;
                float4 color : COLOR;
            };

            Varyings vert(Attributes IN)
            {
                Varyings OUT;
                OUT.positionHCS = TransformObjectToHClip(IN.positionOS.xyz);
                OUT.uv = IN.uv;
                OUT.color = IN.color * _Color;
                return OUT;
            }

            half4 frag(Varyings IN) : SV_Target
            {
                half4 indexed = SAMPLE_TEXTURE2D(_MainTex, sampler_MainTex, IN.uv);
                clip(indexed.a - 0.001h);
                float colorIdx = floor(indexed.r * 255.0 + 0.5);
                float w = max(_LutWidth, 1.0);
                float h = max(_LutHeight, 1.0);
                float u = (clamp(colorIdx, 0.0, w - 1.0) + 0.5) / w;
                float row = clamp(floor(_SkinIndex + 0.5), 0.0, h - 1.0);
                // Flip V for Unity bottom-left texture origin so row 0 maps to top row of LUT PNG.
                float v = 1.0 - ((row + 0.5) / h);
                half4 swapped = SAMPLE_TEXTURE2D(_SwapLUT, sampler_PointClamp, float2(u, v));
                return half4(swapped.rgb * IN.color.rgb, indexed.a * IN.color.a);
            }
            ENDHLSL
        }
    }
}
`, assetID, ident, max(1, lutWidth), max(1, lutHeight))
	return []byte(src)
}
