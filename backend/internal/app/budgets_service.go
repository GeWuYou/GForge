// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"path/filepath"

	"github.com/GeWuYou/GForge/internal/domain/audio"
	"github.com/GeWuYou/GForge/internal/domain/budgets"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// EvaluateWorkspaceBudgets measures runtime VRAM and audio-bank utilization across managed
// and observed workspace assets against [budgets] in gforge.toml (BUD001-BUD004).
func (a *App) EvaluateWorkspaceBudgets(ctx context.Context, slugOrPath string) (budgets.Report, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return budgets.Report{}, err
	}
	cfg := resolveBudgetsConfig(ws.Path)
	textures, audios := a.collectBudgetInputs(ctx, ws.Path)
	return budgets.Evaluate(ws.Slug, cfg, textures, audios), nil
}

func resolveBudgetsConfig(wsPath string) budgets.Config {
	cfg := budgets.Config{
		VRAMFormat: budgets.FormatRGBA8,
	}
	wsCfg, err := workspace.LoadConfig(wsPath)
	if err != nil || wsCfg.Budgets == nil {
		return cfg
	}
	b := wsCfg.Budgets
	cfg.MaxTextureWidth = b.MaxTextureWidth
	cfg.MaxTextureHeight = b.MaxTextureHeight
	cfg.MaxTotalVramMB = b.MaxTotalVramMB
	cfg.VRAMFormat = budgets.NormalizeVRAMFormat(b.VRAMFormat)
	cfg.MaxAudioBankMB = b.MaxAudioBankMB
	cfg.RequirePowerOfTwo = b.RequirePowerOfTwo
	return cfg
}

func (a *App) collectBudgetInputs(ctx context.Context, wsPath string) ([]budgets.TextureAssetInput, []budgets.AudioAssetInput) {
	wfs := workspace.NewLocalFS(wsPath)
	relOf := func(p string) string {
		if r, err := wfs.Rel(p); err == nil && r != "" {
			return filepath.ToSlash(r)
		}
		return filepath.ToSlash(p)
	}

	var textures []budgets.TextureAssetInput
	var audios []budgets.AudioAssetInput

	textures = append(textures, collectManagedTextureBudgets(wsPath, relOf)...)
	audios = append(audios, collectManagedAudioBudgets(wsPath, relOf)...)

	if obsCatalog, err := a.observeWorkspaceCached(ctx, wsPath, "", false); err == nil {
		obsTex, obsAud := collectObservedBudgets(wsPath, obsCatalog)
		textures = append(textures, obsTex...)
		audios = append(audios, obsAud...)
	}
	return textures, audios
}

func collectManagedTextureBudgets(wsPath string, relOf func(string) string) []budgets.TextureAssetInput {
	var out []budgets.TextureAssetInput
	out = append(out, collectSpriteTextureBudgets(wsPath, relOf)...)
	out = append(out, collectTilesetTextureBudgets(wsPath, relOf)...)
	out = append(out, collectUIChromeTextureBudgets(wsPath, relOf)...)
	out = append(out, collectPortraitTextureBudgets(wsPath, relOf)...)
	return out
}

func collectSpriteTextureBudgets(wsPath string, relOf func(string) string) []budgets.TextureAssetInput {
	sprites, err := workspace.ListSprites(wsPath)
	if err != nil {
		return nil
	}
	var out []budgets.TextureAssetInput
	for _, f := range sprites {
		w, h := f.Meta.Cols*f.Meta.CellWidth, f.Meta.Rows*f.Meta.CellHeight
		if w <= 0 || h <= 0 {
			w, h = readPNGDimensions(f.FilePath)
		}
		if w > 0 && h > 0 {
			out = append(out, budgets.TextureAssetInput{
				Domain: DomainSprite, ID: f.ID, Path: relOf(f.FilePath),
				Width: w, Height: h, HasMipmaps: true,
			})
		}
	}
	return out
}

func collectTilesetTextureBudgets(wsPath string, relOf func(string) string) []budgets.TextureAssetInput {
	tilesets, err := workspace.ListTilesets(wsPath)
	if err != nil {
		return nil
	}
	var out []budgets.TextureAssetInput
	for _, f := range tilesets {
		if f.Spec.AtlasWidth > 0 && f.Spec.AtlasHeight > 0 {
			out = append(out, budgets.TextureAssetInput{
				Domain: DomainTileset, ID: f.ID, Path: relOf(f.FilePath),
				Width: f.Spec.AtlasWidth, Height: f.Spec.AtlasHeight, HasMipmaps: true,
			})
		}
	}
	return out
}

