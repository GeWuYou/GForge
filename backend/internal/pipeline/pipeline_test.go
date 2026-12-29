// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package pipeline

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

type memoryRemoteCAS struct {
	mu      sync.Mutex
	blobs   map[string][]byte
	entries map[string][]byte
	puts    int
	gets    int
}

func newMemoryRemoteCAS() *memoryRemoteCAS {
	return &memoryRemoteCAS{
		blobs:   make(map[string][]byte),
		entries: make(map[string][]byte),
	}
}

func (m *memoryRemoteCAS) PutEntry(_ context.Context, cacheKey string, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := make([]byte, len(data))
	copy(cp, data)
	m.entries[cacheKey] = cp
	return nil
}

func (m *memoryRemoteCAS) GetEntry(_ context.Context, cacheKey string) ([]byte, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.entries[cacheKey]
	if !ok {
		return nil, false, nil
	}
	cp := make([]byte, len(b))
	copy(cp, b)
	return cp, true, nil
}

func (m *memoryRemoteCAS) Put(_ context.Context, data []byte, _, _ string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sha := sha256Hex(data)
	cp := make([]byte, len(data))
	copy(cp, data)
	m.blobs[sha] = cp
	m.puts++
	return sha, nil
}

func (m *memoryRemoteCAS) Get(_ context.Context, sha string) ([]byte, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.gets++
	b, ok := m.blobs[sha]
	if !ok {
		return nil, false, nil
	}
	cp := make([]byte, len(b))
	copy(cp, b)
	return cp, true, nil
}

func TestBuildPlanTopologicalTargetAndCycleDetection(t *testing.T) {
	// 1. DefaultWorkspaceSteps follows canonical domain order.
	steps := DefaultWorkspaceSteps(map[string]bool{
		"portrait": true,
		"palette":  true,
		"sprite":   true,
		"tileset":  true,
	})
	plan, err := BuildPlan(steps, "")
	if err != nil {
		t.Fatalf("BuildPlan default: %v", err)
	}
	wantOrder := []string{"palette", "sprite", "tileset", "portrait"}
	if !slices.Equal(plan.TopologicalOrder, wantOrder) {
		t.Fatalf("order = %v, want %v", plan.TopologicalOrder, wantOrder)
	}

	// 2. Transitive target filtering excludes unrelated downstream steps.
	targetPlan, err := BuildPlan(steps, "sprite")
	if err != nil {
		t.Fatalf("BuildPlan target=sprite: %v", err)
	}
	wantSub := []string{"palette", "sprite"}
	if !slices.Equal(targetPlan.TopologicalOrder, wantSub) {
		t.Fatalf("target order = %v, want %v", targetPlan.TopologicalOrder, wantSub)
	}

	// 3. Cycle detection returns explicit cycle error.
	cyclic := []StepSpec{
		{ID: "a", Domain: "sprite", Action: "export", DependsOn: []string{"c"}},
		{ID: "b", Domain: "tileset", Action: "export", DependsOn: []string{"a"}},
		{ID: "c", Domain: "audio", Action: "export", DependsOn: []string{"b"}},
	}
	if _, err := BuildPlan(cyclic, ""); err == nil || !strings.Contains(strings.ToLower(err.Error()), "cycle") {
		t.Fatalf("expected explicit cycle error, got %v", err)
	}

	// 4. Unknown dependency fails cleanly.
	unknownDep := []StepSpec{{ID: "a", Domain: "sprite", Action: "export", DependsOn: []string{"missing"}}}
	if _, err := BuildPlan(unknownDep, ""); err == nil {
		t.Fatal("expected unknown dependency error")
	}

	// 5. ComputeCacheKey is canonical regardless of map/slice input ordering.
	s1 := StepSpec{ID: "sp", Domain: "sprite", Action: "export", Targets: []string{"unity", "godot"}, Params: map[string]string{"b": "2", "a": "1"}}
	s2 := StepSpec{ID: "sp", Domain: "sprite", Action: "export", Targets: []string{"godot", "unity"}, Params: map[string]string{"a": "1", "b": "2"}}
	k1 := ComputeCacheKey(s1, map[string]string{"x": "11", "y": "22"}, "0.9.0")
	k2 := ComputeCacheKey(s2, map[string]string{"y": "22", "x": "11"}, "0.9.0")
	if k1 != k2 {
		t.Fatalf("cache keys must be order-invariant: %s vs %s", k1, k2)
	}
}

