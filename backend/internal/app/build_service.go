// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/pipeline"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store/blobstore"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// DefaultBuildCacheRelDir is the workspace-relative content-addressed build cache directory.
const DefaultBuildCacheRelDir = ".gforge/cache/build"

// RunBuildInput configures a deterministic workspace pipeline build run.
type RunBuildInput struct {
	Target  string
	DryRun  bool
	NoCache bool
}

// BuildPlanStepView enriches pipeline.PlanStep with current cache hit status.
type BuildPlanStepView struct {
	Step       pipeline.StepSpec `json:"step"`
	Order      int               `json:"order"`
	CacheKey   string            `json:"cacheKey"`
	InputCount int               `json:"inputCount"`
	Cached     bool              `json:"cached"`
}

// BuildPlanView describes a resolved topological build DAG for a workspace.
type BuildPlanView struct {
	WorkspaceSlug    string              `json:"workspaceSlug"`
	Target           string              `json:"target,omitempty"`
	TopologicalOrder []string            `json:"topologicalOrder"`
	Steps            []BuildPlanStepView `json:"steps"`
}

// BuildRunReport extends pipeline.BuildResult with optional bridge notification status.
type BuildRunReport struct {
	pipeline.BuildResult
	BridgeNotified bool `json:"bridgeNotified,omitempty"`
}

// PlanWorkspaceBuild resolves the deterministic topological build DAG and computes
// SHA-256 content-addressed cache keys and hit predictions for each step.
func (a *App) PlanWorkspaceBuild(ctx context.Context, slugOrPath, target string) (BuildPlanView, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return BuildPlanView{}, err
	}
	plan, cache, err := a.prepareBuildPlan(ctx, ws.Path, target)
	if err != nil {
		return BuildPlanView{}, err
	}
	steps := make([]BuildPlanStepView, 0, len(plan.Steps))
	for _, ps := range plan.Steps {
		_, hit, _ := cache.Lookup(ctx, ps.CacheKey)
		steps = append(steps, BuildPlanStepView{
			Step:       ps.Step,
			Order:      ps.Order,
			CacheKey:   ps.CacheKey,
			InputCount: ps.InputCount,
			Cached:     hit,
		})
	}
	return BuildPlanView{
		WorkspaceSlug:    ws.Slug,
		Target:           plan.Target,
		TopologicalOrder: plan.TopologicalOrder,
		Steps:            steps,
	}, nil
}

// RunWorkspaceBuild executes the deterministic topological build DAG using the
// content-addressed cache under .gforge/cache/build/ (with optional remote BlobStore CAS sync).
func (a *App) RunWorkspaceBuild(ctx context.Context, slugOrPath string, in RunBuildInput) (BuildRunReport, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return BuildRunReport{}, err
	}
	plan, cache, err := a.prepareBuildPlan(ctx, ws.Path, in.Target)
	if err != nil {
		return BuildRunReport{}, err
	}

	runner := pipeline.NewRunner(cache)
	toolVer := firstNonEmpty(a.build.Version, "dev")
	res, err := runner.Execute(ctx, plan, pipeline.RunOptions{
		WorkspaceSlug: ws.Slug,
		OutRoot:       ws.Path,
		ToolVersion:   toolVer,
		DryRun:        in.DryRun,
		NoCache:       in.NoCache,
		InputDigests: func(_ context.Context, step pipeline.StepSpec) (map[string]string, error) {
			return collectStepInputDigests(ws.Path, step), nil
		},
	}, func(stepCtx context.Context, step pipeline.StepSpec) (map[string][]byte, error) {
		relPaths, execErr := a.executeBuildStep(stepCtx, ws.Slug, ws.Path, step)
		if execErr != nil {
			return nil, execErr
		}
		return readProducedArtifacts(ws.Path, relPaths)
	})
	if err != nil {
		return BuildRunReport{}, err
	}

	report := BuildRunReport{BuildResult: res}
	if !in.DryRun && res.Passed && len(res.Artifacts) > 0 {
		report.BridgeNotified = a.notifyBridge(ctx, ws.Path, ws.Slug, "build", res.Artifacts)
		a.PublishTopics(ctx, realtime.TopicWorkspace)
	}
	return report, nil
}

