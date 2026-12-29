// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/tileset"
)

// DefaultTilesetsDir is the default workspace-relative directory for tileset specs.
const DefaultTilesetsDir = ".gforge/tilesets"

// TilesetFileInfo summarizes a tileset JSON spec discovered inside a workspace.
type TilesetFileInfo struct {
	ID           string
	Name         string
	AutotileMode string
	TileWidth    int
	TileHeight   int
	TileCount    int
	FilePath     string
	Spec         tileset.TilesetSpec
}

// ListTilesets scans the workspace tilesets directory for valid JSON specs.
func ListTilesets(root string) ([]TilesetFileInfo, error) {
	items, _, err := ListTilesetsWithWarnings(root)
	return items, err
}

// ListTilesetsWithWarnings scans the tilesets directory and collects warnings for invalid files.
func ListTilesetsWithWarnings(root string) ([]TilesetFileInfo, []string, error) {
	dir, err := ResolveTilesetsDir(root)
	if err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []TilesetFileInfo{}, nil, nil
		}
		return nil, nil, fmt.Errorf("read tilesets dir: %w", err)
	}
	validator, err := NewValidator()
	if err != nil {
		return nil, nil, err
	}
	out := make([]TilesetFileInfo, 0, len(entries))
	var warnings []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		fullPath, pErr := ResolveSafePath(root, filepath.Join(dir, entry.Name()))
		if pErr != nil {
			warnings = append(warnings, fmt.Sprintf("tileset %s: %v", entry.Name(), pErr))
			continue
		}
		spec, rErr := readTilesetFile(fullPath, validator)
		if rErr != nil {
			warnings = append(warnings, fmt.Sprintf("tileset %s: %v", entry.Name(), rErr))
			continue
		}
		out = append(out, TilesetFileInfo{
			ID:           spec.ID,
			Name:         spec.Name,
			AutotileMode: spec.AutotileMode,
			TileWidth:    spec.TileWidth,
			TileHeight:   spec.TileHeight,
			TileCount:    len(spec.Tiles),
			FilePath:     fullPath,
			Spec:         spec,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, warnings, nil
}

// LoadTileset reads and schema-validates a single tileset spec by ID.
func LoadTileset(root, id string) (tileset.TilesetSpec, string, error) {
	if !validPaletteIDPattern.MatchString(id) {
		return tileset.TilesetSpec{}, "", domain.InvalidInputError(fmt.Sprintf("invalid tileset id %q", id), nil)
	}
	dir, err := ResolveTilesetsDir(root)
	if err != nil {
		return tileset.TilesetSpec{}, "", err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(dir, id+".json"))
	if err != nil {
		return tileset.TilesetSpec{}, "", err
	}
	validator, err := NewValidator()
	if err != nil {
		return tileset.TilesetSpec{}, "", err
	}
	spec, err := readTilesetFile(filePath, validator)
	if err != nil {
		return tileset.TilesetSpec{}, "", err
	}
	return spec, filePath, nil
}

// SaveTileset validates against tileset.v1.schema.json and atomically writes <tilesets>/<spec.ID>.json.
func SaveTileset(root string, spec tileset.TilesetSpec) (string, error) {
	if !validPaletteIDPattern.MatchString(spec.ID) {
		return "", domain.InvalidInputError(fmt.Sprintf("invalid tileset id %q", spec.ID), nil)
	}
	if spec.SchemaVersion == 0 {
		spec.SchemaVersion = 1
	}
	if strings.TrimSpace(spec.Name) == "" {
		spec.Name = spec.ID
	}
	if spec.AutotileMode == "" {
		spec.AutotileMode = tileset.ModeBlob47
	}
	if spec.Tiles == nil {
		spec.Tiles = []tileset.TileSlot{}
	}
	validator, err := NewValidator()
	if err != nil {
		return "", err
	}
	if err := validator.ValidateTileset(spec); err != nil {
		return "", err
	}
	dir, err := ResolveTilesetsDir(root)
	if err != nil {
		return "", err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(dir, spec.ID+".json"))
	if err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal tileset %q: %w", spec.ID, err)
	}
	if err := AtomicWriteFile(filePath, append(raw, '\n'), 0o600); err != nil {
		return "", fmt.Errorf("write tileset %q: %w", spec.ID, err)
	}
	return filePath, nil
}

// DeleteTileset removes a managed tileset JSON spec by ID.
func DeleteTileset(root, id string) error {
	if !validPaletteIDPattern.MatchString(id) {
		return domain.InvalidInputError(fmt.Sprintf("invalid tileset id %q", id), nil)
	}
	dir, err := ResolveTilesetsDir(root)
	if err != nil {
		return err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(dir, id+".json"))
	if err != nil {
		return err
	}
	if err := os.Remove(filePath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return domain.NotFoundError("tileset not found: "+id, nil)
		}
		return err
	}
	return nil
}

// ResolveTilesetsDir returns the jailed absolute directory storing tileset specs.
func ResolveTilesetsDir(root string) (string, error) {
	rel := DefaultTilesetsDir
	cfg, err := LoadConfig(root)
	if err == nil {
		if strings.TrimSpace(cfg.Paths.Tilesets) != "" {
			rel = cfg.Paths.Tilesets
		}
	} else if !errors.Is(err, domain.ErrNotFound) {
		return "", err
	}
	return ResolveSafePath(root, rel)
}

func readTilesetFile(filePath string, validator *Validator) (tileset.TilesetSpec, error) {
	// #nosec G304 -- filePath is strictly jailed via ResolveSafePath.
	raw, err := os.ReadFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return tileset.TilesetSpec{}, domain.NotFoundError("tileset file not found", map[string]string{"path": filePath})
		}
		return tileset.TilesetSpec{}, fmt.Errorf("read tileset: %w", err)
	}
	if err := validator.ValidateTileset(raw); err != nil {
		return tileset.TilesetSpec{}, err
	}
	var spec tileset.TilesetSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return tileset.TilesetSpec{}, domain.InvalidInputError(fmt.Sprintf("unmarshal tileset: %v", err), nil)
	}
	if !validPaletteIDPattern.MatchString(spec.ID) {
		return tileset.TilesetSpec{}, domain.SchemaValidationError("tileset spec missing valid id", nil)
	}
	return spec, nil
}
