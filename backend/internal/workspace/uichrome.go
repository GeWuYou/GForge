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
	"github.com/GeWuYou/GForge/internal/domain/uichrome"
)

// DefaultUIChromeDir is the default workspace-relative directory for UI chrome specs.
const DefaultUIChromeDir = ".gforge/ui-chrome"

// UIChromeFileInfo summarizes a valid UI chrome 9-slice JSON file discovered inside a workspace.
type UIChromeFileInfo struct {
	ID         string
	Name       string
	PlateCount int
	PaletteRef *uichrome.PaletteRef
	FilePath   string
	Spec       uichrome.ChromeSpec
}

// ListUIChromes scans the workspace UI chrome directory for valid ui-chrome.v1 JSON files.
func ListUIChromes(root string) ([]UIChromeFileInfo, error) {
	items, _, err := ListUIChromesWithWarnings(root)
	return items, err
}

// ListUIChromesWithWarnings scans the UI chrome directory and returns warnings for skipped/invalid files.
func ListUIChromesWithWarnings(root string) ([]UIChromeFileInfo, []string, error) {
	dir, err := resolveUIChromeDir(root)
	if err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []UIChromeFileInfo{}, nil, nil
		}
		return nil, nil, fmt.Errorf("read ui-chrome dir: %w", err)
	}

	validator, err := NewValidator()
	if err != nil {
		return nil, nil, err
	}
	out := make([]UIChromeFileInfo, 0, len(entries))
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
			warnings = append(warnings, fmt.Sprintf("ui-chrome %s: %v", name, err))
			continue
		}
		spec, err := readAndValidateUIChrome(fullPath, validator)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("ui-chrome %s: %v", name, err))
			continue
		}
		out = append(out, UIChromeFileInfo{
			ID:         spec.ID,
			Name:       spec.Name,
			PlateCount: len(spec.Plates),
			PaletteRef: spec.PaletteRef,
			FilePath:   fullPath,
			Spec:       spec,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out, warnings, nil
}

// LoadUIChrome reads and schema-validates a single UI chrome spec by ID.
func LoadUIChrome(root, id string) (uichrome.ChromeSpec, string, error) {
	if !validPaletteIDPattern.MatchString(id) {
		return uichrome.ChromeSpec{}, "", domain.InvalidInputError(fmt.Sprintf("invalid ui-chrome id %q", id), nil)
	}
	dir, err := resolveUIChromeDir(root)
	if err != nil {
		return uichrome.ChromeSpec{}, "", err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(dir, id+".json"))
	if err != nil {
		return uichrome.ChromeSpec{}, "", err
	}
	validator, err := NewValidator()
	if err != nil {
		return uichrome.ChromeSpec{}, "", err
	}
	spec, err := readAndValidateUIChrome(filePath, validator)
	if err != nil {
		return uichrome.ChromeSpec{}, "", err
	}
	return spec, filePath, nil
}

// SaveUIChrome validates and atomically writes a UI chrome spec to <uiChrome>/<spec.ID>.json.
func SaveUIChrome(root string, spec uichrome.ChromeSpec) (string, error) {
	if spec.SchemaVersion == 0 {
		spec.SchemaVersion = 1
	}
	validator, err := NewValidator()
	if err != nil {
		return "", err
	}
	if err := validator.ValidateUIChrome(spec); err != nil {
		return "", err
	}
	dir, err := resolveUIChromeDir(root)
	if err != nil {
		return "", err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(dir, spec.ID+".json"))
	if err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal ui-chrome %q: %w", spec.ID, err)
	}
	raw = append(raw, '\n')
	if err := AtomicWriteFile(filePath, raw, 0o600); err != nil {
		return "", fmt.Errorf("write ui-chrome %q: %w", spec.ID, err)
	}
	return filePath, nil
}

// WriteUIChromeExports atomically persists compiled UI chrome export artifacts inside root/outDir
// and updates <root>/SOURCE.md with deterministic SHA-256 provenance entries.
func WriteUIChromeExports(root, outDir string, artifacts []uichrome.ExportArtifact) ([]WrittenArtifact, string, error) {
	targetDir := strings.TrimSpace(outDir)
	if targetDir == "" {
		if cfg, err := LoadConfig(root); err == nil && strings.TrimSpace(cfg.Paths.Exports) != "" {
			targetDir = filepath.Join(cfg.Paths.Exports, "ui-chrome")
		} else {
			targetDir = filepath.Join("exports", "gforge", "ui-chrome")
		}
	}
	absOutDir, err := ResolveSafePath(root, targetDir)
	if err != nil {
		return nil, "", err
	}

	written := make([]WrittenArtifact, 0, len(artifacts))
	entries := make([]ProvenanceEntry, 0, len(artifacts))
	for _, art := range artifacts {
		destPath, err := ResolveSafePath(root, filepath.Join(absOutDir, filepath.FromSlash(art.RelPath)))
		if err != nil {
			return nil, "", err
		}
		if err := AtomicWriteFile(destPath, art.Data, 0o600); err != nil {
			return nil, "", fmt.Errorf("write ui-chrome export %q: %w", art.RelPath, err)
		}
		written = append(written, WrittenArtifact{
			Target:  art.Target,
			PlateID: art.PlateID,
			State:   art.State,
			Path:    destPath,
			SHA256:  art.SHA256,
			Bytes:   len(art.Data),
		})
		scope := art.PlateID
		if art.State != "" && art.State != "all" {
			scope = art.PlateID + "/" + art.State
		}
		entries = append(entries, ProvenanceEntry{
			Target:  art.Target,
			Scope:   scope,
			RelPath: art.RelPath,
			SHA256:  art.SHA256,
			Bytes:   len(art.Data),
		})
	}
	section := "uichrome-exports"
	if len(artifacts) > 0 {
		if packID, _, ok := strings.Cut(filepath.ToSlash(artifacts[0].RelPath), "/"); ok && strings.TrimSpace(packID) != "" {
			section = "uichrome-exports:" + strings.TrimSpace(packID)
		}
	}
	provPath, err := UpdateProvenanceEntries(root, section, "Plate", entries)
	if err != nil {
		return nil, "", err
	}
	return written, provPath, nil
}

func resolveUIChromeDir(root string) (string, error) {
	rel := DefaultUIChromeDir
	cfg, err := LoadConfig(root)
	if err == nil {
		if strings.TrimSpace(cfg.Paths.UIChrome) != "" {
			rel = cfg.Paths.UIChrome
		}
	} else if !errors.Is(err, domain.ErrNotFound) {
		return "", err
	}
	return ResolveSafePath(root, rel)
}

func readAndValidateUIChrome(filePath string, validator *Validator) (uichrome.ChromeSpec, error) {
	// #nosec G304 -- filePath is strictly jailed via ResolveSafePath.
	raw, err := os.ReadFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return uichrome.ChromeSpec{}, domain.NotFoundError("ui-chrome file not found", map[string]string{"path": filePath})
		}
		return uichrome.ChromeSpec{}, fmt.Errorf("read ui-chrome: %w", err)
	}
	if err := validator.ValidateUIChrome(raw); err != nil {
		return uichrome.ChromeSpec{}, err
	}
	var spec uichrome.ChromeSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return uichrome.ChromeSpec{}, domain.InvalidInputError(fmt.Sprintf("unmarshal ui-chrome: %v", err), nil)
	}
	return spec, nil
}
