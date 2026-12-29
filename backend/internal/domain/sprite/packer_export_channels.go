// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"strings"
)

func resolvePackedPages(atlas PackedAtlas) ([]PackedAtlasPage, error) {
	if len(atlas.Pages) > 0 {
		return atlas.Pages, nil
	}
	pngBytes := atlas.PNGBytes
	if len(pngBytes) == 0 && atlas.Image != nil {
		var err error
		pngBytes, err = EncodePNG(atlas.Image)
		if err != nil {
			return nil, err
		}
	}
	return []PackedAtlasPage{
		{
			Page:       0,
			Width:      atlas.Width,
			Height:     atlas.Height,
			Efficiency: atlas.Efficiency,
			SHA256:     atlas.SHA256,
			Filename:   AtlasPageFilename(atlas.AtlasID, 0, 1),
			Image:      atlas.Image,
			PNGBytes:   pngBytes,
		},
	}, nil
}

func compilePackedAtlasPagesArtifacts(atlas PackedAtlas, pages []PackedAtlasPage) ([]ExportArtifact, error) {
	totalPages := len(pages)
	var out []ExportArtifact
	for _, p := range pages {
		fname := p.Filename
		if strings.TrimSpace(fname) == "" {
			fname = AtlasPageFilename(atlas.AtlasID, p.Page, totalPages)
		}
		pngBytes := p.PNGBytes
		if len(pngBytes) == 0 && p.Image != nil {
			var err error
			pngBytes, err = EncodePNG(p.Image)
			if err != nil {
				return nil, err
			}
		}
		out = append(out, newSpriteArtifact("atlas", path.Join(atlas.AtlasID, fname), pngBytes))
		for _, ch := range atlas.Channels {
			chBytes := p.ChannelPNG[ch]
			if len(chBytes) == 0 && p.Channels != nil && p.Channels[ch] != nil {
				var err error
				chBytes, err = EncodePNG(p.Channels[ch])
				if err != nil {
					return nil, err
				}
			}
			if len(chBytes) > 0 {
				chFile := AtlasChannelPageFilename(atlas.AtlasID, p.Page, totalPages, ch)
				out = append(out, newSpriteArtifact("atlas_"+ch, path.Join(atlas.AtlasID, chFile), chBytes))
			}
		}
	}
	return out, nil
}

func compilePackedAtlasJSONMulti(atlas PackedAtlas, pages []PackedAtlasPage) (ExportArtifact, error) {
	totalPages := len(pages)
	frames := make(map[string]map[string]any, len(atlas.Frames))
	for _, f := range atlas.Frames {
		px, py := packedFrameTopLeftPivot(f)
		entry := map[string]any{
			"frame":            tpRect{X: f.X, Y: f.Y, W: f.W, H: f.H},
			"rotated":          false,
			"trimmed":          f.Trimmed,
			"spriteSourceSize": tpRect{X: f.SourceX, Y: f.SourceY, W: f.W, H: f.H},
			"sourceSize":       tpSize{W: f.SourceW, H: f.SourceH},
			"pivot":            tpPivot{X: roundTo(px, 4), Y: roundTo(py, 4)},
		}
		if totalPages > 1 {
			entry["page"] = f.Page
		}
		frames[f.Name] = entry
	}
	firstFile := pages[0].Filename
	if strings.TrimSpace(firstFile) == "" {
		firstFile = AtlasPageFilename(atlas.AtlasID, 0, totalPages)
	}
	meta := map[string]any{
		"app":        "GForge",
		"version":    "1.0",
		"image":      firstFile,
		"format":     "RGBA8888",
		"size":       tpSize{W: pages[0].Width, H: pages[0].Height},
		"paddingPx":  atlas.PaddingPx,
		"extrudePx":  atlas.ExtrudePx,
		"powerOfTwo": atlas.PowerOfTwo,
		"efficiency": atlas.Efficiency,
	}
	if len(atlas.Channels) > 0 {
		chFiles := make(map[string]string, len(atlas.Channels))
		for _, ch := range atlas.Channels {
			chFiles[ch] = AtlasChannelPageFilename(atlas.AtlasID, 0, totalPages, ch)
		}
		meta["channels"] = chFiles
	}
	if totalPages > 1 || len(atlas.Channels) > 0 {
		pageDocs := make([]map[string]any, 0, totalPages)
		for _, p := range pages {
			fname := p.Filename
			if strings.TrimSpace(fname) == "" {
				fname = AtlasPageFilename(atlas.AtlasID, p.Page, totalPages)
			}
			pd := map[string]any{
				"page":       p.Page,
				"image":      fname,
				"size":       tpSize{W: p.Width, H: p.Height},
				"efficiency": p.Efficiency,
				"sha256":     p.SHA256,
			}
			if len(atlas.Channels) > 0 {
				chMap := make(map[string]string, len(atlas.Channels))
				for _, ch := range atlas.Channels {
					chMap[ch] = AtlasChannelPageFilename(atlas.AtlasID, p.Page, totalPages, ch)
				}
				pd["channels"] = chMap
			}
			pageDocs = append(pageDocs, pd)
		}
		meta["pages"] = pageDocs
	}
	doc := map[string]any{"frames": frames, "meta": meta}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return ExportArtifact{}, fmt.Errorf("marshal packed atlas json: %w", err)
	}
	return newSpriteArtifact(atlasTargetJSON, path.Join(atlas.AtlasID, atlas.AtlasID+"_atlas.json"), append(raw, '\n')), nil
}

