// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package workspace implements symlink-safe workspace path jailing, gforge.toml config
// management (v1 and v2), JSON Schema validation, atomic file persistence, and SHA-256 provenance updates.
package workspace

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/GeWuYou/GForge/internal/domain"
)

const (
	// ConfigFileName is the canonical workspace configuration filename.
	ConfigFileName = "gforge.toml"
)

// ProjectConfig identifies the target game project and engine adapter profile.
type ProjectConfig struct {
	ID           string `toml:"id" json:"id"`
	Name         string `toml:"name" json:"name"`
	Engine       string `toml:"engine" json:"engine"`
	GodotResRoot string `toml:"godot_res_root,omitempty" json:"godot_res_root,omitempty"`
	StyleBible   string `toml:"style_bible,omitempty" json:"style_bible,omitempty"`
	Provenance   string `toml:"provenance,omitempty" json:"provenance,omitempty"`
	Theme        string `toml:"theme,omitempty" json:"theme,omitempty"`
}

// ReviewStoreConfig optionally configures the workspace's default review store URI and approval policy.
type ReviewStoreConfig struct {
	Store                  string `toml:"store,omitempty" json:"store,omitempty"`
	BlockApproveOnGateFail bool   `toml:"blockApproveOnGateFail,omitempty" json:"blockApproveOnGateFail,omitempty"`
}

// PreviewStoreConfig optionally configures the workspace's default preview/blob store URI and mode.
type PreviewStoreConfig struct {
	Store string `toml:"store,omitempty" json:"store,omitempty"`
	Mode  string `toml:"mode,omitempty" json:"mode,omitempty"`
}

// PathsConfig declares workspace-relative directories for managed GForge specs and exports.
type PathsConfig struct {
	Palettes   string `toml:"palettes,omitempty" json:"palettes,omitempty"`
	Exports    string `toml:"exports,omitempty" json:"exports,omitempty"`
	References string `toml:"references,omitempty" json:"references,omitempty"`
	UIChrome   string `toml:"uiChrome,omitempty" json:"uiChrome,omitempty"`
	Sprites    string `toml:"sprites,omitempty" json:"sprites,omitempty"`
	Audio      string `toml:"audio,omitempty" json:"audio,omitempty"`
	Portraits  string `toml:"portraits,omitempty" json:"portraits,omitempty"`
	Vfx        string `toml:"vfx,omitempty" json:"vfx,omitempty"`
	Trailers   string `toml:"trailers,omitempty" json:"trailers,omitempty"`
	Tilesets   string `toml:"tilesets,omitempty" json:"tilesets,omitempty"`
	Typography string `toml:"typography,omitempty" json:"typography,omitempty"`
}

// SourceConfig declares an observed or managed asset source in gforge.toml v2.
type SourceConfig struct {
	ID         string   `toml:"id" json:"id"`
	Domain     string   `toml:"domain" json:"domain"`
	Mode       string   `toml:"mode" json:"mode"`
	Kind       string   `toml:"kind" json:"kind"`
	Paths      []string `toml:"paths,omitempty" json:"paths,omitempty"`
	Globs      []string `toml:"globs,omitempty" json:"globs,omitempty"`
	Exclude    []string `toml:"exclude,omitempty" json:"exclude,omitempty"`
	Manifests  []string `toml:"manifests,omitempty" json:"manifests,omitempty"`
	Recipes    []string `toml:"recipes,omitempty" json:"recipes,omitempty"`
	SourceDirs []string `toml:"sourceDirs,omitempty" json:"sourceDirs,omitempty"`
	Theme      string   `toml:"theme,omitempty" json:"theme,omitempty"`
}

