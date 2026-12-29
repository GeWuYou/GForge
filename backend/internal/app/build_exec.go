// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/domain/portrait"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
	"github.com/GeWuYou/GForge/internal/domain/tileset"
	"github.com/GeWuYou/GForge/internal/domain/typography"
	"github.com/GeWuYou/GForge/internal/domain/uichrome"
	"github.com/GeWuYou/GForge/internal/pipeline"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func (a *App) executeBuildStep(ctx context.Context, slug, wsPath string, step pipeline.StepSpec) ([]string, error) {
	dom := strings.ToLower(strings.TrimSpace(step.Domain))
	action := strings.ToLower(strings.TrimSpace(step.Action))
	if action == "" || action == "build" {
		action = "export"
	}
	if action == "audit" {
		rep, err := a.RunWorkspaceCI(ctx, slug, CIOptions{Domains: []string{dom}})
		if err != nil {
			return nil, err
		}
		if !rep.Passed {
			return nil, fmt.Errorf("build audit step %q failed with %d error(s)", step.ID, rep.ErrorCount)
		}
		return nil, nil
	}
	if action != "export" {
		return nil, domain.InvalidInputError(fmt.Sprintf("unsupported build step action %q (expected: export|audit|build)", step.Action), nil)
	}
	return a.executeDomainExportStep(ctx, slug, wsPath, dom, step)
}

func (a *App) executeDomainExportStep(ctx context.Context, slug, wsPath, dom string, step pipeline.StepSpec) ([]string, error) {
	outDir := ""
	if step.Params != nil {
		outDir = strings.TrimSpace(step.Params["outDir"])
	}
	wfs := workspace.NewLocalFS(wsPath)
	toRel := func(p string) string {
		if filepath.IsAbs(p) {
			if r, err := wfs.Rel(p); err == nil && r != "" {
				return filepath.ToSlash(r)
			}
		}
		return filepath.ToSlash(p)
	}
	switch dom {
	case DomainPalette:
		return a.buildExportPalettes(ctx, slug, wsPath, step, outDir, toRel)
	case DomainUIChrome:
		return a.buildExportUIChromes(ctx, slug, wsPath, step, outDir, toRel)
	case DomainSprite:
		return a.buildExportSprites(ctx, slug, wsPath, step, outDir, toRel)
	case DomainTileset:
		return a.buildExportTilesets(ctx, slug, wsPath, step, outDir, toRel)
	case DomainTypography:
		return a.buildExportTypography(ctx, slug, wsPath, step, outDir, toRel)
	case DomainAudio:
		return a.buildExportAudio(ctx, slug, wsPath, step, outDir, toRel)
	case DomainPortrait:
		return a.buildExportPortraits(ctx, slug, wsPath, step, outDir, toRel)
	case DomainRecipe:
		return a.buildExportRecipes(ctx, slug, wsPath, step, outDir, toRel)
	default:
		return nil, domain.InvalidInputError("unsupported build step domain: "+dom, nil)
	}
}

func appendWrittenPaths(outputs []string, arts []workspace.WrittenArtifact, toRel func(string) string) []string {
	for _, art := range arts {
		outputs = append(outputs, toRel(art.Path))
	}
	return outputs
}

func (a *App) buildExportPalettes(ctx context.Context, slug, wsPath string, step pipeline.StepSpec, outDir string, toRel func(string) string) ([]string, error) {
	items, err := workspace.ListPalettes(wsPath)
	if err != nil {
		return nil, err
	}
	targets := step.Targets
	if len(targets) == 0 {
		targets = []string{palette.TargetRamp, palette.TargetGodot}
	}
	var outputs []string
	for _, it := range items {
		if step.TargetID != "" && it.ID != step.TargetID {
			continue
		}
		res, eErr := a.ExportPalette(ctx, slug, it.ID, ExportPaletteInput{Targets: targets, OutDir: outDir})
		if eErr != nil {
			return nil, eErr
		}
		outputs = appendWrittenPaths(outputs, res.Artifacts, toRel)
	}
	return outputs, nil
}

func (a *App) buildExportUIChromes(ctx context.Context, slug, wsPath string, step pipeline.StepSpec, outDir string, toRel func(string) string) ([]string, error) {
	items, err := workspace.ListUIChromes(wsPath)
	if err != nil {
		return nil, err
	}
	targets := step.Targets
	if len(targets) == 0 {
		targets = []string{uichrome.TargetPNG, uichrome.TargetGodot}
	}
	var outputs []string
	for _, it := range items {
		if step.TargetID != "" && it.ID != step.TargetID {
			continue
		}
		res, eErr := a.ExportUIChrome(ctx, slug, it.ID, ExportUIChromeInput{Targets: targets, OutDir: outDir})
		if eErr != nil {
			return nil, eErr
		}
		outputs = appendWrittenPaths(outputs, res.Artifacts, toRel)
	}
	return outputs, nil
}