func TestRunnerCacheHitMissDryRunNoCacheRemoteCASAndPathTraversal(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	cacheDir := filepath.Join(tmp, "cache")
	outDir := filepath.Join(tmp, "out")
	remote := newMemoryRemoteCAS()
	cache := NewCache(cacheDir, remote)
	runner := NewRunner(cache)

	steps := DefaultWorkspaceSteps(map[string]bool{"palette": true, "sprite": true})
	plan, err := BuildPlan(steps, "")
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}

	execCalls := 0
	execFn := func(_ context.Context, step StepSpec) (map[string][]byte, error) {
		execCalls++
		return map[string][]byte{
			step.Domain + "/manifest.json": []byte(`{"step":"` + step.ID + `"}`),
		}, nil
	}
	digestsFn := func(_ context.Context, step StepSpec) (map[string]string, error) {
		return map[string]string{step.ID + ".json": "digest-" + step.ID}, nil
	}

	// 1. Dry-run executes nothing.
	dryRes, err := runner.Execute(ctx, plan, RunOptions{
		WorkspaceSlug: "ws", OutRoot: outDir, ToolVersion: "0.9.0", DryRun: true, InputDigests: digestsFn,
	}, execFn)
	if err != nil || !dryRes.Passed || dryRes.Executed != 0 || dryRes.Skipped != 2 || execCalls != 0 {
		t.Fatalf("unexpected dry-run result: err=%v res=%+v calls=%d", err, dryRes, execCalls)
	}

	// 2. Cold build executes both steps and syncs blobs to remote CAS.
	coldRes, err := runner.Execute(ctx, plan, RunOptions{
		WorkspaceSlug: "ws", OutRoot: outDir, ToolVersion: "0.9.0", InputDigests: digestsFn,
	}, execFn)
	if err != nil || !coldRes.Passed || coldRes.Executed != 2 || coldRes.CacheHits != 0 || remote.puts != 2 {
		t.Fatalf("unexpected cold build result: err=%v res=%+v remotePuts=%d", err, coldRes, remote.puts)
	}

	// 3. Remove outputs AND entire local cache dir (clean CI machine) -> warm run restores entry + blobs from remote CAS!
	_ = os.RemoveAll(outDir)
	_ = os.RemoveAll(cacheDir)
	warmRes, err := runner.Execute(ctx, plan, RunOptions{
		WorkspaceSlug: "ws", OutRoot: outDir, ToolVersion: "0.9.0", InputDigests: digestsFn,
	}, execFn)
	if err != nil || !warmRes.Passed || warmRes.CacheHits != 2 || warmRes.Executed != 0 || execCalls != 2 || remote.gets == 0 {
		t.Fatalf("expected warm remote CAS hit on clean cache dir: err=%v res=%+v execCalls=%d gets=%d", err, warmRes, execCalls, remote.gets)
	}
	data, err := os.ReadFile(filepath.Join(outDir, "palette", "manifest.json"))
	if err != nil || !strings.Contains(string(data), "palette") {
		t.Fatalf("expected materialized palette manifest, got err=%v data=%q", err, string(data))
	}

	// 3b. Changing upstream palette digest invalidates downstream sprite step even when sprite's own digest is unchanged.
	upstreamChangedDigests := func(_ context.Context, step StepSpec) (map[string]string, error) {
		if step.ID == "palette" {
			return map[string]string{"palette.json": "digest-palette-v2"}, nil
		}
		return map[string]string{step.ID + ".json": "digest-" + step.ID}, nil
	}
	depRes, err := runner.Execute(ctx, plan, RunOptions{
		WorkspaceSlug: "ws", OutRoot: outDir, ToolVersion: "0.9.0", InputDigests: upstreamChangedDigests,
	}, execFn)
	if err != nil || !depRes.Passed || depRes.Executed != 2 || depRes.CacheHits != 0 {
		t.Fatalf("expected upstream change to invalidate downstream step, got err=%v res=%+v", err, depRes)
	}

	// 4. --no-cache forces re-execution.
	noCacheRes, err := runner.Execute(ctx, plan, RunOptions{
		WorkspaceSlug: "ws", OutRoot: outDir, ToolVersion: "0.9.0", NoCache: true, InputDigests: digestsFn,
	}, execFn)
	if err != nil || !noCacheRes.Passed || noCacheRes.Executed != 2 || execCalls != 6 {
		t.Fatalf("expected --no-cache to re-execute both steps: err=%v res=%+v calls=%d", err, noCacheRes, execCalls)
	}

	// 4b. ComputeCacheKey lets step.ToolVersion take precedence over fallback toolVersion.
	customVerStep := StepSpec{ID: "sp", Domain: "sprite", Action: "export", ToolVersion: "custom-1.0"}
	if ComputeCacheKey(customVerStep, nil, "app-1.0") != ComputeCacheKey(customVerStep, nil, "app-2.0") {
		t.Fatal("step.ToolVersion must take precedence over fallback toolVersion in ComputeCacheKey")
	}

	// 5. Strict path-traversal rejection in Store and Materialize.
	badKey := strings.Repeat("a", 64)
	if _, err := cache.Store(ctx, CacheEntry{CacheKey: badKey}, map[string][]byte{"../escape.txt": []byte("x")}); err == nil {
		t.Fatal("expected path traversal rejection in Cache.Store")
	}
	if _, err := cache.Materialize(ctx, CacheEntry{
		CacheKey:  badKey,
		Artifacts: []CachedArtifact{{RelPath: "../../evil.txt", SHA256: badKey}},
	}, outDir); err == nil {
		t.Fatal("expected path traversal rejection in Cache.Materialize")
	}
}