func compilePackedAtlasGodotMulti(atlas PackedAtlas, pages []PackedAtlasPage, resPrefix string) ExportArtifact {
	totalPages := len(pages)
	hasCanvasChannels := atlasHasCanvasTextureChannels(atlas.Channels)

	extCount := 0
	var extBuf strings.Builder
	pageTexExpr := make([]string, totalPages)
	var canvasBuf strings.Builder
	canvasSubCount := 0

	for _, p := range pages {
		fname := p.Filename
		if strings.TrimSpace(fname) == "" {
			fname = AtlasPageFilename(atlas.AtlasID, p.Page, totalPages)
		}
		albedoID := fmt.Sprintf("1_atlas_p%d", p.Page)
		if totalPages == 1 {
			albedoID = "1_atlas"
		}
		extCount++
		fmt.Fprintf(&extBuf, "[ext_resource type=\"Texture2D\" path=\"%s\" id=\"%s\"]\n",
			escapeSpriteGodotString(spriteGodotResPath(resPrefix, path.Join(atlas.AtlasID, fname))), albedoID)

		chExtIDs := make(map[string]string, len(atlas.Channels))
		for _, ch := range atlas.Channels {
			chFile := AtlasChannelPageFilename(atlas.AtlasID, p.Page, totalPages, ch)
			chID := fmt.Sprintf("ch_%s_p%d", ch, p.Page)
			extCount++
			fmt.Fprintf(&extBuf, "[ext_resource type=\"Texture2D\" path=\"%s\" id=\"%s\"]\n",
				escapeSpriteGodotString(spriteGodotResPath(resPrefix, path.Join(atlas.AtlasID, chFile))), chID)
			chExtIDs[ch] = chID
		}

		if hasCanvasChannels {
			ctID := fmt.Sprintf("CanvasTexture_%d", p.Page)
			canvasSubCount++
			fmt.Fprintf(&canvasBuf, "[sub_resource type=\"CanvasTexture\" id=\"%s\"]\n", ctID)
			fmt.Fprintf(&canvasBuf, "diffuse_texture = ExtResource(\"%s\")\n", albedoID)
			if nid, ok := chExtIDs[ChannelNormal]; ok {
				fmt.Fprintf(&canvasBuf, "normal_texture = ExtResource(\"%s\")\n", nid)
			}
			if sid, ok := chExtIDs[ChannelSpecular]; ok {
				fmt.Fprintf(&canvasBuf, "specular_texture = ExtResource(\"%s\")\n", sid)
			} else if mid, ok := chExtIDs[ChannelMask]; ok {
				fmt.Fprintf(&canvasBuf, "specular_texture = ExtResource(\"%s\")\n", mid)
			}
			canvasBuf.WriteByte('\n')
			pageTexExpr[p.Page] = fmt.Sprintf("SubResource(\"%s\")", ctID)
		} else {
			pageTexExpr[p.Page] = fmt.Sprintf("ExtResource(\"%s\")", albedoID)
		}
	}

	loadSteps := extCount + canvasSubCount + len(atlas.Frames) + 1
	var sb strings.Builder
	fmt.Fprintf(&sb, "[gd_resource type=\"SpriteFrames\" load_steps=%d format=3]\n\n", loadSteps)
	sb.WriteString(extBuf.String())
	sb.WriteByte('\n')
	if canvasBuf.Len() > 0 {
		sb.WriteString(canvasBuf.String())
	}
	for i, f := range atlas.Frames {
		pIdx := f.Page
		if pIdx < 0 || pIdx >= len(pageTexExpr) {
			pIdx = 0
		}
		fmt.Fprintf(&sb, "[sub_resource type=\"AtlasTexture\" id=\"AtlasTexture_%d\"]\n", i)
		fmt.Fprintf(&sb, "atlas = %s\n", pageTexExpr[pIdx])
		fmt.Fprintf(&sb, "region = Rect2(%d, %d, %d, %d)\n", f.X, f.Y, f.W, f.H)
		if f.Trimmed {
			fmt.Fprintf(&sb, "margin = Rect2(%d, %d, %d, %d)\n", f.SourceX, f.SourceY, f.SourceW-f.W, f.SourceH-f.H)
		}
		sb.WriteByte('\n')
	}
	writePackedGodotAnimations(&sb, atlas)
	return newSpriteArtifact(TargetGodot, path.Join(atlas.AtlasID, atlas.AtlasID+"_atlas.tres"), []byte(sb.String()))
}

func atlasHasCanvasTextureChannels(channels []string) bool {
	for _, ch := range channels {
		if ch == ChannelNormal || ch == ChannelSpecular || ch == ChannelMask {
			return true
		}
	}
	return false
}

