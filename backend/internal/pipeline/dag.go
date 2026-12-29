// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package pipeline implements a deterministic topological build DAG planner,
// canonical SHA-256 build cache keys, local/remote CAS materialization, and step runner.
package pipeline

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

// DefaultDomainOrder defines the canonical topological execution order across managed GForge domains.
var DefaultDomainOrder = []string{
	"palette",
	"uichrome",
	"sprite",
	"tileset",
	"typography",
	"audio",
	"portrait",
}

// StepSpec declares one unit of deterministic build/export work in a GForge pipeline DAG.
type StepSpec struct {
	ID          string            `json:"id" toml:"id"`
	Domain      string            `json:"domain" toml:"domain"`
	Action      string            `json:"action" toml:"action"`
	TargetID    string            `json:"targetId,omitempty" toml:"target_id"`
	DependsOn   []string          `json:"dependsOn,omitempty" toml:"depends_on"`
	Inputs      []string          `json:"inputs,omitempty" toml:"inputs"`
	Outputs     []string          `json:"outputs,omitempty" toml:"outputs"`
	Targets     []string          `json:"targets,omitempty" toml:"targets"`
	Params      map[string]string `json:"params,omitempty" toml:"params"`
	ToolVersion string            `json:"toolVersion,omitempty" toml:"tool_version"`
}

// PlanStep binds a resolved StepSpec to its topological execution order and optional cache key.
type PlanStep struct {
	Step       StepSpec `json:"step"`
	Order      int      `json:"order"`
	CacheKey   string   `json:"cacheKey,omitempty"`
	InputCount int      `json:"inputCount"`
}

// Plan is the validated, deterministically ordered execution plan produced by BuildPlan.
type Plan struct {
	Steps            []PlanStep `json:"steps"`
	Target           string     `json:"target,omitempty"`
	TopologicalOrder []string   `json:"topologicalOrder"`
}

// BuildPlan validates step uniqueness, dependency existence, and acyclicity, then produces a
// deterministic Kahn topological plan. When targetID is non-empty, only targetID and its
// transitive dependencies are retained in the returned plan.
func BuildPlan(steps []StepSpec, targetID string) (Plan, error) {
	byID, err := indexAndValidateSteps(steps)
	if err != nil {
		return Plan{}, err
	}

	sortedAll, err := kahnTopologicalSort(byID)
	if err != nil {
		return Plan{}, err
	}

	selected := sortedAll
	trimmedTarget := strings.TrimSpace(targetID)
	if trimmedTarget != "" {
		if _, ok := byID[trimmedTarget]; !ok {
			return Plan{}, domain.NotFoundError(fmt.Sprintf("pipeline target step %q not found", trimmedTarget), nil)
		}
		keep := collectTransitiveDeps(byID, trimmedTarget)
		selected = make([]string, 0, len(keep))
		for _, id := range sortedAll {
			if keep[id] {
				selected = append(selected, id)
			}
		}
	}

	planSteps := make([]PlanStep, len(selected))
	for i, id := range selected {
		st := byID[id]
		planSteps[i] = PlanStep{
			Step:       st,
			Order:      i,
			InputCount: len(st.Inputs),
		}
	}
	return Plan{
		Steps:            planSteps,
		Target:           trimmedTarget,
		TopologicalOrder: selected,
	}, nil
}

// DefaultWorkspaceSteps builds the default workspace DAG over present managed domains
// following palette -> uichrome -> sprite -> tileset -> typography -> audio -> portrait.
func DefaultWorkspaceSteps(domainsPresent map[string]bool) []StepSpec {
	steps := make([]StepSpec, 0, len(DefaultDomainOrder))
	var prevID string
	for _, dom := range DefaultDomainOrder {
		if !domainsPresent[dom] {
			continue
		}
		var deps []string
		if prevID != "" {
			deps = []string{prevID}
		}
		steps = append(steps, StepSpec{
			ID:        dom,
			Domain:    dom,
			Action:    "export",
			DependsOn: deps,
		})
		prevID = dom
	}
	return steps
}

