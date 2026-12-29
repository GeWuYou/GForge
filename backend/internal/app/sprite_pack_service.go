// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// PackSpriteAtlasInput configures MaxRects-BSSF sprite atlas bin-packing and export.
type PackSpriteAtlasInput struct {
	AtlasID        string
	SpriteIDs      []string
	InputPaths     []string
	MaxWidth       int
	MaxHeight      int
	PaddingPx      *int
	ExtrudePx      *int
	TrimAlpha      *bool
	PowerOfTwo     *bool
	Targets        []string
	OutDir         string
	GodotResPrefix string
	CreateDelivery bool
}

// PackSpriteAtlasResult summarizes a packed MaxRects sprite atlas and exported manifests.
type PackSpriteAtlasResult struct {
	AtlasID        string                      `json:"atlasId"`
	Width          int                         `json:"width"`
	Height         int                         `json:"height"`
	PaddingPx      int                         `json:"paddingPx"`
	ExtrudePx      int                         `json:"extrudePx"`
	PowerOfTwo     bool                        `json:"powerOfTwo"`
	Efficiency     float64                     `json:"efficiency"`
	SHA256         string                      `json:"sha256"`
	PreviewURL     string                      `json:"previewUrl,omitempty"`
	ProvenancePath string                      `json:"provenancePath,omitempty"`
	Delivery       *store.DeliveryRecord       `json:"delivery,omitempty"`
	Frames         []sprite.PackedFrame        `json:"frames"`
	Artifacts      []workspace.WrittenArtifact `json:"artifacts"`
}

// PackSpriteAtlas loads workspace sprites or PNG inputs, packs them using pure-Go MaxRects-BSSF
// with optional alpha trimming, padding, edge extrusion, and power-of-two sizing, exports
// Godot/Unity/JSON atlas bundles, updates provenance, and notifies any loopback editor bridge.
func (a *App) PackSpriteAtlas(ctx context.Context, slugOrPath string, in PackSpriteAtlasInput) (PackSpriteAtlasResult, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return PackSpriteAtlasResult{}, err
	}
	atlasID := strings.TrimSpace(in.AtlasID)
	if atlasID == "" {
		return PackSpriteAtlasResult{}, domain.InvalidInputError("atlasId is required", nil)
	}
	if !workspace.IsValidAssetID(atlasID) {
		return PackSpriteAtlasResult{}, domain.InvalidInputError("invalid atlasId: must match ^[a-z0-9][a-z0-9_-]{0,63}$", nil)
	}

	frames, err := a.collectPackFrames(ctx, ws.Path, in.SpriteIDs, in.InputPaths)
	if err != nil {
		return PackSpriteAtlasResult{}, err
	}
	if len(frames) == 0 {
		return PackSpriteAtlasResult{}, domain.InvalidInputError("at least one spriteId or inputPath is required to pack an atlas", nil)
	}

	opts := sprite.DefaultPackAtlasOptions()
	if in.MaxWidth > 0 {
		opts.MaxWidth = in.MaxWidth
	}
	if in.MaxHeight > 0 {
		opts.MaxHeight = in.MaxHeight
	}
	if in.PaddingPx != nil && *in.PaddingPx >= 0 {
		opts.PaddingPx = *in.PaddingPx
	}
	if in.ExtrudePx != nil && *in.ExtrudePx >= 0 {
		opts.ExtrudePx = *in.ExtrudePx
	}
	if in.TrimAlpha != nil {
		opts.TrimAlpha = *in.TrimAlpha
	}
	if in.PowerOfTwo != nil {
		opts.PowerOfTwo = *in.PowerOfTwo
	}

	packed, err := sprite.PackAtlasMaxRects(atlasID, frames, opts)
	if err != nil {
		return PackSpriteAtlasResult{}, err
	}
	targets := in.Targets
	if len(targets) == 0 {
		targets = []string{"json", sprite.TargetGodot}
	}
	arts, err := sprite.CompilePackedAtlasExports(packed, targets, in.GodotResPrefix)
	if err != nil {
		return PackSpriteAtlasResult{}, err
	}
	written, provPath, err := workspace.WriteSpriteExports(ws.Path, in.OutDir, atlasID, arts)
	if err != nil {
		return PackSpriteAtlasResult{}, err
	}
	prevURL, _ := a.PutWorkspaceBlob(ctx, ws.Slug, ws.Path, packed.PNGBytes, atlasID+"_atlas.png", "image/png")

	res := PackSpriteAtlasResult{
		AtlasID:        packed.AtlasID,
		Width:          packed.Width,
		Height:         packed.Height,
		PaddingPx:      packed.PaddingPx,
		ExtrudePx:      packed.ExtrudePx,
		PowerOfTwo:     packed.PowerOfTwo,
		Efficiency:     packed.Efficiency,
		SHA256:         packed.SHA256,
		PreviewURL:     prevURL,
		ProvenancePath: provPath,
		Frames:         packed.Frames,
		Artifacts:      written,
	}
	paths := make([]string, 0, len(written))
	for _, w := range written {
		paths = append(paths, w.Path)
	}
	if in.CreateDelivery {
		if deliv, dErr := a.CreateDelivery(ctx, CreateDeliveryInput{
			WorkspaceSlug: ws.Slug,
			Domain:        DomainSprite,
			TargetID:      atlasID,
			Title:         fmt.Sprintf("Packed Sprite Atlas: %s", atlasID),
			Summary:       fmt.Sprintf("Packed %d frame(s) into %dx%d atlas", len(packed.Frames), packed.Width, packed.Height),
			ArtifactPaths: paths,
		}); dErr == nil {
			res.Delivery = &deliv
		}
	}
	a.notifyBridge(ctx, ws.Path, ws.Slug, "export:sprite_pack", paths)
	a.PublishTopics(ctx, realtime.TopicSprite, realtime.TopicDelivery)
	return res, nil
}