func writePackedGodotAnimations(sb *strings.Builder, atlas PackedAtlas) {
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
			fmt.Fprintf(sb, "{\"duration\": 1.0, \"texture\": SubResource(\"AtlasTexture_%d\")}", frameIdx)
		}
		lower := strings.ToLower(g.name)
		loop := !strings.HasSuffix(lower, "death") && !strings.HasSuffix(lower, "attack")
		fmt.Fprintf(sb, "],\n\"loop\": %t,\n\"name\": &\"%s\",\n\"speed\": %.2f\n}", loop, escapeSpriteGodotString(g.name), g.fps)
	}
	sb.WriteString("]\n")
}

func compilePackedAtlasUnityMulti(atlas PackedAtlas, pages []PackedAtlasPage) []ExportArtifact {
	totalPages := len(pages)
	var out []ExportArtifact
	for _, p := range pages {
		fname := p.Filename
		if strings.TrimSpace(fname) == "" {
			fname = AtlasPageFilename(atlas.AtlasID, p.Page, totalPages)
		}
		var pageFrames []PackedFrame
		for _, f := range atlas.Frames {
			if f.Page == p.Page {
				pageFrames = append(pageFrames, f)
			}
		}
		secEntries := make([]unitySecondaryTex, 0, len(atlas.Channels))
		for _, ch := range atlas.Channels {
			chFile := AtlasChannelPageFilename(atlas.AtlasID, p.Page, totalPages, ch)
			chGUID := deterministicUnityAtlasGUID(atlas.AtlasID, chFile)
			secEntries = append(secEntries, unitySecondaryTex{
				shaderProp: unitySecondaryShaderProp(ch),
				guid:       chGUID,
			})
			out = append(out, compileUnityChannelMeta(atlas.AtlasID, chFile, chGUID, ch))
		}
		out = append(out, compileUnityAtlasPageMeta(atlas.AtlasID, fname, p.Height, pageFrames, secEntries))
	}
	return out
}

type unitySecondaryTex struct {
	shaderProp string
	guid       string
}

func deterministicUnityAtlasGUID(atlasID, file string) string {
	seedKey := "gforge-unity-packed-atlas:" + path.Join(atlasID, file)
	guidBytes := sha256.Sum256([]byte(seedKey))
	return hex.EncodeToString(guidBytes[:16])
}

func unitySecondaryShaderProp(channel string) string {
	switch channel {
	case ChannelNormal:
		return "_NormalMap"
	case ChannelEmission:
		return "_EmissionMap"
	case ChannelSpecular:
		return "_SpecMap"
	case ChannelMask:
		return "_MaskTex"
	default:
		return "_" + strings.ToUpper(channel) + "Tex"
	}
}

func compileUnityChannelMeta(atlasID, chFile, guid, channel string) ExportArtifact {
	texType := 0
	if channel == ChannelNormal {
		texType = 1
	}
	var sb strings.Builder
	sb.WriteString("fileFormatVersion: 2\n")
	fmt.Fprintf(&sb, "guid: %s\n", guid)
	sb.WriteString("TextureImporter:\n")
	fmt.Fprintf(&sb, "  textureType: %d\n", texType)
	sb.WriteString("  filterMode: 0\n")
	sb.WriteString("  textureCompression: 0\n")
	return newSpriteArtifact(TargetUnity, path.Join(atlasID, chFile+".meta"), []byte(sb.String()))
}

func compileUnityAtlasPageMeta(atlasID, texFile string, pageH int, frames []PackedFrame, secondaries []unitySecondaryTex) ExportArtifact {
	seedKey := "gforge-unity-packed-atlas:" + path.Join(atlasID, texFile)
	guid := deterministicUnityAtlasGUID(atlasID, texFile)

	var sb strings.Builder
	sb.WriteString("fileFormatVersion: 2\n")
	fmt.Fprintf(&sb, "guid: %s\n", guid)
	sb.WriteString("TextureImporter:\n")
	sb.WriteString("  internalIDToNameTable:\n")
	for _, f := range frames {
		fmt.Fprintf(&sb, "  - first:\n      213: %d\n    second: %s\n", deterministicUnityInternalID(seedKey, f.Name), f.Name)
	}
	sb.WriteString("  textureType: 8\n")
	sb.WriteString("  spriteMode: 2\n")
	sb.WriteString("  spritePixelsToUnits: 100\n")
	sb.WriteString("  filterMode: 0\n")
	sb.WriteString("  textureCompression: 0\n")
	if len(secondaries) > 0 {
		sb.WriteString("  secondarySpriteTextures:\n")
		for _, sec := range secondaries {
			fmt.Fprintf(&sb, "  - name: %s\n", sec.shaderProp)
			fmt.Fprintf(&sb, "    texture: {fileID: 2800000, guid: %s, type: 3}\n", sec.guid)
		}
	}
	sb.WriteString("  spriteSheet:\n")
	sb.WriteString("    sprites:\n")
	for _, f := range frames {
		unityY := max(0, pageH-(f.Y+f.H))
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
	return newSpriteArtifact(TargetUnity, path.Join(atlasID, texFile+".meta"), []byte(sb.String()))
}