func readProducedArtifacts(wsPath string, relPaths []string) (map[string][]byte, error) {
	out := make(map[string][]byte, len(relPaths))
	for _, rel := range relPaths {
		clean := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(rel)), "/")
		if clean == "" || clean == "." {
			continue
		}
		safe, err := workspace.ResolveSafePath(wsPath, clean)
		if err != nil {
			return nil, err
		}
		// #nosec G304 -- safe is strictly jailed inside wsPath.
		data, err := os.ReadFile(safe)
		if err != nil {
			return nil, err
		}
		out[clean] = data
	}
	return out, nil
}

func (a *App) prepareBuildPlan(ctx context.Context, wsPath, target string) (pipeline.Plan, *pipeline.Cache, error) {
	cfg, _ := workspace.LoadConfig(wsPath)
	steps := resolveBuildSteps(wsPath, cfg)
	plan, err := pipeline.BuildPlan(steps, strings.TrimSpace(target))
	if err != nil {
		return pipeline.Plan{}, nil, err
	}

	toolVer := firstNonEmpty(a.build.Version, "dev")
	for i := range plan.Steps {
		digests := collectStepInputDigests(wsPath, plan.Steps[i].Step)
		plan.Steps[i].InputCount = len(digests)
		sv := firstNonEmpty(plan.Steps[i].Step.ToolVersion, toolVer)
		plan.Steps[i].CacheKey = pipeline.ComputeCacheKey(plan.Steps[i].Step, digests, sv)
	}

	cacheRel := DefaultBuildCacheRelDir
	var remoteCAS pipeline.RemoteCAS
	if cfg.Build != nil {
		if strings.TrimSpace(cfg.Build.CacheDir) != "" {
			cacheRel = strings.TrimSpace(cfg.Build.CacheDir)
		}
		if cfg.Build.RemoteCAS {
			if bs, _, bsErr := a.OpenBlobStore(ctx, wsPath, ""); bsErr == nil {
				remoteCAS = &blobStoreCASAdapter{bs: bs}
			}
		}
	}
	cacheDir, err := workspace.ResolveSafePath(wsPath, cacheRel)
	if err != nil {
		return pipeline.Plan{}, nil, err
	}
	return plan, pipeline.NewCache(cacheDir, remoteCAS), nil
}

func resolveBuildSteps(wsPath string, cfg workspace.Config) []pipeline.StepSpec {
	if cfg.Build != nil && len(cfg.Build.Steps) > 0 {
		steps := make([]pipeline.StepSpec, 0, len(cfg.Build.Steps))
		for _, s := range cfg.Build.Steps {
			steps = append(steps, pipeline.StepSpec{
				ID:          s.ID,
				Domain:      s.Domain,
				Action:      s.Action,
				TargetID:    s.TargetID,
				DependsOn:   append([]string(nil), s.DependsOn...),
				Inputs:      append([]string(nil), s.Inputs...),
				Outputs:     append([]string(nil), s.Outputs...),
				Targets:     append([]string(nil), s.Targets...),
				Params:      s.Params,
				ToolVersion: s.ToolVersion,
			})
		}
		return steps
	}

	present := make(map[string]bool)
	if items, err := workspace.ListPalettes(wsPath); err == nil && len(items) > 0 {
		present[DomainPalette] = true
	}
	if items, err := workspace.ListUIChromes(wsPath); err == nil && len(items) > 0 {
		present[DomainUIChrome] = true
	}
	if items, err := workspace.ListSprites(wsPath); err == nil && len(items) > 0 {
		present[DomainSprite] = true
	}
	if items, err := workspace.ListTilesets(wsPath); err == nil && len(items) > 0 {
		present[DomainTileset] = true
	}
	if items, err := workspace.ListTypography(wsPath); err == nil && len(items) > 0 {
		present[DomainTypography] = true
	}
	if items, err := workspace.ListAudioPacks(wsPath); err == nil && len(items) > 0 {
		present[DomainAudio] = true
	}
	if items, err := workspace.ListPortraits(wsPath); err == nil && len(items) > 0 {
		present[DomainPortrait] = true
	}
	return pipeline.DefaultWorkspaceSteps(present)
}

