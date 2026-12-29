// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package pipeline

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
)

// Pipeline step execution status constants.
const (
	StatusPlanned  = "planned"
	StatusCached   = "cached"
	StatusExecuted = "executed"
	StatusFailed   = "failed"
	StatusSkipped  = "skipped"
)

// StepExecutionResult captures the outcome of running or replaying one pipeline step.
type StepExecutionResult struct {
	StepID     string   `json:"stepId"`
	Domain     string   `json:"domain"`
	Action     string   `json:"action"`
	Status     string   `json:"status"`
	CacheKey   string   `json:"cacheKey"`
	Error      string   `json:"error,omitempty"`
	Cached     bool     `json:"cached"`
	DurationMs int64    `json:"durationMs"`
	Artifacts  []string `json:"artifacts,omitempty"`
}

// BuildResult summarizes an entire pipeline Runner.Execute invocation.
type BuildResult struct {
	WorkspaceSlug string                `json:"workspaceSlug"`
	DryRun        bool                  `json:"dryRun"`
	NoCache       bool                  `json:"noCache"`
	Passed        bool                  `json:"passed"`
	StepsTotal    int                   `json:"stepsTotal"`
	CacheHits     int                   `json:"cacheHits"`
	Executed      int                   `json:"executed"`
	Skipped       int                   `json:"skipped"`
	DurationMs    int64                 `json:"durationMs"`
	Steps         []StepExecutionResult `json:"steps"`
	Artifacts     []string              `json:"artifacts"`
}

// RunOptions configures Runner.Execute behavior.
type RunOptions struct {
	WorkspaceSlug         string
	OutRoot               string
	ToolVersion           string
	DryRun                bool
	NoCache               bool
	OutputsAlreadyWritten bool
	InputDigests          func(ctx context.Context, step StepSpec) (map[string]string, error)
	ProvenanceForStep     func(step StepSpec, artifacts map[string][]byte) []ProvenanceBlock
}

// StepExecFunc runs a single uncached pipeline step and returns its produced relPath->bytes outputs.
type StepExecFunc func(ctx context.Context, step StepSpec) (map[string][]byte, error)

// Runner executes validated pipeline Plans using an optional content-addressed Cache.
type Runner struct {
	Cache *Cache
}

// NewRunner creates a Runner backed by cache (may be nil for uncached execution).
func NewRunner(cache *Cache) *Runner {
	return &Runner{Cache: cache}
}

// Execute runs plan in topological order, handling --dry-run, --no-cache, cache hits with
// atomic materialization, cache misses with execution + CAS storage, and remote CAS sync.
func (r *Runner) Execute(ctx context.Context, plan Plan, opts RunOptions, execFn StepExecFunc) (BuildResult, error) {
	started := time.Now()
	res := BuildResult{
		WorkspaceSlug: opts.WorkspaceSlug,
		DryRun:        opts.DryRun,
		NoCache:       opts.NoCache,
		StepsTotal:    len(plan.Steps),
		Steps:         make([]StepExecutionResult, 0, len(plan.Steps)),
		Artifacts:     make([]string, 0),
	}

	stepKeys := make(map[string]string, len(plan.Steps))
	for _, ps := range plan.Steps {
		if err := ctx.Err(); err != nil {
			res.DurationMs = time.Since(started).Milliseconds()
			return res, err
		}
		stepRes, err := r.executeOneStep(ctx, ps.Step, stepKeys, opts, execFn)
		res.Steps = append(res.Steps, stepRes)
		res.Artifacts = append(res.Artifacts, stepRes.Artifacts...)
		if err != nil {
			res.DurationMs = time.Since(started).Milliseconds()
			return res, err
		}
		stepKeys[ps.Step.ID] = stepRes.CacheKey
		switch stepRes.Status {
		case StatusCached:
			res.CacheHits++
		case StatusExecuted:
			res.Executed++
		case StatusPlanned, StatusSkipped:
			res.Skipped++
		}
	}

	res.Passed = true
	res.DurationMs = time.Since(started).Milliseconds()
	return res, nil
}

