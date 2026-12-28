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

func observeMediaSource(wfs FS, cfg Config, src SourceConfig, gitMap map[string]string) ([]ObservedAsset, []string) {
	var warnings []string
	var assets []ObservedAsset
	referenced := make(map[string]struct{})

	matched := walkMatchingFiles(wfs, src.Paths, src.Globs, src.Exclude)
	manifestPaths := collectMediaManifestPaths(src.Manifests, matched)

	for _, mRel := range manifestPaths {
		raw, err := wfs.ReadFile(mRel)
		if err != nil {
			continue
		}
		var doc map[string]any
		if uErr := json.Unmarshal(raw, &doc); uErr != nil {
			warnings = append(warnings, fmt.Sprintf("%s: parse %s: %v", src.ID, mRel, uErr))
			continue
		}
		mAssets, mUsed := ingestMediaManifest(wfs, cfg, src, mRel, doc, gitMap)
		assets = append(assets, mAssets...)
		for u := range mUsed {
			referenced[u] = struct{}{}
		}
	}

	assets = append(assets, collectLooseMediaFiles(wfs, src, matched, referenced, gitMap)...)
	return assets, warnings
}

func collectMediaManifestPaths(explicit, matched []string) []string {
	out := make([]string, 0, len(explicit))
	seen := make(map[string]struct{})
	add := func(p string) {
		clean := filepath.ToSlash(strings.TrimSpace(p))
		if clean == "" {
			return
		}
		if _, dup := seen[clean]; !dup {
			seen[clean] = struct{}{}
			out = append(out, clean)
		}
	}
	for _, m := range explicit {
		add(m)
	}
	for _, rel := range matched {
		base := strings.ToLower(filepath.Base(rel))
		if strings.HasSuffix(base, ".json") && strings.Contains(base, "manifest") {
			add(rel)
		}
	}
	return out
}

func collectLooseMediaFiles(wfs FS, src SourceConfig, matched []string, referenced map[string]struct{}, gitMap map[string]string) []ObservedAsset {
	var out []ObservedAsset
	for _, rel := range matched {
		if _, ok := referenced[rel]; ok {
			continue
		}
		ext := strings.ToLower(filepath.Ext(rel))
		if ext != ".png" && ext != ".gif" && ext != ".mp4" && ext != ".webp" && ext != ".jpg" {
			continue
		}
		inspected, err := inspectObservedFile(wfs, rel, statInspectOpts{})
		if err != nil {
			continue
		}
		kind := "capture"
		if ext == ".mp4" || ext == ".gif" {
			kind = "trailer"
		}
		out = append(out, ObservedAsset{
			CanonicalID: src.ID + ":" + rel,
			Domain:      "mediaqa",
			SourceID:    src.ID,
			Kind:        kind,
			Name:        filepath.Base(rel),
			RelPath:     rel,
			MIMEType:    inferMIME(rel),
			ByteSize:    inspected.size,
			SHA256:      inspected.sha256,
			GitStatus:   fileGitStatus(gitMap, rel),
			Metadata:    map[string]any{"dir": filepath.ToSlash(filepath.Dir(rel))},
		})
	}
	return out
}

func ingestMediaManifest(
	wfs FS,
	cfg Config,
	src SourceConfig,
	manifestRel string,
	doc map[string]any,
	gitMap map[string]string,
) ([]ObservedAsset, map[string]struct{}) {
	base := strings.ToLower(filepath.Base(manifestRel))
	manifestDir := filepath.ToSlash(filepath.Dir(manifestRel))
	switch {
	case strings.Contains(base, "audit_manifest") || hasField(doc, "screens"):
		return ingestUIAuditManifest(wfs, cfg, src, manifestRel, manifestDir, doc, gitMap)
	case strings.Contains(base, "preview_manifest") || hasField(doc, "specimens"):
		return ingestSpecimenManifest(wfs, cfg, src, manifestRel, manifestDir, doc, gitMap)
	case strings.Contains(base, "trailer_manifest") || strings.Contains(base, "marketing_clips") ||
		hasField(doc, "deliverables") || hasField(doc, "variants") || hasField(doc, "clips"):
		return ingestTrailerOrClipsManifest(wfs, cfg, src, manifestRel, manifestDir, doc, gitMap)
	default:
		return nil, nil
	}
}

