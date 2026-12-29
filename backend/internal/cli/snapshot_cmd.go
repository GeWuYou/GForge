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

	"github.com/GeWuYou/GForge/internal/app"
)

func (rt *Runtime) runSnapshot(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("snapshot requires a subcommand: list|create|diff|rollback")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list":
		return rt.runSnapshotList(ctx, rest)
	case "create":
		return rt.runSnapshotCreate(ctx, rest)
	case "diff":
		return rt.runSnapshotDiff(ctx, rest)
	case "rollback":
		return rt.runSnapshotRollback(ctx, rest)
	default:
		return fmt.Errorf("unknown snapshot subcommand %q (expected: list|create|diff|rollback)", sub)
	}
}

func (rt *Runtime) runSnapshotList(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("snapshot list", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	domFlag := fs.String("domain", "", "optional domain filter")
	targetFlag := fs.String("target", "", "optional target ID filter")
	limitFlag := fs.Int("limit", 50, "maximum snapshots")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var items []app.SpecSnapshotView
	var err error
	if rt.Remote != nil {
		items, err = rt.fetchRemoteSnapshots(ctx, ws, *domFlag, *targetFlag, *limitFlag)
	} else {
		items, err = rt.App.ListSpecSnapshots(ctx, ws, *domFlag, *targetFlag, *limitFlag)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"snapshots": items})
	}
	for _, s := range items {
		_, _ = fmt.Fprintf(rt.Stdout, "  v%-3d %-10s %-18s %s  %s\n", s.Version, s.Domain, s.TargetID, s.ID, s.Label)
	}
	return nil
}

func (rt *Runtime) fetchRemoteSnapshots(ctx context.Context, ws, dom, target string, limit int) ([]app.SpecSnapshotView, error) {
	q := url.Values{}
	if dom != "" {
		q.Set("domain", dom)
	}
	if target != "" {
		q.Set("targetId", target)
	}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	ep := fmt.Sprintf("/api/v1/workspaces/%s/snapshots", url.PathEscape(ws))
	if enc := q.Encode(); enc != "" {
		ep += "?" + enc
	}
	var resp struct {
		Snapshots []app.SpecSnapshotView `json:"snapshots"`
	}
	if err := rt.Remote.DecodeJSON(ctx, http.MethodGet, ep, nil, &resp); err != nil {
		return nil, err
	}
	return resp.Snapshots, nil
}

func (rt *Runtime) runSnapshotCreate(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("snapshot create", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	domFlag := fs.String("domain", "", "spec domain (palette|uichrome|audio|portrait|tileset|typography)")
	targetFlag := fs.String("target", "", "target spec ID")
	labelFlag := fs.String("label", "", "optional human label")
	authorFlag := fs.String("author", "cli", "snapshot author")
	pos, err := splitFlagsAndPositionals(fs, args)
	if err != nil {
		return err
	}
	dom := *domFlag
	tid := *targetFlag
	if dom == "" && len(pos) >= 1 {
		dom = pos[0]
	}
	if tid == "" && len(pos) >= 2 {
		tid = pos[1]
	}
	if dom == "" || tid == "" {
		return errors.New("snapshot create requires --domain <d> --target <id> (or positional <domain> <id>)")
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var item app.SpecSnapshotView
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/snapshots", url.PathEscape(ws)), map[string]any{
			"domain":   dom,
			"targetId": tid,
			"label":    *labelFlag,
			"author":   *authorFlag,
		}, &item)
	} else {
		item, err = rt.App.CreateSpecSnapshot(ctx, ws, dom, tid, *labelFlag, *authorFlag)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, item)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Created snapshot %s (v%d %s/%s)\n", item.ID, item.Version, item.Domain, item.TargetID)
	return err
}

func (rt *Runtime) runSnapshotDiff(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("snapshot diff", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	compareFlag := fs.String("compare-to", "", "optional snapshot ID to compare against (default: current spec)")
	pos, err := requirePositionals(fs, args, 1, "snapshot diff requires <snapshotId>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var diff app.SnapshotDiffResult
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/snapshots/%s/diff", url.PathEscape(ws), url.PathEscape(pos[0]))
		if *compareFlag != "" {
			ep += "?compareTo=" + url.QueryEscape(*compareFlag)
		}
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, ep, nil, &diff)
	} else {
		diff, err = rt.App.DiffSpecSnapshot(ctx, ws, pos[0], *compareFlag)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, diff)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Diff %s vs %s: identical=%v changes=%d\n", diff.SnapshotID, diff.CompareTo, diff.Identical, diff.ChangeCount)
	return err
}

func (rt *Runtime) runSnapshotRollback(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("snapshot rollback", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	authorFlag := fs.String("author", "cli", "rollback author")
	pos, err := requirePositionals(fs, args, 1, "snapshot rollback requires <snapshotId>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var res app.RollbackSnapshotResult
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/snapshots/%s/rollback", url.PathEscape(ws), url.PathEscape(pos[0])), map[string]any{
			"author": *authorFlag,
		}, &res)
	} else {
		res, err = rt.App.RollbackSpecSnapshot(ctx, ws, pos[0], *authorFlag)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Rolled back %s/%s to v%d -> %s\n", res.Domain, res.TargetID, res.Restored.Version, res.RestoredFile)
	return err
}
