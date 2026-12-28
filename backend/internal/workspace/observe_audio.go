// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

func observeAudioSource(wfs FS, cfg Config, src SourceConfig, gitMap map[string]string) ([]ObservedAsset, []string) {
	var warnings []string
	var assets []ObservedAsset
	referencedPaths := make(map[string]struct{})

	recipeByCue, recipeWarns := parseTolerantAudioRecipes(wfs, src.Recipes)
	warnings = append(warnings, recipeWarns...)

	for _, mRel := range src.Manifests {
		raw, err := wfs.ReadFile(mRel)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: manifest %s unreadable: %v", src.ID, mRel, err))
			continue
		}
		cueAssets, usedPaths, mWarns := parseTolerantAudioManifest(wfs, cfg, src, mRel, raw, recipeByCue, gitMap)
		warnings = append(warnings, mWarns...)
		assets = append(assets, cueAssets...)
		for p := range usedPaths {
			referencedPaths[p] = struct{}{}
		}
	}

	globs := src.Globs
	if len(globs) == 0 {
		globs = []string{"**/*.wav", "**/*.ogg", "**/*.mp3"}
	}
	for _, rel := range walkMatchingFiles(wfs, src.Paths, globs, src.Exclude) {
		if _, seen := referencedPaths[rel]; seen {
			continue
		}
		if asset, ok := observeLooseAudioFile(wfs, src, rel, gitMap); ok {
			assets = append(assets, asset)
		}
	}
	return assets, warnings
}

func observeLooseAudioFile(wfs FS, src SourceConfig, rel string, gitMap map[string]string) (ObservedAsset, bool) {
	ext := strings.ToLower(filepath.Ext(rel))
	if ext != ".wav" && ext != ".ogg" && ext != ".mp3" && ext != ".flac" {
		return ObservedAsset{}, false
	}
	inspected, err := inspectObservedFile(wfs, rel, statInspectOpts{wantWAV: ext == ".wav"})
	if err != nil {
		return ObservedAsset{}, false
	}
	meta := map[string]any{"category": inferAudioCategory(rel)}
	auditPassed, failCount := attachWAVAuditMetrics(inspected.wavMetrics, meta)
	stem := strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
	return ObservedAsset{
		CanonicalID: src.ID + ":" + rel,
		Domain:      "audio",
		SourceID:    src.ID,
		Kind:        "audio_file",
		Name:        stem,
		RelPath:     rel,
		MIMEType:    inferMIME(rel),
		ByteSize:    inspected.size,
		SHA256:      inspected.sha256,
		GitStatus:   fileGitStatus(gitMap, rel),
		AuditPassed: auditPassed,
		FailCount:   failCount,
		Metadata:    meta,
	}, true
}

func attachWAVAuditMetrics(metrics, meta map[string]any) (*bool, int) {
	if len(metrics) == 0 {
		return nil, 0
	}
	for k, v := range metrics {
		meta[k] = v
	}
	if clipped, isClip := metrics["clipped"].(bool); isClip {
		passed := !clipped
		if clipped {
			return &passed, 1
		}
		return &passed, 0
	}
	return nil, 0
}

func parseTolerantAudioManifest(
	wfs FS,
	cfg Config,
	src SourceConfig,
	manifestRel string,
	raw []byte,
	recipeByCue map[string]map[string]any,
	gitMap map[string]string,
) ([]ObservedAsset, map[string]struct{}, []string) {
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, nil, []string{fmt.Sprintf("%s: parse %s: %v", src.ID, manifestRel, err)}
	}

	used := make(map[string]struct{})
	var assets []ObservedAsset
	var warnings []string
	manifestDir := filepath.ToSlash(filepath.Dir(manifestRel))

	for _, entry := range extractCueEntries(doc) {
		asset, cueWarns, ok := buildObservedAudioCue(wfs, cfg, src, manifestRel, manifestDir, entry, recipeByCue, gitMap, used)
		warnings = append(warnings, cueWarns...)
		if ok {
			assets = append(assets, asset)
		}
	}
	return assets, used, warnings
}

func buildObservedAudioCue(
	wfs FS,
	cfg Config,
	src SourceConfig,
	manifestRel, manifestDir string,
	entry parsedCueEntry,
	recipeByCue map[string]map[string]any,
	gitMap map[string]string,
	used map[string]struct{},
) (ObservedAsset, []string, bool) {
	var warnings []string
	variants := make([]map[string]any, 0, len(entry.paths))
	var primaryRel, primaryHash, primaryMIME string
	var primaryBytes int64
	gitSt := "clean"
	anyClipped, anyWAV := false, false

	for i, rawPath := range entry.paths {
		rel := resolveAudioEntryPath(wfs, cfg, manifestDir, rawPath)
		if rel == "" {
			continue
		}
		used[rel] = struct{}{}
		vMeta, byteSize, sha, wavOK, clipped, err := inspectAudioVariant(wfs, rel, i)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: cue %s missing %s", src.ID, entry.id, rel))
			continue
		}
		if primaryRel == "" {
			primaryRel, primaryHash, primaryBytes, primaryMIME = rel, sha, byteSize, inferMIME(rel)
		}
		if st := fileGitStatus(gitMap, rel); st != "clean" {
			gitSt = st
		}
		anyWAV = anyWAV || wavOK
		anyClipped = anyClipped || clipped
		variants = append(variants, vMeta)
	}
	if primaryRel == "" {
		return ObservedAsset{}, warnings, false
	}

	meta := buildCueMetadata(entry, manifestRel, primaryRel, variants, recipeByCue)
	var auditPassed *bool
	failCount := 0
	if anyWAV {
		passed := !anyClipped
		auditPassed = &passed
		if anyClipped {
			failCount = 1
		}
	}
	return ObservedAsset{
		CanonicalID: src.ID + ":" + entry.id,
		Domain:      "audio",
		SourceID:    src.ID,
		Kind:        "audio_cue",
		Name:        entry.id,
		RelPath:     primaryRel,
		MIMEType:    primaryMIME,
		ByteSize:    primaryBytes,
		SHA256:      primaryHash,
		GitStatus:   gitSt,
		AuditPassed: auditPassed,
		FailCount:   failCount,
		Metadata:    meta,
	}, warnings, true
}

