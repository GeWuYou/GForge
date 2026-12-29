// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/GeWuYou/GForge/internal/domain/recipe"
)

func TestWorkspaceRecipeCRUDAndSchemaValidation(t *testing.T) {
	root := t.TempDir()

	dir, err := ResolveRecipesDir(root)
	if err != nil {
		t.Fatalf("ResolveRecipesDir: %v", err)
	}
	if filepath.Base(dir) != "recipes" {
		t.Fatalf("unexpected recipes dir: %s", dir)
	}

	// Empty list before any recipes saved.
	empty, err := ListRecipes(root)
	if err != nil || len(empty) != 0 {
		t.Fatalf("expected empty recipes list, got err=%v items=%v", err, empty)
	}

	spec := recipe.SampleRecipeGraph("hero-cleanup", "Hero Cleanup")
	savedPath, err := SaveRecipe(root, spec)
	if err != nil {
		t.Fatalf("SaveRecipe: %v", err)
	}
	if filepath.Base(savedPath) != "hero-cleanup.recipe.json" {
		t.Fatalf("expected .recipe.json filename, got %s", savedPath)
	}

	loaded, loadedPath, err := LoadRecipe(root, "hero-cleanup")
	if err != nil || loadedPath != savedPath {
		t.Fatalf("LoadRecipe: err=%v path=%s", err, loadedPath)
	}
	if loaded.ID != spec.ID || len(loaded.Nodes) != len(spec.Nodes) {
		t.Fatalf("loaded recipe mismatch: %+v", loaded)
	}

	listed, err := ListRecipes(root)
	if err != nil || len(listed) != 1 || listed[0].ID != "hero-cleanup" || listed[0].NodeCount != 5 {
		t.Fatalf("ListRecipes mismatch: err=%v listed=%+v", err, listed)
	}

	// Embedded schema list includes recipe-graph.v1.
	if !slices.Contains(ListEmbeddedSchemas(), "recipe-graph.v1") {
		t.Fatal("expected recipe-graph.v1 in ListEmbeddedSchemas()")
	}

	// Invalid cyclic recipe is rejected by SaveRecipe.
	bad := recipe.RecipeGraphSpec{
		SchemaVersion: 1,
		ID:            "bad-cyc",
		Name:          "Bad Cycle",
		Nodes: []recipe.RecipeNode{
			{ID: "a", Op: recipe.OpFlipMirror},
			{ID: "b", Op: recipe.OpFlipMirror},
		},
		Edges: []recipe.RecipeEdge{
			{From: "a", To: "b"},
			{From: "b", To: "a"},
		},
		Outputs: []recipe.RecipeOutput{},
	}
	if _, err := SaveRecipe(root, bad); err == nil {
		t.Fatal("expected cyclic recipe to be rejected by SaveRecipe")
	}

	// DeleteRecipe removes file cleanly.
	if err := DeleteRecipe(root, "hero-cleanup"); err != nil {
		t.Fatalf("DeleteRecipe: %v", err)
	}
	if _, err := os.Stat(savedPath); !os.IsNotExist(err) {
		t.Fatalf("expected deleted recipe file to be absent, err=%v", err)
	}
	if err := DeleteRecipe(root, "hero-cleanup"); err == nil {
		t.Fatal("expected second DeleteRecipe to return not found")
	}
}
