// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
)

const (
	// DefaultSpritesDir is the default workspace-relative directory for aligned sprite sheets.
	DefaultSpritesDir = ".gforge/sprites"
	// MaxSpritePNGBytes caps loaded/saved workspace sprite PNGs at 16 MiB.
	MaxSpritePNGBytes = 16 << 20
)

// SpriteFileInfo summarizes one sprite or sprite sheet discovered inside a workspace.
type SpriteFileInfo struct {
	ID          string
	FilePath    string
	MetaPath    string
	HasMetaFile bool
	Meta        sprite.SheetMeta
}

// ListSprites scans the workspace sprites directory for *.sheet.json + companion *.png pairs
// as well as standalone *.png files (synthesizing a 1x1 SheetMeta from PNG dimensions).
func ListSprites(root string) ([]SpriteFileInfo, error) {
	items, _, err := ListSpritesWithWarnings(root)
	return items, err
}

// ListSpritesWithWarnings scans the workspace sprites directory and returns parse/validation warnings for skipped files.
func ListSpritesWithWarnings(root string) ([]SpriteFileInfo, []string, error) {
	dir, err := resolveSpritesDir(root)
	if err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []SpriteFileInfo{}, nil, nil
		}
		return nil, nil, fmt.Errorf("read sprites dir: %w", err)
	}

	validator, err := NewValidator()
	if err != nil {
		return nil, nil, err
	}

	pngFiles, metaFiles := collectSpriteDirEntries(entries)
	out := make([]SpriteFileInfo, 0, len(pngFiles))
	var warnings []string
	for id, pngName := range pngFiles {
		info, buildErr := buildSpriteFileInfo(root, dir, id, pngName, metaFiles[id], validator)
		if buildErr != nil {
			warnings = append(warnings, fmt.Sprintf("sprite %s: %v", pngName, buildErr))
			continue
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	sort.Strings(warnings)
	return out, warnings, nil
}

func collectSpriteDirEntries(entries []os.DirEntry) (map[string]string, map[string]string) {
	pngFiles := make(map[string]string)
	metaFiles := make(map[string]string)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, ".sheet.json") {
			id := strings.TrimSuffix(name, ".sheet.json")
			if validPaletteIDPattern.MatchString(id) {
				metaFiles[id] = name
			}
			continue
		}
		if strings.HasSuffix(strings.ToLower(name), ".png") {
			id := name[:len(name)-4]
			if validPaletteIDPattern.MatchString(id) {
				pngFiles[id] = name
			}
		}
	}
	return pngFiles, metaFiles
}

func buildSpriteFileInfo(root, dir, id, pngName, metaName string, validator *Validator) (SpriteFileInfo, error) {
	pngPath, err := ResolveSafePath(root, filepath.Join(dir, pngName))
	if err != nil {
		return SpriteFileInfo{}, err
	}
	info := SpriteFileInfo{ID: id, FilePath: pngPath}
	if metaName != "" {
		metaPath, err := ResolveSafePath(root, filepath.Join(dir, metaName))
		if err != nil {
			return SpriteFileInfo{}, err
		}
		meta, err := readAndValidateSpriteMeta(metaPath, validator)
		if err != nil {
			return SpriteFileInfo{}, err
		}
		info.MetaPath = metaPath
		info.HasMetaFile = true
		info.Meta = meta
		return info, nil
	}
	meta, err := synthesizeMetaFromPNGFile(pngPath)
	if err != nil {
		return SpriteFileInfo{}, err
	}
	info.Meta = meta
	return info, nil
}

// LoadSprite reads a sprite PNG (<= 16 MiB) and its companion *.sheet.json metadata,
// or synthesizes a 1x1 SheetMeta when no sidecar file exists.
func LoadSprite(root, id string) ([]byte, sprite.SheetMeta, string, error) {
	if !validPaletteIDPattern.MatchString(id) {
		return nil, sprite.SheetMeta{}, "", domain.InvalidInputError(fmt.Sprintf("invalid sprite id %q", id), nil)
	}
	dir, err := resolveSpritesDir(root)
	if err != nil {
		return nil, sprite.SheetMeta{}, "", err
	}
	pngPath, err := ResolveSafePath(root, filepath.Join(dir, id+".png"))
	if err != nil {
		return nil, sprite.SheetMeta{}, "", err
	}
	pngBytes, err := readBoundedPNG(pngPath)
	if err != nil {
		return nil, sprite.SheetMeta{}, "", err
	}

	metaPath, err := ResolveSafePath(root, filepath.Join(dir, id+".sheet.json"))
	if err != nil {
		return nil, sprite.SheetMeta{}, "", err
	}
	validator, err := NewValidator()
	if err != nil {
		return nil, sprite.SheetMeta{}, "", err
	}
	meta, err := readAndValidateSpriteMeta(metaPath, validator)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			synth, synthErr := synthesizeMetaFromPNGBytes(pngBytes)
			if synthErr != nil {
				return nil, sprite.SheetMeta{}, "", synthErr
			}
			return pngBytes, synth, pngPath, nil
		}
		return nil, sprite.SheetMeta{}, "", err
	}
	return pngBytes, meta, pngPath, nil
}