func inspectAudioVariant(wfs FS, rel string, idx int) (map[string]any, int64, string, bool, bool, error) {
	isWAV := strings.EqualFold(filepath.Ext(rel), ".wav")
	inspected, err := inspectObservedFile(wfs, rel, statInspectOpts{wantWAV: isWAV})
	if err != nil {
		return nil, 0, "", false, false, err
	}
	vMeta := map[string]any{
		"index":    idx,
		"relPath":  rel,
		"filename": filepath.Base(rel),
		"blobRef":  EncodeRelBlobRef(rel),
		"sha256":   inspected.sha256,
		"byteSize": int(inspected.size),
		"mimeType": inferMIME(rel),
	}
	wavOK, clipped := false, false
	if isWAV && len(inspected.wavMetrics) > 0 {
		wavOK = true
		for k, v := range inspected.wavMetrics {
			vMeta[k] = v
		}
		clipped, _ = inspected.wavMetrics["clipped"].(bool)
	}
	return vMeta, inspected.size, inspected.sha256, wavOK, clipped, nil
}

func buildCueMetadata(entry parsedCueEntry, manifestRel, primaryRel string, variants []map[string]any, recipeByCue map[string]map[string]any) map[string]any {
	meta := map[string]any{
		"cueId":        entry.id,
		"manifestPath": manifestRel,
		"variantCount": len(variants),
		"variants":     variants,
		"category":     firstNonEmptyStr(entry.category, inferAudioCategory(primaryRel)),
	}
	if entry.loop {
		meta["loop"] = true
	}
	if len(variants) > 0 {
		for _, k := range []string{"durationMs", "sampleRate", "peakDb", "rmsDb", "waveform"} {
			if v, ok := variants[0][k]; ok {
				meta[k] = v
			}
		}
	}
	if rec, ok := lookupAudioRecipe(recipeByCue, entry.id); ok {
		meta["recipe"] = rec
	}
	return meta
}

type parsedCueEntry struct {
	id       string
	category string
	loop     bool
	paths    []string
}

func extractCueEntries(doc map[string]any) []parsedCueEntry {
	var out []parsedCueEntry
	cuesVal, ok := doc["cues"]
	if !ok {
		return out
	}
	switch typed := cuesVal.(type) {
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for k := range typed {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if m, ok := typed[k].(map[string]any); ok {
				out = append(out, cueFromMap(k, m))
			}
		}
	case []any:
		for _, raw := range typed {
			if m, ok := raw.(map[string]any); ok {
				id := firstNonEmptyStr(strField(m, "cueId"), strField(m, "id"), strField(m, "name"))
				if id != "" {
					out = append(out, cueFromMap(id, m))
				}
			}
		}
	}
	return out
}

func cueFromMap(id string, m map[string]any) parsedCueEntry {
	entry := parsedCueEntry{
		id:       id,
		category: firstNonEmptyStr(strField(m, "bus"), strField(m, "category"), strField(m, "group")),
	}
	if b, ok := m["loop"].(bool); ok {
		entry.loop = b
	}
	for _, listKey := range []string{"variants", "files", "paths", "clips"} {
		if arr, ok := m[listKey].([]any); ok {
			for _, item := range arr {
				switch v := item.(type) {
				case string:
					if strings.TrimSpace(v) != "" {
						entry.paths = append(entry.paths, strings.TrimSpace(v))
					}
				case map[string]any:
					if p := firstNonEmptyStr(strField(v, "path"), strField(v, "file"), strField(v, "resPath")); p != "" {
						entry.paths = append(entry.paths, p)
					}
				}
			}
		}
	}
	if len(entry.paths) == 0 {
		if p := firstNonEmptyStr(strField(m, "path"), strField(m, "file"), strField(m, "stream")); p != "" {
			entry.paths = append(entry.paths, p)
		}
	}
	return entry
}

func resolveAudioEntryPath(wfs FS, cfg Config, manifestDir, rawPath string) string {
	res := ResolveResourcePath(cfg, rawPath)
	if res == "" {
		return ""
	}
	if _, err := wfs.Stat(res); err == nil {
		return res
	}
	joined := filepath.ToSlash(filepath.Clean(manifestDir + "/" + res))
	if _, err := wfs.Stat(joined); err == nil {
		return joined
	}
	return ""
}

func inferAudioCategory(rel string) string {
	lower := strings.ToLower(rel)
	switch {
	case strings.Contains(lower, "/music/") || strings.Contains(lower, "bgm"):
		return "bgm"
	case strings.Contains(lower, "/ambient/") || strings.Contains(lower, "amb_"):
		return "ambient"
	default:
		return "sfx"
	}
}

func strField(m map[string]any, key string) string {
	if v, ok := m[key].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}
