// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package realtime

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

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

type gforgeWatchSourceTOML struct {
	ID         string   `toml:"id"`
	Domain     string   `toml:"domain"`
	Mode       string   `toml:"mode"`
	Kind       string   `toml:"kind"`
	Paths      []string `toml:"paths"`
	Globs      []string `toml:"globs"`
	Exclude    []string `toml:"exclude"`
	Manifests  []string `toml:"manifests"`
	Recipes    []string `toml:"recipes"`
	SourceDirs []string `toml:"sourceDirs"`
}

type gforgeWatchTOML struct {
	SchemaVersion int `toml:"schemaVersion"`
	Paths         struct {
		Palettes  string `toml:"palettes"`
		UIChrome  string `toml:"uiChrome"`
		Sprites   string `toml:"sprites"`
		Audio     string `toml:"audio"`
		Portraits string `toml:"portraits"`
		Vfx       string `toml:"vfx"`
		Trailers  string `toml:"trailers"`
	} `toml:"paths"`
	Sources []gforgeWatchSourceTOML `toml:"sources"`
}

type watchSourceRule struct {
	domain    string
	topic     Topic
	roots     []string
	files     []string
	recursive bool
}

type watchSpec struct {
	paletteDirs   []string
	uiChromeDir   string
	spritesDir    string
	audioDir      string
	portraitsDir  string
	vfxDir        string
	trailersDir   string
	watchDirs     []string
	recursiveDirs []string
	sources       []watchSourceRule
}

type cachedWatchSpecEntry struct {
	exists      bool
	modUnixNano int64
	size        int64
	spec        watchSpec
}

type watchSpecCache struct {
	mu      sync.Mutex
	entries map[string]cachedWatchSpecEntry
}

func newWatchSpecCache() *watchSpecCache {
	return &watchSpecCache{entries: make(map[string]cachedWatchSpecEntry)}
}

func (c *watchSpecCache) get(root string) watchSpec {
	cfgPath := filepath.Join(root, "gforge.toml")
	info, err := os.Stat(cfgPath)
	exists := err == nil && !info.IsDir()
	var modNano, size int64
	if exists {
		modNano = info.ModTime().UnixNano()
		size = info.Size()
	}

	c.mu.Lock()
	if cached, ok := c.entries[root]; ok &&
		cached.exists == exists &&
		cached.modUnixNano == modNano &&
		cached.size == size {
		c.mu.Unlock()
		return cached.spec
	}
	c.mu.Unlock()

	spec := resolveWatchSpec(root)

	c.mu.Lock()
	c.entries[root] = cachedWatchSpecEntry{
		exists:      exists,
		modUnixNano: modNano,
		size:        size,
		spec:        spec,
	}
	c.mu.Unlock()
	return spec
}

func (c *watchSpecCache) delete(root string) {
	c.mu.Lock()
	delete(c.entries, root)
	c.mu.Unlock()
}