func collectStepInputDigests(wsPath string, step pipeline.StepSpec) map[string]string {
	digests := make(map[string]string)
	wfs := workspace.NewLocalFS(wsPath)
	hashFile := func(fullPath string) {
		safe, err := workspace.ResolveSafePath(wsPath, fullPath)
		if err != nil {
			return
		}
		// #nosec G304 -- safe is strictly jailed inside wsPath.
		raw, err := os.ReadFile(safe)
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

	if cfgPath, err := workspace.ResolveSafePath(wsPath, workspace.ConfigFileName); err == nil {
		hashFile(cfgPath)
	}
	for _, inp := range step.Inputs {
		hashFile(inp)
	}
	collectDomainFileDigests(wsPath, step.Domain, step.TargetID, hashFile)
	return digests
}

func collectDomainFileDigests(wsPath, dom, targetID string, hashFile func(string)) {
	for _, path := range domainInputFiles(wsPath, strings.ToLower(strings.TrimSpace(dom)), targetID) {
		hashFile(path)
	}
}

func domainInputFiles(wsPath, dom, targetID string) []string {
	match := func(id string) bool { return targetID == "" || id == targetID }
	switch dom {
	case DomainPalette:
		items, err := workspace.ListPalettes(wsPath)
		return collectPaths(items, err, func(it workspace.PaletteFileInfo) []string { return matchFile(match(it.ID), it.FilePath) })
	case DomainUIChrome:
		items, err := workspace.ListUIChromes(wsPath)
		return collectPaths(items, err, func(it workspace.UIChromeFileInfo) []string { return matchFile(match(it.ID), it.FilePath) })
	case DomainSprite:
		items, err := workspace.ListSprites(wsPath)
		return collectPaths(items, err, func(it workspace.SpriteFileInfo) []string { return matchSpriteFiles(match(it.ID), it) })
	case DomainTileset:
		items, err := workspace.ListTilesets(wsPath)
		return collectPaths(items, err, func(it workspace.TilesetFileInfo) []string { return matchFile(match(it.ID), it.FilePath) })
	case DomainTypography:
		items, err := workspace.ListTypography(wsPath)
		return collectPaths(items, err, func(it workspace.TypographyFileInfo) []string { return matchFile(match(it.ID), it.FilePath) })
	case DomainAudio:
		items, err := workspace.ListAudioPacks(wsPath)
		return collectPaths(items, err, func(it workspace.AudioPackFileInfo) []string { return matchFile(match(it.ID), it.FilePath) })
	case DomainPortrait:
		items, err := workspace.ListPortraits(wsPath)
		return collectPaths(items, err, func(it workspace.PortraitFileInfo) []string { return matchFile(match(it.ID), it.FilePath) })
	default:
		return nil
	}
}

func matchFile(ok bool, p string) []string {
	if !ok {
		return nil
	}
	return []string{p}
}

func matchSpriteFiles(ok bool, it workspace.SpriteFileInfo) []string {
	if !ok {
		return nil
	}
	if it.MetaPath != "" {
		return []string{it.FilePath, it.MetaPath}
	}
	return []string{it.FilePath}
}

func collectPaths[T any](items []T, err error, extract func(T) []string) []string {
	if err != nil {
		return nil
	}
	var out []string
	for _, it := range items {
		out = append(out, extract(it)...)
	}
	return out
}

type blobStoreCASAdapter struct {
	bs blobstore.BlobStore
}

func (b *blobStoreCASAdapter) Put(ctx context.Context, data []byte, filename, mimeType string) (string, error) {
	meta, err := b.bs.Put(ctx, data, filename, mimeType)
	if err != nil {
		return "", err
	}
	return meta.SHA256, nil
}

func (b *blobStoreCASAdapter) Get(ctx context.Context, sha string) ([]byte, bool, error) {
	rc, _, err := b.bs.Open(ctx, sha)
	if err != nil {
		return nil, false, nil
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(rc)
	if err != nil {
		return nil, false, err
	}
	return data, true, nil
}
