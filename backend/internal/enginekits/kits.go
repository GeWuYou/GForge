// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package enginekits embeds companion Godot 4, Unity, and Unreal Engine importer kits
// and implements a strict loopback-only HTTP hot-reload bridge client.
package enginekits

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

//go:embed files
var embeddedFiles embed.FS

// Supported target game engine identifiers for companion importer kits.
const (
	EngineGodot  = "godot"
	EngineUnity  = "unity"
	EngineUnreal = "unreal"
)

// KitInfo describes one embedded companion engine importer kit.
type KitInfo struct {
	Engine            string   `json:"engine"`
	Name              string   `json:"name"`
	Description       string   `json:"description"`
	DefaultBridgePort int      `json:"defaultBridgePort,omitempty"`
	Files             []string `json:"files"`
}

// ExportedFile records one atomically written kit file relative to the output directory.
type ExportedFile struct {
	RelPath string `json:"relPath"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
}

// ExportResult summarizes files written by ExportKit.
type ExportResult struct {
	Engine string         `json:"engine"`
	OutDir string         `json:"outDir"`
	Files  []ExportedFile `json:"files"`
}

// ListKits returns metadata and embedded relative file lists for all supported companion engine kits.
func ListKits() []KitInfo {
	defs := []struct {
		engine string
		name   string
		desc   string
		port   int
	}{
		{
			engine: EngineGodot,
			name:   "Godot 4 GForge Bridge",
			desc:   "Godot 4 EditorPlugin loopback HTTP hot-reload bridge triggering EditorFileSystem.scan().",
			port:   18742,
		},
		{
			engine: EngineUnity,
			name:   "Unity GForge AssetPostprocessor & Bridge",
			desc:   "Unity AssetPostprocessor for *.sheet.json/*.ruletile.json/*.asset.json plus loopback AssetDatabase.Refresh() bridge.",
			port:   18743,
		},
		{
			engine: EngineUnreal,
			name:   "Unreal Editor Python Importer",
			desc:   "Unreal Editor Python script importing DT_*.json DataTables and texture assets via unreal.AssetImportTask.",
			port:   0,
		},
	}

	out := make([]KitInfo, 0, len(defs))
	for _, d := range defs {
		files, _ := listEmbeddedKitFiles(d.engine)
		out = append(out, KitInfo{
			Engine:            d.engine,
			Name:              d.name,
			Description:       d.desc,
			DefaultBridgePort: d.port,
			Files:             files,
		})
	}
	return out
}

// ExportKit writes the embedded companion importer kit for engine ("godot"|"unity"|"unreal")
// atomically into outDir, returning the sorted list of written relative paths and SHA-256 digests.
func ExportKit(engine, outDir string) (ExportResult, error) {
	normEngine, err := normalizeEngine(engine)
	if err != nil {
		return ExportResult{}, err
	}
	trimmedOut := strings.TrimSpace(outDir)
	if trimmedOut == "" {
		return ExportResult{}, domain.InvalidInputError("output directory is required for kit export", nil)
	}
	absOut, err := filepath.Abs(trimmedOut)
	if err != nil {
		return ExportResult{}, fmt.Errorf("resolve output directory: %w", err)
	}

	relFiles, err := listEmbeddedKitFiles(normEngine)
	if err != nil {
		return ExportResult{}, err
	}

	exported := make([]ExportedFile, 0, len(relFiles))
	for _, rel := range relFiles {
		embedPath := path.Join("files", normEngine, rel)
		data, err := embeddedFiles.ReadFile(embedPath)
		if err != nil {
			return ExportResult{}, fmt.Errorf("read embedded file %s: %w", embedPath, err)
		}
		destPath, err := resolveSafeKitDest(absOut, rel)
		if err != nil {
			return ExportResult{}, err
		}
		if err := writeKitFileAtomic(destPath, data); err != nil {
			return ExportResult{}, fmt.Errorf("write kit file %s: %w", rel, err)
		}
		sum := sha256.Sum256(data)
		exported = append(exported, ExportedFile{
			RelPath: rel,
			SHA256:  hex.EncodeToString(sum[:]),
			Size:    int64(len(data)),
		})
	}
	sort.Slice(exported, func(i, j int) bool { return exported[i].RelPath < exported[j].RelPath })

	return ExportResult{
		Engine: normEngine,
		OutDir: absOut,
		Files:  exported,
	}, nil
}

func normalizeEngine(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case EngineGodot:
		return EngineGodot, nil
	case EngineUnity:
		return EngineUnity, nil
	case EngineUnreal:
		return EngineUnreal, nil
	default:
		return "", domain.InvalidInputError(
			fmt.Sprintf("unsupported engine kit %q (expected: godot|unity|unreal)", raw), nil)
	}
}

func listEmbeddedKitFiles(engine string) ([]string, error) {
	root := path.Join("files", engine)
	var rels []string
	err := fs.WalkDir(embeddedFiles, root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		rel := strings.TrimPrefix(p, root+"/")
		rels = append(rels, rel)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk embedded kit %s: %w", engine, err)
	}
	sort.Strings(rels)
	return rels, nil
}

func resolveSafeKitDest(absOut, rel string) (string, error) {
	cleaned := path.Clean(rel)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", domain.PathEscapeError(rel)
	}
	dest := filepath.Join(absOut, filepath.FromSlash(cleaned))
	absDest, err := filepath.Abs(dest)
	if err != nil {
		return "", err
	}
	check, err := filepath.Rel(absOut, absDest)
	if err != nil || check == ".." || strings.HasPrefix(check, ".."+string(filepath.Separator)) || filepath.IsAbs(check) {
		return "", domain.PathEscapeError(rel)
	}
	return absDest, nil
}

func writeKitFileAtomic(destPath string, data []byte) error {
	dir := filepath.Dir(destPath)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".gforge-kit-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, destPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}
