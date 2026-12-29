// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain/uichrome"
)

func (rt *Runtime) runUIChrome(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("ui requires a subcommand: list|show|sample|save|audit|export")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list":
		return rt.runUIList(ctx, rest)
	case "show":
		return rt.runUIShow(ctx, rest)
	case "sample":
		return rt.runUISample(ctx, rest)
	case "save":
		return rt.runUISave(ctx, rest)
	case "audit":
		return rt.runUIAudit(ctx, rest)
	case "export":
		return rt.runUIExport(ctx, rest)
	case "delete":
		return rt.runLabDelete(ctx, "uichrome", rest)
	case "rename":
		return rt.runLabRename(ctx, "uichrome", rest)
	case "duplicate":
		return rt.runLabDuplicate(ctx, "uichrome", rest)
	case "tag":
		return rt.runLabTag(ctx, "uichrome", rest)
	default:
		return fmt.Errorf("unknown ui subcommand %q", sub)
	}
}

func (rt *Runtime) runUIList(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("ui list", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var items []app.UIChromeSummary
	var err error
	if rt.Remote != nil {
		var resp struct {
			UIChromes []app.UIChromeSummary `json:"uiChromes"`
		}
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/%s/ui-chrome", url.PathEscape(ws)), nil, &resp)
		items = resp.UIChromes
	} else {
		items, err = rt.App.ListUIChromes(ctx, ws)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"uiChromes": items})
	}
	for _, it := range items {
		_, _ = fmt.Fprintf(rt.Stdout, "  %-20s plates=%d audit=%v  %s\n", it.ID, it.PlateCount, it.AuditPassed, it.StudioURL)
	}
	return nil
}

func (rt *Runtime) runUIShow(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("ui show", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	pos, err := requirePositionals(fs, args, 1, "ui show requires <id>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var detail app.UIChromeDetail
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/%s/ui-chrome/%s", url.PathEscape(ws), url.PathEscape(pos[0])), nil, &detail)
	} else {
		detail, err = rt.App.GetUIChrome(ctx, ws, pos[0])
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "UI Chrome %s (%s) — %d plates, audit passed=%v\nStudio: %s\n",
		detail.Spec.ID, detail.Spec.Name, len(detail.Spec.Plates), detail.Audit.Passed, detail.StudioURL)
	return err
}

func (rt *Runtime) runUISample(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("ui sample", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	idFlag := fs.String("id", "starter-chrome", "UI chrome ID")
	nameFlag := fs.String("name", "Starter Forged Chrome", "UI chrome display name")
	palFlag := fs.String("palette-id", "", "optional linked palette ID")
	biomeFlag := fs.String("biome-id", "", "optional linked biome ID")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	detail, err := rt.App.CreateSampleUIChrome(ctx, defaultWorkspaceArg(*wsFlag), *idFlag, *nameFlag, *palFlag, *biomeFlag)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Created sample UI chrome %s -> %s (audit passed=%v)\nStudio: %s\n",
		detail.Spec.ID, detail.FilePath, detail.Audit.Passed, detail.StudioURL)
	return err
}

func (rt *Runtime) runUISave(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("ui save", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	idFlag := fs.String("id", "", "optional UI chrome ID override")
	pos, err := requirePositionals(fs, args, 1, "ui save requires <spec.json>")
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(pos[0]) //nolint:gosec // G304: explicit CLI file path argument
	if err != nil {
		return err
	}
	var spec uichrome.ChromeSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return fmt.Errorf("parse ui-chrome spec: %w", err)
	}
	id := *idFlag
	if id == "" {
		id = spec.ID
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var detail app.UIChromeDetail
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPut, fmt.Sprintf("/api/v1/workspaces/%s/ui-chrome/%s", url.PathEscape(ws), url.PathEscape(id)), spec, &detail)
	} else {
		detail, err = rt.App.SaveUIChrome(ctx, ws, id, spec)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Saved %s -> %s (audit passed=%v)\nStudio: %s\n",
		detail.Spec.ID, detail.FilePath, detail.Audit.Passed, detail.StudioURL)
	return err
}

func (rt *Runtime) runUIAudit(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("ui audit", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	bgRGBFlag := fs.String("bg-rgb", "21,23,28", "standalone PNG backdrop RGB (R,G,B)")
	symTolFlag := fs.Float64("symmetry-tol", 8.0, "max horizontal edge symmetry diff")
	minDeltaFlag := fs.Float64("min-edge-delta", 8.0, "min mean RGB delta from backdrop")
	marginsFlag := fs.String("margins", "", "optional 9-slice margins L,T,R,B for UIB005 check")
	noFailFlag := fs.Bool("no-fail", false, "exit 0 even when audit gates fail")
	pos, err := requirePositionals(fs, args, 1, "ui audit requires <id-or-png-path>")
	if err != nil {
		return err
	}

	target := pos[0]
	if info, statErr := os.Stat(target); statErr == nil {
		return rt.runStandaloneUIAudit(target, info.IsDir(), *bgRGBFlag, *symTolFlag, *minDeltaFlag, *marginsFlag, *jsonFlag, *noFailFlag)
	}

	ws := defaultWorkspaceArg(*wsFlag)
	var report uichrome.ChromeAuditReport
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/ui-chrome/%s/audit", url.PathEscape(ws), url.PathEscape(target)), nil, &report)
	} else {
		report, err = rt.App.AuditUIChrome(ctx, ws, target)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		if err := writeJSON(rt.Stdout, report); err != nil {
			return err
		}
	} else {
		if _, err := fmt.Fprintf(rt.Stdout, "UI Audit %s: passed=%v (pass=%d, fail=%d)\n",
			report.ChromeID, report.Passed, report.PassCount, report.FailCount); err != nil {
			return err
		}
	}
	return auditExitError(report.Passed, *noFailFlag, "ui")
}

