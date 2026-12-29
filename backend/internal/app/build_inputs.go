// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain/recipe"
	"github.com/GeWuYou/GForge/internal/pipeline"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func collectStepInputDigests(wsPath string, step pipeline.StepSpec) map[string]string {
	digests := make(map[string]string)
	wfs := workspace.NewLocalFS(wsPath)
	hashFile := func(fullPath string) {
		safe, err := workspace.ResolveSafePath(wsPath, fullPath)
		if err != nil {
			return
		}
		info, sErr := os.Stat(safe) //nolint:gosec // G703: safe is strictly jailed inside wsPath via ResolveSafePath
		if sErr != nil || info.IsDir() {
			return
		}
		raw, err := os.ReadFile(safe) //nolint:gosec // G304,G703: safe is strictly jailed inside wsPath via ResolveSafePath
		if err != nil {
			return
		}
		rel, rErr := wfs.Rel(safe)
		if rErr != nil || rel == "" {
			rel = filepath.ToSlash(safe)
		}
		sum := sha256.Sum256(raw)
		digests[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
	}

	dom := strings.ToLower(strings.TrimSpace(step.Domain))
	if cfg, err := workspace.LoadConfig(wsPath); err == nil {
		digests["gforge.toml#section"] = hashRelevantConfigSection(cfg, dom, step.ID)
		if sb := strings.TrimSpace(cfg.Project.StyleBible); sb != "" {
			hashFile(workspace.ResolveResourcePath(cfg, sb))
		}
	}
	for _, inp := range step.Inputs {
		hashFile(inp)
	}
	collectDomainFileDigests(wsPath, dom, step.TargetID, hashFile)
	return digests
}

func hashRelevantConfigSection(cfg workspace.Config, dom, stepID string) string {
	var stepCfg *workspace.BuildStepConfig
	if cfg.Build != nil {
		for i := range cfg.Build.Steps {
			if strings.TrimSpace(cfg.Build.Steps[i].ID) == strings.TrimSpace(stepID) {
				cp := cfg.Build.Steps[i]
				stepCfg = &cp
				break
			}
		}
	}
	section := struct {
		Engine       string                     `json:"engine"`
		GodotResRoot string                     `json:"godotResRoot,omitempty"`
		StyleBible   string                     `json:"styleBible,omitempty"`
		Provenance   string                     `json:"provenance,omitempty"`
		Theme        string                     `json:"theme,omitempty"`
		ExportsDir   string                     `json:"exportsDir,omitempty"`
		DomainDir    string                     `json:"domainDir,omitempty"`
		StepConfig   *workspace.BuildStepConfig `json:"stepConfig,omitempty"`
	}{
		Engine:       cfg.Project.Engine,
		GodotResRoot: cfg.Project.GodotResRoot,
		StyleBible:   cfg.Project.StyleBible,
		Provenance:   cfg.Project.Provenance,
		Theme:        cfg.Project.Theme,
		ExportsDir:   cfg.Paths.Exports,
		DomainDir:    domainConfigPath(cfg.Paths, dom),
		StepConfig:   stepCfg,
	}
	raw, _ := json.Marshal(section)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func domainConfigPath(p workspace.PathsConfig, dom string) string {
	switch dom {
	case DomainPalette:
		return p.Palettes
	case DomainUIChrome:
		return p.UIChrome
	case DomainSprite:
		return p.Sprites
	case DomainTileset:
		return p.Tilesets
	case DomainTypography:
		return p.Typography
	case DomainAudio:
		return p.Audio
	case DomainPortrait:
		return p.Portraits
	case DomainMediaQA:
		return p.Vfx + "|" + p.Trailers
	case DomainRecipe:
		return workspace.DefaultRecipesDir
	default:
		return ""
	}
}

func collectDomainFileDigests(wsPath, dom, targetID string, hashFile func(string)) {
	cfg, _ := workspace.LoadConfig(wsPath)
	resolveRef := func(raw string) string {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return ""
		}
		if idx := strings.Index(trimmed, "::"); idx > 0 {
			trimmed = strings.TrimSpace(trimmed[:idx])
		}
		return workspace.ResolveResourcePath(cfg, trimmed)
	}

	switch dom {
	case DomainPalette:
		collectPaletteInputDigests(wsPath, targetID, hashFile)
	case DomainUIChrome:
		collectUIChromeInputDigests(wsPath, targetID, hashFile)
	case DomainSprite:
		collectSpriteInputDigests(wsPath, targetID, hashFile)
	case DomainTileset:
		collectTilesetInputDigests(wsPath, targetID, resolveRef, hashFile)
	case DomainTypography:
		collectTypographyInputDigests(wsPath, targetID, resolveRef, hashFile)
	case DomainAudio:
		collectAudioInputDigests(wsPath, targetID, resolveRef, hashFile)
	case DomainPortrait:
		collectPortraitInputDigests(wsPath, targetID, hashFile)
	case DomainMediaQA:
		collectMediaQAInputDigests(wsPath, targetID, resolveRef, hashFile)
	case DomainRecipe:
		collectRecipeInputDigests(wsPath, targetID, resolveRef, hashFile)
	}
}

func collectPaletteInputDigests(wsPath, targetID string, hashFile func(string)) {
	items, _ := workspace.ListPalettes(wsPath)
	for _, it := range items {
		if targetID == "" || it.ID == targetID {
			hashFile(it.FilePath)
		}
	}
}

func collectUIChromeInputDigests(wsPath, targetID string, hashFile func(string)) {
	items, _ := workspace.ListUIChromes(wsPath)
	for _, it := range items {
		if targetID != "" && it.ID != targetID {
			continue
		}
		hashFile(it.FilePath)
		spec, _, err := workspace.LoadUIChrome(wsPath, it.ID)
		if err != nil || spec.PaletteRef == nil || strings.TrimSpace(spec.PaletteRef.PaletteID) == "" {
			continue
		}
		if _, palPath, pErr := workspace.LoadPalette(wsPath, spec.PaletteRef.PaletteID); pErr == nil {
			hashFile(palPath)
		}
	}
}

func collectSpriteInputDigests(wsPath, targetID string, hashFile func(string)) {
	items, _ := workspace.ListSprites(wsPath)
	for _, it := range items {
		if targetID != "" && it.ID != targetID {
			continue
		}
		hashFile(it.FilePath)
		if it.MetaPath != "" {
			hashFile(it.MetaPath)
		}
	}
}

func collectTilesetInputDigests(wsPath, targetID string, resolveRef func(string) string, hashFile func(string)) {
	items, _ := workspace.ListTilesets(wsPath)
	for _, it := range items {
		if targetID != "" && it.ID != targetID {
			continue
		}
		hashFile(it.FilePath)
		if p := resolveRef(it.Spec.TexturePath); p != "" {
			hashFile(p)
		}
	}
}

func collectTypographyInputDigests(wsPath, targetID string, resolveRef func(string) string, hashFile func(string)) {
	items, _ := workspace.ListTypography(wsPath)
	typoDir, _ := workspace.ResolveTypographyDir(wsPath)
	hashTypoRef := func(specID, raw string) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return
		}
		if p := resolveRef(trimmed); p != "" {
			hashFile(p)
		}
		if typoDir != "" && !filepath.IsAbs(trimmed) {
			hashFile(filepath.Join(typoDir, trimmed))
			hashFile(filepath.Join(typoDir, specID, trimmed))
		}
	}
	for _, it := range items {
		if targetID != "" && it.ID != targetID {
			continue
		}
		hashFile(it.FilePath)
		hashTypoRef(it.ID, it.Spec.FontPath)
		for _, fb := range it.Spec.FallbackFontPaths {
			hashTypoRef(it.ID, fb)
		}
		for _, lp := range it.Spec.LocalizationTablePaths {
			hashTypoRef(it.ID, lp)
		}
	}
}

