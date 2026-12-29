// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// CompareCIBaseline compares a current workspace baseline and CIReport against a saved baseline
// lockfile, reporting budget regressions, new failures, removed goldens, and audio/golden drift.
func CompareCIBaseline(baseline, current CIBaseline, currentRep CIReport, opts CIBaselineCompareOptions) CIBaselineDiff {
	if opts.MaxVramIncreasePct <= 0 {
		opts.MaxVramIncreasePct = 10.0
	}
	if opts.MaxAudioIncreasePct <= 0 {
		opts.MaxAudioIncreasePct = 10.0
	}
	if opts.MaxLufsDelta <= 0 {
		opts.MaxLufsDelta = 1.5
	}
	if opts.MaxTruePeakDelta <= 0 {
		opts.MaxTruePeakDelta = 1.0
	}

	diff := CIBaselineDiff{
		BaselineVramMB:  baseline.Budgets.TotalVramMB,
		CurrentVramMB:   current.Budgets.TotalVramMB,
		VramDeltaMB:     round4Float(current.Budgets.TotalVramMB - baseline.Budgets.TotalVramMB),
		VramDeltaPct:    pctIncrease(baseline.Budgets.TotalVramMB, current.Budgets.TotalVramMB),
		BaselineAudioMB: baseline.Budgets.TotalAudioMB,
		CurrentAudioMB:  current.Budgets.TotalAudioMB,
		AudioDeltaMB:    round4Float(current.Budgets.TotalAudioMB - baseline.Budgets.TotalAudioMB),
		AudioDeltaPct:   pctIncrease(baseline.Budgets.TotalAudioMB, current.Budgets.TotalAudioMB),
		DomainDeltas:    computeDomainDeltas(baseline.Budgets, current.Budgets),
	}

	addReg := func(ruleID, dom, targetID, path, msg string) {
		diff.Regressed = true
		diff.RegressedAssets = append(diff.RegressedAssets, CIBaselineRegression{
			RuleID: ruleID, Domain: dom, TargetID: targetID, Path: path, Message: msg,
		})
		diff.RegressionFindings = append(diff.RegressionFindings, CIFinding{
			RuleID: ruleID, Severity: "error", Domain: dom, TargetID: targetID, Path: path, Message: msg,
		})
	}

	if diff.VramDeltaMB > 0 && diff.VramDeltaPct > opts.MaxVramIncreasePct {
		addReg(RuleCIBaselineVRAM, "workspace", "vram-budget", "",
			fmt.Sprintf("total GPU VRAM increased by +%.4f MB (+%.1f%%, threshold %.1f%%)", diff.VramDeltaMB, diff.VramDeltaPct, opts.MaxVramIncreasePct))
	}
	if diff.AudioDeltaMB > 0 && diff.AudioDeltaPct > opts.MaxAudioIncreasePct {
		addReg(RuleCIBaselineAudio, "workspace", "audio-budget", "",
			fmt.Sprintf("total audio bank increased by +%.4f MB (+%.1f%%, threshold %.1f%%)", diff.AudioDeltaMB, diff.AudioDeltaPct, opts.MaxAudioIncreasePct))
	}

	compareBaselineAssets(&diff, baseline.Assets, current.Assets, opts, addReg)
	diff.ContactSheetLinks = collectContactSheetLinks(currentRep.Findings)
	return diff
}