func (a *App) collectPackFrames(ctx context.Context, wsPath string, spriteIDs, inputPaths []string) ([]sprite.PackInputFrame, error) {
	frames, err := collectWorkspaceSpritePackFrames(wsPath, spriteIDs)
	if err != nil {
		return nil, err
	}
	pathFrames, err := collectInputPathPackFrames(ctx, wsPath, inputPaths)
	if err != nil {
		return nil, err
	}
	return append(frames, pathFrames...), nil
}

func collectWorkspaceSpritePackFrames(wsPath string, spriteIDs []string) ([]sprite.PackInputFrame, error) {
	var frames []sprite.PackInputFrame
	for _, id := range spriteIDs {
		cleanID := strings.TrimSpace(id)
		if cleanID == "" {
			continue
		}
		pngBytes, meta, _, err := workspace.LoadSprite(wsPath, cleanID)
		if err != nil {
			return nil, err
		}
		img, err := sprite.DecodePNG(pngBytes)
		if err != nil {
			return nil, domain.InvalidInputError(fmt.Sprintf("decode sprite %q: %v", cleanID, err), nil)
		}
		if meta.Cols > 1 || meta.Rows > 1 {
			frames = append(frames, sprite.ExtractSheetFrames(img, meta, cleanID)...)
		} else {
			frames = append(frames, sprite.PackInputFrame{Name: cleanID, Img: img})
		}
	}
	return frames, nil
}

func collectInputPathPackFrames(ctx context.Context, wsPath string, inputPaths []string) ([]sprite.PackInputFrame, error) {
	wfs := workspace.NewLocalFS(wsPath)
	baseCounts := make(map[string]int, len(inputPaths))
	type resolvedInput struct {
		raw, safe, base string
	}
	resolved := make([]resolvedInput, 0, len(inputPaths))
	for _, rawPath := range inputPaths {
		trimmed := strings.TrimSpace(rawPath)
		if trimmed == "" {
			continue
		}
		safe, err := jailPathForContext(ctx, wsPath, trimmed)
		if err != nil {
			return nil, err
		}
		base := strings.TrimSuffix(filepath.Base(safe), filepath.Ext(safe))
		baseCounts[base]++
		resolved = append(resolved, resolvedInput{raw: trimmed, safe: safe, base: base})
	}
	frames := make([]sprite.PackInputFrame, 0, len(resolved))
	for _, inp := range resolved {
		raw, err := os.ReadFile(inp.safe) //nolint:gosec // G304,G703: safe is strictly jailed inside workspace root
		if err != nil {
			return nil, domain.InvalidInputError(fmt.Sprintf("read sprite input %q: %v", inp.raw, err), nil)
		}
		img, err := sprite.DecodePNG(raw)
		if err != nil {
			return nil, domain.InvalidInputError(fmt.Sprintf("decode sprite input %q: %v", inp.raw, err), nil)
		}
		name := inp.base
		if baseCounts[inp.base] > 1 {
			rel, rErr := wfs.Rel(inp.safe)
			if rErr != nil || rel == "" {
				rel = inp.raw
			}
			rel = strings.TrimPrefix(filepath.ToSlash(filepath.Clean(rel)), "/")
			name = strings.TrimSuffix(rel, filepath.Ext(rel))
		}
		frames = append(frames, sprite.PackInputFrame{Name: name, Img: img})
	}
	return frames, nil
}
