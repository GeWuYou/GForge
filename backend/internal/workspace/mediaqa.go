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
	"github.com/GeWuYou/GForge/internal/domain/mediaqa"
)

const (
	// DefaultVfxDir is the default workspace-relative directory for VFX craft preview manifests.
	DefaultVfxDir = ".gforge/vfx"
	// DefaultTrailersDir is the default workspace-relative directory for trailer deliverable manifests.
	DefaultTrailersDir = ".gforge/trailers"
)

// VfxManifestFileInfo summarizes a valid VFX preview manifest discovered inside a workspace.
type VfxManifestFileInfo struct {
	ID            string
	Name          string
	SpecimenCount int
	FilePath      string
	Manifest      mediaqa.VfxPreviewManifest
}

// TrailerManifestFileInfo summarizes a valid trailer deliverable manifest discovered inside a workspace.
type TrailerManifestFileInfo struct {
	ID               string
	Name             string
	DeliverableCount int
	FilePath         string
	Manifest         mediaqa.TrailerManifest
}

// ResolveVfxDir returns the jailed absolute directory storing VFX preview manifests.
func ResolveVfxDir(root string) (string, error) {
	rel := DefaultVfxDir
	cfg, err := LoadConfig(root)
	if err == nil {
		if strings.TrimSpace(cfg.Paths.Vfx) != "" {
			rel = cfg.Paths.Vfx
		}
	} else if !errors.Is(err, domain.ErrNotFound) {
		return "", err
	}
	return ResolveSafePath(root, rel)
}

// ResolveTrailersDir returns the jailed absolute directory storing trailer deliverable manifests.
func ResolveTrailersDir(root string) (string, error) {
	rel := DefaultTrailersDir
	cfg, err := LoadConfig(root)
	if err == nil {
		if strings.TrimSpace(cfg.Paths.Trailers) != "" {
			rel = cfg.Paths.Trailers
		}
	} else if !errors.Is(err, domain.ErrNotFound) {
		return "", err
	}
	return ResolveSafePath(root, rel)
}

// ListVfxManifests scans the workspace VFX directory for valid vfx-preview.v1 JSON files.
func ListVfxManifests(root string) ([]VfxManifestFileInfo, error) {
	items, _, err := ListVfxManifestsWithWarnings(root)
	return items, err
}

