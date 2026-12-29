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

	var domains []string
	for _, d := range strings.Split(*domainsFlag, ",") {
		if trimmed := strings.TrimSpace(d); trimmed != "" {
			domains = append(domains, trimmed)
		}
	}
	checkProv := !*noProvFlag
	checkCross := !*noCrossFlag
	targetWS := defaultWorkspaceArg(*wsFlag)

	var report app.CIReport
	var err error
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/ci", url.PathEscape(targetWS))
		body := map[string]any{
			"domains":          domains,
			"failOnWarnings":   *failWarnFlag,
			"checkProvenance":  checkProv,
			"checkCrossDomain": checkCross,
		}
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, ep, body, &report)
	} else {
		report, err = rt.App.RunWorkspaceCI(ctx, targetWS, app.CIOptions{
			Domains:          domains,
			FailOnWarnings:   *failWarnFlag,
			CheckProvenance:  &checkProv,
			CheckCrossDomain: &checkCross,
		})
	}
	if err != nil {
		return err
	}

	var rendered []byte
	switch format {
	case "sarif":
		rendered, err = app.FormatCISARIF(report, rt.Build.Version)
	case "junit":
		rendered, err = app.FormatCIJUnit(report)
	case "github":
		rendered = []byte(app.FormatCIGitHub(report))
	default:
		if *outFlag != "" {
			if err := writeCIFile(*outFlag, report, nil); err != nil {
				return err
			}
		}
		if err := writeJSON(rt.Stdout, report); err != nil {
			return err
		}
		return auditExitError(report.Passed, *noFailFlag, "ci")
	}
	if err != nil {
		return err
	}
	if *outFlag != "" {
		if err := writeCIFile(*outFlag, nil, rendered); err != nil {
			return err
		}
	}
	if _, err := rt.Stdout.Write(rendered); err != nil {
		return err
	}
	return auditExitError(report.Passed, *noFailFlag, "ci")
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
