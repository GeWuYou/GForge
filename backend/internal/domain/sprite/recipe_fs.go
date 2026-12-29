// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

func findRecipeJailRoot(startDir string) string {
	dir := filepath.Clean(startDir)
	for {
		if _, err := os.Stat(filepath.Join(dir, "gforge.toml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return filepath.Clean(startDir)
		}
		dir = parent
	}
}

func resolveJailedRecipePath(jailRoot, candidate string) (string, error) {
	absRoot, err := filepath.Abs(jailRoot)
	if err != nil {
		return "", domain.PathEscapeError(candidate)
	}
	absCand, err := filepath.Abs(candidate)
	if err != nil {
		return "", domain.PathEscapeError(candidate)
	}
	realRoot := absRoot
	if evalRoot, rErr := filepath.EvalSymlinks(absRoot); rErr == nil {
		realRoot = evalRoot
	}
	if realCand, cErr := filepath.EvalSymlinks(absCand); cErr == nil {
		if !pathWithinRoot(realRoot, realCand) {
			return "", domain.PathEscapeError(candidate)
		}
		return realCand, nil
	} else if !errors.Is(cErr, os.ErrNotExist) {
		return "", domain.PathEscapeError(candidate)
	}
	probe := filepath.Dir(absCand)
	for {
		if realAnc, aErr := filepath.EvalSymlinks(probe); aErr == nil {
			if !pathWithinRoot(realRoot, realAnc) {
				return "", domain.PathEscapeError(candidate)
			}
			relTail, relErr := filepath.Rel(probe, absCand)
			if relErr != nil || relTail == ".." || strings.HasPrefix(relTail, ".."+string(os.PathSeparator)) || filepath.IsAbs(relTail) {
				return "", domain.PathEscapeError(candidate)
			}
			resolved := filepath.Join(realAnc, relTail)
			if !pathWithinRoot(realRoot, resolved) {
				return "", domain.PathEscapeError(candidate)
			}
			return resolved, nil
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			break
		}
		probe = parent
	}
	if !pathWithinRoot(absRoot, absCand) && !pathWithinRoot(realRoot, absCand) {
		return "", domain.PathEscapeError(candidate)
	}
	return absCand, nil
}

func pathWithinRoot(root, candidate string) bool {
	rel, err := filepath.Rel(root, candidate)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) && !filepath.IsAbs(rel)
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("mkdir %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".gforge-recipe-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp for %s: %w", path, err)
	}
	tmpPath := tmp.Name()
	success := false
	defer func() {
		if !success {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp %s: %w", path, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp %s: %w", path, err)
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		return fmt.Errorf("chmod temp %s: %w", path, err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("rename %s: %w", path, err)
	}
	success = true
	return nil
}

func withSheetSuffix(p string) string {
	ext := filepath.Ext(p)
	return strings.TrimSuffix(p, ext) + ".sheet.json"
}

func readFileClean(path string) ([]byte, error) {
	return os.ReadFile(filepath.Clean(path)) //nolint:gosec // Recipe runner reads jailed workspace asset paths.
}

func readPNGFile(path string) (*image.NRGBA, error) {
	raw, err := readFileClean(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return DecodePNG(raw)
}

func writeFileSafe(path string, data []byte) error {
	return writeFileAtomic(path, data)
}

func writePNGFile(path string, img image.Image) error {
	data, err := EncodePNG(img)
	if err != nil {
		return err
	}
	return writeFileSafe(path, data)
}

func readMetaFile(path string) (SheetMeta, error) {
	raw, err := readFileClean(path)
	if err != nil {
		return SheetMeta{}, fmt.Errorf("read meta %s: %w", path, err)
	}
	var meta SheetMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return SheetMeta{}, fmt.Errorf("parse meta %s: %w", path, err)
	}
	return meta, nil
}

func writeMetaFile(path string, meta SheetMeta) error {
	raw, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal meta: %w", err)
	}
	return writeFileSafe(path, append(raw, '\n'))
}

func derefFloat(p *float64, fallback float64) float64 {
	if p != nil {
		return *p
	}
	return fallback
}

func derefInt(p *int, fallback int) int {
	if p != nil {
		return *p
	}
	return fallback
}

func defaultStr(s, fallback string) string {
	if s != "" {
		return s
	}
	return fallback
}
