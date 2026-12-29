// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"fmt"
	"strings"
)

// FormatCIPRComment renders a GitHub/Gitea-ready Markdown PR summary combining CI results,
// baseline VRAM/audio budget deltas, regressed assets, and contact-sheet / visual-diff links.
func FormatCIPRComment(report CIReport, diff *CIBaselineDiff, current *CIBaseline) string {
	var sb strings.Builder
	statusBadge := "PASSED"
	if !report.Passed {
		statusBadge = "FAILED"
	}
	if diff != nil && diff.Regressed {
		statusBadge = "REGRESSED"
	}

	fmt.Fprintf(&sb, "## GForge Asset CI Summary — **%s**\n\n", statusBadge)
	fmt.Fprintf(&sb, "- **Workspace**: `%s`\n", report.WorkspaceSlug)
	fmt.Fprintf(&sb, "- **Assets Checked**: %d | **Errors**: %d | **Warnings**: %d | **Duration**: %dms\n\n",
		report.AssetsChecked, report.ErrorCount, report.WarningCount, report.DurationMs)

	writePRCommentBudgets(&sb, diff, current)
	writePRCommentRegressions(&sb, diff)
	writePRCommentFindings(&sb, report.Findings)
	writePRCommentLinks(&sb, diff)
	return sb.String()
}

func writePRCommentBudgets(sb *strings.Builder, diff *CIBaselineDiff, current *CIBaseline) {
	if diff != nil {
		writePRCommentBudgetDelta(sb, diff)
		return
	}
	if current == nil {
		return
	}
	sb.WriteString("### Resource Budgets\n\n")
	sb.WriteString("| Metric | Current |\n")
	sb.WriteString("| --- | ---: |\n")
	fmt.Fprintf(sb, "| Total GPU VRAM (%s) | %.4f MB |\n", current.Budgets.VRAMFormat, current.Budgets.TotalVramMB)
	fmt.Fprintf(sb, "| Total Audio Bank | %.4f MB |\n\n", current.Budgets.TotalAudioMB)
}

func writePRCommentBudgetDelta(sb *strings.Builder, diff *CIBaselineDiff) {
	sb.WriteString("### Budget Delta vs Baseline\n\n")
	sb.WriteString("| Metric | Baseline | Current | Delta | Status |\n")
	sb.WriteString("| --- | ---: | ---: | ---: | :---: |\n")
	vramStatus := budgetStatusLabel(diff.VramDeltaMB > 0 && hasRegressionRule(diff, RuleCIBaselineVRAM))
	audioStatus := budgetStatusLabel(diff.AudioDeltaMB > 0 && hasRegressionRule(diff, RuleCIBaselineAudio))
	fmt.Fprintf(sb, "| Total GPU VRAM | %.4f MB | %.4f MB | %+.4f MB (%+.1f%%) | %s |\n",
		diff.BaselineVramMB, diff.CurrentVramMB, diff.VramDeltaMB, diff.VramDeltaPct, vramStatus)
	fmt.Fprintf(sb, "| Total Audio Bank | %.4f MB | %.4f MB | %+.4f MB (%+.1f%%) | %s |\n",
		diff.BaselineAudioMB, diff.CurrentAudioMB, diff.AudioDeltaMB, diff.AudioDeltaPct, audioStatus)
	for _, dd := range diff.DomainDeltas {
		if dd.BaselineVramMB > 0 || dd.CurrentVramMB > 0 {
			fmt.Fprintf(sb, "| Domain `%s` VRAM | %.4f MB | %.4f MB | %+.4f MB | - |\n",
				dd.Domain, dd.BaselineVramMB, dd.CurrentVramMB, dd.VramDeltaMB)
		}
		if dd.BaselineAudioMB > 0 || dd.CurrentAudioMB > 0 {
			fmt.Fprintf(sb, "| Domain `%s` Audio | %.4f MB | %.4f MB | %+.4f MB | - |\n",
				dd.Domain, dd.BaselineAudioMB, dd.CurrentAudioMB, dd.AudioDeltaMB)
		}
	}
	sb.WriteByte('\n')
}

func budgetStatusLabel(regressed bool) string {
	if regressed {
		return "REGRESSED"
	}
	return "OK"
}

func writePRCommentRegressions(sb *strings.Builder, diff *CIBaselineDiff) {
	if diff == nil || len(diff.RegressedAssets) == 0 {
		return
	}
	sb.WriteString("### Baseline Regressions\n\n")
	sb.WriteString("| Rule | Domain | Target | Details |\n")
	sb.WriteString("| --- | --- | --- | --- |\n")
	for _, r := range diff.RegressedAssets {
		fmt.Fprintf(sb, "| `%s` | `%s` | `%s` | %s |\n",
			escapeMarkdownCell(r.RuleID), escapeMarkdownCell(r.Domain),
			escapeMarkdownCell(firstNonEmpty(r.TargetID, r.Path, "-")), escapeMarkdownCell(r.Message))
	}
	sb.WriteByte('\n')
}

func writePRCommentFindings(sb *strings.Builder, findings []CIFinding) {
	if len(findings) == 0 {
		return
	}
	sb.WriteString("### Findings\n\n")
	sb.WriteString("| Severity | Rule | Domain | Target | Message |\n")
	sb.WriteString("| :---: | --- | --- | --- | --- |\n")
	limit := min(len(findings), 50)
	for i := range limit {
		f := findings[i]
		fmt.Fprintf(sb, "| %s | `%s` | `%s` | `%s` | %s |\n",
			strings.ToUpper(f.Severity), escapeMarkdownCell(f.RuleID), escapeMarkdownCell(f.Domain),
			escapeMarkdownCell(firstNonEmpty(f.TargetID, f.Path, "-")), escapeMarkdownCell(f.Message))
	}
	if len(findings) > limit {
		fmt.Fprintf(sb, "\n_...and %d more finding(s)._\n", len(findings)-limit)
	}
	sb.WriteByte('\n')
}

func writePRCommentLinks(sb *strings.Builder, diff *CIBaselineDiff) {
	if diff == nil || len(diff.ContactSheetLinks) == 0 {
		return
	}
	sb.WriteString("### Visual Diff & Contact-Sheet Artifacts\n\n")
	for _, link := range diff.ContactSheetLinks {
		fmt.Fprintf(sb, "- [%s](%s)\n", link, link)
	}
	sb.WriteByte('\n')
}

func hasRegressionRule(diff *CIBaselineDiff, ruleID string) bool {
	if diff == nil {
		return false
	}
	for _, r := range diff.RegressedAssets {
		if r.RuleID == ruleID {
			return true
		}
	}
	return false
}

func escapeMarkdownCell(s string) string {
	return strings.NewReplacer("|", "\\|", "\n", " ", "\r", "").Replace(s)
}
