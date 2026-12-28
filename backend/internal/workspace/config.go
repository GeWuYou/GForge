// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package workspace implements symlink-safe workspace path jailing, gforge.toml config
// management, JSON Schema validation, atomic file persistence, and SHA-256 provenance updates.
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
	ID     string `toml:"id" json:"id"`
	Name   string `toml:"name" json:"name"`
	Engine string `toml:"engine" json:"engine"`
}

// PathsConfig declares workspace-relative directories for palettes, exports, references,
// and optional multi-domain asset roots.
type PathsConfig struct {
	Palettes   string `toml:"palettes" json:"palettes"`
	Exports    string `toml:"exports" json:"exports"`
	References string `toml:"references" json:"references"`
	UIChrome   string `toml:"uiChrome,omitempty" json:"uiChrome,omitempty"`
	Sprites    string `toml:"sprites,omitempty" json:"sprites,omitempty"`
	Audio      string `toml:"audio,omitempty" json:"audio,omitempty"`
	Portraits  string `toml:"portraits,omitempty" json:"portraits,omitempty"`
	Vfx        string `toml:"vfx,omitempty" json:"vfx,omitempty"`
	Trailers   string `toml:"trailers,omitempty" json:"trailers,omitempty"`
}

// Config is the canonical gforge.toml v1 workspace configuration.
type Config struct {
	SchemaVersion int           `toml:"schemaVersion" json:"schemaVersion"`
	Project       ProjectConfig `toml:"project" json:"project"`
	Paths         PathsConfig   `toml:"paths" json:"paths"`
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
		cfg, loadErr := LoadConfig(absRoot)
		if loadErr != nil {
			return Config{}, loadErr
		}
		if err := ensureWorkspaceDirs(absRoot, cfg); err != nil {
			return Config{}, err
		}
		return cfg, nil
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return Config{}, fmt.Errorf("stat %s: %w", ConfigFileName, statErr)
	}

	cfg := DefaultConfig(slug, name, engine)
	validator, err := NewValidator()
	if err != nil {
		return Config{}, err
	}
	if err := validator.ValidateWorkspace(cfg); err != nil {
		return Config{}, err
	}
	if err := ensureWorkspaceDirs(absRoot, cfg); err != nil {
		return Config{}, err
	}

	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(cfg); err != nil {
		return Config{}, fmt.Errorf("encode %s: %w", ConfigFileName, err)
	}
	if err := AtomicWriteFile(cfgPath, buf.Bytes(), 0o600); err != nil {
		return Config{}, fmt.Errorf("write %s: %w", ConfigFileName, err)
	}
	return cfg, nil
}

// LoadConfig reads and validates gforge.toml from root.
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

func ensureWorkspaceDirs(root string, cfg Config) error {
	for _, rel := range []string{cfg.Paths.Palettes, cfg.Paths.Exports, cfg.Paths.References} {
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