func compareBaselineAssets(
	diff *CIBaselineDiff,
	baseAssets, curAssets []CIBaselineAsset,
	opts CIBaselineCompareOptions,
	addReg func(ruleID, dom, targetID, path, msg string),
) {
	baseMap := make(map[string]CIBaselineAsset, len(baseAssets))
	for _, a := range baseAssets {
		baseMap[a.Key] = a
	}
	curMap := make(map[string]CIBaselineAsset, len(curAssets))
	for _, a := range curAssets {
		curMap[a.Key] = a
	}

	for _, ba := range baseAssets {
		ca, exists := curMap[ba.Key]
		if !exists {
			if ba.GoldenSHA256 != "" {
				diff.RemovedGoldens = append(diff.RemovedGoldens, ba.Key)
				addReg(RuleCIBaselineRemoved, ba.Domain, ba.ID, ba.Path,
					fmt.Sprintf("baseline golden asset %s was removed", ba.Key))
			}
			continue
		}
		compareMatchedBaselineAsset(diff, ba, ca, opts, addReg)
	}
	for _, ca := range curAssets {
		if _, inBase := baseMap[ca.Key]; !inBase && !ca.Passed {
			diff.NewFailuresCount++
			addReg(RuleCIBaselineNewFail, ca.Domain, ca.ID, ca.Path,
				fmt.Sprintf("new asset %s fails CI gates", ca.Key))
		}
	}
}

func compareMatchedBaselineAsset(
	diff *CIBaselineDiff,
	ba, ca CIBaselineAsset,
	opts CIBaselineCompareOptions,
	addReg func(ruleID, dom, targetID, path, msg string),
) {
	if ba.Passed && !ca.Passed {
		diff.NewFailuresCount++
		addReg(RuleCIBaselineNewFail, ca.Domain, ca.ID, ca.Path,
			fmt.Sprintf("asset %s passed in baseline but fails current CI", ca.Key))
	}
	if ba.GoldenSHA256 != "" && ca.GoldenSHA256 != "" && ba.GoldenSHA256 != ca.GoldenSHA256 {
		addReg(RuleCIBaselineDrift, ca.Domain, ca.ID, ca.Path,
			fmt.Sprintf("golden hash changed (%s -> %s)", shortSHA(ba.GoldenSHA256), shortSHA(ca.GoldenSHA256)))
	}
	if ba.LUFS != nil && ca.LUFS != nil {
		if delta := math.Abs(*ca.LUFS - *ba.LUFS); delta > opts.MaxLufsDelta {
			addReg(RuleCIBaselineAudioLUFS, ca.Domain, ca.ID, ca.Path,
				fmt.Sprintf("audio LUFS drifted by %.2f LU (%.2f -> %.2f, threshold %.2f)", delta, *ba.LUFS, *ca.LUFS, opts.MaxLufsDelta))
		}
	}
	if ba.TruePeakDBTP != nil && ca.TruePeakDBTP != nil {
		if delta := math.Abs(*ca.TruePeakDBTP - *ba.TruePeakDBTP); delta > opts.MaxTruePeakDelta {
			addReg(RuleCIBaselineAudioLUFS, ca.Domain, ca.ID, ca.Path,
				fmt.Sprintf("audio TruePeak drifted by %.2f dBTP (%.2f -> %.2f, threshold %.2f)", delta, *ba.TruePeakDBTP, *ca.TruePeakDBTP, opts.MaxTruePeakDelta))
		}
	}
}

func collectContactSheetLinks(findings []CIFinding) []string {
	seen := make(map[string]bool)
	var links []string
	for _, f := range findings {
		if f.Path != "" && !seen[f.Path] && (strings.HasSuffix(f.Path, ".png") || strings.Contains(f.Path, "contact")) {
			seen[f.Path] = true
			links = append(links, f.Path)
		}
	}
	return links
}

// ReadCIBaselineFile loads and parses a gforge.baseline.json file.
func ReadCIBaselineFile(path string) (CIBaseline, error) {
	// #nosec G304 -- caller validates workspace path jail for HTTP calls.
	raw, err := os.ReadFile(path)
	if err != nil {
		return CIBaseline{}, domain.InvalidInputError(fmt.Sprintf("read baseline file %q: %v", path, err), nil)
	}
	var b CIBaseline
	if err := json.Unmarshal(raw, &b); err != nil {
		return CIBaseline{}, domain.InvalidInputError(fmt.Sprintf("parse baseline file %q: %v", path, err), nil)
	}
	if b.SchemaVersion <= 0 {
		return CIBaseline{}, domain.InvalidInputError("invalid baseline file: missing schemaVersion", nil)
	}
	return b, nil
}