func ingestUIAuditManifest(
	wfs FS,
	cfg Config,
	src SourceConfig,
	manifestRel, manifestDir string,
	doc map[string]any,
	gitMap map[string]string,
) ([]ObservedAsset, map[string]struct{}) {
	used := make(map[string]struct{})
	var assets []ObservedAsset
	screens, ok := doc["screens"].([]any)
	if !ok {
		return nil, used
	}
	for idx, rawScreen := range screens {
		m, ok := rawScreen.(map[string]any)
		if !ok {
			continue
		}
		screenID := firstNonEmptyStr(strField(m, "id"), strField(m, "screen"), strField(m, "name"), fmt.Sprintf("screen-%02d", idx+1))
		imgCandidate := firstNonEmptyStr(strField(m, "screenshot"), strField(m, "image"), strField(m, "path"), strField(m, "file"))
		rel := resolveRelCandidate(wfs, cfg, manifestDir, imgCandidate)
		if rel == "" {
			continue
		}
		used[rel] = struct{}{}
		inspected, err := inspectObservedFile(wfs, rel, statInspectOpts{})
		if err != nil {
			continue
		}
		failCount := 0
		if issues, ok := m["issues"].([]any); ok {
			failCount = len(issues)
		}
		if errs, ok := m["errors"].([]any); ok {
			failCount += len(errs)
		}
		passed := failCount == 0
		if p, ok := m["passed"].(bool); ok {
			passed = p
		}
		meta := map[string]any{
			"manifestPath": manifestRel,
			"screenId":     screenID,
			"raw":          m,
		}
		assets = append(assets, ObservedAsset{
			CanonicalID: src.ID + ":" + manifestDir + "/" + screenID,
			Domain:      "mediaqa",
			SourceID:    src.ID,
			Kind:        "ui_audit",
			Name:        screenID,
			RelPath:     rel,
			MIMEType:    inferMIME(rel),
			ByteSize:    inspected.size,
			SHA256:      inspected.sha256,
			GitStatus:   fileGitStatus(gitMap, rel),
			AuditPassed: &passed,
			FailCount:   failCount,
			Metadata:    meta,
		})
	}
	return assets, used
}

func ingestSpecimenManifest(
	wfs FS,
	cfg Config,
	src SourceConfig,
	manifestRel, manifestDir string,
	doc map[string]any,
	gitMap map[string]string,
) ([]ObservedAsset, map[string]struct{}) {
	used := make(map[string]struct{})
	var assets []ObservedAsset
	specimens, ok := doc["specimens"].([]any)
	if !ok {
		return nil, used
	}
	for idx, rawSpec := range specimens {
		m, ok := rawSpec.(map[string]any)
		if !ok {
			continue
		}
		key := firstNonEmptyStr(strField(m, "key"), strField(m, "id"), strField(m, "name"), fmt.Sprintf("specimen-%03d", idx+1))
		imgCandidate := firstNonEmptyStr(strField(m, "path"), strField(m, "file"), strField(m, "image"))
		rel := resolveRelCandidate(wfs, cfg, manifestDir, imgCandidate)
		if rel == "" {
			continue
		}
		used[rel] = struct{}{}
		inspected, err := inspectObservedFile(wfs, rel, statInspectOpts{})
		if err != nil {
			continue
		}
		meta := map[string]any{
			"manifestPath": manifestRel,
			"category":     firstNonEmptyStr(strField(m, "category"), "specimen"),
			"key":          key,
		}
		assets = append(assets, ObservedAsset{
			CanonicalID: src.ID + ":" + key,
			Domain:      "mediaqa",
			SourceID:    src.ID,
			Kind:        "specimen",
			Name:        firstNonEmptyStr(strField(m, "name"), key),
			RelPath:     rel,
			MIMEType:    inferMIME(rel),
			ByteSize:    inspected.size,
			SHA256:      inspected.sha256,
			GitStatus:   fileGitStatus(gitMap, rel),
			Metadata:    meta,
		})
	}
	return assets, used
}

