// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/GeWuYou/GForge/internal/graph"
)

func (rt *Runtime) runGraph(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("graph", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	formatFlag := fs.String("format", "summary", "output format: summary|json|dot")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	targetWS := defaultWorkspaceArg(*wsFlag)

	var report graph.Report
	var err error
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/graph", url.PathEscape(targetWS))
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, ep, nil, &report)
	} else {
		report, err = rt.App.GetWorkspaceGraph(ctx, targetWS)
	}
	if err != nil {
		return err
	}

	format := strings.ToLower(strings.TrimSpace(*formatFlag))
	if *jsonFlag || format == "json" {
		return writeJSON(rt.Stdout, report)
	}
	if format == "dot" {
		_, err = fmt.Fprint(rt.Stdout, report.ToDOT())
		return err
	}
	_, _ = fmt.Fprintf(rt.Stdout, "Graph %s: nodes=%d edges=%d broken=%d stale=%d orphans=%d\n",
		report.WorkspaceSlug, report.Stats.NodeCount, report.Stats.EdgeCount,
		report.Stats.BrokenCount, report.Stats.StaleCount, report.Stats.OrphanCount)
	for _, br := range report.BrokenRefs {
		_, _ = fmt.Fprintf(rt.Stdout, "  [BROKEN] %s (%s): %s\n", br.Code, br.Domain, br.Message)
	}
	for _, st := range report.StaleExports {
		_, _ = fmt.Fprintf(rt.Stdout, "  [STALE]  %s (%s): %s\n", st.Code, st.Domain, st.Message)
	}
	return nil
}
