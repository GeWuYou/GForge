// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"  // Register GIF decoder for image.DecodeConfig dimensions.
	_ "image/jpeg" // Register JPEG decoder for image.DecodeConfig dimensions.
	_ "image/png"  // Register PNG decoder for image.DecodeConfig dimensions.
	"path/filepath"
	"regexp"
	"strings"
)

var (
	tresColorRe = regexp.MustCompile(`([A-Za-z0-9_]+)\s*=\s*Color\(([^)]+)\)`)
	tresFontRe  = regexp.MustCompile(`path="res://([^"]+\.(?:ttf|otf|woff2?))"`)
)

func observeImageSource(wfs FS, cfg Config, src SourceConfig, gitMap map[string]string) ([]ObservedAsset, []string) {
	var warnings []string

	asepriteByStem := indexAsepriteSources(wfs, src.SourceDirs)
	manifestMeta, manifestWarnings := parseTolerantImageManifests(wfs, cfg, src)
	warnings = append(warnings, manifestWarnings...)
	themeTokens := parseGodotThemeTokens(wfs, cfg, firstNonEmptyStr(src.Theme, cfg.Project.Theme))

	if src.Domain == "portrait" {
		celAssets, celWarns := observeCelStripPortraits(wfs, src, gitMap)
		if len(celAssets) > 0 {
			return celAssets, append(warnings, celWarns...)
		}
		warnings = append(warnings, celWarns...)
	}

	files := walkMatchingFiles(wfs, src.Paths, src.Globs, src.Exclude)
	assets := make([]ObservedAsset, 0, len(files))
	for _, rel := range files {
		asset, warn, ok := observeOneImageFile(wfs, src, rel, gitMap, manifestMeta, asepriteByStem, themeTokens)
		if warn != "" {
			warnings = append(warnings, warn)
		}
		if ok {
			assets = append(assets, asset)
		}
	}
	return assets, warnings
}

func observeOneImageFile(
	wfs FS,
	src SourceConfig,
	rel string,
	gitMap map[string]string,
	manifestMeta map[string]map[string]any,
	asepriteByStem map[string]string,
	themeTokens map[string]any,
) (ObservedAsset, string, bool) {
	ext := strings.ToLower(filepath.Ext(rel))
	if !isSupportedImageExt(ext) {
		return ObservedAsset{}, "", false
	}
	raw, err := wfs.ReadFile(rel)
	if err != nil {
		return ObservedAsset{}, fmt.Sprintf("%s: read %s: %v", src.ID, rel, err), false
	}
	stem := strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
	meta := buildImageMetadata(wfs, src, rel, ext, stem, raw, manifestMeta, asepriteByStem, themeTokens)

	canonicalID := rel
	if idVal, ok := meta["id"].(string); ok && strings.TrimSpace(idVal) != "" {
		canonicalID = src.ID + ":" + strings.TrimSpace(idVal)
	}
	name := filepath.Base(rel)
	if nVal, ok := meta["name"].(string); ok && strings.TrimSpace(nVal) != "" {
		name = strings.TrimSpace(nVal)
	}
	return ObservedAsset{
		CanonicalID: canonicalID,
		Domain:      src.Domain,
		SourceID:    src.ID,
		Kind:        classifyImageKind(src.Domain, ext, meta),
		Name:        name,
		RelPath:     rel,
		MIMEType:    inferMIME(rel),
		ByteSize:    int64(len(raw)),
		SHA256:      hashBytesHex(raw),
		GitStatus:   fileGitStatus(gitMap, rel),
		Metadata:    meta,
	}, "", true
}

func isSupportedImageExt(ext string) bool {
	switch ext {
	case ".png", ".svg", ".webp", ".jpg", ".jpeg", ".gdshader":
		return true
	default:
		return false
	}
}