func collectUIChromeTextureBudgets(wsPath string, relOf func(string) string) []budgets.TextureAssetInput {
	chromes, err := workspace.ListUIChromes(wsPath)
	if err != nil {
		return nil
	}
	var out []budgets.TextureAssetInput
	for _, f := range chromes {
		for _, pl := range f.Spec.Plates {
			for s := range max(1, len(pl.States)) {
				stName := pl.ID
				if s < len(pl.States) {
					stName = pl.ID + "/" + pl.States[s]
				}
				out = append(out, budgets.TextureAssetInput{
					Domain: DomainUIChrome, ID: f.ID + ":" + stName, Path: relOf(f.FilePath),
					Width: pl.Width, Height: pl.Height, HasMipmaps: false,
				})
			}
		}
	}
	return out
}

func collectPortraitTextureBudgets(wsPath string, relOf func(string) string) []budgets.TextureAssetInput {
	portraits, err := workspace.ListPortraits(wsPath)
	if err != nil {
		return nil
	}
	var out []budgets.TextureAssetInput
	for _, f := range portraits {
		if f.Spec.CanvasWidth > 0 && f.Spec.CanvasHeight > 0 {
			out = append(out, budgets.TextureAssetInput{
				Domain: DomainPortrait, ID: f.ID, Path: relOf(f.FilePath),
				Width: f.Spec.CanvasWidth, Height: f.Spec.CanvasHeight, HasMipmaps: true,
			})
		}
	}
	return out
}

func collectManagedAudioBudgets(wsPath string, relOf func(string) string) []budgets.AudioAssetInput {
	var out []budgets.AudioAssetInput
	packs, err := workspace.ListAudioPacks(wsPath)
	if err != nil {
		return out
	}
	for _, f := range packs {
		sr := f.SampleRate
		if sr <= 0 {
			sr = audio.DefaultSampleRate
		}
		var totalBytes int64
		var totalDurMs float64
		for _, c := range f.Spec.Cues {
			vars := max(1, c.Variants)
			samples := int64(c.DurationMs * float64(sr) / 1000.0)
			if samples < 1 {
				samples = 1
			}
			// 16-bit PCM WAV (2 bytes/sample) + 44-byte RIFF header per variant.
			totalBytes += int64(vars) * (samples*2 + 44)
			totalDurMs += c.DurationMs * float64(vars)
		}
		out = append(out, budgets.AudioAssetInput{
			Domain: DomainAudio, ID: f.ID, Path: relOf(f.FilePath),
			Bytes: totalBytes, SampleRate: sr, Channels: 1, DurationMs: totalDurMs,
		})
	}
	return out
}

func collectObservedBudgets(wsPath string, cat workspace.ObservedCatalog) ([]budgets.TextureAssetInput, []budgets.AudioAssetInput) {
	var textures []budgets.TextureAssetInput
	var audios []budgets.AudioAssetInput
	for _, asset := range cat.Assets {
		switch asset.Kind {
		case "images":
			w := intFromMeta(asset.Metadata, "width")
			h := intFromMeta(asset.Metadata, "height")
			if w > 0 && h > 0 {
				textures = append(textures, budgets.TextureAssetInput{
					Domain: asset.Domain, ID: asset.CanonicalID, Path: asset.RelPath,
					Width: w, Height: h, HasMipmaps: true,
				})
			}
		case "audio":
			sz := asset.ByteSize
			if sz <= 0 {
				if p, err := workspace.ResolveSafePath(wsPath, asset.RelPath); err == nil {
					if info, sErr := os.Stat(p); sErr == nil {
						sz = info.Size()
					}
				}
			}
			if sz > 0 {
				audios = append(audios, budgets.AudioAssetInput{
					Domain: asset.Domain, ID: asset.CanonicalID, Path: asset.RelPath,
					Bytes: sz,
				})
			}
		}
	}
	return textures, audios
}

func readPNGDimensions(path string) (int, int) {
	// #nosec G304 -- path is already jailed within workspace root.
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, 0
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

func intFromMeta(meta map[string]any, key string) int {
	if meta == nil {
		return 0
	}
	switch v := meta[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	default:
		return 0
	}
}

func (a *App) ciCheckBudgets(ctx context.Context, slug, wsPath string, wantDomain func(string) bool) []CIFinding {
	wsCfg, err := workspace.LoadConfig(wsPath)
	if err != nil || wsCfg.Budgets == nil {
		return nil
	}
	rep, err := a.EvaluateWorkspaceBudgets(ctx, slug)
	if err != nil {
		return nil
	}
	var out []CIFinding
	for _, f := range rep.Findings {
		if f.Passed {
			continue
		}
		if f.Domain != "workspace" && !wantDomain(f.Domain) {
			continue
		}
		out = append(out, CIFinding{
			RuleID:   f.Gate,
			Severity: f.Severity,
			Domain:   f.Domain,
			TargetID: f.TargetID,
			Path:     f.Path,
			Message:  f.Message,
		})
	}
	return out
}
