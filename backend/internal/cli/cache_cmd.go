// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
)

func (rt *Runtime) runCache(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("cache requires a subcommand: status|push|pull|prune")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "status":
		return rt.runCacheStatus(ctx, rest)
	case "push":
		return rt.runCachePush(ctx, rest)
	case "pull":
		return rt.runCachePull(ctx, rest)
	case "prune":
		return rt.runCachePrune(ctx, rest)
	default:
		return fmt.Errorf("unknown cache subcommand %q (expected: status|push|pull|prune)", sub)
	}
}

func (rt *Runtime) runCacheStatus(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("cache status", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var status app.BuildCacheStatus
	var err error
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/cache/status", url.PathEscape(ws))
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, ep, nil, &status)
	} else {
		status, err = rt.App.GetBuildCacheStatus(ctx, ws)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, status)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Build Cache %s: entries=%d blobs=%d bytes=%d remote=%s (configured=%v)\n",
		status.WorkspaceSlug, status.Stats.EntryCount, status.Stats.BlobCount, status.Stats.TotalBytes,
		status.RemoteCASURI, status.RemoteConfigured)
	return err
}

func (rt *Runtime) runCachePush(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("cache push", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	remoteFlag := fs.String("remote", rt.PreviewStore, "optional remote CAS store URI (s3://, http(s)://, dir://, repo://)")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var res app.BuildCacheSyncResult
	var err error
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/cache/push", url.PathEscape(ws))
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, ep, map[string]any{
			"remoteUri": strings.TrimSpace(*remoteFlag),
		}, &res)
	} else {
		res, err = rt.App.PushBuildCache(ctx, ws, *remoteFlag)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Cache push (%s -> %s): scanned=%d synced=%d uploaded=%d skipped=%d bytes=%d\n",
		res.WorkspaceSlug, res.RemoteURI, res.Report.EntriesScanned, res.Report.EntriesSynced,
		res.Report.BlobsUploaded, res.Report.BlobsSkipped, res.Report.BytesTransferred)
	return err
}

func (rt *Runtime) runCachePull(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("cache pull", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	remoteFlag := fs.String("remote", rt.PreviewStore, "optional remote CAS store URI (s3://, http(s)://, dir://, repo://)")
	targetFlag := fs.String("target", "", "optional build target to compute cache keys when --keys is omitted")
	keysFlag := fs.String("keys", "", "optional comma-separated SHA-256 cache keys to pull")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	keys := splitNonEmptyCSV(*keysFlag)
	ws := defaultWorkspaceArg(*wsFlag)
	var res app.BuildCacheSyncResult
	var err error
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/cache/pull", url.PathEscape(ws))
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, ep, map[string]any{
			"remoteUri": strings.TrimSpace(*remoteFlag),
			"target":    strings.TrimSpace(*targetFlag),
			"keys":      keys,
		}, &res)
	} else {
		res, err = rt.App.PullBuildCache(ctx, ws, *remoteFlag, *targetFlag, keys)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Cache pull (%s <- %s): scanned=%d synced=%d downloaded=%d skipped=%d missing=%d bytes=%d\n",
		res.WorkspaceSlug, res.RemoteURI, res.Report.EntriesScanned, res.Report.EntriesSynced,
		res.Report.BlobsDownloaded, res.Report.BlobsSkipped, len(res.Report.MissingKeys), res.Report.BytesTransferred)
	return err
}

func (rt *Runtime) runCachePrune(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("cache prune", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	maxAgeFlag := fs.Int64("max-age-sec", 0, "evict entries older than this many seconds (0 = unlimited)")
	maxBytesFlag := fs.Int64("max-bytes", 0, "evict oldest entries until cache size <= bytes (0 = unlimited)")
	dryRunFlag := fs.Bool("dry-run", true, "report evictions without deleting files")
	executeFlag := fs.Bool("execute", false, "permanently delete evicted cache entries and orphan blobs")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	dryRun := *dryRunFlag
	if *executeFlag {
		dryRun = false
	}
	ws := defaultWorkspaceArg(*wsFlag)
	in := app.PruneBuildCacheInput{
		MaxAgeSec: *maxAgeFlag,
		MaxBytes:  *maxBytesFlag,
		DryRun:    dryRun,
	}
	var res app.BuildCachePruneResult
	var err error
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/cache/prune", url.PathEscape(ws))
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, ep, map[string]any{
			"maxAgeSec": in.MaxAgeSec,
			"maxBytes":  in.MaxBytes,
			"dryRun":    in.DryRun,
		}, &res)
	} else {
		res, err = rt.App.PruneBuildCache(ctx, ws, in)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Cache prune %s (dryRun=%v): entriesRemoved=%d blobsRemoved=%d reclaimed=%dB remaining=%dB\n",
		res.WorkspaceSlug, res.Report.DryRun, res.Report.EntriesRemoved, res.Report.BlobsRemoved,
		res.Report.BytesReclaimed, res.Report.RemainingBytes)
	return err
}