func buildImageMetadata(
	wfs FS,
	src SourceConfig,
	rel, ext, stem string,
	raw []byte,
	manifestMeta map[string]map[string]any,
	asepriteByStem map[string]string,
	themeTokens map[string]any,
) map[string]any {
	meta := map[string]any{}
	if ext == ".png" || ext == ".jpg" || ext == ".jpeg" {
		if imgCfg, _, decErr := image.DecodeConfig(bytes.NewReader(raw)); decErr == nil {
			meta["width"] = imgCfg.Width
			meta["height"] = imgCfg.Height
		}
	}
	if entry, ok := lookupManifestEntry(manifestMeta, rel, stem); ok {
		for k, v := range entry {
			meta[k] = v
		}
	}
	if aseRel, ok := asepriteByStem[strings.ToLower(stem)]; ok {
		meta["asepriteSource"] = aseRel
		if isSourceNewer(wfs, aseRel, rel) {
			meta["asepriteStale"] = true
		}
	}
	if src.Domain == "uichrome" && len(themeTokens) > 0 {
		meta["themeTokens"] = themeTokens
	}
	return meta
}

func isSourceNewer(wfs FS, srcRel, dstRel string) bool {
	aseInfo, errA := wfs.Stat(srcRel)
	pngInfo, errP := wfs.Stat(dstRel)
	return errA == nil && errP == nil && aseInfo.ModTime().After(pngInfo.ModTime())
}

func observeCelStripPortraits(wfs FS, src SourceConfig, gitMap map[string]string) ([]ObservedAsset, []string) {
	animFiles := walkMatchingFiles(wfs, src.Paths, []string{"**/portrait_anim.json"}, src.Exclude)
	if len(animFiles) == 0 {
		return nil, nil
	}
	var assets []ObservedAsset
	var warnings []string
	for _, animRel := range animFiles {
		rawAnim, err := wfs.ReadFile(animRel)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: read %s: %v", src.ID, animRel, err))
			continue
		}
		var doc map[string]any
		if uErr := json.Unmarshal(rawAnim, &doc); uErr != nil {
			warnings = append(warnings, fmt.Sprintf("%s: parse %s: %v", src.ID, animRel, uErr))
			continue
		}
		dir := filepath.ToSlash(filepath.Dir(animRel))
		charID := filepath.Base(dir)
		sheetRel := dir + "/portrait_sheet.png"
		refRel := dir + "/master_ref.png"

		sheetBytes, sErr := wfs.ReadFile(sheetRel)
		if sErr != nil {
			warnings = append(warnings, fmt.Sprintf("%s: missing %s", src.ID, sheetRel))
			continue
		}
		meta := map[string]any{
			"animManifest": animRel,
			"celAnim":      doc,
		}
		if imgCfg, _, decErr := image.DecodeConfig(bytes.NewReader(sheetBytes)); decErr == nil {
			meta["sheetWidth"] = imgCfg.Width
			meta["sheetHeight"] = imgCfg.Height
		}
		if _, rErr := wfs.Stat(refRel); rErr == nil {
			meta["masterRefPath"] = refRel
			meta["masterRefBlobRef"] = EncodeRelBlobRef(refRel)
		}

		gitSt := fileGitStatus(gitMap, sheetRel)
		if gitSt == "clean" {
			gitSt = fileGitStatus(gitMap, animRel)
		}

		assets = append(assets, ObservedAsset{
			CanonicalID: src.ID + ":" + charID,
			Domain:      "portrait",
			SourceID:    src.ID,
			Kind:        "portrait_cel",
			Name:        charID,
			RelPath:     sheetRel,
			MIMEType:    "image/png",
			ByteSize:    int64(len(sheetBytes)),
			SHA256:      hashBytesHex(sheetBytes),
			GitStatus:   gitSt,
			Metadata:    meta,
		})
	}
	return assets, warnings
}

func parseTolerantImageManifests(wfs FS, cfg Config, src SourceConfig) (map[string]map[string]any, []string) {
	out := make(map[string]map[string]any)
	var warnings []string
	for _, mRel := range src.Manifests {
		raw, err := wfs.ReadFile(mRel)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: manifest %s not readable: %v", src.ID, mRel, err))
			continue
		}
		var doc map[string]any
		if uErr := json.Unmarshal(raw, &doc); uErr != nil {
			warnings = append(warnings, fmt.Sprintf("%s: manifest %s invalid json: %v", src.ID, mRel, uErr))
			continue
		}
		// Inspect common array/map containers: assets, sprites, sheets, plates, entries, items.
		for _, key := range []string{"assets", "sprites", "sheets", "plates", "entries", "items"} {
			val, ok := doc[key]
			if !ok {
				continue
			}
			ingestManifestCollection(cfg, val, out)
		}
	}
	return out, warnings
}