// Config is the canonical gforge.toml workspace configuration (schemaVersion 1 or 2).
type Config struct {
	SchemaVersion int                  `toml:"schemaVersion" json:"schemaVersion"`
	Project       ProjectConfig        `toml:"project" json:"project"`
	Review        *ReviewStoreConfig   `toml:"review,omitempty" json:"review,omitempty"`
	Preview       *PreviewStoreConfig  `toml:"preview,omitempty" json:"preview,omitempty"`
	Build         *BuildConfig         `toml:"build,omitempty" json:"build,omitempty"`
	LicensePolicy *LicensePolicyConfig `toml:"license_policy,omitempty" json:"license_policy,omitempty"`
	Budgets       *BudgetsConfig       `toml:"budgets,omitempty" json:"budgets,omitempty"`
	Bridge        *BridgeConfig        `toml:"bridge,omitempty" json:"bridge,omitempty"`
	Paths         PathsConfig          `toml:"paths,omitempty" json:"paths,omitempty"`
	Sources       []SourceConfig       `toml:"sources,omitempty" json:"sources,omitempty"`
}

// DefaultConfig creates a schema-valid v1 workspace Config with clean relative directories.
func DefaultConfig(slug, name, engine string) Config {
	cleanSlug := strings.TrimSpace(slug)
	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		cleanName = cleanSlug
	}
	cleanEngine := strings.TrimSpace(engine)
	if cleanEngine == "" {
		cleanEngine = "godot4"
	}
	return Config{
		SchemaVersion: 1,
		Project: ProjectConfig{
			ID:     cleanSlug,
			Name:   cleanName,
			Engine: cleanEngine,
		},
		Paths: PathsConfig{
			Palettes:   ".gforge/palettes",
			Exports:    "exports/gforge",
			References: ".gforge/references",
		},
	}
}

