// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/plugin"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func (rt *Runtime) runInit(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("init", rt.JSONOut)
	pathFlag := fs.String("path", ".", "workspace directory path")
	slugFlag := fs.String("slug", "", "workspace slug")
	nameFlag := fs.String("name", "", "workspace display name")
	engineFlag := fs.String("engine", "gframework", "engine target: godot4, gframework, generic")
	detectFlag := fs.Bool("detect", false, "auto-detect existing repo assets and write observe-mode gforge.toml v2")
	forceFlag := fs.Bool("force", false, "overwrite existing gforge.toml when used with --detect")
	pos, err := splitFlagsAndPositionals(fs, args)
	if err != nil {
		return err
	}
	target := *pathFlag
	if len(pos) > 0 {
		target = pos[0]
	}
	if *detectFlag {
		if _, loadErr := workspace.LoadConfig(target); loadErr != nil || *forceFlag {
			detected := workspace.DetectConfig(target, *slugFlag, *nameFlag, *engineFlag)
			if saveErr := workspace.SaveConfig(target, detected); saveErr != nil {
				return saveErr
			}
		}
	}
	summary, err := rt.App.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path:          target,
		Slug:          *slugFlag,
		Name:          *nameFlag,
		Engine:        *engineFlag,
		InitIfMissing: true,
	})
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, summary)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Initialized workspace %s (%s)\nStudio: %s\n", summary.Slug, summary.Path, summary.StudioURL)
	return err
}

func (rt *Runtime) runDoctor(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("doctor", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "optional workspace slug or path")
	trustWSFlag := fs.Bool("trust-workspace-plugins", false, "opt in to probing workspace-local .gforge/plugins binaries")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	if *trustWSFlag {
		ctx = app.WithTrustWorkspacePlugins(ctx)
	}
	var report app.DoctorReport
	if rt.Remote != nil {
		ep := "/api/v1/doctor"
		if *wsFlag != "" {
			ep += "?workspace=" + url.QueryEscape(*wsFlag)
		}
		if err := rt.Remote.DecodeJSON(ctx, http.MethodGet, ep, nil, &report); err != nil {
			return err
		}
	} else {
		report = rt.App.Doctor(ctx, *wsFlag)
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, report)
	}
	_, _ = fmt.Fprintf(rt.Stdout, "GForge %s (%s/%s, cgo=%v)\n", report.Version, report.GOOS, report.GOARCH, report.CGOEnabled)
	for _, t := range report.Tools {
		_, _ = fmt.Fprintf(rt.Stdout, "  %-10s %-9s %s\n", t.Name, t.Status, t.Version)
	}
	_, err := fmt.Fprintf(rt.Stdout, "Plugins discovered: %d\n", len(report.Plugins))
	return err
}

func (rt *Runtime) runPlugins(ctx context.Context, args []string) error {
	sub := "list"
	rest := args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub = args[0]
		rest = args[1:]
	}
	if sub == "trust" {
		fs, jsonFlag := newFlagSet("plugins trust", rt.JSONOut)
		pos, err := splitFlagsAndPositionals(fs, rest)
		if err != nil {
			return err
		}
		if len(pos) == 0 {
			return errors.New("plugins trust requires <executable-path>")
		}
		regPath := plugin.DefaultTrustRegistryPath(rt.Paths.StateDir)
		entry, err := plugin.TrustFile(regPath, pos[0])
		if err != nil {
			return err
		}
		if *jsonFlag {
			return writeJSON(rt.Stdout, entry)
		}
		_, err = fmt.Fprintf(rt.Stdout, "Trusted plugin %s (sha256=%s)\n", entry.Path, entry.SHA256)
		return err
	}
	if sub != "list" {
		return fmt.Errorf("unknown plugins subcommand %q (expected: list|trust)", sub)
	}
	fs, jsonFlag := newFlagSet("plugins list", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "optional workspace slug or path")
	trustWSFlag := fs.Bool("trust-workspace-plugins", false, "opt in to probing workspace-local .gforge/plugins binaries")
	if _, err := splitFlagsAndPositionals(fs, rest); err != nil {
		return err
	}
	if *trustWSFlag {
		ctx = app.WithTrustWorkspacePlugins(ctx)
	}
	var items []plugin.Info
	if rt.Remote != nil {
		ep := "/api/v1/plugins"
		if *wsFlag != "" {
			ep += "?workspace=" + url.QueryEscape(*wsFlag)
		}
		var resp struct {
			Plugins []plugin.Info `json:"plugins"`
		}
		if err := rt.Remote.DecodeJSON(ctx, http.MethodGet, ep, nil, &resp); err != nil {
			return err
		}
		items = resp.Plugins
	} else {
		items = rt.App.ListPlugins(ctx, *wsFlag)
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"plugins": items})
	}
	if len(items) == 0 {
		_, err := fmt.Fprintln(rt.Stdout, "No external gforge-* plugins discovered.")
		return err
	}
	for _, p := range items {
		_, _ = fmt.Fprintf(rt.Stdout, "  %-16s %-10s %-10s (%s) %s\n", p.Name, p.Version, p.Status, p.License, p.Executable)
	}
	return nil
}

