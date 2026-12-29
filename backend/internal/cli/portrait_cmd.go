// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain/portrait"
)

func (rt *Runtime) runPortrait(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("portrait requires a subcommand: list|show|sample|save|audit")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list":
		return rt.runPortraitList(ctx, rest)
	case "show":
		return rt.runPortraitShow(ctx, rest)
	case "sample":
		return rt.runPortraitSample(ctx, rest)
	case "save":
		return rt.runPortraitSave(ctx, rest)
	case "audit":
		return rt.runPortraitAudit(ctx, rest)
	case "export":
		return rt.runPortraitExport(ctx, rest)
	case "delete":
		return rt.runLabDelete(ctx, "portrait", rest)
	case "rename":
		return rt.runLabRename(ctx, "portrait", rest)
	case "duplicate":
		return rt.runLabDuplicate(ctx, "portrait", rest)
	case "tag":
		return rt.runLabTag(ctx, "portrait", rest)
	default:
		return fmt.Errorf("unknown portrait subcommand %q", sub)
	}
}

func (rt *Runtime) runPortraitList(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("portrait list", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var items []app.PortraitSummary
	var err error
	if rt.Remote != nil {
		var resp struct {
			Portraits []app.PortraitSummary `json:"portraits"`
		}
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/%s/portraits", url.PathEscape(ws)), nil, &resp)
		items = resp.Portraits
	} else {
		items, err = rt.App.ListPortraits(ctx, ws)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"portraits": items})
	}
	for _, it := range items {
		_, _ = fmt.Fprintf(rt.Stdout, "  %-20s %dx%d layers=%d audit=%v  %s\n",
			it.ID, it.CanvasWidth, it.CanvasHeight, it.LayerCount, it.AuditPassed, it.StudioURL)
	}
	return nil
}

func (rt *Runtime) runPortraitShow(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("portrait show", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	pos, err := requirePositionals(fs, args, 1, "portrait show requires <id>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var detail app.PortraitDetail
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/%s/portraits/%s", url.PathEscape(ws), url.PathEscape(pos[0])), nil, &detail)
	} else {
		detail, err = rt.App.GetPortrait(ctx, ws, pos[0])
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Portrait %s (%s) — %d layers, audit passed=%v\nStudio: %s\n",
		detail.Spec.ID, detail.Spec.Name, len(detail.Spec.Layers), detail.Audit.Passed, detail.StudioURL)
	return err
}

func (rt *Runtime) runPortraitSample(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("portrait sample", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	idFlag := fs.String("id", "starter-portrait", "portrait rig ID")
	nameFlag := fs.String("name", "Starter Live Portrait", "portrait rig display name")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	detail, err := rt.App.CreateSamplePortrait(ctx, defaultWorkspaceArg(*wsFlag), *idFlag, *nameFlag)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Created sample portrait %s -> %s (audit passed=%v)\nStudio: %s\n",
		detail.Spec.ID, detail.FilePath, detail.Audit.Passed, detail.StudioURL)
	return err
}

func (rt *Runtime) runPortraitSave(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("portrait save", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	idFlag := fs.String("id", "", "optional portrait ID override")
	pos, err := requirePositionals(fs, args, 1, "portrait save requires <portrait_rig.json>")
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(pos[0]) //nolint:gosec // G304: explicit CLI file path argument
	if err != nil {
		return err
	}
	var spec portrait.RigSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return fmt.Errorf("parse portrait rig: %w", err)
	}
	id := *idFlag
	if id == "" {
		id = spec.ID
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var detail app.PortraitDetail
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPut, fmt.Sprintf("/api/v1/workspaces/%s/portraits/%s", url.PathEscape(ws), url.PathEscape(id)), spec, &detail)
	} else {
		detail, err = rt.App.SavePortrait(ctx, ws, id, spec)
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

func (rt *Runtime) runPortraitAudit(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("portrait audit", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	phasesFlag := fs.Int("phases", portrait.DefaultPhases, "phase samples across [0,1)")
	gridFlag := fs.Int("grid", portrait.DefaultGrid, "mesh subdivision grid resolution")
	noFailFlag := fs.Bool("no-fail", false, "exit 0 even when audit gates fail")
	pos, err := requirePositionals(fs, args, 1, "portrait audit requires <id-or-portrait-rig.json>")
	if err != nil {
		return err
	}

	target := pos[0]
	if info, statErr := os.Stat(target); statErr == nil && !info.IsDir() {
		return rt.runStandalonePortraitAudit(target, *phasesFlag, *gridFlag, *jsonFlag, *noFailFlag)
	}

	ws := defaultWorkspaceArg(*wsFlag)
	var report portrait.RigAuditReport
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/portraits/%s/audit", url.PathEscape(ws), url.PathEscape(target)), map[string]any{
			"phases": *phasesFlag,
			"grid":   *gridFlag,
		}, &report)
	} else {
		report, err = rt.App.AuditPortrait(ctx, ws, target, *phasesFlag, *gridFlag)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		if err := writeJSON(rt.Stdout, report); err != nil {
			return err
		}
		return auditExitError(report.Passed, *noFailFlag, "portrait")
	}
	if _, err := fmt.Fprintf(rt.Stdout, "Portrait Audit %s: passed=%v (layers=%d, phases=%d, grid=%d)\n",
		target, report.Passed, report.LayerCount, report.Phases, report.Grid); err != nil {
		return err
	}
	return auditExitError(report.Passed, *noFailFlag, "portrait")
}