func collectRecipeInputDigests(wsPath, targetID string, resolveRef func(string) string, hashFile func(string)) {
	items, _ := workspace.ListRecipes(wsPath)
	for _, it := range items {
		if targetID != "" && it.ID != targetID {
			continue
		}
		hashFile(it.FilePath)
		for _, n := range it.Spec.Nodes {
			hashRecipeNodeInputs(wsPath, n, resolveRef, hashFile)
		}
	}
}

func hashRecipeNodeInputs(wsPath string, n recipe.RecipeNode, resolveRef func(string) string, hashFile func(string)) {
	switch n.Op {
	case recipe.OpSourceImage:
		raw, _ := n.Params["path"].(string)
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return
		}
		if sid, hasPrefix := strings.CutPrefix(trimmed, "sprite:"); hasPrefix {
			if _, _, spPath, err := workspace.LoadSprite(wsPath, strings.TrimSpace(sid)); err == nil {
				hashFile(spPath)
			}
			return
		}
		if p := resolveRef(trimmed); p != "" {
			hashFile(p)
		}
	case recipe.OpPaletteRemap:
		raw, _ := n.Params["paletteId"].(string)
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			palID, _, _ := strings.Cut(trimmed, ":")
			if _, palPath, err := workspace.LoadPalette(wsPath, palID); err == nil {
				hashFile(palPath)
			}
		}
	}
}