func (rt *Runtime) runWorkspace(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("workspace requires a subcommand: list|register|show|remove")
	}
	switch args[0] {
	case "list":
		return rt.runWorkspaceList(ctx, args[1:])
	case "register":
		return rt.runWorkspaceRegister(ctx, args[1:])
	case "show":
		return rt.runWorkspaceShow(ctx, args[1:])
	case "remove":
		return rt.runWorkspaceRemove(ctx, args[1:])
	case "checkouts":
		return rt.runWorkspaceCheckouts(ctx, args[1:])
	case "switch-checkout":
		return rt.runWorkspaceSwitchCheckout(ctx, args[1:])
	default:
		return fmt.Errorf("unknown workspace subcommand %q", args[0])
	}
}

func (rt *Runtime) runWorkspaceCheckouts(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("workspace checkouts", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	pos, err := splitFlagsAndPositionals(fs, args)
	if err != nil {
		return err
	}
	wsArg := *wsFlag
	if wsArg == "" && len(pos) > 0 {
		wsArg = pos[0]
	}
	wsTarget := defaultWorkspaceArg(wsArg)
	var items []store.ProjectCheckoutRecord
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/checkouts", url.PathEscape(wsTarget))
		var resp struct {
			Checkouts []store.ProjectCheckoutRecord `json:"checkouts"`
		}
		if err := rt.Remote.DecodeJSON(ctx, http.MethodGet, ep, nil, &resp); err != nil {
			return err
		}
		items = resp.Checkouts
	} else {
		items, err = rt.App.ListProjectCheckouts(ctx, wsTarget)
		if err != nil {
			return err
		}
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"checkouts": items})
	}
	for _, c := range items {
		mark := " "
		if c.IsActive {
			mark = "*"
		}
		_, _ = fmt.Fprintf(rt.Stdout, "%s %-14s %-18s %s\n", mark, c.CheckoutID, c.Branch, c.Path)
	}
	return nil
}

func (rt *Runtime) runWorkspaceSwitchCheckout(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("workspace switch-checkout", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	pos, err := requirePositionals(fs, args, 1, "workspace switch-checkout requires <checkoutId>")
	if err != nil {
		return err
	}
	wsTarget := defaultWorkspaceArg(*wsFlag)
	var rec store.ProjectCheckoutRecord
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/checkouts/activate", url.PathEscape(wsTarget))
		if err := rt.Remote.DecodeJSON(ctx, http.MethodPost, ep, map[string]any{"checkoutId": pos[0]}, &rec); err != nil {
			return err
		}
	} else {
		rec, err = rt.App.ActivateProjectCheckout(ctx, wsTarget, pos[0])
		if err != nil {
			return err
		}
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, rec)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Activated checkout %s (%s) -> %s\n", rec.CheckoutID, rec.Branch, rec.Path)
	return err
}

func (rt *Runtime) runWorkspaceList(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("workspace list", rt.JSONOut)
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	var items []app.WorkspaceSummary
	var err error
	if rt.Remote != nil {
		var resp struct {
			Workspaces []app.WorkspaceSummary `json:"workspaces"`
		}
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, "/api/v1/workspaces", nil, &resp)
		items = resp.Workspaces
	} else {
		items, err = rt.App.ListWorkspaces(ctx)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"workspaces": items})
	}
	for _, w := range items {
		_, _ = fmt.Fprintf(rt.Stdout, "  %-20s %-10s %s (%d palettes)\n", w.Slug, w.Engine, w.Path, w.PaletteCount)
	}
	return nil
}

func (rt *Runtime) runWorkspaceRegister(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("workspace register", rt.JSONOut)
	pathFlag := fs.String("path", ".", "workspace directory path")
	slugFlag := fs.String("slug", "", "workspace slug")
	nameFlag := fs.String("name", "", "workspace name")
	engineFlag := fs.String("engine", "", "engine target")
	initFlag := fs.Bool("init", false, "initialize gforge.toml if missing")
	pos, err := splitFlagsAndPositionals(fs, args)
	if err != nil {
		return err
	}
	target := *pathFlag
	if len(pos) > 0 {
		target = pos[0]
	}
	var res app.WorkspaceSummary
	if rt.Remote != nil {
		body := map[string]any{
			"path":          target,
			"slug":          *slugFlag,
			"name":          *nameFlag,
			"initIfMissing": *initFlag,
		}
		if *engineFlag != "" {
			body["engine"] = *engineFlag
		}
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, "/api/v1/workspaces", body, &res)
	} else {
		res, err = rt.App.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
			Path: target, Slug: *slugFlag, Name: *nameFlag, Engine: *engineFlag, InitIfMissing: *initFlag,
		})
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Registered workspace %s -> %s\n", res.Slug, res.StudioURL)
	return err
}