// SaveSprite atomically writes <spritesDir>/<id>.png and schema-validated <spritesDir>/<id>.sheet.json.
func SaveSprite(root, id string, pngBytes []byte, meta sprite.SheetMeta) (string, string, error) {
	if !validPaletteIDPattern.MatchString(id) {
		return "", "", domain.InvalidInputError(fmt.Sprintf("invalid sprite id %q", id), nil)
	}
	if len(pngBytes) == 0 {
		return "", "", domain.InvalidInputError("sprite PNG payload is empty", nil)
	}
	if len(pngBytes) > MaxSpritePNGBytes {
		return "", "", domain.InvalidInputError(fmt.Sprintf("sprite PNG exceeds %d byte limit", MaxSpritePNGBytes), nil)
	}
	if _, err := png.DecodeConfig(bytes.NewReader(pngBytes)); err != nil {
		return "", "", domain.InvalidInputError(fmt.Sprintf("invalid sprite PNG payload: %v", err), nil)
	}
	validator, err := NewValidator()
	if err != nil {
		return "", "", err
	}
	if err := validator.ValidateSpriteSheet(meta); err != nil {
		return "", "", err
	}

	dir, err := resolveSpritesDir(root)
	if err != nil {
		return "", "", err
	}
	pngPath, err := ResolveSafePath(root, filepath.Join(dir, id+".png"))
	if err != nil {
		return "", "", err
	}
	metaPath, err := ResolveSafePath(root, filepath.Join(dir, id+".sheet.json"))
	if err != nil {
		return "", "", err
	}

	metaRaw, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return "", "", fmt.Errorf("marshal sprite meta %q: %w", id, err)
	}
	metaRaw = append(metaRaw, '\n')

	if err := AtomicWriteFile(pngPath, pngBytes, 0o600); err != nil {
		return "", "", fmt.Errorf("write sprite png %q: %w", id, err)
	}
	if err := AtomicWriteFile(metaPath, metaRaw, 0o600); err != nil {
		return "", "", fmt.Errorf("write sprite meta %q: %w", id, err)
	}
	return pngPath, metaPath, nil
}

func resolveSpritesDir(root string) (string, error) {
	rel := DefaultSpritesDir
	cfg, err := LoadConfig(root)
	if err == nil {
		if strings.TrimSpace(cfg.Paths.Sprites) != "" {
			rel = cfg.Paths.Sprites
		}
	} else if !errors.Is(err, domain.ErrNotFound) {
		return "", err
	}
	return ResolveSafePath(root, rel)
}

func readBoundedPNG(pngPath string) ([]byte, error) {
	info, err := os.Stat(pngPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, domain.NotFoundError("sprite png not found", map[string]string{"path": pngPath})
		}
		return nil, fmt.Errorf("stat sprite png: %w", err)
	}
	if info.Size() > MaxSpritePNGBytes {
		return nil, domain.InvalidInputError(fmt.Sprintf("sprite png exceeds %d byte limit", MaxSpritePNGBytes), map[string]string{"path": pngPath})
	}
	// #nosec G304 -- pngPath is strictly jailed via ResolveSafePath.
	raw, err := os.ReadFile(pngPath)
	if err != nil {
		return nil, fmt.Errorf("read sprite png: %w", err)
	}
	return raw, nil
}

func readAndValidateSpriteMeta(metaPath string, validator *Validator) (sprite.SheetMeta, error) {
	// #nosec G304 -- metaPath is strictly jailed via ResolveSafePath.
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return sprite.SheetMeta{}, domain.NotFoundError("sprite sheet metadata not found", map[string]string{"path": metaPath})
		}
		return sprite.SheetMeta{}, fmt.Errorf("read sprite meta: %w", err)
	}
	if err := validator.ValidateSpriteSheet(raw); err != nil {
		return sprite.SheetMeta{}, err
	}
	var meta sprite.SheetMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return sprite.SheetMeta{}, domain.InvalidInputError(fmt.Sprintf("unmarshal sprite meta: %v", err), nil)
	}
	return meta, nil
}

func synthesizeMetaFromPNGFile(pngPath string) (sprite.SheetMeta, error) {
	raw, err := readBoundedPNG(pngPath)
	if err != nil {
		return sprite.SheetMeta{}, err
	}
	return synthesizeMetaFromPNGBytes(raw)
}

func synthesizeMetaFromPNGBytes(raw []byte) (sprite.SheetMeta, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return sprite.SheetMeta{}, domain.InvalidInputError(fmt.Sprintf("decode sprite png dimensions: %v", err), nil)
	}
	if cfg.Width < 1 || cfg.Height < 1 {
		return sprite.SheetMeta{}, domain.InvalidInputError("sprite png has invalid zero dimensions", nil)
	}
	return sprite.SheetMeta{
		Cols:           1,
		Rows:           1,
		CellWidth:      cfg.Width,
		CellHeight:     cfg.Height,
		BottomPadRatio: 0,
		AnchorXRatio:   0.5,
		AnchorMode:     sprite.AnchorModeCenter,
	}, nil
}
