// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package realtime

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

const (
	defaultPalettesRelDir = ".gforge/palettes"
	defaultUIChromeRelDir = ".gforge/ui-chrome"
	defaultSpritesRelDir  = ".gforge/sprites"
)

var legacyPaletteRelDirs = []string{
	"art/palettes",
	".local/gforge/feedback",
}

type gforgeWatchTOML struct {
	Paths struct {
		Palettes  string `toml:"palettes"`
		UIChrome  string `toml:"uiChrome"`
		Sprites   string `toml:"sprites"`
		Audio     string `toml:"audio"`
		Portraits string `toml:"portraits"`
		Trailers  string `toml:"trailers"`
	} `toml:"paths"`
}

type watchSpec struct {
	paletteDirs []string
	uiChromeDir string
	spritesDir  string
	assetDirs   []string
	watchDirs   []string
}

func resolveWatchSpec(root string) watchSpec {
	configuredPalette := defaultPalettesRelDir
	configuredUIChrome := defaultUIChromeRelDir
	configuredSprites := defaultSpritesRelDir
	var rawAssetDirs []string

	if cfg, ok := loadWatchTOML(root); ok {
		if palDir, valid := cleanRelWatchDir(cfg.Paths.Palettes); valid {
			configuredPalette = palDir
		}
		if uiDir, valid := cleanRelWatchDir(cfg.Paths.UIChrome); valid {
			configuredUIChrome = uiDir
		}
		if spDir, valid := cleanRelWatchDir(cfg.Paths.Sprites); valid {
			configuredSprites = spDir
		}
		rawAssetDirs = []string{
			cfg.Paths.Audio,
			cfg.Paths.Portraits,
			cfg.Paths.Trailers,
		}
	}

	spec := watchSpec{
		uiChromeDir: configuredUIChrome,
		spritesDir:  configuredSprites,
	}
	spec.paletteDirs = appendUniqueStrings(spec.paletteDirs, configuredPalette)
	for _, legacy := range legacyPaletteRelDirs {
		spec.paletteDirs = appendUniqueStrings(spec.paletteDirs, legacy)
	}
	for _, rawDir := range rawAssetDirs {
		if cleaned, ok := cleanRelWatchDir(rawDir); ok &&
			!slices.Contains(spec.paletteDirs, cleaned) &&
			cleaned != spec.uiChromeDir &&
			cleaned != spec.spritesDir {
			spec.assetDirs = appendUniqueStrings(spec.assetDirs, cleaned)
		}
	}

	for _, dir := range spec.scanDirs() {
		spec.watchDirs = appendWatchAncestors(spec.watchDirs, dir)
	}
	return spec
}

func loadWatchTOML(root string) (gforgeWatchTOML, bool) {
	cfgPath := filepath.Join(root, "gforge.toml")
	raw, err := os.ReadFile(cfgPath) //nolint:gosec // G304: workspace root gforge.toml config
	if err != nil {
		return gforgeWatchTOML{}, false
	}
	var cfg gforgeWatchTOML
	if _, err := toml.Decode(string(raw), &cfg); err != nil {
		return gforgeWatchTOML{}, false
	}
	return cfg, true
}

func (s watchSpec) scanDirs() []string {
	out := make([]string, 0, len(s.paletteDirs)+len(s.assetDirs)+2)
	out = append(out, s.paletteDirs...)
	if s.uiChromeDir != "" {
		out = appendUniqueStrings(out, s.uiChromeDir)
	}
	if s.spritesDir != "" {
		out = appendUniqueStrings(out, s.spritesDir)
	}
	out = append(out, s.assetDirs...)
	return out
}

func (s watchSpec) hasWatchDir(relSlash string) bool {
	return slices.Contains(s.watchDirs, relSlash)
}

func (s watchSpec) classifyRelPath(relSlash string) (Topic, bool) {
	if relSlash == "gforge.toml" {
		return TopicWorkspace, true
	}
	lower := strings.ToLower(relSlash)
	isJSON := strings.HasSuffix(lower, ".json")
	isPNG := strings.HasSuffix(lower, ".png")
	if isJSON {
		for _, dir := range s.paletteDirs {
			if isDirectChildOf(relSlash, dir) {
				return TopicPalette, true
			}
		}
		if s.uiChromeDir != "" && isDirectChildOf(relSlash, s.uiChromeDir) {
			return TopicUIChrome, true
		}
	}
	if (isJSON || isPNG) && s.spritesDir != "" && isDirectChildOf(relSlash, s.spritesDir) {
		return TopicSprite, true
	}
	for _, dir := range s.assetDirs {
		if isUnderDir(relSlash, dir) {
			return TopicWorkspace, true
		}
	}
	return "", false
}

func cleanRelWatchDir(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	normalized := strings.ReplaceAll(trimmed, "\\", "/")
	if strings.HasPrefix(normalized, "/") || filepath.IsAbs(trimmed) {
		return "", false
	}
	cleaned := filepath.ToSlash(filepath.Clean(filepath.FromSlash(normalized)))
	if cleaned == "" || cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", false
	}
	return cleaned, true
}

func appendUniqueStrings(dst []string, val string) []string {
	if val == "" || slices.Contains(dst, val) {
		return dst
	}
	return append(dst, val)
}

func appendWatchAncestors(dst []string, relSlash string) []string {
	parts := strings.Split(relSlash, "/")
	cur := ""
	for _, p := range parts {
		if p == "" {
			continue
		}
		if cur == "" {
			cur = p
		} else {
			cur = cur + "/" + p
		}
		dst = appendUniqueStrings(dst, cur)
	}
	return dst
}

func isDirectChildOf(relSlash, dir string) bool {
	prefix := dir + "/"
	if !strings.HasPrefix(relSlash, prefix) {
		return false
	}
	rest := strings.TrimPrefix(relSlash, prefix)
	return rest != "" && !strings.Contains(rest, "/")
}

func isUnderDir(relSlash, dir string) bool {
	prefix := dir + "/"
	return strings.HasPrefix(relSlash, prefix) && len(relSlash) > len(prefix)
}
