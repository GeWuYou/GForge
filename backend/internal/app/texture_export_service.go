// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image/png"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/adapters"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/texture"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// ExportTextureInput configures GPU texture compression export (PNG, WebP, or KTX2/Basis Universal).
type ExportTextureInput struct {
	SpriteID       string
	InputPath      string
	Format         string // png | webp | ktx2
	Quality        int
	Lossless       bool
	KTX2Mode       string // etc1s | uastc
	Mipmaps        *bool
	NormalMap      bool
	EstimateOnly   bool
	OutDir         string
	CreateDelivery bool
}

// ExportTextureResult summarizes GPU texture compression export, tool used, and byte/VRAM savings.
type ExportTextureResult struct {
	AssetID        string                      `json:"assetId"`
	Format         string                      `json:"format"`
	ToolUsed       string                      `json:"toolUsed"`
	EstimateOnly   bool                        `json:"estimateOnly"`
	Estimate       texture.CompressionEstimate `json:"estimate"`
	ProvenancePath string                      `json:"provenancePath,omitempty"`
	Artifact       *workspace.WrittenArtifact  `json:"artifact,omitempty"`
	Delivery       *store.DeliveryRecord       `json:"delivery,omitempty"`
}

type textureFormatOptions struct {
	Quality      int
	Lossless     bool
	KTX2Mode     string
	Mipmaps      bool
	NormalMap    bool
	EstimateOnly bool
}

// ExportTexture transcodes a workspace sprite or PNG file into PNG, WebP (via cwebp or pure-Go
// VP8L lossless fallback), or KTX2/Basis Universal (via toktx/basisu) and reports disk & VRAM savings.
func (a *App) ExportTexture(ctx context.Context, slugOrPath string, in ExportTextureInput) (ExportTextureResult, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return ExportTextureResult{}, err
	}
	normFmt, err := texture.NormalizeFormat(in.Format)
	if err != nil {
		return ExportTextureResult{}, err
	}
	ktxMode := ""
	if normFmt == texture.FormatKTX2 {
		ktxMode, err = texture.NormalizeKTX2Mode(in.KTX2Mode)
		if err != nil {
			return ExportTextureResult{}, err
		}
	}

	pngBytes, assetID, err := loadTextureSourcePNG(ctx, ws.Path, in.SpriteID, in.InputPath)
	if err != nil {
		return ExportTextureResult{}, err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(pngBytes))
	if err != nil {
		return ExportTextureResult{}, domain.InvalidInputError(fmt.Sprintf("decode source PNG dimensions: %v", err), nil)
	}
	mipmaps := in.Mipmaps == nil || *in.Mipmaps

	encoded, toolUsed, est, err := encodePNGForTextureFormat(ctx, pngBytes, cfg.Width, cfg.Height, normFmt, textureFormatOptions{
		Quality:      in.Quality,
		Lossless:     in.Lossless,
		KTX2Mode:     ktxMode,
		Mipmaps:      mipmaps,
		NormalMap:    in.NormalMap,
		EstimateOnly: in.EstimateOnly,
	})
	if err != nil {
		return ExportTextureResult{}, err
	}

	res := ExportTextureResult{
		AssetID:      assetID,
		Format:       normFmt,
		ToolUsed:     toolUsed,
		EstimateOnly: in.EstimateOnly,
		Estimate:     est,
	}
	if in.EstimateOnly {
		return res, nil
	}

	sum := sha256.Sum256(encoded)
	relFile := path.Join(assetID, assetID+texture.FileExtension(normFmt))
	written, provPath, err := workspace.WriteTextureExports(ws.Path, in.OutDir, assetID, []workspace.TextureExportArtifact{
		{
			Target:  normFmt,
			RelPath: relFile,
			Data:    encoded,
			SHA256:  hex.EncodeToString(sum[:]),
		},
	})
	if err != nil {
		return ExportTextureResult{}, err
	}
	res.ProvenancePath = provPath
	if len(written) > 0 {
		w := written[0]
		res.Artifact = &w
		if in.CreateDelivery {
			if deliv, dErr := a.CreateDelivery(ctx, CreateDeliveryInput{
				WorkspaceSlug: ws.Slug,
				Domain:        DomainSprite,
				TargetID:      assetID,
				Title:         fmt.Sprintf("GPU Texture Export (%s): %s", strings.ToUpper(normFmt), assetID),
				Summary:       fmt.Sprintf("%dx%d %s via %s (VRAM savings %.1f%%)", cfg.Width, cfg.Height, normFmt, toolUsed, est.VRAMSavingsPct),
				ArtifactPaths: []string{w.Path},
			}); dErr == nil {
				res.Delivery = &deliv
			}
		}
		a.notifyBridge(ctx, ws.Path, ws.Slug, "export:texture", []string{w.Path})
	}
	a.PublishTopics(ctx, realtime.TopicSprite, realtime.TopicDelivery)
	return res, nil
}

