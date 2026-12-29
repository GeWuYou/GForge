// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/GeWuYou/GForge/internal/app"
)

func (rt *Runtime) runGC(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("gc", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	dryRunFlag := fs.Bool("dry-run", true, "report unreferenced CAS blobs without deleting them")
	executeFlag := fs.Bool("execute", false, "permanently prune unreferenced CAS blobs (overrides --dry-run)")
	storeFlag := fs.String("preview-store", rt.PreviewStore, "override preview/blob store URI")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	dryRun := *dryRunFlag
	if *executeFlag {
		dryRun = false
	}
	targetWS := defaultWorkspaceArg(*wsFlag)

	var res app.GCResult
	var err error
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/gc", url.PathEscape(targetWS))
		body := map[string]any{
			"dryRun":       dryRun,
			"previewStore": *storeFlag,
		}
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, ep, body, &res)
	} else {
		res, err = rt.App.RunWorkspaceGC(ctx, targetWS, app.GCOptions{
			DryRun:          dryRun,
			PreviewStoreURI: *storeFlag,
		})
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	mode := "dry-run"
	if !res.DryRun {
		mode = "executed"
	}
	_, err = fmt.Fprintf(rt.Stdout, "GC (%s) %s [%s]: total=%d referenced=%d orphanBlobs=%d reclaimed=%d B orphanFiles=%d\n",
		mode, res.WorkspaceSlug, res.StoreURI, res.TotalBlobs, res.ReferencedBlobs, res.OrphanBlobs, res.ReclaimedBytes, len(res.OrphanFiles))
	return err
}