func (r *Runner) executeOneStep(ctx context.Context, step StepSpec, depKeys map[string]string, opts RunOptions, execFn StepExecFunc) (StepExecutionResult, error) {
	t0 := time.Now()
	cacheKey, err := computeStepCacheKey(ctx, step, depKeys, opts)
	if err != nil {
		return failedStepResult(step, "", t0, err), err
	}
	if opts.DryRun {
		return r.planDryRunStep(ctx, step, cacheKey, t0, opts), nil
	}
	if hitRes, ok, lErr := r.tryCachedStep(ctx, step, cacheKey, t0, opts); lErr != nil {
		return failedStepResult(step, cacheKey, t0, lErr), lErr
	} else if ok {
		return hitRes, nil
	}
	if execFn == nil {
		execErr := domain.InvalidInputError(fmt.Sprintf("no executor provided for uncached step %q", step.ID), nil)
		return failedStepResult(step, cacheKey, t0, execErr), execErr
	}
	produced, err := execFn(ctx, step)
	if err != nil {
		return failedStepResult(step, cacheKey, t0, err), err
	}
	written, err := persistOrValidateOutputs(opts, produced)
	if err != nil {
		return failedStepResult(step, cacheKey, t0, err), err
	}
	if err := r.storeStepCache(ctx, step, cacheKey, opts, produced); err != nil {
		return failedStepResult(step, cacheKey, t0, err), err
	}
	return StepExecutionResult{
		StepID:     step.ID,
		Domain:     step.Domain,
		Action:     step.Action,
		Status:     StatusExecuted,
		CacheKey:   cacheKey,
		Cached:     false,
		DurationMs: time.Since(t0).Milliseconds(),
		Artifacts:  written,
	}, nil
}

func computeStepCacheKey(ctx context.Context, step StepSpec, depKeys map[string]string, opts RunOptions) (string, error) {
	digests, err := resolveStepDigests(ctx, step, opts)
	if err != nil {
		return "", err
	}
	merged := make(map[string]string, len(digests)+len(step.DependsOn))
	for k, v := range digests {
		merged[k] = v
	}
	for _, rawDep := range step.DependsOn {
		dep := strings.TrimSpace(rawDep)
		if key, ok := depKeys[dep]; ok && key != "" {
			merged["dep:"+dep] = key
		}
	}
	return ComputeCacheKey(step, merged, opts.ToolVersion), nil
}

func (r *Runner) planDryRunStep(ctx context.Context, step StepSpec, cacheKey string, t0 time.Time, opts RunOptions) StepExecutionResult {
	hit := false
	if !opts.NoCache && r.Cache != nil {
		_, hit, _ = r.Cache.Lookup(ctx, cacheKey)
	}
	return StepExecutionResult{
		StepID:     step.ID,
		Domain:     step.Domain,
		Action:     step.Action,
		Status:     StatusPlanned,
		CacheKey:   cacheKey,
		Cached:     hit,
		DurationMs: time.Since(t0).Milliseconds(),
	}
}

func (r *Runner) tryCachedStep(ctx context.Context, step StepSpec, cacheKey string, t0 time.Time, opts RunOptions) (StepExecutionResult, bool, error) {
	if opts.NoCache || r.Cache == nil {
		return StepExecutionResult{}, false, nil
	}
	entry, hit, err := r.Cache.Lookup(ctx, cacheKey)
	if err != nil || !hit {
		return StepExecutionResult{}, false, err
	}
	mats, mErr := r.materializeHit(ctx, entry, opts.OutRoot)
	if mErr != nil {
		return StepExecutionResult{}, false, mErr
	}
	return StepExecutionResult{
		StepID:     step.ID,
		Domain:     step.Domain,
		Action:     step.Action,
		Status:     StatusCached,
		CacheKey:   cacheKey,
		Cached:     true,
		DurationMs: time.Since(t0).Milliseconds(),
		Artifacts:  mats,
	}, true, nil
}

