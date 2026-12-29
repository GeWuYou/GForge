// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/palette"
)

var validPaletteIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// PaletteFileInfo summarizes a valid biome theme JSON file discovered inside a workspace.
type PaletteFileInfo struct {
	ID           string
	Name         string
	StyleProfile string
	BiomeCount   int
	FilePath     string
	Spec         palette.BiomeThemeSpec
}

// WrittenArtifact describes a compiled export file persisted to disk with its SHA-256 digest.
type WrittenArtifact struct {
	Target  string `json:"target"`
	BiomeID string `json:"biomeId,omitempty"`
	PlateID string `json:"plateId,omitempty"`
	CueID   string `json:"cueId,omitempty"`
	State   string `json:"state,omitempty"`
	Path    string `json:"path"`
	SHA256  string `json:"sha256"`
	Bytes   int    `json:"bytes"`
}

// ListPalettes scans the workspace palettes directory for valid biome theme JSON files.
func ListPalettes(root string) ([]PaletteFileInfo, error) {
	items, _, err := ListPalettesWithWarnings(root)
	return items, err
}

// ListPalettesWithWarnings scans the workspace palettes directory and returns parse/validation warnings for skipped files.
func ListPalettesWithWarnings(root string) ([]PaletteFileInfo, []string, error) {
	palettesDir, err := resolvePalettesDir(root)
	if err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(palettesDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []PaletteFileInfo{}, nil, nil
		}
		return nil, nil, fmt.Errorf("read palettes dir: %w", err)
	}

	validator, err := NewValidator()
	if err != nil {
		return nil, nil, err
	}
	out := make([]PaletteFileInfo, 0, len(entries))
	var warnings []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".feedback.json") {
			continue
		}
		fullPath, err := ResolveSafePath(root, filepath.Join(palettesDir, name))
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("palette %s: %v", name, err))
			continue
		}
		spec, err := readAndValidatePalette(fullPath, validator)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("palette %s: %v", name, err))
			continue
		}
		out = append(out, PaletteFileInfo{
			ID:           spec.ID,
			Name:         spec.Name,
			StyleProfile: spec.StyleProfile,
			BiomeCount:   len(spec.Biomes),
			FilePath:     fullPath,
			Spec:         spec,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out, warnings, nil
}

// LoadPalette reads and schema-validates a single biome theme spec by ID.
func LoadPalette(root, id string) (palette.BiomeThemeSpec, string, error) {
	if !validPaletteIDPattern.MatchString(id) {
		return palette.BiomeThemeSpec{}, "", domain.InvalidInputError(fmt.Sprintf("invalid palette id %q", id), nil)
	}
	palettesDir, err := resolvePalettesDir(root)
	if err != nil {
		return palette.BiomeThemeSpec{}, "", err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(palettesDir, id+".json"))
	if err != nil {
		return palette.BiomeThemeSpec{}, "", err
	}
	validator, err := NewValidator()
	if err != nil {
		return palette.BiomeThemeSpec{}, "", err
	}
	spec, err := readAndValidatePalette(filePath, validator)
	if err != nil {
		return palette.BiomeThemeSpec{}, "", err
	}
	return spec, filePath, nil
}

// SavePalette validates and atomically writes a biome theme spec to <palettes>/<spec.ID>.json.
func SavePalette(root string, spec palette.BiomeThemeSpec) (string, error) {
	if spec.SchemaVersion == 0 {
		spec.SchemaVersion = 1
	}
	validator, err := NewValidator()
	if err != nil {
		return "", err
	}
	if err := validator.ValidateBiomeTheme(spec); err != nil {
		return "", err
	}
	palettesDir, err := resolvePalettesDir(root)
	if err != nil {
		return "", err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(palettesDir, spec.ID+".json"))
	if err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal palette %q: %w", spec.ID, err)
	}
	raw = append(raw, '\n')
	if err := AtomicWriteFile(filePath, raw, 0o600); err != nil {
		return "", fmt.Errorf("write palette %q: %w", spec.ID, err)
	}
	return filePath, nil
}

