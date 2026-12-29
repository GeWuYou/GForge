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

func appendOptionalOGGExports(
	ctx context.Context,
	wsPath, outDir, packID, format, oggCodec string,
	variants []audio.RenderedVariant,
	written []workspace.WrittenArtifact,
	provPath string,
) ([]workspace.WrittenArtifact, string, error) {
	if format != "ogg" && format != "both" {
		return written, provPath, nil
	}
	oggWritten, oggProv, err := transcodeAndWriteOGGVariants(ctx, wsPath, outDir, packID, oggCodec, variants)
	if err != nil {
		return nil, "", err
	}
	written = append(written, oggWritten...)
	if oggProv != "" {
		provPath = oggProv
	}
	return written, provPath, nil
}

func collectArtifactPaths(written []workspace.WrittenArtifact) []string {
	paths := make([]string, 0, len(written))
	for _, w := range written {
		paths = append(paths, w.Path)
	}
	return paths
}
