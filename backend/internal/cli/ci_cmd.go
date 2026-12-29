// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
)

func (rt *Runtime) runCI(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("ci", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	formatFlag := fs.String("format", "json", "output format: json|sarif|junit|github")
	outFlag := fs.String("out", "", "optional output file path")
	domainsFlag := fs.String("domains", "", "optional comma-separated domains to validate")
	failWarnFlag := fs.Bool("fail-on-warnings", false, "treat warnings as gate failures (exit code 2)")
	noProvFlag := fs.Bool("no-provenance", false, "skip style_bible and provenance checks")
	noCrossFlag := fs.Bool("no-cross-domain", false, "skip cross-domain dependency graph checks")
	baselineFlag := fs.String("baseline", "", "compare CI run against a saved gforge.baseline.json lockfile")
	writeBaselineFlag := fs.String("write-baseline", "", "write deterministic gforge.baseline.json lockfile to path")
	prCommentFlag := fs.String("pr-comment", "", "write Markdown PR summary comment with budget deltas and regressions to path")
	vramRegPctFlag := fs.Float64("vram-regression-pct", 10.0, "max allowed VRAM increase percentage vs baseline")
	audioRegPctFlag := fs.Float64("audio-regression-pct", 10.0, "max allowed audio bank increase percentage vs baseline")
	noFailFlag := fs.Bool("no-fail", false, "exit 0 even when CI gates fail")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}

	format := strings.ToLower(strings.TrimSpace(*formatFlag))
	if *jsonFlag && format == "" {
		format = "json"
	}
	switch format {
	case "json", "sarif", "junit", "github":
	default:
		return fmt.Errorf("unsupported --format %q (expected: json|sarif|junit|github)", *formatFlag)
	}

	checkProv := !*noProvFlag
	checkCross := !*noCrossFlag
	ciOpts := app.CIOptions{
		Domains:            splitNonEmptyCSV(*domainsFlag),
		FailOnWarnings:     *failWarnFlag,
		CheckProvenance:    &checkProv,
		CheckCrossDomain:   &checkCross,
		BaselinePath:       strings.TrimSpace(*baselineFlag),
		WriteBaselinePath:  strings.TrimSpace(*writeBaselineFlag),
		IncludePRComment:   strings.TrimSpace(*prCommentFlag) != "",
		VramRegressionPct:  *vramRegPctFlag,
		AudioRegressionPct: *audioRegPctFlag,
	}
	report, err := rt.executeCI(ctx, defaultWorkspaceArg(*wsFlag), ciOpts)
	if err != nil {
		return err
	}
	if prPath := strings.TrimSpace(*prCommentFlag); prPath != "" {
		md := report.PRCommentMarkdown
		if md == "" {
			md = app.FormatCIPRComment(report, report.BaselineDiff, nil)
		}
		if err := writeCIFile(prPath, nil, []byte(md)); err != nil {
			return err
		}
	}
	return rt.emitCIOutput(report, format, *outFlag, *noFailFlag)
}

func (rt *Runtime) executeCI(ctx context.Context, targetWS string, opts app.CIOptions) (app.CIReport, error) {
	if rt.Remote == nil {
		return rt.App.RunWorkspaceCI(ctx, targetWS, opts)
	}
	var report app.CIReport
	ep := fmt.Sprintf("/api/v1/workspaces/%s/ci", url.PathEscape(targetWS))
	body := map[string]any{
		"domains":            opts.Domains,
		"failOnWarnings":     opts.FailOnWarnings,
		"checkProvenance":    opts.CheckProvenance == nil || *opts.CheckProvenance,
		"checkCrossDomain":   opts.CheckCrossDomain == nil || *opts.CheckCrossDomain,
		"baselinePath":       opts.BaselinePath,
		"writeBaselinePath":  opts.WriteBaselinePath,
		"includePrComment":   opts.IncludePRComment,
		"vramRegressionPct":  opts.VramRegressionPct,
		"audioRegressionPct": opts.AudioRegressionPct,
	}
	err := rt.Remote.DecodeJSON(ctx, http.MethodPost, ep, body, &report)
	return report, err
}

func (rt *Runtime) emitCIOutput(report app.CIReport, format, outPath string, noFail bool) error {
	var rendered []byte
	var err error
	switch format {
	case "sarif":
		rendered, err = app.FormatCISARIF(report, rt.Build.Version)
	case "junit":
		rendered, err = app.FormatCIJUnit(report)
	case "github":
		rendered = []byte(app.FormatCIGitHub(report))
	default:
		if outPath != "" {
			if err := writeCIFile(outPath, report, nil); err != nil {
				return err
			}
		}
		if err := writeJSON(rt.Stdout, report); err != nil {
			return err
		}
		return auditExitError(report.Passed, noFail, "ci")
	}
	if err != nil {
		return err
	}
	if outPath != "" {
		if err := writeCIFile(outPath, nil, rendered); err != nil {
			return err
		}
	}
	if _, err := rt.Stdout.Write(rendered); err != nil {
		return err
	}
	return auditExitError(report.Passed, noFail, "ci")
}

func writeCIFile(path string, jsonVal any, raw []byte) error {
	clean := filepath.Clean(path)
	if err := os.MkdirAll(filepath.Dir(clean), 0o750); err != nil {
		return err
	}
	if len(raw) > 0 {
		return os.WriteFile(clean, raw, 0o600)
	}
	var buf strings.Builder
	if err := writeJSON(&buf, jsonVal); err != nil {
		return err
	}
	return os.WriteFile(clean, []byte(buf.String()), 0o600)
}
