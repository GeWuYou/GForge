// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// GeneratePaletteSwapLUTInput configures runtime indexed sprite + palette-swap LUT generation.
type GeneratePaletteSwapLUTInput struct {
	SpriteID       string                 `json:"spriteId,omitempty"`
	InputPath      string                 `json:"inputPath,omitempty"`
	AssetID        string                 `json:"assetId,omitempty"`
	MaxColors      int                    `json:"maxColors,omitempty"`
	Skins          []palette.SwapSkinSpec `json:"skins,omitempty"`
	IncludeShaders *bool                  `json:"includeShaders,omitempty"`
	BakePreviews   *bool                  `json:"bakePreviews,omitempty"`
	OutDir         string                 `json:"outDir,omitempty"`
	CreateDelivery bool                   `json:"createDelivery,omitempty"`
}

// SwapLUTPreview describes one baked skin preview staged in the workspace BlobStore.
type SwapLUTPreview struct {
	SkinID     string `json:"skinId"`
	Name       string `json:"name"`
	PreviewURL string `json:"previewUrl"`
	SHA256     string `json:"sha256"`
}

// GeneratePaletteSwapLUTResult summarizes compiled swap LUT artifacts, preview URLs, and provenance.
type GeneratePaletteSwapLUTResult struct {
	PaletteID         string                      `json:"paletteId"`
	AssetID           string                      `json:"assetId"`
	OutDir            string                      `json:"outDir"`
	Manifest          palette.SwapLUTManifest     `json:"manifest"`
	IndexedPreviewURL string                      `json:"indexedPreviewUrl,omitempty"`
	LUTPreviewURL     string                      `json:"lutPreviewUrl,omitempty"`
	SkinPreviews      []SwapLUTPreview            `json:"skinPreviews,omitempty"`
	ProvenancePath    string                      `json:"provenancePath,omitempty"`
	Delivery          *store.DeliveryRecord       `json:"delivery,omitempty"`
	Artifacts         []workspace.WrittenArtifact `json:"artifacts"`
}

// GeneratePaletteSwapLUT extracts an indexed sprite + N x (1+K) swap LUT texture, optional
// Godot/Unity swap shaders, and baked skin preview PNGs staged into the BlobStore.
func (a *App) GeneratePaletteSwapLUT(ctx context.Context, slugOrPath, paletteID string, in GeneratePaletteSwapLUTInput) (GeneratePaletteSwapLUTResult, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return GeneratePaletteSwapLUTResult{}, err
	}
	spec, _, err := workspace.LoadPalette(ws.Path, paletteID)
	if err != nil {
		return GeneratePaletteSwapLUTResult{}, err
	}
	pngBytes, loadedAssetID, err := loadTextureSourcePNG(ctx, ws.Path, in.SpriteID, in.InputPath)
	if err != nil {
		return GeneratePaletteSwapLUTResult{}, err
	}
	srcImg, err := sprite.DecodePNG(pngBytes)
	if err != nil {
		return GeneratePaletteSwapLUTResult{}, domain.InvalidInputError(fmt.Sprintf("decode source sprite PNG: %v", err), nil)
	}

	assetID := firstNonEmpty(strings.TrimSpace(in.AssetID), loadedAssetID, "sprite")
	includeShaders := in.IncludeShaders == nil || *in.IncludeShaders
	bakePreviews := in.BakePreviews == nil || *in.BakePreviews

	lutRes, err := palette.BuildPaletteSwapLUT(spec, srcImg, palette.SwapLUTOptions{
		AssetID:        assetID,
		MaxColors:      in.MaxColors,
		Skins:          in.Skins,
		IncludeSkinPNG: bakePreviews,
		IncludeGodot:   includeShaders,
		IncludeUnity:   includeShaders,
	})
	if err != nil {
		return GeneratePaletteSwapLUTResult{}, err
	}

	outDir := resolveSwapLUTOutDir(ws.Path, in.OutDir)
	written, provPath, err := writeSwapLUTArtifacts(ws.Path, outDir, spec.ID, lutRes.Manifest.AssetID, lutRes.Artifacts)
	if err != nil {
		return GeneratePaletteSwapLUTResult{}, err
	}

	indexedURL, lutURL, skinPreviews := a.stageSwapLUTPreviews(ctx, ws.Slug, ws.Path, lutRes)
	res := GeneratePaletteSwapLUTResult{
		PaletteID:         spec.ID,
		AssetID:           lutRes.Manifest.AssetID,
		OutDir:            outDir,
		Manifest:          lutRes.Manifest,
		IndexedPreviewURL: indexedURL,
		LUTPreviewURL:     lutURL,
		SkinPreviews:      skinPreviews,
		ProvenancePath:    provPath,
		Artifacts:         written,
	}

	paths := make([]string, 0, len(written))
	for _, w := range written {
		paths = append(paths, w.Path)
	}
	if in.CreateDelivery {
		if deliv, dErr := a.CreateDelivery(ctx, CreateDeliveryInput{
			WorkspaceSlug: ws.Slug,
			Domain:        DomainPalette,
			TargetID:      spec.ID,
			Title:         fmt.Sprintf("Palette Swap LUT: %s (%s)", spec.Name, lutRes.Manifest.AssetID),
			Summary:       fmt.Sprintf("Generated %d-color indexed sprite and %d-skin swap LUT", lutRes.Manifest.ColorCount, lutRes.Manifest.SkinCount),
			ArtifactPaths: paths,
		}); dErr == nil {
			res.Delivery = &deliv
		}
	}
	a.notifyBridge(ctx, ws.Path, ws.Slug, "export:palette_swap", paths)
	a.PublishTopics(ctx, realtime.TopicPalette, realtime.TopicDelivery)
	return res, nil
}

