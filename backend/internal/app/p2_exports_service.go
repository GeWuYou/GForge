// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain/portrait"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// ExportSpriteInput configures Godot SpriteFrames / Unity .meta / TexturePacker JSON hash export.
type ExportSpriteInput struct {
	Targets        []string
	OutDir         string
	GodotResPrefix string
	CreateDelivery bool
}

// ExportSpriteResult summarizes written sprite engine bundle files and provenance.
type ExportSpriteResult struct {
	SpriteID       string                      `json:"spriteId"`
	Targets        []string                    `json:"targets"`
	ProvenancePath string                      `json:"provenancePath"`
	Delivery       *store.DeliveryRecord       `json:"delivery,omitempty"`
	Artifacts      []workspace.WrittenArtifact `json:"artifacts"`
}

// ExportPortraitInput configures Godot .tres layered rig + WebP/PNG layer bundle manifest export.
type ExportPortraitInput struct {
	Targets        []string
	OutDir         string
	GodotResPrefix string
	LayerFormat    string // webp | png
	CreateDelivery bool
}

// ExportPortraitResult summarizes written portrait rig bundle files and provenance.
type ExportPortraitResult struct {
	PortraitID     string                      `json:"portraitId"`
	Targets        []string                    `json:"targets"`
	ProvenancePath string                      `json:"provenancePath"`
	Delivery       *store.DeliveryRecord       `json:"delivery,omitempty"`
	Artifacts      []workspace.WrittenArtifact `json:"artifacts"`
}

// ExportSprite compiles engine-ready Godot SpriteFrames / Unity .meta / TexturePacker atlas bundles.
func (a *App) ExportSprite(ctx context.Context, slugOrPath, id string, in ExportSpriteInput) (ExportSpriteResult, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return ExportSpriteResult{}, err
	}
	pngBytes, meta, _, err := workspace.LoadSprite(ws.Path, id)
	if err != nil {
		return ExportSpriteResult{}, err
	}
	targets := in.Targets
	if len(targets) == 0 {
		targets = []string{sprite.TargetGodot}
	}
	outBase := strings.TrimSpace(in.OutDir)
	if outBase == "" {
		if cfg, cfgErr := workspace.LoadConfig(ws.Path); cfgErr == nil && strings.TrimSpace(cfg.Paths.Exports) != "" {
			outBase = filepath.Join(cfg.Paths.Exports, "sprites")
		} else {
			outBase = filepath.Join("exports", "gforge", "sprites")
		}
	}
	wsRelTexPath := path.Join(filepath.ToSlash(outBase), id, id+".png")
	var existingMeta []byte
	if metaPath, mErr := workspace.ResolveSafePath(ws.Path, filepath.Join(outBase, id, id+".png.meta")); mErr == nil {
		// #nosec G304 -- metaPath is strictly jailed inside workspace root.
		existingMeta, _ = os.ReadFile(metaPath)
	}
	arts, err := sprite.CompileExports(id, pngBytes, meta, targets, sprite.ExportOptions{
		GodotResPrefix:    in.GodotResPrefix,
		TextureFile:       id + ".png",
		WorkspaceRelPath:  wsRelTexPath,
		ExistingUnityMeta: existingMeta,
	})
	if err != nil {
		return ExportSpriteResult{}, err
	}
	written, provPath, err := workspace.WriteSpriteExports(ws.Path, in.OutDir, id, arts)
	if err != nil {
		return ExportSpriteResult{}, err
	}
	res := ExportSpriteResult{
		SpriteID:       id,
		Targets:        targets,
		ProvenancePath: provPath,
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
			TargetID:      id,
			Title:         fmt.Sprintf("Sprite Export: %s", id),
			Summary:       fmt.Sprintf("Exported %d sprite bundle file(s) for %s", len(written), strings.Join(targets, ", ")),
			ArtifactPaths: paths,
		}); dErr == nil {
			res.Delivery = &deliv
		}
	}
	a.notifyBridge(ctx, ws.Path, ws.Slug, "export:sprite", paths)
	a.PublishTopics(ctx, realtime.TopicSprite, realtime.TopicDelivery)
	return res, nil
}

// ExportPortrait compiles Godot .tres layered rig resources, WebP/PNG layer bundle manifests, and Unity/Unreal bundles.
func (a *App) ExportPortrait(ctx context.Context, slugOrPath, id string, in ExportPortraitInput) (ExportPortraitResult, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return ExportPortraitResult{}, err
	}
	spec, _, err := workspace.LoadPortrait(ws.Path, id)
	if err != nil {
		return ExportPortraitResult{}, err
	}
	targets := in.Targets
	if len(targets) == 0 {
		targets = []string{portrait.TargetGodot}
	}
	arts, err := portrait.CompileExports(spec, targets, portrait.ExportOptions{
		GodotResPrefix: in.GodotResPrefix,
		LayerFormat:    in.LayerFormat,
	})
	if err != nil {
		return ExportPortraitResult{}, err
	}
	written, provPath, err := workspace.WritePortraitExports(ws.Path, in.OutDir, spec.ID, arts)
	if err != nil {
		return ExportPortraitResult{}, err
	}
	res := ExportPortraitResult{
		PortraitID:     spec.ID,
		Targets:        targets,
		ProvenancePath: provPath,
		Artifacts:      written,
	}
	paths := make([]string, 0, len(written))
	for _, w := range written {
		paths = append(paths, w.Path)
	}
	if in.CreateDelivery {
		if deliv, dErr := a.CreateDelivery(ctx, CreateDeliveryInput{
			WorkspaceSlug: ws.Slug,
			Domain:        DomainPortrait,
			TargetID:      spec.ID,
			Title:         fmt.Sprintf("Portrait Rig Export: %s", spec.Name),
			Summary:       fmt.Sprintf("Exported %d portrait rig bundle file(s) for %s", len(written), strings.Join(targets, ", ")),
			ArtifactPaths: paths,
		}); dErr == nil {
			res.Delivery = &deliv
		}
	}
	a.notifyBridge(ctx, ws.Path, ws.Slug, "export:portrait", paths)
	a.PublishTopics(ctx, realtime.TopicPortrait, realtime.TopicDelivery)
	return res, nil
}
