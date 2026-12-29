// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/recipe"
)

// DefaultRecipesDir is the default workspace-relative directory storing non-destructive recipe graphs.
const DefaultRecipesDir = ".gforge/recipes"

const recipeFileSuffix = ".recipe.json"

// RecipeFileInfo summarizes one persisted recipe transform graph discovered in a workspace.
type RecipeFileInfo struct {
	ID          string
	Name        string
	Description string
	NodeCount   int
	EdgeCount   int
	FilePath    string
	Spec        recipe.RecipeGraphSpec
}

// ResolveRecipesDir returns the symlink-safe absolute directory storing recipe graphs.
func ResolveRecipesDir(root string) (string, error) {
	return ResolveSafePath(root, DefaultRecipesDir)
}

// ListRecipes scans <root>/.gforge/recipes for schema-valid *.recipe.json files.
func ListRecipes(root string) ([]RecipeFileInfo, error) {
	items, _, err := ListRecipesWithWarnings(root)
	return items, err
}

// ListRecipesWithWarnings scans the recipes directory and collects warnings for invalid files.
func ListRecipesWithWarnings(root string) ([]RecipeFileInfo, []string, error) {
	dir, err := ResolveRecipesDir(root)
	if err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []RecipeFileInfo{}, nil, nil
		}
		return nil, nil, fmt.Errorf("read recipes dir: %w", err)
	}
	validator, err := NewValidator()
	if err != nil {
		return nil, nil, err
	}
	out := make([]RecipeFileInfo, 0, len(entries))
	var warnings []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), recipeFileSuffix) {
			continue
		}
		fullPath, pErr := ResolveSafePath(root, filepath.Join(dir, entry.Name()))
		if pErr != nil {
			warnings = append(warnings, fmt.Sprintf("recipe %s: %v", entry.Name(), pErr))
			continue
		}
		spec, rErr := readRecipeFile(fullPath, validator)
		if rErr != nil {
			warnings = append(warnings, fmt.Sprintf("recipe %s: %v", entry.Name(), rErr))
			continue
		}
		out = append(out, RecipeFileInfo{
			ID:          spec.ID,
			Name:        spec.Name,
			Description: spec.Description,
			NodeCount:   len(spec.Nodes),
			EdgeCount:   len(spec.Edges),
			FilePath:    fullPath,
			Spec:        spec,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, warnings, nil
}

// LoadRecipe reads, schema-validates, and returns a single recipe graph by ID.
func LoadRecipe(root, id string) (recipe.RecipeGraphSpec, string, error) {
	if !validPaletteIDPattern.MatchString(id) {
		return recipe.RecipeGraphSpec{}, "", domain.InvalidInputError(fmt.Sprintf("invalid recipe id %q", id), nil)
	}
	dir, err := ResolveRecipesDir(root)
	if err != nil {
		return recipe.RecipeGraphSpec{}, "", err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(dir, id+recipeFileSuffix))
	if err != nil {
		return recipe.RecipeGraphSpec{}, "", err
	}
	validator, err := NewValidator()
	if err != nil {
		return recipe.RecipeGraphSpec{}, "", err
	}
	spec, err := readRecipeFile(filePath, validator)
	if err != nil {
		return recipe.RecipeGraphSpec{}, "", err
	}
	return spec, filePath, nil
}

// SaveRecipe validates spec against recipe-graph.v1.schema.json and domain graph invariants,
// then atomically writes <root>/.gforge/recipes/<spec.ID>.recipe.json.
func SaveRecipe(root string, spec recipe.RecipeGraphSpec) (string, error) {
	if !validPaletteIDPattern.MatchString(spec.ID) {
		return "", domain.InvalidInputError(fmt.Sprintf("invalid recipe id %q", spec.ID), nil)
	}
	if spec.SchemaVersion == 0 {
		spec.SchemaVersion = 1
	}
	if strings.TrimSpace(spec.Name) == "" {
		spec.Name = spec.ID
	}
	if spec.Nodes == nil {
		spec.Nodes = []recipe.RecipeNode{}
	}
	if spec.Edges == nil {
		spec.Edges = []recipe.RecipeEdge{}
	}
	if spec.Outputs == nil {
		spec.Outputs = []recipe.RecipeOutput{}
	}
	validator, err := NewValidator()
	if err != nil {
		return "", err
	}
	if err := validator.ValidateRecipeGraph(spec); err != nil {
		return "", err
	}
	if _, err := recipe.ValidateGraph(spec); err != nil {
		return "", err
	}
	dir, err := ResolveRecipesDir(root)
	if err != nil {
		return "", err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(dir, spec.ID+recipeFileSuffix))
	if err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal recipe %q: %w", spec.ID, err)
	}
	if err := AtomicWriteFile(filePath, append(raw, '\n'), 0o600); err != nil {
		return "", fmt.Errorf("write recipe %q: %w", spec.ID, err)
	}
	return filePath, nil
}

// DeleteRecipe deletes a managed recipe graph JSON file by ID.
func DeleteRecipe(root, id string) error {
	if !validPaletteIDPattern.MatchString(id) {
		return domain.InvalidInputError(fmt.Sprintf("invalid recipe id %q", id), nil)
	}
	dir, err := ResolveRecipesDir(root)
	if err != nil {
		return err
	}
	filePath, err := ResolveSafePath(root, filepath.Join(dir, id+recipeFileSuffix))
	if err != nil {
		return err
	}
	if err := os.Remove(filePath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return domain.NotFoundError("recipe not found: "+id, nil)
		}
		return err
	}
	return nil
}

func readRecipeFile(filePath string, validator *Validator) (recipe.RecipeGraphSpec, error) {
	// #nosec G304 -- filePath is strictly jailed via ResolveSafePath.
	raw, err := os.ReadFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return recipe.RecipeGraphSpec{}, domain.NotFoundError("recipe file not found", map[string]string{"path": filePath})
		}
		return recipe.RecipeGraphSpec{}, fmt.Errorf("read recipe: %w", err)
	}
	if err := validator.ValidateRecipeGraph(raw); err != nil {
		return recipe.RecipeGraphSpec{}, err
	}
	var spec recipe.RecipeGraphSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return recipe.RecipeGraphSpec{}, domain.InvalidInputError(fmt.Sprintf("unmarshal recipe: %v", err), nil)
	}
	if !validPaletteIDPattern.MatchString(spec.ID) {
		return recipe.RecipeGraphSpec{}, domain.SchemaValidationError("recipe spec missing valid id", nil)
	}
	return spec, nil
}