func loadTextureSourcePNG(ctx context.Context, wsPath, spriteID, inputPath string) ([]byte, string, error) {
	if sid := strings.TrimSpace(spriteID); sid != "" {
		pngBytes, _, _, err := workspace.LoadSprite(wsPath, sid)
		if err != nil {
			return nil, "", err
		}
		return pngBytes, sid, nil
	}
	rawPath := strings.TrimSpace(inputPath)
	if rawPath == "" {
		return nil, "", domain.InvalidInputError("texture export requires spriteId or inputPath", nil)
	}
	safePath, err := resolveWorkspaceOrLocalPath(ctx, wsPath, rawPath)
	if err != nil {
		return nil, "", err
	}
	info, err := os.Stat(safePath)
	if err != nil {
		return nil, "", domain.InvalidInputError(fmt.Sprintf("read texture input %q: %v", rawPath, err), nil)
	}
	if info.Size() > workspace.MaxSpritePNGBytes {
		return nil, "", domain.InvalidInputError("texture PNG exceeds 16 MiB limit", nil)
	}
	// #nosec G304 -- safePath is strictly jailed via jailPathForContext.
	raw, err := os.ReadFile(safePath)
	if err != nil {
		return nil, "", domain.InvalidInputError(fmt.Sprintf("read texture input %q: %v", rawPath, err), nil)
	}
	base := strings.TrimSuffix(filepath.Base(safePath), filepath.Ext(safePath))
	assetID := normalizeSpriteID(base, "texture")
	return raw, assetID, nil
}

func encodePNGForTextureFormat(
	ctx context.Context,
	pngBytes []byte,
	w, h int,
	normFmt string,
	opts textureFormatOptions,
) ([]byte, string, texture.CompressionEstimate, error) {
	if opts.EstimateOnly {
		est := texture.EstimateCompression(w, h, int64(len(pngBytes)), 0, normFmt, opts.KTX2Mode, opts.Mipmaps)
		return nil, "estimate", est, nil
	}
	switch normFmt {
	case texture.FormatPNG:
		est := texture.EstimateCompression(w, h, int64(len(pngBytes)), int64(len(pngBytes)), normFmt, "", opts.Mipmaps)
		return pngBytes, "png", est, nil
	case texture.FormatWebP:
		out, tool, err := adapters.EncodePNGToWebP(ctx, pngBytes, opts.Quality, opts.Lossless)
		if err != nil {
			return nil, "", texture.CompressionEstimate{}, err
		}
		est := texture.EstimateCompression(w, h, int64(len(pngBytes)), int64(len(out)), normFmt, "", opts.Mipmaps)
		return out, tool, est, nil
	case texture.FormatKTX2:
		out, tool, err := adapters.EncodePNGToKTX2(ctx, pngBytes, adapters.KTX2EncodeOptions{
			Mode:      opts.KTX2Mode,
			Mipmaps:   opts.Mipmaps,
			Quality:   opts.Quality,
			NormalMap: opts.NormalMap,
		})
		if err != nil {
			return nil, "", texture.CompressionEstimate{}, err
		}
		est := texture.EstimateCompression(w, h, int64(len(pngBytes)), int64(len(out)), normFmt, opts.KTX2Mode, opts.Mipmaps)
		return out, tool, est, nil
	default:
		return nil, "", texture.CompressionEstimate{}, domain.InvalidInputError("unsupported texture format: "+normFmt, nil)
	}
}