// ListVfxManifestsWithWarnings scans the VFX directory and returns warnings for skipped/invalid manifests.
func ListVfxManifestsWithWarnings(root string) ([]VfxManifestFileInfo, []string, error) {
	dir, err := ResolveVfxDir(root)
	if err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []VfxManifestFileInfo{}, nil, nil
		}
		return nil, nil, fmt.Errorf("read vfx dir: %w", err)
	}

	validator, err := NewValidator()
	if err != nil {
		return nil, nil, err
	}
	out := make([]VfxManifestFileInfo, 0, len(entries))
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
			warnings = append(warnings, fmt.Sprintf("vfx %s: %v", name, err))
			continue
		}
		manifest, err := readAndValidateVfxManifest(fullPath, validator)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("vfx %s: %v", name, err))
			continue
		}
		out = append(out, VfxManifestFileInfo{
			ID:            manifest.ID,
			Name:          manifest.Name,
			SpecimenCount: len(manifest.Specimens),
			FilePath:      fullPath,
			Manifest:      manifest,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out, warnings, nil
}

// LoadVfxManifest reads a VFX preview manifest and loads any companion specimen PNGs on disk.
func LoadVfxManifest(root, id string) (mediaqa.VfxPreviewManifest, map[string][]byte, string, error) {
	if !validPaletteIDPattern.MatchString(id) {
		return mediaqa.VfxPreviewManifest{}, nil, "", domain.InvalidInputError(fmt.Sprintf("invalid vfx manifest id %q", id), nil)
	}
	dir, err := ResolveVfxDir(root)
	if err != nil {
		return mediaqa.VfxPreviewManifest{}, nil, "", err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(dir, id+".json"))
	if err != nil {
		return mediaqa.VfxPreviewManifest{}, nil, "", err
	}
	validator, err := NewValidator()
	if err != nil {
		return mediaqa.VfxPreviewManifest{}, nil, "", err
	}
	manifest, err := readAndValidateVfxManifest(filePath, validator)
	if err != nil {
		return mediaqa.VfxPreviewManifest{}, nil, "", err
	}
	images := make(map[string][]byte, len(manifest.Specimens))
	for _, spec := range manifest.Specimens {
		if pngBytes, ok := readVfxSpecimenBytes(root, dir, manifest.ID, spec.Path); ok {
			images[spec.Key] = pngBytes
		}
	}
	return manifest, images, filePath, nil
}

// SaveVfxManifest validates and atomically writes a VFX preview manifest and companion specimen PNGs.
func SaveVfxManifest(root string, manifest mediaqa.VfxPreviewManifest, images map[string][]byte) (string, error) {
	if manifest.SchemaVersion == 0 {
		manifest.SchemaVersion = 1
	}
	validator, err := NewValidator()
	if err != nil {
		return "", err
	}
	if err := validator.ValidateVfxManifest(manifest); err != nil {
		return "", err
	}
	dir, err := ResolveVfxDir(root)
	if err != nil {
		return "", err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(dir, manifest.ID+".json"))
	if err != nil {
		return "", err
	}

	for _, spec := range manifest.Specimens {
		rawPNG := lookupSpecimenMapBytes(images, spec)
		if len(rawPNG) == 0 {
			continue
		}
		if len(rawPNG) > MaxSpritePNGBytes {
			return "", domain.InvalidInputError(fmt.Sprintf("vfx specimen %q exceeds %d byte limit", spec.Key, MaxSpritePNGBytes), nil)
		}
		targetRel := filepath.Join(dir, manifest.ID, filepath.FromSlash(spec.Path))
		if strings.Contains(filepath.ToSlash(spec.Path), "/") {
			targetRel = filepath.Join(dir, filepath.FromSlash(spec.Path))
		}
		pngPath, pathErr := ResolveSafePath(root, targetRel)
		if pathErr != nil {
			return "", pathErr
		}
		if writeErr := AtomicWriteFile(pngPath, rawPNG, 0o600); writeErr != nil {
			return "", fmt.Errorf("write vfx specimen %q: %w", spec.Key, writeErr)
		}
	}

	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal vfx manifest %q: %w", manifest.ID, err)
	}
	raw = append(raw, '\n')
	if err := AtomicWriteFile(filePath, raw, 0o600); err != nil {
		return "", fmt.Errorf("write vfx manifest %q: %w", manifest.ID, err)
	}
	return filePath, nil
}

// ListTrailerManifests scans the workspace trailers directory for valid trailer-manifest.v1 JSON files.
func ListTrailerManifests(root string) ([]TrailerManifestFileInfo, error) {
	items, _, err := ListTrailerManifestsWithWarnings(root)
	return items, err
}

