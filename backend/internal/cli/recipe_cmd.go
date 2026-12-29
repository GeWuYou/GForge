// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain/recipe"
)

func (rt *Runtime) runRecipe(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("recipe requires a subcommand: list|get|show|sample|save|delete|execute|run")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list":
		return rt.runRecipeList(ctx, rest)
	case "get", "show":
		return rt.runRecipeGet(ctx, rest)
	case "sample":
		return rt.runRecipeSample(ctx, rest)
	case "save":
		return rt.runRecipeSave(ctx, rest)
	case "delete":
		return rt.runRecipeDelete(ctx, rest)
	case "execute", "run":
		return rt.runRecipeExecute(ctx, rest)
	default:
		return fmt.Errorf("unknown recipe subcommand %q (expected: list|get|sample|save|delete|execute)", sub)
	}
}

func (rt *Runtime) runRecipeList(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("recipe list", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var items []app.RecipeSummary
	var err error
	if rt.Remote != nil {
		var resp struct {
			Recipes []app.RecipeSummary `json:"recipes"`
		}
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/%s/recipes", url.PathEscape(ws)), nil, &resp)
		items = resp.Recipes
	} else {
		items, err = rt.App.ListRecipes(ctx, ws)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"recipes": items})
	}
	for _, it := range items {
		_, _ = fmt.Fprintf(rt.Stdout, "  %-24s nodes=%d edges=%d outputs=%d  %s\n",
			it.ID, it.NodeCount, it.EdgeCount, it.OutputCount, it.StudioURL)
	}
	return nil
}

func (rt *Runtime) runRecipeGet(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("recipe get", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	pos, err := requirePositionals(fs, args, 1, "recipe get requires <id>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var detail app.RecipeDetail
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/%s/recipes/%s", url.PathEscape(ws), url.PathEscape(pos[0])), nil, &detail)
	} else {
		detail, err = rt.App.GetRecipe(ctx, ws, pos[0])
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Recipe %s (%s) — %d nodes, order=[%s]\nStudio: %s\n",
		detail.Spec.ID, detail.Spec.Name, len(detail.Spec.Nodes), strings.Join(detail.TopologicalOrder, " -> "), detail.StudioURL)
	return err
}

func (rt *Runtime) runRecipeSample(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("recipe sample", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	idFlag := fs.String("id", "starter-sprite-cleanup", "recipe graph ID")
	nameFlag := fs.String("name", "Starter Sprite Cleanup Pipeline", "recipe graph display name")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var detail app.RecipeDetail
	var err error
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/recipes/sample", url.PathEscape(ws)), map[string]any{
			"id":   *idFlag,
			"name": *nameFlag,
		}, &detail)
	} else {
		detail, err = rt.App.CreateSampleRecipe(ctx, ws, *idFlag, *nameFlag)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Created sample recipe %s -> %s (%d nodes)\nStudio: %s\n",
		detail.Spec.ID, detail.FilePath, len(detail.Spec.Nodes), detail.StudioURL)
	return err
}

func (rt *Runtime) runRecipeSave(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("recipe save", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	idFlag := fs.String("id", "", "optional recipe ID override")
	pos, err := requirePositionals(fs, args, 1, "recipe save requires <recipe.json>")
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(pos[0]) //nolint:gosec // G304: explicit CLI file path argument
	if err != nil {
		return err
	}
	var spec recipe.RecipeGraphSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return fmt.Errorf("parse recipe graph spec: %w", err)
	}
	id := firstNonEmptyCLI(*idFlag, spec.ID)
	ws := defaultWorkspaceArg(*wsFlag)
	var detail app.RecipeDetail
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPut, fmt.Sprintf("/api/v1/workspaces/%s/recipes/%s", url.PathEscape(ws), url.PathEscape(id)), spec, &detail)
	} else {
		detail, err = rt.App.SaveRecipe(ctx, ws, id, spec)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Saved recipe %s -> %s (%d nodes)\n", detail.Spec.ID, detail.FilePath, len(detail.Spec.Nodes))
	return err
}

func (rt *Runtime) runRecipeDelete(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("recipe delete", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	pos, err := requirePositionals(fs, args, 1, "recipe delete requires <id>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	if rt.Remote != nil {
		_, err = rt.Remote.DoJSON(ctx, http.MethodDelete, fmt.Sprintf("/api/v1/workspaces/%s/recipes/%s", url.PathEscape(ws), url.PathEscape(pos[0])), nil)
	} else {
		err = rt.App.DeleteRecipe(ctx, ws, pos[0])
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"deleted": true, "id": pos[0]})
	}
	_, err = fmt.Fprintf(rt.Stdout, "Deleted recipe %s\n", pos[0])
	return err
}

func (rt *Runtime) runRecipeExecute(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("recipe execute", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	targetNodeFlag := fs.String("target-node", "", "optional target node ID to evaluate upstream subgraph")
	dryRunFlag := fs.Bool("dry-run", false, "compute topological order and node digests without rendering outputs")
	outFlag := fs.String("out", "", "optional workspace-relative output directory")
	deliverFlag := fs.Bool("deliver", false, "create a clickable Studio delivery link")
	pos, err := requirePositionals(fs, args, 1, "recipe execute requires <id>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	in := app.ExecuteRecipeInput{
		TargetNodeID:   strings.TrimSpace(*targetNodeFlag),
		DryRun:         *dryRunFlag,
		OutDir:         strings.TrimSpace(*outFlag),
		CreateDelivery: *deliverFlag,
	}
	var res app.ExecuteRecipeResult
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/recipes/%s/execute", url.PathEscape(ws), url.PathEscape(pos[0]))
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, ep, map[string]any{
			"targetNodeId":   in.TargetNodeID,
			"dryRun":         in.DryRun,
			"outDir":         in.OutDir,
			"createDelivery": in.CreateDelivery,
		}, &res)
	} else {
		res, err = rt.App.ExecuteRecipe(ctx, ws, pos[0], in)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Recipe %s (dryRun=%v, passed=%v): %d node(s), %d output(s)\n",
		res.RecipeID, res.DryRun, res.Passed, len(res.NodeResults), len(res.Outputs))
	return err
}
