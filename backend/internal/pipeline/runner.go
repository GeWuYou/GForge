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
	WorkspaceSlug string
	OutRoot       string
	ToolVersion   string
	DryRun        bool
	NoCache       bool
	InputDigests  func(ctx context.Context, step StepSpec) (map[string]string, error)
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

	for _, ps := range plan.Steps {
		if err := ctx.Err(); err != nil {
			res.DurationMs = time.Since(started).Milliseconds()
			return res, err
		}
		stepRes, err := r.executeOneStep(ctx, ps.Step, opts, execFn)
		res.Steps = append(res.Steps, stepRes)
		res.Artifacts = append(res.Artifacts, stepRes.Artifacts...)
		if err != nil {
			res.DurationMs = time.Since(started).Milliseconds()
			return res, err
		}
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

func (r *Runner) executeOneStep(ctx context.Context, step StepSpec, opts RunOptions, execFn StepExecFunc) (StepExecutionResult, error) {
	t0 := time.Now()
	digests, err := resolveStepDigests(ctx, step, opts)
	if err != nil {
		return failedStepResult(step, "", t0, err), err
	}
	cacheKey := ComputeCacheKey(step, digests, opts.ToolVersion)

	if opts.DryRun {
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
		}, nil
	}

	if !opts.NoCache && r.Cache != nil {
		entry, hit, lErr := r.Cache.Lookup(ctx, cacheKey)
		if lErr != nil {
			return failedStepResult(step, cacheKey, t0, lErr), lErr
		}
		if hit {
			mats, mErr := r.materializeHit(ctx, entry, opts.OutRoot)
			if mErr != nil {
				return failedStepResult(step, cacheKey, t0, mErr), mErr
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
			}, nil
		}
	}

	if execFn == nil {
		err := domain.InvalidInputError(fmt.Sprintf("no executor provided for uncached step %q", step.ID), nil)
		return failedStepResult(step, cacheKey, t0, err), err
	}
	produced, err := execFn(ctx, step)
	if err != nil {
		return failedStepResult(step, cacheKey, t0, err), err
	}
	written, err := writeStepOutputs(opts.OutRoot, produced)
	if err != nil {
		return failedStepResult(step, cacheKey, t0, err), err
	}
	if r.Cache != nil {
		entry := CacheEntry{
			CacheKey:    cacheKey,
			StepID:      step.ID,
			Domain:      step.Domain,
			Action:      step.Action,
			ToolVersion: opts.ToolVersion,
		}
		if _, sErr := r.Cache.Store(ctx, entry, produced); sErr != nil {
			return failedStepResult(step, cacheKey, t0, sErr), sErr
		}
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
