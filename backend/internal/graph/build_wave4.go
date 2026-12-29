// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package graph

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain/recipe"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func (b *builder) indexTypography() map[string]string {
	filesByTypo := make(map[string]string)
	items, err := workspace.ListTypography(b.root)
	if err != nil {
		return filesByTypo
	}
	typoDir, _ := workspace.ResolveTypographyDir(b.root)
	for _, ty := range items {
		nodeID := "typography:" + ty.ID
		specRel := b.relPath(ty.FilePath)
		b.addNode(Node{
			ID:     nodeID,
			Kind:   "spec",
			Domain: "typography",
			Name:   ty.Name,
			Path:   specRel,
		})
		filesByTypo[ty.ID] = ty.FilePath

		if fp := strings.TrimSpace(ty.Spec.FontPath); fp != "" {
			b.indexTypographyFileRef(typoDir, ty.ID, nodeID, specRel, fp, "font", RelFontToTypography, "GRAPH_MISSING_FONT")
		}
		for _, fb := range ty.Spec.FallbackFontPaths {
			if trimmed := strings.TrimSpace(fb); trimmed != "" {
				b.indexTypographyFileRef(typoDir, ty.ID, nodeID, specRel, trimmed, "font", RelFontToTypography, "GRAPH_MISSING_FONT")
			}
		}
		for _, lp := range ty.Spec.LocalizationTablePaths {
			if trimmed := strings.TrimSpace(lp); trimmed != "" {
				b.indexTypographyFileRef(typoDir, ty.ID, nodeID, specRel, trimmed, "l10n", RelL10nToTypography, "GRAPH_MISSING_L10N")
			}
		}
	}
	return filesByTypo
}

func (b *builder) indexTypographyFileRef(typoDir, specID, targetNodeID, specRel, rawPath, kind, relation, issueCode string) {
	resolved, ok := resolveExistingCandidate(b.root,
		filepath.FromSlash(rawPath),
		filepath.Join(typoDir, filepath.FromSlash(rawPath)),
		filepath.Join(typoDir, specID, filepath.FromSlash(rawPath)),
	)
	refPath := filepath.ToSlash(rawPath)
	if ok {
		refPath = b.relPath(resolved)
	}
	refNodeID := kind + ":" + refPath
	b.addNode(Node{ID: refNodeID, Kind: kind, Domain: "typography", Name: filepath.Base(refPath), Path: refPath})
	reason := ""
	if !ok {
		reason = fmt.Sprintf("typography %s file %q not found", kind, rawPath)
		b.brokenRefs = append(b.brokenRefs, Issue{
			Code: issueCode, Severity: "error", Domain: "typography",
			SourceID: refNodeID, TargetID: targetNodeID, Path: specRel, Message: reason,
		})
	}
	b.edges = append(b.edges, Edge{
		From: refNodeID, To: targetNodeID, Relation: relation, Broken: !ok, Reason: reason,
	})
}

func (b *builder) indexRecipes(palBiomes map[string]map[string]struct{}, spriteFiles map[string]string) map[string]string {
	filesByRecipe := make(map[string]string)
	items, err := workspace.ListRecipes(b.root)
	if err != nil {
		return filesByRecipe
	}
	for _, rc := range items {
		nodeID := "recipe:" + rc.ID
		specRel := b.relPath(rc.FilePath)
		b.addNode(Node{
			ID:     nodeID,
			Kind:   "spec",
			Domain: "recipe",
			Name:   rc.Name,
			Path:   specRel,
		})
		filesByRecipe[rc.ID] = rc.FilePath
		for _, n := range rc.Spec.Nodes {
			switch n.Op {
			case recipe.OpSourceImage:
				if raw, ok := n.Params["path"].(string); ok && strings.TrimSpace(raw) != "" {
					b.indexRecipeSourceRef(nodeID, specRel, strings.TrimSpace(raw), spriteFiles)
				}
			case recipe.OpPaletteRemap:
				if raw, ok := n.Params["paletteId"].(string); ok && strings.TrimSpace(raw) != "" {
					b.indexRecipePaletteRef(nodeID, specRel, strings.TrimSpace(raw), palBiomes)
				}
			}
		}
	}
	return filesByRecipe
}

func (b *builder) indexRecipeSourceRef(recipeNodeID, specRel, rawPath string, spriteFiles map[string]string) {
	if sid, hasPrefix := strings.CutPrefix(rawPath, "sprite:"); hasPrefix {
		cleanID := strings.TrimSpace(sid)
		spNodeID := "sprite:" + cleanID
		_, exists := spriteFiles[cleanID]
		reason := ""
		if !exists {
			reason = fmt.Sprintf("recipe source sprite %q not found", cleanID)
			b.brokenRefs = append(b.brokenRefs, Issue{
				Code: "GRAPH_MISSING_RECIPE_SOURCE", Severity: "error", Domain: "recipe",
				SourceID: spNodeID, TargetID: recipeNodeID, Path: specRel, Message: reason,
			})
		}
		b.edges = append(b.edges, Edge{
			From: spNodeID, To: recipeNodeID, Relation: RelSourceToRecipe, Broken: !exists, Reason: reason,
		})
		return
	}

	resolved, ok := resolveExistingCandidate(b.root, filepath.FromSlash(rawPath))
	if !ok && !strings.ContainsAny(rawPath, `/\.`) {
		if _, isSprite := spriteFiles[rawPath]; isSprite {
			b.edges = append(b.edges, Edge{
				From: "sprite:" + rawPath, To: recipeNodeID, Relation: RelSourceToRecipe,
			})
			return
		}
	}
	mediaPath := filepath.ToSlash(rawPath)
	if ok {
		mediaPath = b.relPath(resolved)
	}
	mediaNodeID := "media:" + mediaPath
	b.addNode(Node{ID: mediaNodeID, Kind: "media", Domain: "recipe", Name: filepath.Base(mediaPath), Path: mediaPath})
	reason := ""
	if !ok {
		reason = fmt.Sprintf("recipe source image %q not found", rawPath)
		b.brokenRefs = append(b.brokenRefs, Issue{
			Code: "GRAPH_MISSING_RECIPE_SOURCE", Severity: "error", Domain: "recipe",
			SourceID: mediaNodeID, TargetID: recipeNodeID, Path: specRel, Message: reason,
		})
	}
	b.edges = append(b.edges, Edge{
		From: mediaNodeID, To: recipeNodeID, Relation: RelSourceToRecipe, Broken: !ok, Reason: reason,
	})
}

func (b *builder) indexRecipePaletteRef(recipeNodeID, specRel, rawID string, palBiomes map[string]map[string]struct{}) {
	pid, bid, _ := strings.Cut(rawID, ":")
	pid = strings.TrimSpace(pid)
	bid = strings.TrimSpace(bid)
	palNodeID := "palette:" + pid
	biomes, hasPal := palBiomes[pid]
	broken, reason := validatePaletteBiomeRef(pid, bid, biomes, hasPal)
	b.edges = append(b.edges, Edge{
		From: palNodeID, To: recipeNodeID, Relation: RelPaletteToRecipe, Broken: broken, Reason: reason,
	})
	if broken {
		b.brokenRefs = append(b.brokenRefs, Issue{
			Code: "GRAPH_BROKEN_PALETTE_REF", Severity: "error", Domain: "recipe",
			SourceID: palNodeID, TargetID: recipeNodeID, Path: specRel, Message: reason,
		})
	}
}
