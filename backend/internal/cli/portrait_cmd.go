// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"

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
	items, err := rt.App.ListPortraits(ctx, defaultWorkspaceArg(*wsFlag))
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
	pos, err := splitFlagsAndPositionals(fs, args)
	if err != nil || len(pos) == 0 {
		return errors.New("portrait show requires <id>")
	}
	detail, err := rt.App.GetPortrait(ctx, defaultWorkspaceArg(*wsFlag), pos[0])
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
	pos, err := splitFlagsAndPositionals(fs, args)
	if err != nil || len(pos) == 0 {
		return errors.New("portrait save requires <portrait_rig.json>")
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
	detail, err := rt.App.SavePortrait(ctx, defaultWorkspaceArg(*wsFlag), id, spec)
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
	pos, err := splitFlagsAndPositionals(fs, args)
	if err != nil || len(pos) == 0 {
		return errors.New("portrait audit requires <id-or-portrait-rig.json>")
	}

	target := pos[0]
	if info, statErr := os.Stat(target); statErr == nil && !info.IsDir() {
		raw, rErr := os.ReadFile(target) //nolint:gosec // G304: explicit standalone CLI file path
		if rErr != nil {
			return rErr
		}
		report, aErr := portrait.AuditRawJSON(raw, *phasesFlag, *gridFlag)
		if aErr != nil {
			return aErr
		}
		if *jsonFlag {
			return writeJSON(rt.Stdout, report)
		}
		_, err = fmt.Fprintf(rt.Stdout, "Standalone Portrait Audit %s: passed=%v (layers=%d, phases=%d, grid=%d)\n",
			target, report.Passed, report.LayerCount, report.Phases, report.Grid)
		return err
	}

	report, err := rt.App.AuditPortrait(ctx, defaultWorkspaceArg(*wsFlag), target, *phasesFlag, *gridFlag)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, report)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Portrait Audit %s: passed=%v (layers=%d, phases=%d, grid=%d)\n",
		target, report.Passed, report.LayerCount, report.Phases, report.Grid)
	return err
}