func (rt *Runtime) runWorkspaceShow(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("workspace show", rt.JSONOut)
	pos, err := requirePositionals(fs, args, 1, "workspace show requires <slug>")
	if err != nil {
		return err
	}
	var res app.WorkspaceSummary
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, "/api/v1/workspaces/"+url.PathEscape(pos[0]), nil, &res)
	} else {
		res, err = rt.App.GetWorkspace(ctx, pos[0])
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "%s (%s): %s\nStudio: %s\n", res.Slug, res.Engine, res.Path, res.StudioURL)
	return err
}

func (rt *Runtime) runWorkspaceRemove(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("workspace remove", rt.JSONOut)
	pos, err := requirePositionals(fs, args, 1, "workspace remove requires <slug>")
	if err != nil {
		return err
	}
	if rt.Remote != nil {
		if _, err := rt.Remote.DoJSON(ctx, http.MethodDelete, "/api/v1/workspaces/"+url.PathEscape(pos[0]), nil); err != nil {
			return err
		}
	} else if err := rt.App.DeleteWorkspace(ctx, pos[0]); err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"deleted": true})
	}
	_, err = fmt.Fprintf(rt.Stdout, "Removed workspace %s from daemon index.\n", pos[0])
	return err
}

func (rt *Runtime) runDelivery(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("delivery requires a subcommand: list|create")
	}
	switch args[0] {
	case "list":
		return rt.runDeliveryList(ctx, args[1:])
	case "create":
		return rt.runDeliveryCreate(ctx, args[1:])
	default:
		return fmt.Errorf("unknown delivery subcommand %q", args[0])
	}
}

func (rt *Runtime) runDeliveryList(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("delivery list", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "optional workspace slug")
	limitFlag := fs.Int("limit", 50, "maximum deliveries")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	var items []store.DeliveryRecord
	var err error
	if rt.Remote != nil {
		items, err = rt.fetchRemoteDeliveries(ctx, *wsFlag, *limitFlag)
	} else {
		items, err = rt.App.ListDeliveries(ctx, *wsFlag, *limitFlag)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"deliveries": items})
	}
	for _, d := range items {
		_, _ = fmt.Fprintf(rt.Stdout, "  %s  %-12s  %s\n", d.ID, d.WorkspaceSlug, d.StudioURL)
	}
	return nil
}

func (rt *Runtime) fetchRemoteDeliveries(ctx context.Context, ws string, limit int) ([]store.DeliveryRecord, error) {
	q := url.Values{}
	if ws != "" {
		q.Set("workspace", ws)
	}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	ep := "/api/v1/deliveries"
	if enc := q.Encode(); enc != "" {
		ep += "?" + enc
	}
	var resp struct {
		Deliveries []store.DeliveryRecord `json:"deliveries"`
	}
	if err := rt.Remote.DecodeJSON(ctx, http.MethodGet, ep, nil, &resp); err != nil {
		return nil, err
	}
	return resp.Deliveries, nil
}

func (rt *Runtime) runDeliveryCreate(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("delivery create", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	domFlag := fs.String("domain", "palette", "delivery domain")
	targetFlag := fs.String("target", "", "target asset/palette ID")
	titleFlag := fs.String("title", "", "delivery title")
	summaryFlag := fs.String("summary", "", "delivery summary")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	wsVal := defaultWorkspaceArg(*wsFlag)
	in := app.CreateDeliveryInput{
		Domain:   *domFlag,
		TargetID: *targetFlag,
		Title:    *titleFlag,
		Summary:  *summaryFlag,
	}
	if strings.ContainsAny(wsVal, `/\`) || wsVal == "." {
		in.WorkspacePath = wsVal
	} else {
		in.WorkspaceSlug = wsVal
	}
	var item store.DeliveryRecord
	var err error
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, "/api/v1/deliveries", map[string]any{
			"workspaceSlug": in.WorkspaceSlug,
			"workspacePath": in.WorkspacePath,
			"domain":        in.Domain,
			"targetId":      in.TargetID,
			"title":         in.Title,
			"summary":       in.Summary,
		}, &item)
	} else {
		item, err = rt.App.CreateDelivery(ctx, in)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, item)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Delivery created: %s\nStudio URL: %s\n", item.ID, item.StudioURL)
	return err
}