// ListTrailerManifestsWithWarnings scans the trailers directory and returns warnings for skipped/invalid manifests.
func ListTrailerManifestsWithWarnings(root string) ([]TrailerManifestFileInfo, []string, error) {
	dir, err := ResolveTrailersDir(root)
	if err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []TrailerManifestFileInfo{}, nil, nil
		}
		return nil, nil, fmt.Errorf("read trailers dir: %w", err)
	}

	validator, err := NewValidator()
	if err != nil {
		return nil, nil, err
	}
	out := make([]TrailerManifestFileInfo, 0, len(entries))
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
			warnings = append(warnings, fmt.Sprintf("trailer %s: %v", name, err))
			continue
		}
		manifest, err := readAndValidateTrailerManifest(fullPath, validator)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("trailer %s: %v", name, err))
			continue
		}
		out = append(out, TrailerManifestFileInfo{
			ID:               manifest.ID,
			Name:             manifest.Name,
			DeliverableCount: len(manifest.Deliverables),
			FilePath:         fullPath,
			Manifest:         manifest,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out, warnings, nil
}

// LoadTrailerManifest reads and schema-validates a single trailer deliverable manifest by ID.
func LoadTrailerManifest(root, id string) (mediaqa.TrailerManifest, string, error) {
	if !validPaletteIDPattern.MatchString(id) {
		return mediaqa.TrailerManifest{}, "", domain.InvalidInputError(fmt.Sprintf("invalid trailer manifest id %q", id), nil)
	}
	dir, err := ResolveTrailersDir(root)
	if err != nil {
		return mediaqa.TrailerManifest{}, "", err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(dir, id+".json"))
	if err != nil {
		return mediaqa.TrailerManifest{}, "", err
	}
	validator, err := NewValidator()
	if err != nil {
		return mediaqa.TrailerManifest{}, "", err
	}
	manifest, err := readAndValidateTrailerManifest(filePath, validator)
	if err != nil {
		return mediaqa.TrailerManifest{}, "", err
	}
	return manifest, filePath, nil
}

// SaveTrailerManifest validates and atomically writes a trailer deliverable manifest to <trailersDir>/<id>.json.
func SaveTrailerManifest(root string, manifest mediaqa.TrailerManifest) (string, error) {
	if manifest.SchemaVersion == 0 {
		manifest.SchemaVersion = 1
	}
	validator, err := NewValidator()
	if err != nil {
		return "", err
	}
	if err := validator.ValidateTrailerManifest(manifest); err != nil {
		return "", err
	}
	dir, err := ResolveTrailersDir(root)
	if err != nil {
		return "", err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(dir, manifest.ID+".json"))
	if err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal trailer manifest %q: %w", manifest.ID, err)
	}
	raw = append(raw, '\n')
	if err := AtomicWriteFile(filePath, raw, 0o600); err != nil {
		return "", fmt.Errorf("write trailer manifest %q: %w", manifest.ID, err)
	}
	return filePath, nil
}

func readAndValidateVfxManifest(filePath string, validator *Validator) (mediaqa.VfxPreviewManifest, error) {
	// #nosec G304 -- filePath is strictly jailed via ResolveSafePath.
	raw, err := os.ReadFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return mediaqa.VfxPreviewManifest{}, domain.NotFoundError("vfx manifest file not found", map[string]string{"path": filePath})
		}
		return mediaqa.VfxPreviewManifest{}, fmt.Errorf("read vfx manifest: %w", err)
	}
	if err := validator.ValidateVfxManifest(raw); err != nil {
		return mediaqa.VfxPreviewManifest{}, err
	}
	var manifest mediaqa.VfxPreviewManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return mediaqa.VfxPreviewManifest{}, domain.InvalidInputError(fmt.Sprintf("unmarshal vfx manifest: %v", err), nil)
	}
	return manifest, nil
}

func readAndValidateTrailerManifest(filePath string, validator *Validator) (mediaqa.TrailerManifest, error) {
	// #nosec G304 -- filePath is strictly jailed via ResolveSafePath.
	raw, err := os.ReadFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return mediaqa.TrailerManifest{}, domain.NotFoundError("trailer manifest file not found", map[string]string{"path": filePath})
		}
		return mediaqa.TrailerManifest{}, fmt.Errorf("read trailer manifest: %w", err)
	}
	if err := validator.ValidateTrailerManifest(raw); err != nil {
		return mediaqa.TrailerManifest{}, err
	}
	var manifest mediaqa.TrailerManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return mediaqa.TrailerManifest{}, domain.InvalidInputError(fmt.Sprintf("unmarshal trailer manifest: %v", err), nil)
	}
	return manifest, nil
}

func readVfxSpecimenBytes(root, vfxDir, manifestID, specPath string) ([]byte, bool) {
	relSlash := filepath.FromSlash(strings.TrimSpace(specPath))
	candidates := []string{
		filepath.Join(vfxDir, manifestID, relSlash),
		filepath.Join(vfxDir, relSlash),
		relSlash,
	}
	for _, cand := range candidates {
		safePath, err := ResolveSafePath(root, cand)
		if err != nil {
			continue
		}
		raw, err := readBoundedPNG(safePath)
		if err == nil && len(raw) > 0 {
			return raw, true
		}
	}
	return nil, false
}

func lookupSpecimenMapBytes(images map[string][]byte, spec mediaqa.VfxSpecimenSpec) []byte {
	if len(images) == 0 {
		return nil
	}
	if raw := images[spec.Key]; len(raw) > 0 {
		return raw
	}
	return images[spec.Path]
}