func ingestManifestCollection(cfg Config, val any, out map[string]map[string]any) {
	switch typed := val.(type) {
	case []any:
		for _, item := range typed {
			if m, ok := item.(map[string]any); ok {
				indexManifestObject(cfg, "", m, out)
			}
		}
	case map[string]any:
		for idKey, item := range typed {
			if m, ok := item.(map[string]any); ok {
				indexManifestObject(cfg, idKey, m, out)
			}
		}
	}
}

func indexManifestObject(cfg Config, mapKey string, m map[string]any, out map[string]map[string]any) {
	normalized := make(map[string]any, len(m)+4)
	for k, v := range m {
		normalized[k] = v
	}
	if mapKey != "" {
		if _, has := normalized["id"]; !has {
			normalized["id"] = mapKey
		}
	}
	// Normalize common camelCase/snake_case grid keys.
	normalizeAliasInt(normalized, "cellWidth", "cell_width")
	normalizeAliasInt(normalized, "cellHeight", "cell_height")
	normalizeAliasInt(normalized, "cols", "columns")
	normalizeAliasInt(normalized, "rows", "row_count")

	candidates := []string{mapKey}
	for _, pathField := range []string{"path", "image", "file", "png", "id"} {
		if s, ok := m[pathField].(string); ok && strings.TrimSpace(s) != "" {
			res := ResolveResourcePath(cfg, s)
			candidates = append(candidates, res, filepath.Base(res), strings.TrimSuffix(filepath.Base(res), filepath.Ext(res)))
		}
	}
	for _, k := range candidates {
		clean := strings.ToLower(strings.TrimSpace(k))
		if clean != "" {
			out[clean] = normalized
		}
	}
}

func lookupManifestEntry(idx map[string]map[string]any, rel, stem string) (map[string]any, bool) {
	for _, key := range []string{strings.ToLower(rel), strings.ToLower(filepath.Base(rel)), strings.ToLower(stem)} {
		if m, ok := idx[key]; ok {
			return m, true
		}
	}
	return nil, false
}

func indexAsepriteSources(wfs FS, dirs []string) map[string]string {
	out := make(map[string]string)
	if len(dirs) == 0 {
		return out
	}
	files := walkMatchingFiles(wfs, dirs, []string{"**/*.aseprite", "**/*.ase"}, nil)
	for _, rel := range files {
		stem := strings.ToLower(strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel)))
		out[stem] = rel
	}
	return out
}

func parseGodotThemeTokens(wfs FS, cfg Config, rel string) map[string]any {
	clean := ResolveResourcePath(cfg, rel)
	if clean == "" {
		return nil
	}
	raw, err := wfs.ReadFile(clean)
	if err != nil {
		return nil
	}
	text := string(raw)
	colors := make(map[string]string)
	for _, m := range tresColorRe.FindAllStringSubmatch(text, 64) {
		if len(m) == 3 {
			colors[m[1]] = "Color(" + strings.TrimSpace(m[2]) + ")"
		}
	}
	fonts := make([]string, 0, 8)
	seenFont := make(map[string]struct{})
	for _, m := range tresFontRe.FindAllStringSubmatch(text, 16) {
		if len(m) == 2 {
			if _, dup := seenFont[m[1]]; !dup {
				seenFont[m[1]] = struct{}{}
				fonts = append(fonts, m[1])
			}
		}
	}
	if len(colors) == 0 && len(fonts) == 0 {
		return nil
	}
	return map[string]any{
		"themePath": clean,
		"colors":    colors,
		"fonts":     fonts,
	}
}

func classifyImageKind(domainName, ext string, meta map[string]any) string {
	if ext == ".gdshader" {
		return "shader"
	}
	if domainName == "uichrome" {
		return "nine_slice"
	}
	if _, hasAnim := meta["animations"]; hasAnim {
		return "sheet"
	}
	if _, hasCols := meta["cols"]; hasCols {
		return "sheet"
	}
	return "sprite"
}

func normalizeAliasInt(m map[string]any, canonical, alias string) {
	if _, ok := m[canonical]; ok {
		return
	}
	if v, ok := m[alias]; ok {
		m[canonical] = v
	}
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