func resolveWatchSpec(root string) watchSpec {
	configuredPalette := defaultPalettesRelDir
	configuredUIChrome := defaultUIChromeRelDir
	configuredSprites := defaultSpritesRelDir
	configuredAudio := defaultAudioRelDir
	configuredPortraits := defaultPortraitsRelDir
	configuredVfx := defaultVfxRelDir
	configuredTrailers := defaultTrailersRelDir

	cfg, hasCfg := loadWatchTOML(root)
	if hasCfg {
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

	if hasCfg && len(cfg.Sources) > 0 {
		for _, src := range cfg.Sources {
			rule, ok := buildWatchSourceRule(src)
			if !ok {
				continue
			}
			spec.sources = append(spec.sources, rule)
			for _, dir := range rule.roots {
				spec.watchDirs = appendWatchAncestors(spec.watchDirs, dir)
				spec.recursiveDirs = appendUniqueStrings(spec.recursiveDirs, dir)
			}
			for _, f := range rule.files {
				if parent := filepath.ToSlash(filepath.Dir(f)); parent != "." && parent != "" {
					spec.watchDirs = appendWatchAncestors(spec.watchDirs, parent)
				}
			}
		}
	}

	for _, dir := range spec.scanDirs() {
		spec.watchDirs = appendWatchAncestors(spec.watchDirs, dir)
	}
	if spec.vfxDir != "" {
		spec.recursiveDirs = appendUniqueStrings(spec.recursiveDirs, spec.vfxDir)
	}
	return spec
}

func buildWatchSourceRule(src gforgeWatchSourceTOML) (watchSourceRule, bool) {
	topic, ok := topicForWatchDomain(src.Domain)
	if !ok {
		return watchSourceRule{}, false
	}
	rule := watchSourceRule{
		domain:    strings.ToLower(strings.TrimSpace(src.Domain)),
		topic:     topic,
		recursive: true,
	}
	for _, raw := range src.Paths {
		if cleaned, valid := cleanRelWatchDir(raw); valid {
			rule.roots = appendUniqueStrings(rule.roots, cleaned)
		}
	}
	for _, raw := range src.SourceDirs {
		if cleaned, valid := cleanRelWatchDir(raw); valid {
			rule.roots = appendUniqueStrings(rule.roots, cleaned)
		}
	}
	for _, raw := range append(append([]string(nil), src.Manifests...), src.Recipes...) {
		if cleaned, valid := cleanRelWatchDir(raw); valid {
			rule.files = appendUniqueStrings(rule.files, cleaned)
		}
	}
	if len(rule.roots) == 0 && len(rule.files) == 0 {
		return watchSourceRule{}, false
	}
	return rule, true
}

func topicForWatchDomain(domainName string) (Topic, bool) {
	switch strings.ToLower(strings.TrimSpace(domainName)) {
	case "palette":
		return TopicPalette, true
	case "uichrome":
		return TopicUIChrome, true
	case "sprite":
		return TopicSprite, true
	case "audio":
		return TopicAudio, true
	case "portrait":
		return TopicPortrait, true
	case "mediaqa":
		return TopicMediaQA, true
	default:
		return "", false
	}
}

func domainForTopic(t Topic) string {
	switch t {
	case TopicPalette:
		return "palette"
	case TopicUIChrome:
		return "uichrome"
	case TopicSprite:
		return "sprite"
	case TopicAudio:
		return "audio"
	case TopicPortrait:
		return "portrait"
	case TopicMediaQA:
		return "mediaqa"
	case TopicJob:
		return "job"
	default:
		return ""
	}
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
	for _, rdir := range s.recursiveDirs {
		if relSlash == rdir || isUnderDir(relSlash, rdir) {
			return true
		}
	}
	return false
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
	return s.classifySourcePath(relSlash)
}

func (s watchSpec) classifySourcePath(relSlash string) (Topic, bool) {
	if strings.HasSuffix(strings.ToLower(relSlash), ".import") {
		return "", false
	}
	for _, rule := range s.sources {
		if slices.Contains(rule.files, relSlash) {
			return rule.topic, true
		}
		for _, root := range rule.roots {
			if isUnderDir(relSlash, root) {
				return rule.topic, true
			}
		}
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

func isIgnoredWatchDirName(name string) bool {
	return name == ".git" || name == ".godot" || name == "node_modules" || name == ".worktrees"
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

// isDrvFSOr9p detects WSL DrvFS (/mnt/<drive>/...) and 9p mounts on Linux where
// inotify events from the host OS are not reliably delivered.
func isDrvFSOr9p(absRoot string) bool {
	if runtime.GOOS != "linux" {
		return false
	}
	if isWSLDriveMountPath(absRoot) {
		return true
	}
	return isMountedAs9pOrDrvFS(absRoot, "/proc/self/mounts")
}

func isWSLDriveMountPath(p string) bool {
	cleaned := filepath.ToSlash(filepath.Clean(p))
	if !strings.HasPrefix(cleaned, "/mnt/") || len(cleaned) < 6 {
		return false
	}
	drive := cleaned[5]
	isLetter := (drive >= 'a' && drive <= 'z') || (drive >= 'A' && drive <= 'Z')
	if !isLetter {
		return false
	}
	return len(cleaned) == 6 || cleaned[6] == '/'
}

func isMountedAs9pOrDrvFS(absRoot, mountsFile string) bool {
	raw, err := os.ReadFile(mountsFile) //nolint:gosec // G304: reads Linux /proc/self/mounts
	if err != nil {
		return false
	}
	cleanedRoot := filepath.ToSlash(filepath.Clean(absRoot))
	bestLen := -1
	bestFS := ""
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		mountPoint := filepath.ToSlash(filepath.Clean(fields[1]))
		fsType := strings.ToLower(fields[2])
		if !pathWithinMount(cleanedRoot, mountPoint) {
			continue
		}
		if len(mountPoint) > bestLen {
			bestLen = len(mountPoint)
			bestFS = fsType
		}
	}
	return bestFS == "9p" || bestFS == "drvfs"
}

func pathWithinMount(target, mountPoint string) bool {
	if mountPoint == "/" {
		return strings.HasPrefix(target, "/")
	}
	return target == mountPoint || strings.HasPrefix(target, mountPoint+"/")
}