func persistOrValidateOutputs(opts RunOptions, produced map[string][]byte) ([]string, error) {
	if opts.OutputsAlreadyWritten {
		return validateProducedOutputPaths(opts.OutRoot, produced)
	}
	return writeStepOutputs(opts.OutRoot, produced)
}

func (r *Runner) storeStepCache(ctx context.Context, step StepSpec, cacheKey string, opts RunOptions, produced map[string][]byte) error {
	if r.Cache == nil {
		return nil
	}
	effVersion := strings.TrimSpace(step.ToolVersion)
	if effVersion == "" {
		effVersion = strings.TrimSpace(opts.ToolVersion)
	}
	var prov []ProvenanceBlock
	if opts.ProvenanceForStep != nil {
		prov = opts.ProvenanceForStep(step, produced)
	}
	entry := CacheEntry{
		CacheKey:    cacheKey,
		StepID:      step.ID,
		Domain:      step.Domain,
		Action:      step.Action,
		ToolVersion: effVersion,
		Provenance:  prov,
	}
	_, err := r.Cache.Store(ctx, entry, produced)
	return err
}

func (r *Runner) materializeHit(ctx context.Context, entry CacheEntry, outRoot string) ([]string, error) {
	if strings.TrimSpace(outRoot) == "" {
		out := make([]string, len(entry.Artifacts))
		for i, a := range entry.Artifacts {
			out[i] = a.RelPath
		}
		return out, nil
	}
	return r.Cache.Materialize(ctx, entry, outRoot)
}

func resolveStepDigests(ctx context.Context, step StepSpec, opts RunOptions) (map[string]string, error) {
	if opts.InputDigests == nil {
		return nil, nil
	}
	return opts.InputDigests(ctx, step)
}

func failedStepResult(step StepSpec, cacheKey string, started time.Time, err error) StepExecutionResult {
	return StepExecutionResult{
		StepID:     step.ID,
		Domain:     step.Domain,
		Action:     step.Action,
		Status:     StatusFailed,
		CacheKey:   cacheKey,
		Error:      err.Error(),
		DurationMs: time.Since(started).Milliseconds(),
	}
}

func validateProducedOutputPaths(outRoot string, artifacts map[string][]byte) ([]string, error) {
	keys := make([]string, 0, len(artifacts))
	for k := range artifacts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	hasOut := strings.TrimSpace(outRoot) != ""
	var absRoot string
	if hasOut {
		var err error
		absRoot, err = resolveOutRoot(outRoot)
		if err != nil {
			return nil, err
		}
	}
	written := make([]string, 0, len(keys))
	for _, rawRel := range keys {
		cleanRel, err := validateSafeRelPath(rawRel)
		if err != nil {
			return nil, err
		}
		if hasOut {
			if _, _, err := resolveSafeDest(absRoot, cleanRel); err != nil {
				return nil, err
			}
		}
		written = append(written, cleanRel)
	}
	return written, nil
}

func writeStepOutputs(outRoot string, artifacts map[string][]byte) ([]string, error) {
	keys := make([]string, 0, len(artifacts))
	for k := range artifacts {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	hasOut := strings.TrimSpace(outRoot) != ""
	var absRoot string
	if hasOut {
		var err error
		absRoot, err = resolveOutRoot(outRoot)
		if err != nil {
			return nil, err
		}
	}

	written := make([]string, 0, len(keys))
	for _, rawRel := range keys {
		cleanRel, err := validateSafeRelPath(rawRel)
		if err != nil {
			return nil, err
		}
		if hasOut {
			_, destPath, err := resolveSafeDest(absRoot, cleanRel)
			if err != nil {
				return nil, err
			}
			if err := writeFileAtomic(destPath, artifacts[rawRel]); err != nil {
				return nil, fmt.Errorf("write output %s: %w", cleanRel, err)
			}
		}
		written = append(written, cleanRel)
	}
	return written, nil
}