func collectAudioInputDigests(wsPath, targetID string, resolveRef func(string) string, hashFile func(string)) {
	items, _ := workspace.ListAudioPacks(wsPath)
	audioDir, _ := workspace.ResolveAudioDir(wsPath)
	hashAudioRef := func(raw string) {
		p := resolveRef(raw)
		if p == "" {
			return
		}
		hashFile(p)
		if audioDir != "" && !filepath.IsAbs(p) {
			hashFile(filepath.Join(audioDir, p))
		}
	}
	for _, it := range items {
		if targetID != "" && it.ID != targetID {
			continue
		}
		hashFile(it.FilePath)
		pack, _, err := workspace.LoadAudioPack(wsPath, it.ID)
		if err != nil {
			continue
		}
		for _, cue := range pack.Cues {
			for _, layer := range cue.Layers {
				hashAudioRef(layer.Source)
				for _, vs := range layer.VariantSources {
					hashAudioRef(vs)
				}
			}
		}
	}
}

func collectPortraitInputDigests(wsPath, targetID string, hashFile func(string)) {
	items, _ := workspace.ListPortraits(wsPath)
	portraitsDir, _ := workspace.ResolvePortraitsDir(wsPath)
	for _, it := range items {
		if targetID != "" && it.ID != targetID {
			continue
		}
		hashFile(it.FilePath)
		if portraitsDir == "" {
			continue
		}
		for _, layer := range it.Spec.Layers {
			lid := strings.TrimSpace(layer.ID)
			if lid == "" || strings.ContainsAny(lid, `/\`) || lid == "." || lid == ".." {
				continue
			}
			for _, baseDir := range []string{
				filepath.Join(portraitsDir, it.ID, "layers"),
				filepath.Join(portraitsDir, it.ID),
				portraitsDir,
			} {
				for _, ext := range []string{".png", ".webp"} {
					hashFile(filepath.Join(baseDir, lid+ext))
				}
			}
		}
	}
}

func collectMediaQAInputDigests(wsPath, targetID string, resolveRef func(string) string, hashFile func(string)) {
	vfxItems, _ := workspace.ListVfxManifests(wsPath)
	for _, it := range vfxItems {
		if targetID != "" && it.ID != targetID {
			continue
		}
		hashFile(it.FilePath)
		manifest, _, _, err := workspace.LoadVfxManifest(wsPath, it.ID)
		if err != nil {
			continue
		}
		for _, sp := range manifest.Specimens {
			if p := resolveRef(sp.Path); p != "" {
				hashFile(p)
			}
			if gp := resolveRef(sp.GoldenPath); gp != "" {
				hashFile(gp)
			}
		}
	}
	trailerItems, _ := workspace.ListTrailerManifests(wsPath)
	for _, it := range trailerItems {
		if targetID != "" && it.ID != targetID {
			continue
		}
		hashFile(it.FilePath)
		manifest, _, err := workspace.LoadTrailerManifest(wsPath, it.ID)
		if err != nil {
			continue
		}
		for _, deliv := range manifest.Deliverables {
			if p := resolveRef(deliv.Path); p != "" {
				hashFile(p)
			}
		}
	}
}