// InitWorkspace initializes a workspace directory with gforge.toml and required subdirectories.
// If a valid gforge.toml already exists, it is loaded and preserved while ensuring directories exist.
func InitWorkspace(root, slug, name, engine string) (Config, error) {
	if strings.TrimSpace(root) == "" {
		return Config{}, domain.InvalidInputError("workspace root path is required", nil)
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return Config{}, fmt.Errorf("resolve workspace root: %w", err)
	}
	if err := os.MkdirAll(absRoot, 0o750); err != nil {
		return Config{}, fmt.Errorf("create workspace root: %w", err)
	}

	cfgPath, err := ResolveSafePath(absRoot, ConfigFileName)
	if err != nil {
		return Config{}, err
	}
	if _, statErr := os.Stat(cfgPath); statErr == nil {
		return loadExistingWorkspaceConfig(absRoot)
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return Config{}, fmt.Errorf("stat %s: %w", ConfigFileName, statErr)
	}

	cfg := DefaultConfig(slug, name, engine)
	if err := SaveConfig(absRoot, cfg); err != nil {
		return Config{}, err
	}
	if err := ensureWorkspaceDirs(absRoot, cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// SaveConfig validates and atomically writes gforge.toml (v1 or v2) to root.
func SaveConfig(root string, cfg Config) error {
	validator, err := NewValidator()
	if err != nil {
		return err
	}
	if err := validator.ValidateWorkspace(cfg); err != nil {
		return err
	}
	cfgPath, err := ResolveSafePath(root, ConfigFileName)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(cfg); err != nil {
		return fmt.Errorf("encode %s: %w", ConfigFileName, err)
	}
	if err := AtomicWriteFile(cfgPath, buf.Bytes(), 0o600); err != nil {
		return fmt.Errorf("write %s: %w", ConfigFileName, err)
	}
	return nil
}

// LoadConfig reads and validates gforge.toml (schemaVersion 1 or 2) from root.
func LoadConfig(root string) (Config, error) {
	cfgPath, err := ResolveSafePath(root, ConfigFileName)
	if err != nil {
		return Config{}, err
	}
	// #nosec G304 -- cfgPath is strictly jailed within root via ResolveSafePath.
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Config{}, domain.NotFoundError("workspace config gforge.toml not found", map[string]string{"path": root})
		}
		return Config{}, fmt.Errorf("read %s: %w", ConfigFileName, err)
	}

	var cfg Config
	meta, err := toml.Decode(string(raw), &cfg)
	if err != nil {
		return Config{}, domain.InvalidInputError(fmt.Sprintf("parse %s: %v", ConfigFileName, err), nil)
	}
	if len(meta.Undecoded()) > 0 {
		return Config{}, domain.SchemaValidationError(
			fmt.Sprintf("unknown keys in %s: %v", ConfigFileName, meta.Undecoded()),
			nil,
		)
	}

	validator, err := NewValidator()
	if err != nil {
		return Config{}, err
	}
	if err := validator.ValidateWorkspace(cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// ResolveResourcePath maps Godot res:// paths (via cfg.Project.GodotResRoot) or relative paths
// into clean workspace-relative POSIX paths.
func ResolveResourcePath(cfg Config, raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "res://") {
		sub := strings.TrimPrefix(trimmed, "res://")
		resRoot := strings.Trim(strings.TrimSpace(cfg.Project.GodotResRoot), "/")
		if resRoot != "" {
			return filepath.ToSlash(filepath.Clean(resRoot + "/" + sub))
		}
		return filepath.ToSlash(filepath.Clean(sub))
	}
	return filepath.ToSlash(filepath.Clean(trimmed))
}

// DetectConfig inspects an existing repository directory and generates a non-destructive
// read-only observe-mode gforge.toml v2 draft based on discovered assets and manifests.
func DetectConfig(root, slug, name, engine string) Config {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		absRoot = filepath.Clean(root)
	}
	baseName := filepath.Base(absRoot)
	cleanSlug := strings.TrimSpace(slug)
	if cleanSlug == "" {
		cleanSlug = strings.ToLower(strings.ReplaceAll(baseName, "_", "-"))
	}
	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		cleanName = baseName
	}
	cleanEngine := strings.TrimSpace(engine)
	if cleanEngine == "" {
		cleanEngine = "godot4"
	}

	cfg := Config{
		SchemaVersion: 2,
		Project: ProjectConfig{
			ID:     cleanSlug,
			Name:   cleanName,
			Engine: cleanEngine,
		},
	}

	if fileExists(absRoot, "game/project.godot") {
		cfg.Project.GodotResRoot = "game"
	}
	for _, cand := range []string{"docs/art-style-bible.md", "docs/style-bible.md"} {
		if fileExists(absRoot, cand) {
			cfg.Project.StyleBible = cand
			break
		}
	}
	for _, cand := range []string{"game/assets/SOURCE.md", "assets/SOURCE.md"} {
		if fileExists(absRoot, cand) {
			cfg.Project.Provenance = cand
			break
		}
	}

	if src, ok := detectAudioSource(absRoot); ok {
		cfg.Sources = append(cfg.Sources, src)
	}
	if src, ok := detectArtSource(absRoot); ok {
		cfg.Sources = append(cfg.Sources, src)
	}
	if src, ok := detectUIChromeSource(absRoot); ok {
		cfg.Sources = append(cfg.Sources, src)
	}
	if dirExists(absRoot, "game/assets/portraits") {
		cfg.Sources = append(cfg.Sources, SourceConfig{
			ID:     "portraits",
			Domain: "portrait",
			Mode:   "observe",
			Kind:   "images",
			Paths:  []string{"game/assets/portraits"},
			Globs:  []string{"**/*.png", "**/portrait_anim.json"},
		})
	}
	if src, ok := detectMediaSource(absRoot); ok {
		cfg.Sources = append(cfg.Sources, src)
	}
	return cfg
}

func loadExistingWorkspaceConfig(absRoot string) (Config, error) {
	cfg, err := LoadConfig(absRoot)
	if err != nil {
		return Config{}, err
	}
	if cfg.SchemaVersion == 1 {
		if err := ensureWorkspaceDirs(absRoot, cfg); err != nil {
			return Config{}, err
		}
	}
	return cfg, nil
}

