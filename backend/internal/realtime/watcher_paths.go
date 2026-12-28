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
	defaultPalettesRelDir  = ".gforge/palettes"
	defaultUIChromeRelDir  = ".gforge/ui-chrome"
	defaultSpritesRelDir   = ".gforge/sprites"
	defaultAudioRelDir     = ".gforge/audio"
	defaultPortraitsRelDir = ".gforge/portraits"
	defaultVfxRelDir       = ".gforge/vfx"
	defaultTrailersRelDir  = ".gforge/trailers"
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
		Vfx       string `toml:"vfx"`
		Trailers  string `toml:"trailers"`
	} `toml:"paths"`
}

type watchSpec struct {
	paletteDirs  []string
	uiChromeDir  string
	spritesDir   string
	audioDir     string
	portraitsDir string
	vfxDir       string
	trailersDir  string
	watchDirs    []string
}

func resolveWatchSpec(root string) watchSpec {
	configuredPalette := defaultPalettesRelDir
	configuredUIChrome := defaultUIChromeRelDir
	configuredSprites := defaultSpritesRelDir
	configuredAudio := defaultAudioRelDir
	configuredPortraits := defaultPortraitsRelDir
	configuredVfx := defaultVfxRelDir
	configuredTrailers := defaultTrailersRelDir

	if cfg, ok := loadWatchTOML(root); ok {
		configuredPalette = pickWatchDir(cfg.Paths.Palettes, configuredPalette)
		configuredUIChrome = pickWatchDir(cfg.Paths.UIChrome, configuredUIChrome)
		configuredSprites = pickWatchDir(cfg.Paths.Sprites, configuredSprites)
		configuredAudio = pickWatchDir(cfg.Paths.Audio, configuredAudio)
		configuredPortraits = pickWatchDir(cfg.Paths.Portraits, configuredPortraits)
		configuredVfx = pickWatchDir(cfg.Paths.Vfx, configuredVfx)
		configuredTrailers = pickWatchDir(cfg.Paths.Trailers, configuredTrailers)
	}

	spec := watchSpec{
		uiChromeDir:  configuredUIChrome,
		spritesDir:   configuredSprites,
		audioDir:     configuredAudio,
		portraitsDir: configuredPortraits,
		vfxDir:       configuredVfx,
		trailersDir:  configuredTrailers,
	}
	spec.paletteDirs = appendUniqueStrings(spec.paletteDirs, configuredPalette)
	for _, legacy := range legacyPaletteRelDirs {
		spec.paletteDirs = appendUniqueStrings(spec.paletteDirs, legacy)
	}

	for _, dir := range spec.scanDirs() {
		spec.watchDirs = appendWatchAncestors(spec.watchDirs, dir)
	}
	return spec
}

func pickWatchDir(raw, fallback string) string {
	if cleaned, ok := cleanRelWatchDir(raw); ok {
		return cleaned
	}
	return fallback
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
	out := make([]string, 0, len(s.paletteDirs)+6)
	out = append(out, s.paletteDirs...)
	for _, d := range []string{s.uiChromeDir, s.spritesDir, s.audioDir, s.portraitsDir, s.vfxDir, s.trailersDir} {
		out = appendUniqueStrings(out, d)
	}
	return out
}

func (s watchSpec) hasWatchDir(relSlash string) bool {
	if slices.Contains(s.watchDirs, relSlash) {
		return true
	}
	return s.vfxDir != "" && isDirectChildOf(relSlash, s.vfxDir)
}

func (s watchSpec) classifyRelPath(relSlash string) (Topic, bool) {
	if relSlash == "gforge.toml" {
		return TopicWorkspace, true
	}
	lower := strings.ToLower(relSlash)
	isJSON := strings.HasSuffix(lower, ".json")
	isPNG := strings.HasSuffix(lower, ".png")
	if isJSON {
		if topic, ok := s.classifyJSONPath(relSlash); ok {
			return topic, true
		}
	}
	if (isJSON || isPNG) && s.spritesDir != "" && isDirectChildOf(relSlash, s.spritesDir) {
		return TopicSprite, true
	}
	if (isJSON || isPNG) && s.vfxDir != "" && isUnderDir(relSlash, s.vfxDir) {
		return TopicMediaQA, true
	}
	return "", false
}

func (s watchSpec) classifyJSONPath(relSlash string) (Topic, bool) {
	for _, dir := range s.paletteDirs {
		if isDirectChildOf(relSlash, dir) {
			return TopicPalette, true
		}
	}
	switch {
	case s.uiChromeDir != "" && isDirectChildOf(relSlash, s.uiChromeDir):
		return TopicUIChrome, true
	case s.audioDir != "" && isDirectChildOf(relSlash, s.audioDir):
		return TopicAudio, true
	case s.portraitsDir != "" && isDirectChildOf(relSlash, s.portraitsDir):
		return TopicPortrait, true
	case s.trailersDir != "" && isDirectChildOf(relSlash, s.trailersDir):
		return TopicMediaQA, true
	default:
		return "", false
	}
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
