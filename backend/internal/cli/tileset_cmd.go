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
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain/tileset"
)

func (rt *Runtime) runTileset(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("tileset requires a subcommand: list|get|show|sample|save|audit|export|delete|rename|duplicate|tag")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list":
		return rt.runTilesetList(ctx, rest)
	case "get", "show":
		return rt.runTilesetGet(ctx, rest)
	case "sample":
		return rt.runTilesetSample(ctx, rest)
	case "save":
		return rt.runTilesetSave(ctx, rest)
	case "audit":
		return rt.runTilesetAudit(ctx, rest)
	case "export":
		return rt.runTilesetExport(ctx, rest)
	case "delete":
		return rt.runTilesetDelete(ctx, rest)
	case "rename":
		return rt.runLabRename(ctx, "tileset", rest)
	case "duplicate":
		return rt.runLabDuplicate(ctx, "tileset", rest)
	case "tag":
		return rt.runLabTag(ctx, "tileset", rest)
	default:
		return fmt.Errorf("unknown tileset subcommand %q", sub)
	}
}

func (rt *Runtime) runTilesetList(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("tileset list", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var items []app.TilesetSummary
	var err error
	if rt.Remote != nil {
		var resp struct {
			Tilesets []app.TilesetSummary `json:"tilesets"`
		}
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/%s/tilesets", url.PathEscape(ws)), nil, &resp)
		items = resp.Tilesets
	} else {
		items, err = rt.App.ListTilesets(ctx, ws)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"tilesets": items})
	}
	for _, it := range items {
		_, _ = fmt.Fprintf(rt.Stdout, "  %-24s %-7s %dx%d cov=%.1f%% audit=%v  %s\n",
			it.ID, it.AutotileMode, it.TileWidth, it.TileHeight, it.CoveragePct, it.AuditPassed, it.StudioURL)
	}
	return nil
}

func (rt *Runtime) runTilesetGet(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("tileset get", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	pos, err := requirePositionals(fs, args, 1, "tileset get requires <id>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var detail app.TilesetDetail
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/%s/tilesets/%s", url.PathEscape(ws), url.PathEscape(pos[0])), nil, &detail)
	} else {
		detail, err = rt.App.GetTileset(ctx, ws, pos[0])
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Tileset %s (%s) — %s %d/%d slots, audit=%v\nStudio: %s\n",
		detail.Spec.ID, detail.Spec.Name, detail.Audit.AutotileMode, detail.Audit.PresentSlots, detail.Audit.ExpectedSlots, detail.Audit.Passed, detail.StudioURL)
	return err
}

func (rt *Runtime) runTilesetSample(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("tileset sample", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	idFlag := fs.String("id", "starter-terrain-blob47", "tileset ID")
	nameFlag := fs.String("name", "Starter Meadow Terrain (47-Tile Blob)", "tileset display name")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var detail app.TilesetDetail
	var err error
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/tilesets/sample", url.PathEscape(ws)), map[string]any{
			"id":   *idFlag,
			"name": *nameFlag,
		}, &detail)
	} else {
		detail, err = rt.App.CreateSampleTileset(ctx, ws, *idFlag, *nameFlag)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Created sample tileset %s -> %s (audit=%v)\nStudio: %s\n",
		detail.Spec.ID, detail.FilePath, detail.Audit.Passed, detail.StudioURL)
	return err
}

func (rt *Runtime) runTilesetSave(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("tileset save", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	idFlag := fs.String("id", "", "optional tileset ID override")
	pos, err := requirePositionals(fs, args, 1, "tileset save requires <tileset.json>")
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(pos[0]) //nolint:gosec // G304: explicit CLI file argument
	if err != nil {
		return err
	}
	var spec tileset.TilesetSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return fmt.Errorf("parse tileset spec: %w", err)
	}
	id := firstNonEmptyCLI(*idFlag, spec.ID)
	ws := defaultWorkspaceArg(*wsFlag)
	var detail app.TilesetDetail
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPut, fmt.Sprintf("/api/v1/workspaces/%s/tilesets/%s", url.PathEscape(ws), url.PathEscape(id)), spec, &detail)
	} else {
		detail, err = rt.App.SaveTileset(ctx, ws, id, spec)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Saved tileset %s -> %s (audit=%v)\n", detail.Spec.ID, detail.FilePath, detail.Audit.Passed)
	return err
}

func (rt *Runtime) runTilesetAudit(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("tileset audit", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	noFailFlag := fs.Bool("no-fail", false, "exit 0 even when audit gates fail")
	pos, err := requirePositionals(fs, args, 1, "tileset audit requires <id>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var rep tileset.AuditReport
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/tilesets/%s/audit", url.PathEscape(ws), url.PathEscape(pos[0])), nil, &rep)
	} else {
		rep, err = rt.App.AuditTileset(ctx, ws, pos[0])
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		if err := writeJSON(rt.Stdout, rep); err != nil {
			return err
		}
	} else {
		_, _ = fmt.Fprintf(rt.Stdout, "Tileset Audit %s: passed=%v (%d/%d slots, pass=%d fail=%d)\n",
			rep.TilesetID, rep.Passed, rep.PresentSlots, rep.ExpectedSlots, rep.PassCount, rep.FailCount)
	}
	return auditExitError(rep.Passed, *noFailFlag, "tileset")
}

func (rt *Runtime) runTilesetExport(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("tileset export", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	targetFlag := fs.String("target", "godot", "comma-separated export targets: godot|unity|all")
	outFlag := fs.String("out", "", "optional relative export output dir")
	deliverFlag := fs.Bool("deliver", false, "create a Studio delivery link")
	pos, err := requirePositionals(fs, args, 1, "tileset export requires <id>")
	if err != nil {
		return err
	}
	targets := splitCSVTargets(*targetFlag, "godot")
	ws := defaultWorkspaceArg(*wsFlag)
	var res app.ExportTilesetResult
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/tilesets/%s/export", url.PathEscape(ws), url.PathEscape(pos[0])), map[string]any{
			"targets":        targets,
			"outDir":         *outFlag,
			"createDelivery": *deliverFlag,
		}, &res)
	} else {
		res, err = rt.App.ExportTileset(ctx, ws, pos[0], app.ExportTilesetInput{
			Targets:        targets,
			OutDir:         *outFlag,
			CreateDelivery: *deliverFlag,
		})
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Exported %d tileset artifact(s) for %s\n", len(res.Artifacts), res.TilesetID)
	return err
}

func (rt *Runtime) runTilesetDelete(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("tileset delete", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	pos, err := requirePositionals(fs, args, 1, "tileset delete requires <id>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	if rt.Remote != nil {
		_, err = rt.Remote.DoJSON(ctx, http.MethodDelete, fmt.Sprintf("/api/v1/workspaces/%s/tilesets/%s", url.PathEscape(ws), url.PathEscape(pos[0])), nil)
	} else {
		err = rt.App.DeleteTileset(ctx, ws, pos[0])
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"deleted": true, "id": pos[0]})
	}
	_, err = fmt.Fprintf(rt.Stdout, "Deleted tileset %s\n", pos[0])
	return err
}

func splitCSVTargets(raw, fallback string) []string {
	var out []string
	for _, tok := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(tok); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 && fallback != "" {
		return []string{fallback}
	}
	return out
}
