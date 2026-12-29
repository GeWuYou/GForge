// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
	"github.com/GeWuYou/GForge/internal/domain/texture"
	"github.com/GeWuYou/GForge/internal/workspace"
)

var channelSuffixConventions = map[string][]string{
	sprite.ChannelNormal:   {"_n.png", "_normal.png"},
	sprite.ChannelEmission: {"_e.png", "_emission.png"},
	sprite.ChannelSpecular: {"_s.png", "_specular.png"},
	sprite.ChannelMask:     {"_m.png", "_mask.png"},
}

func resolveRequestedPackChannels(raw []string) ([]string, bool, error) {
	autoDetect := false
	seen := make(map[string]bool)
	for _, tok := range raw {
		clean := strings.ToLower(strings.TrimSpace(tok))
		if clean == "" {
			continue
		}
		if clean == "auto" {
			autoDetect = true
			continue
		}
		norm, err := sprite.NormalizeAtlasChannel(clean)
		if err != nil {
			return nil, false, err
		}
		seen[norm] = true
	}
	order := []string{sprite.ChannelNormal, sprite.ChannelEmission, sprite.ChannelSpecular, sprite.ChannelMask}
	out := make([]string, 0, len(seen))
	for _, ch := range order {
		if seen[ch] {
			out = append(out, ch)
		}
	}
	return out, autoDetect, nil
}

func loadCompanionChannelsForFile(
	ctx context.Context,
	wsPath string,
	albedoAbsPath string,
	spriteKey string,
	requested []string,
	autoDetect bool,
	explicitMap map[string]map[string]string,
) (map[string]*image.NRGBA, error) {
	candidates := requested
	if autoDetect || (len(candidates) == 0 && len(explicitMap[spriteKey]) > 0) {
		candidates = []string{sprite.ChannelNormal, sprite.ChannelEmission, sprite.ChannelSpecular, sprite.ChannelMask}
	}
	if len(candidates) == 0 {
		return nil, nil
	}

	out := make(map[string]*image.NRGBA)
	explicit := explicitMap[spriteKey]
	baseNoExt := strings.TrimSuffix(albedoAbsPath, filepath.Ext(albedoAbsPath))

	for _, ch := range candidates {
		resolvedPath, err := resolveCompanionChannelPath(ctx, wsPath, baseNoExt, ch, explicit)
		if err != nil {
			return nil, err
		}
		if resolvedPath == "" {
			continue
		}
		// #nosec G304 -- resolvedPath is strictly jailed inside workspace root.
		raw, err := os.ReadFile(resolvedPath)
		if err != nil {
			return nil, domain.InvalidInputError(fmt.Sprintf("read companion channel %s for %q: %v", ch, spriteKey, err), nil)
		}
		img, err := sprite.DecodePNG(raw)
		if err != nil {
			return nil, domain.InvalidInputError(fmt.Sprintf("decode companion channel %s for %q: %v", ch, spriteKey, err), nil)
		}
		out[ch] = img
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

func resolveCompanionChannelPath(ctx context.Context, wsPath, baseNoExt, ch string, explicit map[string]string) (string, error) {
	if explicit != nil {
		if rawRel, ok := explicit[ch]; ok && strings.TrimSpace(rawRel) != "" {
			return resolveWorkspaceOrLocalPath(ctx, wsPath, rawRel)
		}
	}
	for _, suffix := range channelSuffixConventions[ch] {
		safe, err := workspace.ResolveSafePath(wsPath, baseNoExt+suffix)
		if err != nil {
			continue
		}
		if info, sErr := os.Stat(safe); sErr == nil && !info.IsDir() {
			return safe, nil
		}
	}
	return "", nil
}

func transcodePackedAtlasArtifacts(
	ctx context.Context,
	packed sprite.PackedAtlas,
	in PackSpriteAtlasInput,
) ([]sprite.ExportArtifact, []texture.CompressionEstimate, error) {
	texFmt, err := texture.NormalizeFormat(in.TextureFormat)
	if err != nil {
		return nil, nil, err
	}
	if texFmt == texture.FormatPNG {
		return nil, nil, nil
	}

	var extra []sprite.ExportArtifact
	var estimates []texture.CompressionEstimate
	totalPages := len(packed.Pages)
	mipmaps := in.Mipmaps == nil || *in.Mipmaps

	for _, p := range packed.Pages {
		albedoPNG := p.PNGBytes
		if len(albedoPNG) > 0 {
			data, _, est, encErr := encodePNGForTextureFormat(ctx, albedoPNG, p.Width, p.Height, texFmt, textureFormatOptions{
				Quality:   in.TextureQuality,
				Lossless:  in.TextureLossless,
				KTX2Mode:  in.KTX2Mode,
				Mipmaps:   mipmaps,
				NormalMap: false,
			})
			if encErr != nil {
				return nil, nil, encErr
			}
			estimates = append(estimates, est)
			if len(data) > 0 {
				fname := strings.TrimSuffix(sprite.AtlasPageFilename(packed.AtlasID, p.Page, totalPages), ".png") + texture.FileExtension(texFmt)
				extra = append(extra, newEncodedSpriteArtifact("atlas_"+texFmt, path.Join(packed.AtlasID, fname), data))
			}
		}
		for _, ch := range packed.Channels {
			chPNG := p.ChannelPNG[ch]
			if len(chPNG) == 0 {
				continue
			}
			data, _, est, encErr := encodePNGForTextureFormat(ctx, chPNG, p.Width, p.Height, texFmt, textureFormatOptions{
				Quality:   in.TextureQuality,
				Lossless:  in.TextureLossless,
				KTX2Mode:  in.KTX2Mode,
				Mipmaps:   mipmaps,
				NormalMap: ch == sprite.ChannelNormal,
			})
			if encErr != nil {
				return nil, nil, encErr
			}
			estimates = append(estimates, est)
			if len(data) > 0 {
				chName := strings.TrimSuffix(sprite.AtlasChannelPageFilename(packed.AtlasID, p.Page, totalPages, ch), ".png") + texture.FileExtension(texFmt)
				extra = append(extra, newEncodedSpriteArtifact("atlas_"+ch+"_"+texFmt, path.Join(packed.AtlasID, chName), data))
			}
		}
	}
	return extra, estimates, nil
}

func newEncodedSpriteArtifact(target, relPath string, data []byte) sprite.ExportArtifact {
	sum := sha256.Sum256(data)
	return sprite.ExportArtifact{
		Target:  target,
		RelPath: relPath,
		Data:    data,
		SHA256:  hex.EncodeToString(sum[:]),
	}
}