func (a *App) buildExportSprites(ctx context.Context, slug, wsPath string, step pipeline.StepSpec, outDir string, toRel func(string) string) ([]string, error) {
	items, err := workspace.ListSprites(wsPath)
	if err != nil {
		return nil, err
	}
	targets := step.Targets
	if len(targets) == 0 {
		targets = []string{sprite.TargetGodot}
	}
	var outputs []string
	for _, it := range items {
		if step.TargetID != "" && it.ID != step.TargetID {
			continue
		}
		res, eErr := a.ExportSprite(ctx, slug, it.ID, ExportSpriteInput{Targets: targets, OutDir: outDir})
		if eErr != nil {
			return nil, eErr
		}
		outputs = appendWrittenPaths(outputs, res.Artifacts, toRel)
	}
	return outputs, nil
}

func (a *App) buildExportTilesets(ctx context.Context, slug, wsPath string, step pipeline.StepSpec, outDir string, toRel func(string) string) ([]string, error) {
	items, err := workspace.ListTilesets(wsPath)
	if err != nil {
		return nil, err
	}
	targets := step.Targets
	if len(targets) == 0 {
		targets = []string{tileset.TargetGodot}
	}
	var outputs []string
	for _, it := range items {
		if step.TargetID != "" && it.ID != step.TargetID {
			continue
		}
		res, eErr := a.ExportTileset(ctx, slug, it.ID, ExportTilesetInput{Targets: targets, OutDir: outDir})
		if eErr != nil {
			return nil, eErr
		}
		outputs = appendWrittenPaths(outputs, res.Artifacts, toRel)
	}
	return outputs, nil
}

func (a *App) buildExportTypography(ctx context.Context, slug, wsPath string, step pipeline.StepSpec, outDir string, toRel func(string) string) ([]string, error) {
	items, err := workspace.ListTypography(wsPath)
	if err != nil {
		return nil, err
	}
	targets := step.Targets
	if len(targets) == 0 {
		targets = []string{typography.TargetBMFont, typography.TargetGodot}
	}
	var outputs []string
	for _, it := range items {
		if step.TargetID != "" && it.ID != step.TargetID {
			continue
		}
		res, eErr := a.ExportTypography(ctx, slug, it.ID, ExportTypographyInput{Targets: targets, OutDir: outDir})
		if eErr != nil {
			return nil, eErr
		}
		outputs = appendWrittenPaths(outputs, res.Artifacts, toRel)
	}
	return outputs, nil
}

func (a *App) buildExportAudio(ctx context.Context, slug, wsPath string, step pipeline.StepSpec, outDir string, toRel func(string) string) ([]string, error) {
	items, err := workspace.ListAudioPacks(wsPath)
	if err != nil {
		return nil, err
	}
	target := ""
	if len(step.Targets) > 0 {
		target = step.Targets[0]
	}
	var outputs []string
	for _, it := range items {
		if step.TargetID != "" && it.ID != step.TargetID {
			continue
		}
		res, eErr := a.ExportAudioPack(ctx, slug, it.ID, ExportAudioPackInput{Target: target, OutDir: outDir})
		if eErr != nil {
			return nil, eErr
		}
		outputs = appendWrittenPaths(outputs, res.Artifacts, toRel)
	}
	return outputs, nil
}

func (a *App) buildExportPortraits(ctx context.Context, slug, wsPath string, step pipeline.StepSpec, outDir string, toRel func(string) string) ([]string, error) {
	items, err := workspace.ListPortraits(wsPath)
	if err != nil {
		return nil, err
	}
	targets := step.Targets
	if len(targets) == 0 {
		targets = []string{portrait.TargetGodot}
	}
	var outputs []string
	for _, it := range items {
		if step.TargetID != "" && it.ID != step.TargetID {
			continue
		}
		res, eErr := a.ExportPortrait(ctx, slug, it.ID, ExportPortraitInput{Targets: targets, OutDir: outDir})
		if eErr != nil {
			return nil, eErr
		}
		outputs = appendWrittenPaths(outputs, res.Artifacts, toRel)
	}
	return outputs, nil
}

func (a *App) buildExportRecipes(ctx context.Context, slug, wsPath string, step pipeline.StepSpec, outDir string, toRel func(string) string) ([]string, error) {
	items, err := workspace.ListRecipes(wsPath)
	if err != nil {
		return nil, err
	}
	var outputs []string
	for _, it := range items {
		if step.TargetID != "" && it.ID != step.TargetID {
			continue
		}
		res, eErr := a.ExecuteRecipe(ctx, slug, it.ID, ExecuteRecipeInput{OutDir: outDir})
		if eErr != nil {
			return nil, eErr
		}
		for _, out := range res.Outputs {
			if strings.TrimSpace(out.Path) != "" {
				outputs = append(outputs, toRel(out.Path))
			}
		}
	}
	return outputs, nil
}