func detectAudioSource(absRoot string) (SourceConfig, bool) {
	if !fileExists(absRoot, "game/assets/audio/audio_manifest.json") && !dirExists(absRoot, "game/assets/audio") {
		return SourceConfig{}, false
	}
	src := SourceConfig{
		ID:     "audio-bank",
		Domain: "audio",
		Mode:   "observe",
		Kind:   "audio",
		Paths:  []string{"game/assets/audio"},
		Globs:  []string{"**/*.wav", "**/*.ogg"},
	}
	if fileExists(absRoot, "game/assets/audio/audio_manifest.json") {
		src.Manifests = []string{"game/assets/audio/audio_manifest.json"}
	}
	if recipes := findFilesMatching(absRoot, "art/audio_synth", ".json"); len(recipes) > 0 {
		src.Recipes = recipes
	}
	return src, true
}

func detectArtSource(absRoot string) (SourceConfig, bool) {
	if !dirExists(absRoot, "game/assets") {
		return SourceConfig{}, false
	}
	src := SourceConfig{
		ID:      "art-catalog",
		Domain:  "sprite",
		Mode:    "observe",
		Kind:    "images",
		Paths:   []string{"game/assets"},
		Globs:   []string{"**/*.png"},
		Exclude: []string{"**/*.import", "**/portraits/**", "**/ui/frames/**", "**/ui/chrome/**"},
	}
	for _, m := range []string{"game/assets/art_manifest.json", "assets/art_manifest.json"} {
		if fileExists(absRoot, m) {
			src.Manifests = append(src.Manifests, m)
		}
	}
	if dirExists(absRoot, "assets/art_src") {
		src.SourceDirs = []string{"assets/art_src"}
	}
	return src, true
}

func detectUIChromeSource(absRoot string) (SourceConfig, bool) {
	for _, uiDir := range []string{"game/assets/ui/frames", "game/assets/ui/chrome", "game/assets/ui"} {
		if !dirExists(absRoot, uiDir) {
			continue
		}
		src := SourceConfig{
			ID:     "ui-chrome",
			Domain: "uichrome",
			Mode:   "observe",
			Kind:   "images",
			Paths:  []string{uiDir},
			Globs:  []string{"*.png", "*.svg"},
		}
		if fileExists(absRoot, "scripts/ui_chrome_config.json") {
			src.Manifests = []string{"scripts/ui_chrome_config.json"}
		}
		return src, true
	}
	return SourceConfig{}, false
}

func detectMediaSource(absRoot string) (SourceConfig, bool) {
	mediaManifests := make([]string, 0)
	for _, cand := range []string{
		"docs/media/trailer/trailer_manifest.json",
		"artifacts/ui-audit/audit_manifest.json",
	} {
		if fileExists(absRoot, cand) {
			mediaManifests = append(mediaManifests, cand)
		}
	}
	if len(mediaManifests) == 0 && !dirExists(absRoot, "artifacts") {
		return SourceConfig{}, false
	}
	return SourceConfig{
		ID:        "media-qa",
		Domain:    "mediaqa",
		Mode:      "observe",
		Kind:      "media",
		Paths:     []string{"artifacts", "docs/media"},
		Globs:     []string{"**/audit_manifest.json", "**/preview_manifest.json", "**/trailer_manifest.json", "**/marketing_clips_manifest.json", "**/*_qa.png"},
		Manifests: mediaManifests,
	}, true
}

func ensureWorkspaceDirs(root string, cfg Config) error {
	for _, rel := range []string{cfg.Paths.Palettes, cfg.Paths.Exports, cfg.Paths.References} {
		if strings.TrimSpace(rel) == "" {
			continue
		}
		dir, err := ResolveSafePath(root, rel)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return fmt.Errorf("create workspace dir %q: %w", rel, err)
		}
	}
	return nil
}

func fileExists(root, rel string) bool {
	info, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil && !info.IsDir()
}

func dirExists(root, rel string) bool {
	info, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil && info.IsDir()
}

func findFilesMatching(root, relDir, suffix string) []string {
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(relDir)))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), suffix) {
			out = append(out, filepath.ToSlash(filepath.Join(relDir, e.Name())))
		}
	}
	return out
}