func (rt *Runtime) runStandaloneUIAudit(target string, isDir bool, bgStr string, symTol, minDelta float64, marginsStr string, jsonOut, noFail bool) error {
	opts := uichrome.DefaultAuditOptions()
	bg, err := parseRGBTriplet(bgStr)
	if err != nil {
		return err
	}
	opts.BgRGB = bg
	opts.SymmetryTol = symTol
	opts.MinEdgeDelta = minDelta
	if strings.TrimSpace(marginsStr) != "" {
		m, mErr := parseMarginsQuad(marginsStr)
		if mErr != nil {
			return mErr
		}
		opts.Margins = &m
	}

	paths, err := collectPNGTargets(target, isDir)
	if err != nil {
		return err
	}
	results := make([]uichrome.PNGAuditResult, 0, len(paths))
	passedAll := true
	failCount := 0
	for _, p := range paths {
		raw, readErr := os.ReadFile(p) //nolint:gosec // G304: explicit standalone CLI target path
		if readErr != nil {
			return readErr
		}
		img, decErr := png.Decode(bytes.NewReader(raw))
		if decErr != nil {
			return fmt.Errorf("decode %s: %w", p, decErr)
		}
		res := uichrome.AuditPNG(img, p, opts)
		if !res.Passed {
			passedAll = false
			failCount += len(res.Failures)
		}
		results = append(results, res)
	}

	if jsonOut {
		if err := writeJSON(rt.Stdout, map[string]any{
			"passed":    passedAll,
			"count":     len(results),
			"failCount": failCount,
			"results":   results,
		}); err != nil {
			return err
		}
	} else {
		for _, r := range results {
			_, _ = fmt.Fprintf(rt.Stdout, "  %-40s %dx%d passed=%v failures=%d\n", r.Path, r.Width, r.Height, r.Passed, len(r.Failures))
		}
	}
	return auditExitError(passedAll, noFail, "ui")
}

func (rt *Runtime) runUIExport(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("ui export", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	targetsFlag := fs.String("targets", "all", "comma-separated export targets: png,godot,unity,unreal,css,all")
	targetFlag := fs.String("target", "", "alias for --targets")
	outDirFlag := fs.String("out", "", "optional relative export output directory")
	deliverFlag := fs.Bool("deliver", false, "create a clickable Studio delivery link after export")
	pos, err := requirePositionals(fs, args, 1, "ui export requires <id>")
	if err != nil {
		return err
	}
	rawTargets := *targetsFlag
	if strings.TrimSpace(*targetFlag) != "" {
		rawTargets = *targetFlag
	}
	targets := splitCSVTargets(rawTargets, "all")
	ws := defaultWorkspaceArg(*wsFlag)
	var res app.ExportUIChromeResult
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/ui-chrome/%s/export", url.PathEscape(ws), url.PathEscape(pos[0])), map[string]any{
			"targets":        targets,
			"outDir":         *outDirFlag,
			"createDelivery": *deliverFlag,
		}, &res)
	} else {
		res, err = rt.App.ExportUIChrome(ctx, ws, pos[0], app.ExportUIChromeInput{
			Targets:        targets,
			OutDir:         *outDirFlag,
			CreateDelivery: *deliverFlag,
		})
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Exported %d UI chrome artifact(s) to %s\n", len(res.Artifacts), res.OutDir)
	return err
}

func parseRGBTriplet(raw string) ([3]uint8, error) {
	parts := strings.Split(strings.TrimSpace(raw), ",")
	if len(parts) != 3 {
		return [3]uint8{}, fmt.Errorf("invalid --bg-rgb %q: expected R,G,B", raw)
	}
	var out [3]uint8
	for i, p := range parts {
		v, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || v < 0 || v > 255 {
			return [3]uint8{}, fmt.Errorf("invalid --bg-rgb component %q: expected 0..255", p)
		}
		out[i] = uint8(v)
	}
	return out, nil
}

func parseMarginsQuad(raw string) (uichrome.Margins, error) {
	parts := strings.Split(strings.TrimSpace(raw), ",")
	if len(parts) != 4 {
		return uichrome.Margins{}, fmt.Errorf("invalid --margins %q: expected L,T,R,B", raw)
	}
	vals := make([]int, 4)
	for i, p := range parts {
		v, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || v < 0 {
			return uichrome.Margins{}, fmt.Errorf("invalid --margins value %q", p)
		}
		vals[i] = v
	}
	return uichrome.Margins{Left: vals[0], Top: vals[1], Right: vals[2], Bottom: vals[3]}, nil
}

func collectPNGTargets(target string, isDir bool) ([]string, error) {
	if !isDir {
		return []string{target}, nil
	}
	var paths []string
	err := filepath.WalkDir(target, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() && strings.HasSuffix(strings.ToLower(d.Name()), ".png") {
			paths = append(paths, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no .png files found in %s", target)
	}
	sort.Strings(paths)
	return paths, nil
}
