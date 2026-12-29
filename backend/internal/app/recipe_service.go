// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/domain/recipe"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// RecipeSummary summarizes one persisted non-destructive recipe transform graph in a workspace.
type RecipeSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	NodeCount   int    `json:"nodeCount"`
	EdgeCount   int    `json:"edgeCount"`
	OutputCount int    `json:"outputCount"`
	FilePath    string `json:"filePath"`
	StudioURL   string `json:"studioUrl"`
}

// RecipeDetail bundles a validated RecipeGraphSpec with its deterministic Kahn topological order.
type RecipeDetail struct {
	Spec             recipe.RecipeGraphSpec `json:"spec"`
	TopologicalOrder []string               `json:"topologicalOrder"`
	FilePath         string                 `json:"filePath"`
	StudioURL        string                 `json:"studioUrl"`
}

// ExecuteRecipeInput configures targeted subgraph execution, dry-run planning, and output persistence.
type ExecuteRecipeInput struct {
	TargetNodeID   string `json:"targetNodeId,omitempty"`
	DryRun         bool   `json:"dryRun,omitempty"`
	PreviewOnly    bool   `json:"previewOnly,omitempty"`
	OutDir         string `json:"outDir,omitempty"`
	CreateDelivery bool   `json:"createDelivery,omitempty"`
}

// RecipeNodeResultView enriches recipe.NodeExecutionResult with a BlobStore preview URL.
type RecipeNodeResultView struct {
	NodeID     string         `json:"nodeId"`
	Op         string         `json:"op"`
	Digest     string         `json:"digest"`
	Width      int            `json:"width,omitempty"`
	Height     int            `json:"height,omitempty"`
	Skipped    bool           `json:"skipped,omitempty"`
	PreviewURL string         `json:"previewUrl,omitempty"`
	Metadata   map[string]any `json:"metadata,omitempty"`
}

// RecipeOutputArtifactView summarizes one materialized recipe output file and preview URL.
type RecipeOutputArtifactView struct {
	Name       string `json:"name"`
	NodeID     string `json:"nodeId"`
	Format     string `json:"format"`
	SHA256     string `json:"sha256"`
	ByteSize   int    `json:"byteSize"`
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
	Path       string `json:"path,omitempty"`
	PreviewURL string `json:"previewUrl,omitempty"`
}

// ExecuteRecipeResult summarizes non-destructive recipe graph execution, staged previews, and provenance.
type ExecuteRecipeResult struct {
	RecipeID         string                     `json:"recipeId"`
	TargetNodeID     string                     `json:"targetNodeId,omitempty"`
	DryRun           bool                       `json:"dryRun"`
	Passed           bool                       `json:"passed"`
	TopologicalOrder []string                   `json:"topologicalOrder"`
	NodeResults      []RecipeNodeResultView     `json:"nodeResults"`
	Outputs          []RecipeOutputArtifactView `json:"outputs"`
	ProvenancePath   string                     `json:"provenancePath,omitempty"`
	Delivery         *store.DeliveryRecord      `json:"delivery,omitempty"`
}

// ListRecipes lists all persisted recipe transform graphs in a workspace.
func (a *App) ListRecipes(ctx context.Context, slugOrPath string) ([]RecipeSummary, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return nil, err
	}
	files, err := workspace.ListRecipes(ws.Path)
	if err != nil {
		return nil, err
	}
	base := a.StudioBaseURL(ctx)
	out := make([]RecipeSummary, 0, len(files))
	for _, f := range files {
		out = append(out, RecipeSummary{
			ID:          f.ID,
			Name:        f.Name,
			Description: f.Description,
			NodeCount:   f.NodeCount,
			EdgeCount:   f.EdgeCount,
			OutputCount: len(f.Spec.Outputs),
			FilePath:    f.FilePath,
			StudioURL:   assetStudioURL(base, ws.Slug, DomainRecipe, f.ID, ""),
		})
	}
	return out, nil
}

// GetRecipe loads a recipe transform graph and computes its deterministic topological order.
func (a *App) GetRecipe(ctx context.Context, slugOrPath, id string) (RecipeDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return RecipeDetail{}, err
	}
	spec, filePath, err := workspace.LoadRecipe(ws.Path, id)
	if err != nil {
		return RecipeDetail{}, err
	}
	return a.buildRecipeDetail(ctx, ws.Slug, spec, filePath)
}