// LoadFeedback reads and schema-validates <palettes>/<paletteID>.feedback.json.
func LoadFeedback(root, paletteID string) (palette.Feedback, error) {
	if !validPaletteIDPattern.MatchString(paletteID) {
		return palette.Feedback{}, domain.InvalidInputError(fmt.Sprintf("invalid palette id %q", paletteID), nil)
	}
	palettesDir, err := resolvePalettesDir(root)
	if err != nil {
		return palette.Feedback{}, err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(palettesDir, paletteID+".feedback.json"))
	if err != nil {
		return palette.Feedback{}, err
	}
	// #nosec G304 -- filePath is strictly jailed within root via ResolveSafePath.
	raw, err := os.ReadFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return palette.Feedback{}, domain.NotFoundError("palette feedback not found", map[string]string{"paletteId": paletteID})
		}
		return palette.Feedback{}, fmt.Errorf("read feedback: %w", err)
	}
	validator, err := NewValidator()
	if err != nil {
		return palette.Feedback{}, err
	}
	if err := validator.ValidateFeedback(raw); err != nil {
		return palette.Feedback{}, err
	}
	var fb palette.Feedback
	if err := json.Unmarshal(raw, &fb); err != nil {
		return palette.Feedback{}, domain.InvalidInputError(fmt.Sprintf("unmarshal feedback: %v", err), nil)
	}
	return fb, nil
}

// SaveFeedback validates and atomically writes <palettes>/<fb.PaletteID>.feedback.json.
func SaveFeedback(root string, fb palette.Feedback) (string, error) {
	if fb.SchemaVersion == 0 {
		fb.SchemaVersion = 1
	}
	if fb.UpdatedAt == "" {
		fb.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	validator, err := NewValidator()
	if err != nil {
		return "", err
	}
	if err := validator.ValidateFeedback(fb); err != nil {
		return "", err
	}
	palettesDir, err := resolvePalettesDir(root)
	if err != nil {
		return "", err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(palettesDir, fb.PaletteID+".feedback.json"))
	if err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(fb, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal feedback: %w", err)
	}
	raw = append(raw, '\n')
	if err := AtomicWriteFile(filePath, raw, 0o600); err != nil {
		return "", fmt.Errorf("write feedback: %w", err)
	}
	return filePath, nil
}

// WriteExports atomically persists compiled palette export artifacts inside root/outDir
// and updates <root>/SOURCE.md with deterministic SHA-256 provenance entries.
func WriteExports(root, outDir string, artifacts []palette.ExportArtifact) ([]WrittenArtifact, string, error) {
	targetDir := strings.TrimSpace(outDir)
	if targetDir == "" {
		cfg, err := LoadConfig(root)
		if err != nil {
			return nil, "", err
		}
		targetDir = cfg.Paths.Exports
		if strings.TrimSpace(targetDir) == "" {
			targetDir = "exports/gforge"
		}
	}
	absOutDir, err := ResolveSafePath(root, targetDir)
	if err != nil {
		return nil, "", err
	}

	written := make([]WrittenArtifact, 0, len(artifacts))
	for _, art := range artifacts {
		destPath, err := ResolveSafePath(root, filepath.Join(absOutDir, filepath.FromSlash(art.RelPath)))
		if err != nil {
			return nil, "", err
		}
		if err := AtomicWriteFile(destPath, art.Data, 0o600); err != nil {
			return nil, "", fmt.Errorf("write export %q: %w", art.RelPath, err)
		}
		written = append(written, WrittenArtifact{
			Target:  art.Target,
			BiomeID: art.BiomeID,
			Path:    destPath,
			SHA256:  art.SHA256,
			Bytes:   len(art.Data),
		})
	}
	section := "palette-exports"
	if len(artifacts) > 0 {
		if packID, _, ok := strings.Cut(filepath.ToSlash(artifacts[0].RelPath), "/"); ok && strings.TrimSpace(packID) != "" {
			section = "palette-exports:" + strings.TrimSpace(packID)
		}
	}
	provPath, err := UpdateProvenance(root, section, artifacts)
	if err != nil {
		return nil, "", err
	}
	return written, provPath, nil
}

func resolvePalettesDir(root string) (string, error) {
	rel := ".gforge/palettes"
	cfg, err := LoadConfig(root)
	if err == nil {
		if strings.TrimSpace(cfg.Paths.Palettes) != "" {
			rel = cfg.Paths.Palettes
		}
	} else if !errors.Is(err, domain.ErrNotFound) {
		return "", err
	}
	return ResolveSafePath(root, rel)
}

func readAndValidatePalette(filePath string, validator *Validator) (palette.BiomeThemeSpec, error) {
	// #nosec G304 -- filePath is strictly jailed via ResolveSafePath.
	raw, err := os.ReadFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return palette.BiomeThemeSpec{}, domain.NotFoundError("palette file not found", map[string]string{"path": filePath})
		}
		return palette.BiomeThemeSpec{}, fmt.Errorf("read palette: %w", err)
	}
	if err := validator.ValidateBiomeTheme(raw); err != nil {
		return palette.BiomeThemeSpec{}, err
	}
	var spec palette.BiomeThemeSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return palette.BiomeThemeSpec{}, domain.InvalidInputError(fmt.Sprintf("unmarshal palette: %v", err), nil)
	}
	return spec, nil
}
