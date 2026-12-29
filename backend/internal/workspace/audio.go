// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/audio"
)

// DefaultAudioDir is the default workspace-relative directory for audio recipe packs.
const DefaultAudioDir = ".gforge/audio"

// AudioPackFileInfo summarizes a valid audio recipe pack discovered inside a workspace.
type AudioPackFileInfo struct {
	ID         string
	Name       string
	CueCount   int
	SampleRate int
	FilePath   string
	Spec       audio.AudioRecipePack
}

// ResolveAudioDir returns the jailed absolute directory storing audio recipe packs.
func ResolveAudioDir(root string) (string, error) {
	rel := DefaultAudioDir
	cfg, err := LoadConfig(root)
	if err == nil {
		if strings.TrimSpace(cfg.Paths.Audio) != "" {
			rel = cfg.Paths.Audio
		}
	} else if !errors.Is(err, domain.ErrNotFound) {
		return "", err
	}
	return ResolveSafePath(root, rel)
}

// ListAudioPacks scans the workspace audio directory for valid audio-recipes.v1 JSON files.
func ListAudioPacks(root string) ([]AudioPackFileInfo, error) {
	items, _, err := ListAudioPacksWithWarnings(root)
	return items, err
}

// ListAudioPacksWithWarnings scans the audio directory and returns warnings for skipped/invalid files.
func ListAudioPacksWithWarnings(root string) ([]AudioPackFileInfo, []string, error) {
	dir, err := ResolveAudioDir(root)
	if err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []AudioPackFileInfo{}, nil, nil
		}
		return nil, nil, fmt.Errorf("read audio dir: %w", err)
	}

	validator, err := NewValidator()
	if err != nil {
		return nil, nil, err
	}
	out := make([]AudioPackFileInfo, 0, len(entries))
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
			warnings = append(warnings, fmt.Sprintf("audio %s: %v", name, err))
			continue
		}
		spec, err := readAndValidateAudioPack(fullPath, validator)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("audio %s: %v", name, err))
			continue
		}
		sr := spec.SampleRate
		if sr <= 0 {
			sr = audio.DefaultSampleRate
		}
		out = append(out, AudioPackFileInfo{
			ID:         spec.ID,
			Name:       spec.Name,
			CueCount:   len(spec.Cues),
			SampleRate: sr,
			FilePath:   fullPath,
			Spec:       spec,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out, warnings, nil
}

// LoadAudioPack reads and schema-validates a single audio recipe pack by ID.
func LoadAudioPack(root, id string) (audio.AudioRecipePack, string, error) {
	if !validPaletteIDPattern.MatchString(id) {
		return audio.AudioRecipePack{}, "", domain.InvalidInputError(fmt.Sprintf("invalid audio pack id %q", id), nil)
	}
	dir, err := ResolveAudioDir(root)
	if err != nil {
		return audio.AudioRecipePack{}, "", err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(dir, id+".json"))
	if err != nil {
		return audio.AudioRecipePack{}, "", err
	}
	validator, err := NewValidator()
	if err != nil {
		return audio.AudioRecipePack{}, "", err
	}
	spec, err := readAndValidateAudioPack(filePath, validator)
	if err != nil {
		return audio.AudioRecipePack{}, "", err
	}
	return spec, filePath, nil
}

// SaveAudioPack validates and atomically writes an audio recipe pack to <audioDir>/<spec.ID>.json.
func SaveAudioPack(root string, spec audio.AudioRecipePack) (string, error) {
	if spec.SchemaVersion == 0 {
		spec.SchemaVersion = 1
	}
	validator, err := NewValidator()
	if err != nil {
		return "", err
	}
	if err := validator.ValidateAudioPack(spec); err != nil {
		return "", err
	}
	dir, err := ResolveAudioDir(root)
	if err != nil {
		return "", err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(dir, spec.ID+".json"))
	if err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal audio pack %q: %w", spec.ID, err)
	}
	raw = append(raw, '\n')
	if err := AtomicWriteFile(filePath, raw, 0o600); err != nil {
		return "", fmt.Errorf("write audio pack %q: %w", spec.ID, err)
	}
	return filePath, nil
}