func ingestTrailerOrClipsManifest(
	wfs FS,
	cfg Config,
	src SourceConfig,
	manifestRel, manifestDir string,
	doc map[string]any,
	gitMap map[string]string,
) ([]ObservedAsset, map[string]struct{}) {
	used := make(map[string]struct{})
	var assets []ObservedAsset
	for _, field := range []string{"deliverables", "variants", "clips"} {
		val, ok := doc[field]
		if !ok {
			continue
		}
		for _, pair := range extractTrailerEntries(val) {
			if asset, ok := buildTrailerAsset(wfs, cfg, src, manifestRel, manifestDir, pair.key, pair.meta, gitMap, used); ok {
				assets = append(assets, asset)
			}
		}
	}
	return assets, used
}

type trailerEntryPair struct {
	key  string
	meta map[string]any
}

func extractTrailerEntries(val any) []trailerEntryPair {
	var out []trailerEntryPair
	switch typed := val.(type) {
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for k := range typed {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if m, ok := typed[k].(map[string]any); ok {
				out = append(out, trailerEntryPair{key: k, meta: m})
			}
		}
	case []any:
		for i, item := range typed {
			if m, ok := item.(map[string]any); ok {
				k := firstNonEmptyStr(strField(m, "id"), strField(m, "name"), strField(m, "variant"), fmt.Sprintf("clip-%02d", i+1))
				out = append(out, trailerEntryPair{key: k, meta: m})
			}
		}
	}
	return out
}

func buildTrailerAsset(
	wfs FS,
	cfg Config,
	src SourceConfig,
	manifestRel, manifestDir, variantKey string,
	m map[string]any,
	gitMap map[string]string,
	used map[string]struct{},
) (ObservedAsset, bool) {
	cand := firstNonEmptyStr(strField(m, "path"), strField(m, "file"), strField(m, "output"), strField(m, "gif"), strField(m, "mp4"))
	rel := resolveRelCandidate(wfs, cfg, manifestDir, cand)
	if rel == "" {
		return ObservedAsset{}, false
	}
	used[rel] = struct{}{}
	info, err := wfs.Stat(rel)
	if err != nil {
		return ObservedAsset{}, false
	}
	meta := map[string]any{"manifestPath": manifestRel, "variant": variantKey, "raw": m}
	for _, k := range []string{"duration_sec", "durationSec", "size_mb", "video_codec", "audio_codec", "fps", "width", "height"} {
		if v, ok := m[k]; ok {
			meta[k] = v
		}
	}
	sha := ""
	if info.Size() <= 8<<20 {
		if inspected, rErr := inspectObservedFile(wfs, rel, statInspectOpts{}); rErr == nil {
			sha = inspected.sha256
		}
	}
	return ObservedAsset{
		CanonicalID: src.ID + ":" + variantKey,
		Domain:      "mediaqa",
		SourceID:    src.ID,
		Kind:        "trailer",
		Name:        variantKey,
		RelPath:     rel,
		MIMEType:    inferMIME(rel),
		ByteSize:    info.Size(),
		SHA256:      sha,
		GitStatus:   fileGitStatus(gitMap, rel),
		Metadata:    meta,
	}, true
}

func resolveRelCandidate(wfs FS, cfg Config, manifestDir, raw string) string {
	res := ResolveResourcePath(cfg, raw)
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

func hasField(m map[string]any, key string) bool {
	_, ok := m[key]
	return ok
}
