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
	"github.com/GeWuYou/GForge/internal/domain/typography"
)

// DefaultTypographyDir is the default workspace-relative directory for typography specs.
const DefaultTypographyDir = ".gforge/typography"

// TypographyFileInfo summarizes a typography/localization JSON spec discovered inside a workspace.
type TypographyFileInfo struct {
	ID          string
	Name        string
	FontFamily  string
	LocaleCount int
	FilePath    string
	Spec        typography.TypographySpec
}

// ListTypography scans the workspace typography directory for valid JSON specs.
func ListTypography(root string) ([]TypographyFileInfo, error) {
	items, _, err := ListTypographyWithWarnings(root)
	return items, err
}

// ListTypographyWithWarnings scans the typography directory and collects warnings for invalid files.
func ListTypographyWithWarnings(root string) ([]TypographyFileInfo, []string, error) {
	dir, err := resolveTypographyDir(root)
	if err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []TypographyFileInfo{}, nil, nil
		}
		return nil, nil, fmt.Errorf("read typography dir: %w", err)
	}
	validator, err := NewValidator()
	if err != nil {
		return nil, nil, err
	}
	out := make([]TypographyFileInfo, 0, len(entries))
	var warnings []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		fullPath, pErr := ResolveSafePath(root, filepath.Join(dir, entry.Name()))
		if pErr != nil {
			warnings = append(warnings, fmt.Sprintf("typography %s: %v", entry.Name(), pErr))
			continue
		}
		spec, rErr := readTypographyFile(fullPath, validator)
		if rErr != nil {
			warnings = append(warnings, fmt.Sprintf("typography %s: %v", entry.Name(), rErr))
			continue
		}
		out = append(out, TypographyFileInfo{
			ID:          spec.ID,
			Name:        spec.Name,
			FontFamily:  spec.FontFamily,
			LocaleCount: len(spec.Locales),
			FilePath:    fullPath,
			Spec:        spec,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, warnings, nil
}

// LoadTypography reads and schema-validates a single typography spec by ID.
func LoadTypography(root, id string) (typography.TypographySpec, string, error) {
	if !validPaletteIDPattern.MatchString(id) {
		return typography.TypographySpec{}, "", domain.InvalidInputError(fmt.Sprintf("invalid typography id %q", id), nil)
	}
	dir, err := resolveTypographyDir(root)
	if err != nil {
		return typography.TypographySpec{}, "", err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(dir, id+".json"))
	if err != nil {
		return typography.TypographySpec{}, "", err
	}
	validator, err := NewValidator()
	if err != nil {
		return typography.TypographySpec{}, "", err
	}
	spec, err := readTypographyFile(filePath, validator)
	if err != nil {
		return typography.TypographySpec{}, "", err
	}
	return spec, filePath, nil
}

// SaveTypography validates against typography.v1.schema.json and atomically writes <typography>/<spec.ID>.json.
func SaveTypography(root string, spec typography.TypographySpec) (string, error) {
	if !validPaletteIDPattern.MatchString(spec.ID) {
		return "", domain.InvalidInputError(fmt.Sprintf("invalid typography id %q", spec.ID), nil)
	}
	if spec.SchemaVersion == 0 {
		spec.SchemaVersion = 1
	}
	if strings.TrimSpace(spec.Name) == "" {
		spec.Name = spec.ID
	}
	if spec.BaseSizePx <= 0 {
		spec.BaseSizePx = 16
	}
	if spec.LineHeight <= 0 {
		spec.LineHeight = 1.4
	}
	if spec.TargetCharsets == nil {
		spec.TargetCharsets = []string{}
	}
	if spec.Locales == nil {
		spec.Locales = []typography.LocaleStrings{}
	}
	for i := range spec.Locales {
		if spec.Locales[i].Strings == nil {
			spec.Locales[i].Strings = map[string]string{}
		}
	}
	validator, err := NewValidator()
	if err != nil {
		return "", err
	}
	if err := validator.ValidateTypography(spec); err != nil {
		return "", err
	}
	dir, err := resolveTypographyDir(root)
	if err != nil {
		return "", err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(dir, spec.ID+".json"))
	if err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal typography %q: %w", spec.ID, err)
	}
	if err := AtomicWriteFile(filePath, append(raw, '\n'), 0o600); err != nil {
		return "", fmt.Errorf("write typography %q: %w", spec.ID, err)
	}
	return filePath, nil
}

// DeleteTypography removes a managed typography JSON spec by ID.
func DeleteTypography(root, id string) error {
	if !validPaletteIDPattern.MatchString(id) {
		return domain.InvalidInputError(fmt.Sprintf("invalid typography id %q", id), nil)
	}
	dir, err := resolveTypographyDir(root)
	if err != nil {
		return err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(dir, id+".json"))
	if err != nil {
		return err
	}
	if err := os.Remove(filePath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return domain.NotFoundError("typography spec not found: "+id, nil)
		}
		return err
	}
	return nil
}

// ResolveTypographyDir returns the jailed absolute directory storing typography specs.
func ResolveTypographyDir(root string) (string, error) {
	return resolveTypographyDir(root)
}

func resolveTypographyDir(root string) (string, error) {
	rel := DefaultTypographyDir
	cfg, err := LoadConfig(root)
	if err == nil {
		if strings.TrimSpace(cfg.Paths.Typography) != "" {
			rel = cfg.Paths.Typography
		}
	} else if !errors.Is(err, domain.ErrNotFound) {
		return "", err
	}
	return ResolveSafePath(root, rel)
}

func readTypographyFile(filePath string, validator *Validator) (typography.TypographySpec, error) {
	// #nosec G304 -- filePath is strictly jailed via ResolveSafePath.
	raw, err := os.ReadFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return typography.TypographySpec{}, domain.NotFoundError("typography file not found", map[string]string{"path": filePath})
		}
		return typography.TypographySpec{}, fmt.Errorf("read typography: %w", err)
	}
	if err := validator.ValidateTypography(raw); err != nil {
		return typography.TypographySpec{}, err
	}
	var spec typography.TypographySpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return typography.TypographySpec{}, domain.InvalidInputError(fmt.Sprintf("unmarshal typography: %v", err), nil)
	}
	if !validPaletteIDPattern.MatchString(spec.ID) {
		return typography.TypographySpec{}, domain.SchemaValidationError("typography spec missing valid id", nil)
	}
	return spec, nil
}