// WriteCIBaselineFile atomically writes a deterministic gforge.baseline.json lockfile.
func WriteCIBaselineFile(path string, b CIBaseline) error {
	raw, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	return workspace.AtomicWriteFile(path, append(raw, '\n'), 0o600)
}

func (a *App) applyCIBaselineAndComment(ctx context.Context, wsSlug, wsPath string, opts CIOptions, report *CIReport) error {
	needBaseline := strings.TrimSpace(opts.BaselinePath) != "" ||
		strings.TrimSpace(opts.WriteBaselinePath) != "" ||
		opts.IncludePRComment
	if !needBaseline {
		return nil
	}
	current, err := a.BuildWorkspaceBaseline(ctx, wsSlug, *report)
	if err != nil {
		return err
	}
	if bp := strings.TrimSpace(opts.BaselinePath); bp != "" {
		safe, pErr := resolveWorkspaceOrLocalPath(ctx, wsPath, bp)
		if pErr != nil {
			return pErr
		}
		base, rErr := ReadCIBaselineFile(safe)
		if rErr != nil {
			return rErr
		}
		diff := CompareCIBaseline(base, current, *report, CIBaselineCompareOptions{
			MaxVramIncreasePct:  opts.VramRegressionPct,
			MaxAudioIncreasePct: opts.AudioRegressionPct,
		})
		report.BaselineDiff = &diff
		if len(diff.RegressionFindings) > 0 {
			report.Findings = append(report.Findings, diff.RegressionFindings...)
			report.ErrorCount += len(diff.RegressionFindings)
			report.Passed = false
		}
	}
	if wp := strings.TrimSpace(opts.WriteBaselinePath); wp != "" {
		safe, pErr := resolveWorkspaceOrLocalPath(ctx, wsPath, wp)
		if pErr != nil {
			return pErr
		}
		if wErr := WriteCIBaselineFile(safe, current); wErr != nil {
			return wErr
		}
		report.BaselineWrittenPath = wp
	}
	if opts.IncludePRComment {
		report.PRCommentMarkdown = FormatCIPRComment(*report, report.BaselineDiff, &current)
	}
	return nil
}

func computeDomainDeltas(base, cur CIBaselineBudgets) []CIBaselineDomainDelta {
	doms := make(map[string]bool)
	for d := range base.DomainVramMB {
		doms[d] = true
	}
	for d := range cur.DomainVramMB {
		doms[d] = true
	}
	for d := range base.DomainAudioMB {
		doms[d] = true
	}
	for d := range cur.DomainAudioMB {
		doms[d] = true
	}
	names := make([]string, 0, len(doms))
	for d := range doms {
		names = append(names, d)
	}
	sort.Strings(names)
	out := make([]CIBaselineDomainDelta, 0, len(names))
	for _, d := range names {
		out = append(out, CIBaselineDomainDelta{
			Domain:          d,
			BaselineVramMB:  base.DomainVramMB[d],
			CurrentVramMB:   cur.DomainVramMB[d],
			VramDeltaMB:     round4Float(cur.DomainVramMB[d] - base.DomainVramMB[d]),
			BaselineAudioMB: base.DomainAudioMB[d],
			CurrentAudioMB:  cur.DomainAudioMB[d],
			AudioDeltaMB:    round4Float(cur.DomainAudioMB[d] - base.DomainAudioMB[d]),
		})
	}
	return out
}

func pctIncrease(base, cur float64) float64 {
	if base <= 0 {
		if cur > 0 {
			return 100.0
		}
		return 0
	}
	return round2Float(((cur - base) / base) * 100.0)
}

func shortSHA(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}
