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
	"github.com/GeWuYou/GForge/internal/domain/portrait"
)

// DefaultPortraitsDir is the default workspace-relative directory for live portrait rig specs.
const DefaultPortraitsDir = ".gforge/portraits"

// PortraitFileInfo summarizes a valid portrait rig JSON file discovered inside a workspace.
type PortraitFileInfo struct {
	ID           string
	Name         string
	LayerCount   int
	CanvasWidth  int
	CanvasHeight int
	FilePath     string
	Spec         portrait.RigSpec
}

// ResolvePortraitsDir returns the jailed absolute directory storing portrait rigs.
func ResolvePortraitsDir(root string) (string, error) {
	rel := DefaultPortraitsDir
	cfg, err := LoadConfig(root)
	if err == nil {
		if strings.TrimSpace(cfg.Paths.Portraits) != "" {
			rel = cfg.Paths.Portraits
		}
	} else if !errors.Is(err, domain.ErrNotFound) {
		return "", err
	}
	return ResolveSafePath(root, rel)
}

// ListPortraits scans the workspace portraits directory for valid portrait-rig.v1 JSON files.
func ListPortraits(root string) ([]PortraitFileInfo, error) {
	items, _, err := ListPortraitsWithWarnings(root)
	return items, err
}

// ListPortraitsWithWarnings scans the workspace portraits directory and returns warnings for invalid files.
func ListPortraitsWithWarnings(root string) ([]PortraitFileInfo, []string, error) {
	dir, err := ResolvePortraitsDir(root)
	if err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []PortraitFileInfo{}, nil, nil
		}
		return nil, nil, fmt.Errorf("read portraits dir: %w", err)
	}

	validator, err := NewValidator()
	if err != nil {
		return nil, nil, err
	}
	out := make([]PortraitFileInfo, 0, len(entries))
	var warnings []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".feedback.json") {
			continue
		}
		fullPath, err := ResolveSafePath(root, filepath.Join(dir, name))
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("portrait %s: %v", name, err))
			continue
		}
		stem := strings.TrimSuffix(name, ".json")
		spec, err := readAndValidatePortrait(fullPath, stem, validator)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("portrait %s: %v", name, err))
			continue
		}
		out = append(out, PortraitFileInfo{
			ID:           spec.ID,
			Name:         spec.Name,
			LayerCount:   len(spec.Layers),
			CanvasWidth:  spec.CanvasWidth,
			CanvasHeight: spec.CanvasHeight,
			FilePath:     fullPath,
			Spec:         spec,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out, warnings, nil
}

// LoadPortrait reads and schema-validates a single portrait rig spec by ID.
func LoadPortrait(root, id string) (portrait.RigSpec, string, error) {
	if !validPaletteIDPattern.MatchString(id) {
		return portrait.RigSpec{}, "", domain.InvalidInputError(fmt.Sprintf("invalid portrait id %q", id), nil)
	}
	dir, err := ResolvePortraitsDir(root)
	if err != nil {
		return portrait.RigSpec{}, "", err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(dir, id+".json"))
	if err != nil {
		return portrait.RigSpec{}, "", err
	}
	validator, err := NewValidator()
	if err != nil {
		return portrait.RigSpec{}, "", err
	}
	spec, err := readAndValidatePortrait(filePath, id, validator)
	if err != nil {
		return portrait.RigSpec{}, "", err
	}
	return spec, filePath, nil
}

// SavePortrait validates and atomically writes a portrait rig spec to <portraitsDir>/<spec.ID>.json.
func SavePortrait(root string, spec portrait.RigSpec) (string, error) {
	if spec.SchemaVersion == 0 {
		spec.SchemaVersion = 1
	}
	if !validPaletteIDPattern.MatchString(spec.ID) {
		return "", domain.InvalidInputError(fmt.Sprintf("invalid portrait id %q", spec.ID), nil)
	}
	if strings.TrimSpace(spec.Name) == "" {
		spec.Name = spec.ID
	}
	validator, err := NewValidator()
	if err != nil {
		return "", err
	}
	if err := validator.ValidatePortraitRig(spec); err != nil {
		return "", err
	}
	dir, err := ResolvePortraitsDir(root)
	if err != nil {
		return "", err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(dir, spec.ID+".json"))
	if err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal portrait %q: %w", spec.ID, err)
	}
	raw = append(raw, '\n')
	if err := AtomicWriteFile(filePath, raw, 0o600); err != nil {
		return "", fmt.Errorf("write portrait %q: %w", spec.ID, err)
	}
	return filePath, nil
}

func readAndValidatePortrait(filePath, fallbackID string, validator *Validator) (portrait.RigSpec, error) {
	// #nosec G304 -- filePath is strictly jailed via ResolveSafePath.
	raw, err := os.ReadFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return portrait.RigSpec{}, domain.NotFoundError("portrait rig file not found", map[string]string{"path": filePath})
		}
		return portrait.RigSpec{}, fmt.Errorf("read portrait rig: %w", err)
	}
	if err := validator.ValidatePortraitRig(raw); err != nil {
		return portrait.RigSpec{}, err
	}
	var spec portrait.RigSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return portrait.RigSpec{}, domain.InvalidInputError(fmt.Sprintf("unmarshal portrait rig: %v", err), nil)
	}
	if spec.SchemaVersion == 0 {
		spec.SchemaVersion = 1
	}
	if strings.TrimSpace(spec.ID) == "" {
		spec.ID = fallbackID
	}
	if strings.TrimSpace(spec.Name) == "" {
		spec.Name = spec.ID
	}
	return spec, nil
}