// SaveRecipe validates and persists a recipe transform graph and publishes SSE invalidations.
func (a *App) SaveRecipe(ctx context.Context, slugOrPath, id string, spec recipe.RecipeGraphSpec) (RecipeDetail, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return RecipeDetail{}, err
	}
	if strings.TrimSpace(id) != "" {
		spec.ID = strings.TrimSpace(id)
	}
	filePath, err := workspace.SaveRecipe(ws.Path, spec)
	if err != nil {
		return RecipeDetail{}, err
	}
	detail, err := a.buildRecipeDetail(ctx, ws.Slug, spec, filePath)
	if err != nil {
		return RecipeDetail{}, err
	}
	a.PublishScoped(ctx, realtime.ScopedScope{
		WorkspaceSlug: ws.Slug, ProjectID: ws.Slug, Domain: DomainRecipe, TargetID: spec.ID,
	}, realtime.TopicRecipe, realtime.TopicWorkspace)
	return detail, nil
}

// DeleteRecipe deletes a recipe transform graph from the workspace.
func (a *App) DeleteRecipe(ctx context.Context, slugOrPath, id string) error {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return err
	}
	if err := workspace.DeleteRecipe(ws.Path, id); err != nil {
		return err
	}
	a.cleanupDeletedAssetState(ctx, ws, DomainRecipe, id)
	a.PublishScoped(ctx, realtime.ScopedScope{
		WorkspaceSlug: ws.Slug, ProjectID: ws.Slug, Domain: DomainRecipe, TargetID: id,
	}, realtime.TopicRecipe, realtime.TopicWorkspace)
	return nil
}

// CreateSampleRecipe generates and saves a schema-valid starter non-destructive sprite cleanup recipe.
func (a *App) CreateSampleRecipe(ctx context.Context, slugOrPath, id, name string) (RecipeDetail, error) {
	spec := recipe.SampleRecipeGraph(id, name)
	return a.SaveRecipe(ctx, slugOrPath, spec.ID, spec)
}

// ExecuteRecipe evaluates a recipe transform graph non-destructively, staging per-node PNG previews
// into the BlobStore and (when !DryRun && !PreviewOnly) atomically writing terminal outputs and updating SOURCE.md.
func (a *App) ExecuteRecipe(ctx context.Context, slugOrPath, id string, in ExecuteRecipeInput) (ExecuteRecipeResult, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return ExecuteRecipeResult{}, err
	}
	spec, _, err := workspace.LoadRecipe(ws.Path, id)
	if err != nil {
		return ExecuteRecipeResult{}, err
	}

	env := buildRecipeExecutionEnv(ws.Path)
	rep, err := recipe.ExecuteGraph(ctx, spec, env, recipe.ExecuteOptions{
		TargetNodeID: strings.TrimSpace(in.TargetNodeID),
		DryRun:       in.DryRun,
	})
	if err != nil {
		return ExecuteRecipeResult{}, err
	}

	nodeViews := make([]RecipeNodeResultView, 0, len(rep.NodeResults))
	for _, nr := range rep.NodeResults {
		prevURL := ""
		if len(nr.PNGBytes) > 0 {
			prevURL, _ = a.PutWorkspaceBlob(ctx, ws.Slug, ws.Path, nr.PNGBytes, fmt.Sprintf("%s_%s.png", spec.ID, nr.NodeID), "image/png")
		}
		nodeViews = append(nodeViews, RecipeNodeResultView{
			NodeID:     nr.NodeID,
			Op:         nr.Op,
			Digest:     nr.Digest,
			Width:      nr.Width,
			Height:     nr.Height,
			Skipped:    nr.Skipped,
			PreviewURL: prevURL,
			Metadata:   nr.Metadata,
		})
	}

	skipDiskWrites := in.DryRun || in.PreviewOnly
	outViews, provPath, writtenPaths, err := a.materializeRecipeOutputs(ctx, ws, spec, in, skipDiskWrites, rep.Outputs)
	if err != nil {
		return ExecuteRecipeResult{}, err
	}

	res := ExecuteRecipeResult{
		RecipeID:         rep.RecipeID,
		TargetNodeID:     rep.TargetNodeID,
		DryRun:           rep.DryRun,
		Passed:           rep.Passed,
		TopologicalOrder: rep.TopologicalOrder,
		NodeResults:      nodeViews,
		Outputs:          outViews,
		ProvenancePath:   provPath,
	}
	if !skipDiskWrites && len(writtenPaths) > 0 {
		if in.CreateDelivery {
			if deliv, dErr := a.CreateDelivery(ctx, CreateDeliveryInput{
				WorkspaceSlug: ws.Slug,
				Domain:        DomainRecipe,
				TargetID:      spec.ID,
				Title:         fmt.Sprintf("Recipe Output: %s", spec.Name),
				Summary:       fmt.Sprintf("Executed %d node(s), wrote %d output(s)", len(nodeViews), len(writtenPaths)),
				ArtifactPaths: writtenPaths,
			}); dErr == nil {
				res.Delivery = &deliv
			}
		}
		a.notifyBridge(ctx, ws.Path, ws.Slug, "export:recipe", writtenPaths)
		a.PublishTopics(ctx, realtime.TopicRecipe, realtime.TopicDelivery)
	}
	return res, nil
}

