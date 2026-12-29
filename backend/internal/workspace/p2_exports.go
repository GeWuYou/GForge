// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain/audio"
	"github.com/GeWuYou/GForge/internal/domain/portrait"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
	"github.com/GeWuYou/GForge/internal/domain/tileset"
	"github.com/GeWuYou/GForge/internal/domain/typography"
)

type genericExportItem struct {
	Target  string
	Scope   string
	RelPath string
	Data    []byte
	SHA256  string
}

func writeGenericExports(root, outDir, defaultSubdir, sectionPrefix, scopeHeader, itemID string, items []genericExportItem) ([]WrittenArtifact, string, error) {
	targetDir := strings.TrimSpace(outDir)
	if targetDir == "" {
		if cfg, err := LoadConfig(root); err == nil && strings.TrimSpace(cfg.Paths.Exports) != "" {
			targetDir = filepath.Join(cfg.Paths.Exports, defaultSubdir)
		} else {
			targetDir = filepath.Join("exports", "gforge", defaultSubdir)
		}
	}
	absOutDir, err := ResolveSafePath(root, targetDir)
	if err != nil {
		return nil, "", err
	}

	wfs := NewLocalFS(root)
	written := make([]WrittenArtifact, 0, len(items))
	entries := make([]ProvenanceEntry, 0, len(items))
	for _, it := range items {
		destPath, err := ResolveSafePath(absOutDir, filepath.FromSlash(it.RelPath))
		if err != nil {
			return nil, "", err
		}
		if err := AtomicWriteFile(destPath, it.Data, 0o600); err != nil {
			return nil, "", fmt.Errorf("write export %q: %w", it.RelPath, err)
		}
		relPath, rErr := wfs.Rel(destPath)
		if rErr != nil || relPath == "" {
			relPath = filepath.ToSlash(it.RelPath)
		} else {
			relPath = filepath.ToSlash(relPath)
		}
		written = append(written, WrittenArtifact{
			Target: it.Target,
			Path:   relPath,
			SHA256: it.SHA256,
			Bytes:  len(it.Data),
		})
		entries = append(entries, ProvenanceEntry{
			Target:  it.Target,
			Scope:   it.Scope,
			RelPath: relPath,
			SHA256:  it.SHA256,
			Bytes:   len(it.Data),
		})
	}
	section := sectionPrefix
	if strings.TrimSpace(itemID) != "" {
		section = sectionPrefix + ":" + strings.TrimSpace(itemID)
	}
	provPath, err := UpdateProvenanceEntries(root, section, scopeHeader, entries)
	if err != nil {
		return nil, "", err
	}
	return written, provPath, nil
}

// WriteSpriteExports persists compiled sprite engine artifacts and updates SOURCE.md provenance.
func WriteSpriteExports(root, outDir, spriteID string, artifacts []sprite.ExportArtifact) ([]WrittenArtifact, string, error) {
	items := make([]genericExportItem, 0, len(artifacts))
	for _, a := range artifacts {
		items = append(items, genericExportItem{Target: a.Target, Scope: spriteID, RelPath: a.RelPath, Data: a.Data, SHA256: a.SHA256})
	}
	return writeGenericExports(root, outDir, "sprites", "sprite-exports", "Sprite", spriteID, items)
}

// WritePortraitExports persists compiled portrait rig engine artifacts and updates SOURCE.md provenance.
func WritePortraitExports(root, outDir, rigID string, artifacts []portrait.ExportArtifact) ([]WrittenArtifact, string, error) {
	items := make([]genericExportItem, 0, len(artifacts))
	for _, a := range artifacts {
		items = append(items, genericExportItem{Target: a.Target, Scope: rigID, RelPath: a.RelPath, Data: a.Data, SHA256: a.SHA256})
	}
	return writeGenericExports(root, outDir, "portraits", "portrait-exports", "Portrait", rigID, items)
}

// WriteTilesetExports persists compiled tileset artifacts and updates SOURCE.md provenance.
func WriteTilesetExports(root, outDir, tilesetID string, artifacts []tileset.ExportArtifact) ([]WrittenArtifact, string, error) {
	items := make([]genericExportItem, 0, len(artifacts))
	for _, a := range artifacts {
		items = append(items, genericExportItem{Target: a.Target, Scope: tilesetID, RelPath: a.RelPath, Data: a.Data, SHA256: a.SHA256})
	}
	return writeGenericExports(root, outDir, "tilesets", "tileset-exports", "Tileset", tilesetID, items)
}

// WriteTypographyExports persists compiled typography/font artifacts and updates SOURCE.md provenance.
func WriteTypographyExports(root, outDir, typoID string, artifacts []typography.ExportArtifact) ([]WrittenArtifact, string, error) {
	items := make([]genericExportItem, 0, len(artifacts))
	for _, a := range artifacts {
		items = append(items, genericExportItem{Target: a.Target, Scope: typoID, RelPath: a.RelPath, Data: a.Data, SHA256: a.SHA256})
	}
	return writeGenericExports(root, outDir, "typography", "typography-exports", "Typography", typoID, items)
}

// WriteAudioEngineExports persists additional engine cue/loudness artifacts alongside audio exports.
func WriteAudioEngineExports(root, outDir, packID string, artifacts []audio.EngineExportArtifact) ([]WrittenArtifact, string, error) {
	items := make([]genericExportItem, 0, len(artifacts))
	for _, a := range artifacts {
		items = append(items, genericExportItem{Target: a.Target, Scope: packID, RelPath: a.RelPath, Data: a.Data, SHA256: a.SHA256})
	}
	return writeGenericExports(root, outDir, filepath.Join("audio", packID), "audio-engine-exports", "Audio", packID, items)
}

// TextureExportArtifact describes one compiled GPU texture file (PNG, WebP, or KTX2).
type TextureExportArtifact struct {
	Target  string
	RelPath string
	Data    []byte
	SHA256  string
}

// WriteTextureExports persists compiled GPU texture artifacts and updates SOURCE.md provenance.
func WriteTextureExports(root, outDir, assetID string, artifacts []TextureExportArtifact) ([]WrittenArtifact, string, error) {
	items := make([]genericExportItem, 0, len(artifacts))
	for _, a := range artifacts {
		items = append(items, genericExportItem{Target: a.Target, Scope: assetID, RelPath: a.RelPath, Data: a.Data, SHA256: a.SHA256})
	}
	return writeGenericExports(root, outDir, "textures", "texture-exports", "Texture", assetID, items)
}