// WriteAudioExports atomically writes rendered WAV variants and audio_manifest.json inside
// root/outDir, then updates <root>/SOURCE.md with deterministic SHA-256 provenance entries.
func WriteAudioExports(
	root, outDir, packID string,
	variants []audio.RenderedVariant,
	manifest audio.AudioManifest,
) ([]WrittenArtifact, string, string, error) {
	targetDir := strings.TrimSpace(outDir)
	if targetDir == "" {
		if cfg, err := LoadConfig(root); err == nil && strings.TrimSpace(cfg.Paths.Exports) != "" {
			targetDir = filepath.Join(cfg.Paths.Exports, "audio", packID)
		} else {
			targetDir = filepath.Join("exports", "gforge", "audio", packID)
		}
	}
	absOutDir, err := ResolveSafePath(root, targetDir)
	if err != nil {
		return nil, "", "", err
	}

	written := make([]WrittenArtifact, 0, len(variants)+1)
	entries := make([]ProvenanceEntry, 0, len(variants)+1)
	for _, v := range variants {
		destPath, pathErr := ResolveSafePath(root, filepath.Join(absOutDir, v.Filename))
		if pathErr != nil {
			return nil, "", "", pathErr
		}
		if writeErr := AtomicWriteFile(destPath, v.WAVBytes, 0o600); writeErr != nil {
			return nil, "", "", fmt.Errorf("write audio wav %q: %w", v.Filename, writeErr)
		}
		relPath := filepath.ToSlash(filepath.Join(targetDir, v.Filename))
		written = append(written, WrittenArtifact{
			Target: "wav",
			CueID:  v.CueID,
			Path:   destPath,
			SHA256: v.SHA256,
			Bytes:  len(v.WAVBytes),
		})
		entries = append(entries, ProvenanceEntry{
			Target:  "wav",
			Scope:   v.CueID,
			RelPath: relPath,
			SHA256:  v.SHA256,
			Bytes:   len(v.WAVBytes),
		})
	}

	manifestPath, manifestArt, manifestEntry, err := writeAudioManifest(root, absOutDir, targetDir, packID, manifest)
	if err != nil {
		return nil, "", "", err
	}
	written = append(written, manifestArt)
	entries = append(entries, manifestEntry)

	section := "audio-exports"
	if strings.TrimSpace(packID) != "" {
		section = "audio-exports:" + strings.TrimSpace(packID)
	}
	provPath, err := UpdateProvenanceEntries(root, section, "Cue", entries)
	if err != nil {
		return nil, "", "", err
	}
	return written, manifestPath, provPath, nil
}

func writeAudioManifest(
	root, absOutDir, targetDir, packID string,
	manifest audio.AudioManifest,
) (string, WrittenArtifact, ProvenanceEntry, error) {
	manifestPath, err := ResolveSafePath(root, filepath.Join(absOutDir, "audio_manifest.json"))
	if err != nil {
		return "", WrittenArtifact{}, ProvenanceEntry{}, err
	}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return "", WrittenArtifact{}, ProvenanceEntry{}, fmt.Errorf("marshal audio manifest: %w", err)
	}
	raw = append(raw, '\n')
	if err := AtomicWriteFile(manifestPath, raw, 0o600); err != nil {
		return "", WrittenArtifact{}, ProvenanceEntry{}, fmt.Errorf("write audio manifest: %w", err)
	}
	sum := sha256.Sum256(raw)
	sha := hex.EncodeToString(sum[:])
	art := WrittenArtifact{
		Target: "manifest",
		CueID:  packID,
		Path:   manifestPath,
		SHA256: sha,
		Bytes:  len(raw),
	}
	entry := ProvenanceEntry{
		Target:  "manifest",
		Scope:   packID,
		RelPath: filepath.ToSlash(filepath.Join(targetDir, "audio_manifest.json")),
		SHA256:  sha,
		Bytes:   len(raw),
	}
	return manifestPath, art, entry, nil
}

func readAndValidateAudioPack(filePath string, validator *Validator) (audio.AudioRecipePack, error) {
	// #nosec G304 -- filePath is strictly jailed via ResolveSafePath.
	raw, err := os.ReadFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return audio.AudioRecipePack{}, domain.NotFoundError("audio pack file not found", map[string]string{"path": filePath})
		}
		return audio.AudioRecipePack{}, fmt.Errorf("read audio pack: %w", err)
	}
	if err := validator.ValidateAudioPack(raw); err != nil {
		return audio.AudioRecipePack{}, err
	}
	var spec audio.AudioRecipePack
	if err := json.Unmarshal(raw, &spec); err != nil {
		return audio.AudioRecipePack{}, domain.InvalidInputError(fmt.Sprintf("unmarshal audio pack: %v", err), nil)
	}
	return spec, nil
}