func (a *App) buildRecipeDetail(ctx context.Context, slug string, spec recipe.RecipeGraphSpec, filePath string) (RecipeDetail, error) {
	order, err := recipe.ValidateGraph(spec)
	if err != nil {
		return RecipeDetail{}, err
	}
	return RecipeDetail{
		Spec:             spec,
		TopologicalOrder: order,
		FilePath:         filePath,
		StudioURL:        assetStudioURL(a.StudioBaseURL(ctx), slug, DomainRecipe, spec.ID, ""),
	}, nil
}

func (a *App) materializeRecipeOutputs(
	ctx context.Context,
	ws store.WorkspaceRecord,
	spec recipe.RecipeGraphSpec,
	in ExecuteRecipeInput,
	skipDiskWrites bool,
	outputs []recipe.GraphOutputArtifact,
) ([]RecipeOutputArtifactView, string, []string, error) {
	outViews := make([]RecipeOutputArtifactView, 0, len(outputs))
	if len(outputs) == 0 {
		return outViews, "", nil, nil
	}

	var absOutDir string
	if !skipDiskWrites {
		outDir := resolveRecipeOutDir(ws.Path, spec.ID, in.OutDir)
		var err error
		absOutDir, err = workspace.ResolveSafePath(ws.Path, outDir)
		if err != nil {
			return nil, "", nil, err
		}
	}

	wfs := workspace.NewLocalFS(ws.Path)
	var provEntries []workspace.ProvenanceEntry
	var writtenPaths []string

	for _, out := range outputs {
		view, prov, writtenPath, err := a.materializeOneRecipeOutput(ctx, ws, wfs, spec.ID, absOutDir, skipDiskWrites, out)
		if err != nil {
			return nil, "", nil, err
		}
		if writtenPath != "" {
			writtenPaths = append(writtenPaths, writtenPath)
			provEntries = append(provEntries, prov)
		}
		outViews = append(outViews, view)
	}

	provPath := ""
	if !skipDiskWrites && len(provEntries) > 0 {
		var pErr error
		provPath, pErr = workspace.UpdateProvenanceEntries(ws.Path, "recipe-exports:"+spec.ID, "Recipe", provEntries)
		if pErr != nil {
			return nil, "", nil, pErr
		}
	}
	return outViews, provPath, writtenPaths, nil
}

func (a *App) materializeOneRecipeOutput(
	ctx context.Context,
	ws store.WorkspaceRecord,
	wfs *workspace.LocalFS,
	recipeID, absOutDir string,
	dryRun bool,
	out recipe.GraphOutputArtifact,
) (RecipeOutputArtifactView, workspace.ProvenanceEntry, string, error) {
	view := RecipeOutputArtifactView{
		Name:     out.Name,
		NodeID:   out.NodeID,
		Format:   out.Format,
		SHA256:   out.SHA256,
		ByteSize: out.ByteSize,
		Width:    out.Width,
		Height:   out.Height,
	}
	if out.Format == "png" && len(out.Data) > 0 {
		view.PreviewURL, _ = a.PutWorkspaceBlob(ctx, ws.Slug, ws.Path, out.Data, filepath.Base(out.Name), "image/png")
	}
	if dryRun || len(out.Data) == 0 {
		return view, workspace.ProvenanceEntry{}, "", nil
	}
	destPath, pErr := workspace.ResolveSafePath(absOutDir, filepath.FromSlash(out.Name))
	if pErr != nil {
		return RecipeOutputArtifactView{}, workspace.ProvenanceEntry{}, "", pErr
	}
	if wErr := workspace.AtomicWriteFile(destPath, out.Data, 0o600); wErr != nil {
		return RecipeOutputArtifactView{}, workspace.ProvenanceEntry{}, "", fmt.Errorf("write recipe output %q: %w", out.Name, wErr)
	}
	relPath := filepath.ToSlash(out.Name)
	if r, rErr := wfs.Rel(destPath); rErr == nil && r != "" {
		relPath = filepath.ToSlash(r)
	}
	view.Path = relPath
	prov := workspace.ProvenanceEntry{
		Target:  out.Format,
		Scope:   recipeID,
		RelPath: relPath,
		SHA256:  out.SHA256,
		Bytes:   len(out.Data),
	}
	return view, prov, relPath, nil
}