func resolveSwapLUTOutDir(wsPath, explicit string) string {
	if trimmed := strings.TrimSpace(explicit); trimmed != "" {
		return trimmed
	}
	if cfg, err := workspace.LoadConfig(wsPath); err == nil && strings.TrimSpace(cfg.Paths.Exports) != "" {
		return filepath.ToSlash(filepath.Join(cfg.Paths.Exports, "palettes"))
	}
	return "exports/palettes"
}

func writeSwapLUTArtifacts(wsPath, outDir, paletteID, assetID string, artifacts []palette.ExportArtifact) ([]workspace.WrittenArtifact, string, error) {
	absOutDir, err := workspace.ResolveSafePath(wsPath, outDir)
	if err != nil {
		return nil, "", err
	}
	wfs := workspace.NewLocalFS(wsPath)
	written := make([]workspace.WrittenArtifact, 0, len(artifacts))
	entries := make([]workspace.ProvenanceEntry, 0, len(artifacts))
	for _, art := range artifacts {
		destPath, pErr := workspace.ResolveSafePath(absOutDir, filepath.FromSlash(art.RelPath))
		if pErr != nil {
			return nil, "", pErr
		}
		if wErr := workspace.AtomicWriteFile(destPath, art.Data, 0o600); wErr != nil {
			return nil, "", fmt.Errorf("write swap lut artifact %q: %w", art.RelPath, wErr)
		}
		relPath, rErr := wfs.Rel(destPath)
		if rErr != nil || relPath == "" {
			relPath = filepath.ToSlash(art.RelPath)
		} else {
			relPath = filepath.ToSlash(relPath)
		}
		written = append(written, workspace.WrittenArtifact{
			Target:  art.Target,
			BiomeID: art.BiomeID,
			Path:    relPath,
			SHA256:  art.SHA256,
			Bytes:   len(art.Data),
		})
		entries = append(entries, workspace.ProvenanceEntry{
			Target:  art.Target,
			Scope:   art.BiomeID,
			RelPath: relPath,
			SHA256:  art.SHA256,
			Bytes:   len(art.Data),
		})
	}
	section := fmt.Sprintf("palette-swap:%s:%s", paletteID, assetID)
	provPath, err := workspace.UpdateProvenanceEntries(wsPath, section, "Skin", entries)
	if err != nil {
		return nil, "", err
	}
	return written, provPath, nil
}

func (a *App) stageSwapLUTPreviews(ctx context.Context, slug, wsPath string, lutRes palette.SwapLUTResult) (indexedURL, lutURL string, skinPreviews []SwapLUTPreview) {
	rowNames := make(map[string]string, len(lutRes.Manifest.Rows))
	for _, row := range lutRes.Manifest.Rows {
		rowNames[row.ID] = row.Name
	}
	for _, art := range lutRes.Artifacts {
		base := path.Base(art.RelPath)
		switch art.Target {
		case "swap_indexed":
			indexedURL, _ = a.PutWorkspaceBlob(ctx, slug, wsPath, art.Data, base, "image/png")
		case "swap_lut":
			lutURL, _ = a.PutWorkspaceBlob(ctx, slug, wsPath, art.Data, base, "image/png")
		case "swap_skin":
			prevURL, _ := a.PutWorkspaceBlob(ctx, slug, wsPath, art.Data, base, "image/png")
			name := rowNames[art.BiomeID]
			if name == "" {
				name = art.BiomeID
			}
			skinPreviews = append(skinPreviews, SwapLUTPreview{
				SkinID:     art.BiomeID,
				Name:       name,
				PreviewURL: prevURL,
				SHA256:     art.SHA256,
			})
		}
	}
	return indexedURL, lutURL, skinPreviews
}
