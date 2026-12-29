// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/adapters"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/audio"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func resolveAudioExportFormat(target, format string) (normTarget, normFormat string, err error) {
	normTarget = strings.ToLower(strings.TrimSpace(target))
	normFormat = strings.ToLower(strings.TrimSpace(format))
	if normTarget == "ogg" {
		normTarget = audio.TargetGodot
		if normFormat == "" {
			normFormat = "ogg"
		}
	}
	if normTarget == "" {
		normTarget = audio.TargetGodot
	}
	if normFormat == "" {
		normFormat = "wav"
	}
	switch normFormat {
	case "wav", "ogg", "both":
		return normTarget, normFormat, nil
	default:
		return "", "", domain.InvalidInputError(
			fmt.Sprintf("unsupported audio export format %q (expected: wav|ogg|both)", format),
			map[string]string{"format": format},
		)
	}
}

func transcodeAndWriteOGGVariants(
	ctx context.Context,
	wsRoot, outDir, packID, codec string,
	variants []audio.RenderedVariant,
) ([]workspace.WrittenArtifact, string, error) {
	var oggArts []audio.EngineExportArtifact
	for _, v := range variants {
		oggBytes, err := adapters.EncodeWAVToOGG(ctx, v.WAVBytes, codec, 0.65)
		if err != nil {
			return nil, "", err
		}
		base := strings.TrimSuffix(v.Filename, filepath.Ext(v.Filename))
		oggName := base + ".ogg"
		sum := sha256.Sum256(oggBytes)
		oggArts = append(oggArts, audio.EngineExportArtifact{
			Target:  "ogg",
			RelPath: oggName,
			Data:    oggBytes,
			SHA256:  hex.EncodeToString(sum[:]),
		})
	}
	return workspace.WriteAudioEngineExports(wsRoot, outDir, packID, oggArts)
}

func resolveAudioExportOutDir(wsPath, packID, explicitOut string) string {
	outDir := strings.TrimSpace(explicitOut)
	if outDir != "" {
		return outDir
	}
	if cfg, err := workspace.LoadConfig(wsPath); err == nil && strings.TrimSpace(cfg.Paths.Exports) != "" {
		return filepath.Join(cfg.Paths.Exports, "audio", packID)
	}
	return filepath.Join("exports", "audio", packID)
}

func writeAudioExportByFormat(
	ctx context.Context,
	wsPath, outDir, packID, format, oggCodec string,
	variants []audio.RenderedVariant,
	manifest audio.AudioManifest,
) ([]workspace.WrittenArtifact, string, string, audio.AudioManifest, []audio.RenderedVariant, error) {
	if format == "ogg" {
		oggManifest := rewriteAudioManifestToOGG(manifest)
		oggVariants := make([]audio.RenderedVariant, len(variants))
		for i, v := range variants {
			cp := v
			base := strings.TrimSuffix(v.Filename, filepath.Ext(v.Filename))
			cp.Filename = base + ".ogg"
			oggVariants[i] = cp
		}
		written, manifestPath, provPath, err := workspace.WriteAudioExports(wsPath, outDir, packID, nil, oggManifest)
		if err != nil {
			return nil, "", "", oggManifest, oggVariants, err
		}
		oggWritten, oggProv, err := transcodeAndWriteOGGVariants(ctx, wsPath, outDir, packID, oggCodec, variants)
		if err != nil {
			return nil, "", "", oggManifest, oggVariants, err
		}
		written = append(written, oggWritten...)
		if oggProv != "" {
			provPath = oggProv
		}
		return written, manifestPath, provPath, oggManifest, oggVariants, nil
	}

	written, manifestPath, provPath, err := workspace.WriteAudioExports(wsPath, outDir, packID, variants, manifest)
	if err != nil {
		return nil, "", "", manifest, variants, err
	}
	if format == "both" {
		oggWritten, oggProv, err := transcodeAndWriteOGGVariants(ctx, wsPath, outDir, packID, oggCodec, variants)
		if err != nil {
			return nil, "", "", manifest, variants, err
		}
		written = append(written, oggWritten...)
		if oggProv != "" {
			provPath = oggProv
		}
	}
	return written, manifestPath, provPath, manifest, variants, nil
}

func rewriteAudioManifestToOGG(manifest audio.AudioManifest) audio.AudioManifest {
	out := manifest
	out.Cues = make([]audio.ManifestCue, len(manifest.Cues))
	for i, c := range manifest.Cues {
		cp := c
		cp.Variants = make([]string, len(c.Variants))
		for j, p := range c.Variants {
			ext := filepath.Ext(p)
			if strings.EqualFold(ext, ".wav") {
				cp.Variants[j] = strings.TrimSuffix(p, ext) + ".ogg"
			} else {
				cp.Variants[j] = p
			}
		}
		out.Cues[i] = cp
	}
	return out
}

func collectArtifactPaths(written []workspace.WrittenArtifact) []string {
	paths := make([]string, 0, len(written))
	for _, w := range written {
		paths = append(paths, w.Path)
	}
	return paths
}