func resolveRecipeOutDir(wsPath, recipeID, explicit string) string {
	if trimmed := strings.TrimSpace(explicit); trimmed != "" {
		return trimmed
	}
	if cfg, err := workspace.LoadConfig(wsPath); err == nil && strings.TrimSpace(cfg.Paths.Exports) != "" {
		return filepath.ToSlash(filepath.Join(cfg.Paths.Exports, "recipes", recipeID))
	}
	return filepath.ToSlash(filepath.Join("exports", "gforge", "recipes", recipeID))
}

func buildRecipeExecutionEnv(wsPath string) recipe.ExecutionEnv {
	return recipe.ExecutionEnv{
		LoadImage: func(_ context.Context, relPath string) (image.Image, string, error) {
			return loadRecipeSourceImage(wsPath, relPath)
		},
		LoadPalette: func(_ context.Context, paletteID string) ([]string, error) {
			return loadRecipePaletteColors(wsPath, paletteID)
		},
	}
}

func loadRecipeSourceImage(wsPath, relPath string) (image.Image, string, error) {
	trimmed := strings.TrimSpace(relPath)
	if trimmed == "" {
		return nil, "", domain.InvalidInputError("recipe source image path is required", nil)
	}
	if sid, ok := strings.CutPrefix(trimmed, "sprite:"); ok {
		return loadSpriteForRecipe(wsPath, strings.TrimSpace(sid))
	}

	safe, err := workspace.ResolveSafePath(wsPath, trimmed)
	if err != nil {
		return nil, "", err
	}
	info, statErr := os.Stat(safe) //nolint:gosec // G703: safe is strictly jailed inside wsPath via ResolveSafePath
	if statErr == nil && !info.IsDir() {
		if info.Size() > workspace.MaxSpritePNGBytes {
			return nil, "", domain.InvalidInputError("recipe source PNG exceeds 16 MiB limit", nil)
		}
		// #nosec G304,G703 -- safe is strictly jailed inside wsPath.
		raw, rErr := os.ReadFile(safe)
		if rErr != nil {
			return nil, "", domain.InvalidInputError(fmt.Sprintf("read recipe source %q: %v", trimmed, rErr), nil)
		}
		img, dErr := sprite.DecodePNG(raw)
		if dErr != nil {
			return nil, "", domain.InvalidInputError(fmt.Sprintf("decode recipe source %q: %v", trimmed, dErr), nil)
		}
		sum := sha256.Sum256(raw)
		return img, hex.EncodeToString(sum[:]), nil
	}

	if !strings.ContainsAny(trimmed, `/\.`) {
		if img, dig, sErr := loadSpriteForRecipe(wsPath, trimmed); sErr == nil {
			return img, dig, nil
		}
	}
	return nil, "", domain.NotFoundError("recipe source image not found: "+trimmed, nil)
}

func loadSpriteForRecipe(wsPath, spriteID string) (image.Image, string, error) {
	pngBytes, _, _, err := workspace.LoadSprite(wsPath, spriteID)
	if err != nil {
		return nil, "", err
	}
	img, err := sprite.DecodePNG(pngBytes)
	if err != nil {
		return nil, "", domain.InvalidInputError(fmt.Sprintf("decode sprite %q: %v", spriteID, err), nil)
	}
	sum := sha256.Sum256(pngBytes)
	return img, hex.EncodeToString(sum[:]), nil
}

func loadRecipePaletteColors(wsPath, rawID string) ([]string, error) {
	palID, biomeFilter, _ := strings.Cut(strings.TrimSpace(rawID), ":")
	spec, _, err := workspace.LoadPalette(wsPath, strings.TrimSpace(palID))
	if err != nil {
		return nil, err
	}
	synth := palette.SynthesizeTheme(spec)
	synthByBiome := make(map[string]palette.SynthesizedBiome, len(synth))
	for _, sb := range synth {
		synthByBiome[sb.BiomeID] = sb
	}
	seen := make(map[string]struct{})
	var colors []string
	for _, bio := range spec.Biomes {
		if biomeFilter != "" && bio.ID != biomeFilter {
			continue
		}
		sb := synthByBiome[bio.ID]
		for _, nr := range bio.Anchors.OrderedRoles() {
			for _, stop := range sb.Ramps[nr.Role] {
				hexCode := strings.ToUpper(strings.TrimSpace(stop.Hex))
				if hexCode == "" {
					continue
				}
				if _, dup := seen[hexCode]; dup {
					continue
				}
				seen[hexCode] = struct{}{}
				colors = append(colors, hexCode)
			}
		}
	}
	if len(colors) == 0 {
		return nil, domain.NotFoundError(fmt.Sprintf("palette %q contains no matching colors", rawID), nil)
	}
	return colors, nil
}