func (rt *Runtime) runStandalonePortraitAudit(target string, phases, grid int, jsonOut, noFail bool) error {
	raw, err := os.ReadFile(target) //nolint:gosec // G304: explicit standalone CLI file path
	if err != nil {
		return err
	}
	report, err := portrait.AuditRawJSON(raw, phases, grid)
	if err != nil {
		return err
	}
	if jsonOut {
		if err := writeJSON(rt.Stdout, report); err != nil {
			return err
		}
		return auditExitError(report.Passed, noFail, "portrait")
	}
	if _, err := fmt.Fprintf(rt.Stdout, "Standalone Portrait Audit %s: passed=%v (layers=%d, phases=%d, grid=%d)\n",
		target, report.Passed, report.LayerCount, report.Phases, report.Grid); err != nil {
		return err
	}
	return auditExitError(report.Passed, noFail, "portrait")
}

func (rt *Runtime) runPortraitExport(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("portrait export", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	targetFlag := fs.String("target", "godot", "comma-separated targets: godot|unity|unreal|all")
	outFlag := fs.String("out", "", "optional relative export directory")
	resPrefixFlag := fs.String("godot-res-prefix", "", "optional Godot res:// prefix")
	layerFmtFlag := fs.String("layer-format", "webp", "layer texture format: webp|png")
	deliverFlag := fs.Bool("deliver", false, "create a clickable Studio delivery link")
	pos, err := requirePositionals(fs, args, 1, "portrait export requires <id>")
	if err != nil {
		return err
	}
	targets := splitCSVTargets(*targetFlag, "godot")
	ws := defaultWorkspaceArg(*wsFlag)
	var res app.ExportPortraitResult
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/portraits/%s/export", url.PathEscape(ws), url.PathEscape(pos[0])), map[string]any{
			"targets":        targets,
			"outDir":         *outFlag,
			"godotResPrefix": *resPrefixFlag,
			"layerFormat":    *layerFmtFlag,
			"createDelivery": *deliverFlag,
		}, &res)
	} else {
		res, err = rt.App.ExportPortrait(ctx, ws, pos[0], app.ExportPortraitInput{
			Targets:        targets,
			OutDir:         *outFlag,
			GodotResPrefix: *resPrefixFlag,
			LayerFormat:    *layerFmtFlag,
			CreateDelivery: *deliverFlag,
		})
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Exported %d portrait artifact(s) for %s\n", len(res.Artifacts), res.PortraitID)
	return err
}