// ComputeCacheKey computes a canonical SHA-256 hex cache key over step id, domain, action,
// targetId, sorted dependsOn, sorted targets, sorted params, sorted input digests, and effective toolVersion.
// step.ToolVersion takes precedence over the fallback toolVersion parameter.
func ComputeCacheKey(step StepSpec, inputDigests map[string]string, toolVersion string) string {
	type kv struct {
		K string `json:"k"`
		V string `json:"v"`
	}
	effVersion := strings.TrimSpace(step.ToolVersion)
	if effVersion == "" {
		effVersion = strings.TrimSpace(toolVersion)
	}

	seenDeps := make(map[string]struct{}, len(step.DependsOn))
	deps := make([]string, 0, len(step.DependsOn))
	for _, rawDep := range step.DependsOn {
		d := strings.TrimSpace(rawDep)
		if d == "" {
			continue
		}
		if _, dup := seenDeps[d]; dup {
			continue
		}
		seenDeps[d] = struct{}{}
		deps = append(deps, d)
	}
	sort.Strings(deps)

	targets := make([]string, len(step.Targets))
	copy(targets, step.Targets)
	sort.Strings(targets)

	params := make([]kv, 0, len(step.Params))
	for k, v := range step.Params {
		params = append(params, kv{K: k, V: v})
	}
	sort.Slice(params, func(i, j int) bool { return params[i].K < params[j].K })

	digests := make([]kv, 0, len(inputDigests))
	for k, v := range inputDigests {
		digests = append(digests, kv{K: k, V: v})
	}
	sort.Slice(digests, func(i, j int) bool { return digests[i].K < digests[j].K })

	payload := struct {
		ID           string   `json:"id"`
		Domain       string   `json:"domain"`
		Action       string   `json:"action"`
		TargetID     string   `json:"targetId"`
		DependsOn    []string `json:"dependsOn,omitempty"`
		Targets      []string `json:"targets"`
		Params       []kv     `json:"params"`
		InputDigests []kv     `json:"inputDigests"`
		ToolVersion  string   `json:"toolVersion"`
	}{
		ID:           strings.TrimSpace(step.ID),
		Domain:       strings.TrimSpace(step.Domain),
		Action:       strings.TrimSpace(step.Action),
		TargetID:     strings.TrimSpace(step.TargetID),
		DependsOn:    deps,
		Targets:      targets,
		Params:       params,
		InputDigests: digests,
		ToolVersion:  effVersion,
	}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func indexAndValidateSteps(steps []StepSpec) (map[string]StepSpec, error) {
	byID := make(map[string]StepSpec, len(steps))
	for i, raw := range steps {
		id := strings.TrimSpace(raw.ID)
		if id == "" {
			return nil, domain.InvalidInputError(fmt.Sprintf("pipeline step at index %d has empty id", i), nil)
		}
		if _, exists := byID[id]; exists {
			return nil, domain.InvalidInputError(fmt.Sprintf("duplicate pipeline step id %q", id), nil)
		}
		cp := raw
		cp.ID = id
		byID[id] = cp
	}
	for id, st := range byID {
		for _, rawDep := range st.DependsOn {
			dep := strings.TrimSpace(rawDep)
			if dep == "" {
				continue
			}
			if dep == id {
				return nil, domain.InvalidInputError(fmt.Sprintf("pipeline dependency cycle detected: step %q depends on itself", id), nil)
			}
			if _, ok := byID[dep]; !ok {
				return nil, domain.InvalidInputError(fmt.Sprintf("pipeline step %q depends on unknown step %q", id, dep), nil)
			}
		}
	}
	return byID, nil
}

func kahnTopologicalSort(byID map[string]StepSpec) ([]string, error) {
	inDegree := make(map[string]int, len(byID))
	dependents := make(map[string][]string, len(byID))
	for id := range byID {
		inDegree[id] = 0
	}
	for id, st := range byID {
		seenDep := make(map[string]bool, len(st.DependsOn))
		for _, rawDep := range st.DependsOn {
			dep := strings.TrimSpace(rawDep)
			if dep == "" || seenDep[dep] {
				continue
			}
			seenDep[dep] = true
			inDegree[id]++
			dependents[dep] = append(dependents[dep], id)
		}
	}
	for dep := range dependents {
		sort.Strings(dependents[dep])
	}

	ready := make([]string, 0, len(byID))
	for id, deg := range inDegree {
		if deg == 0 {
			ready = append(ready, id)
		}
	}
	sort.Strings(ready)

	order := make([]string, 0, len(byID))
	for len(ready) > 0 {
		cur := ready[0]
		ready = ready[1:]
		order = append(order, cur)
		for _, nxt := range dependents[cur] {
			inDegree[nxt]--
			if inDegree[nxt] == 0 {
				ready = insertSorted(ready, nxt)
			}
		}
	}
	if len(order) != len(byID) {
		var cyclic []string
		for id, deg := range inDegree {
			if deg > 0 {
				cyclic = append(cyclic, id)
			}
		}
		sort.Strings(cyclic)
		return nil, domain.InvalidInputError(
			fmt.Sprintf("pipeline dependency cycle detected involving: %s", strings.Join(cyclic, ", ")), nil)
	}
	return order, nil
}

func insertSorted(sorted []string, val string) []string {
	idx, _ := slices.BinarySearch(sorted, val)
	sorted = append(sorted, "")
	copy(sorted[idx+1:], sorted[idx:])
	sorted[idx] = val
	return sorted
}

func collectTransitiveDeps(byID map[string]StepSpec, targetID string) map[string]bool {
	keep := make(map[string]bool)
	stack := []string{targetID}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if keep[cur] {
			continue
		}
		keep[cur] = true
		for _, rawDep := range byID[cur].DependsOn {
			dep := strings.TrimSpace(rawDep)
			if dep != "" && !keep[dep] {
				stack = append(stack, dep)
			}
		}
	}
	return keep
}
