// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/store/blobstore"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func (rt *Runtime) runContext(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("context", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path (defaults to nearest ancestor gforge.toml)")
	revStoreFlag := fs.String("review-store", rt.ReviewStore, "override review store URI")
	prevStoreFlag := fs.String("preview-store", rt.PreviewStore, "override preview/blob store URI")
	pos, err := splitFlagsAndPositionals(fs, args)
	if err != nil {
		return err
	}
	wsArg := *wsFlag
	if wsArg == "" && len(pos) > 0 {
		wsArg = pos[0]
	}
	target := defaultWorkspaceArg(wsArg)

	if rt.Remote != nil {
		return rt.runContextRemote(ctx, target, *revStoreFlag, *prevStoreFlag, *jsonFlag)
	}

	wctx, err := rt.App.GetWorkspaceContext(ctx, target, *revStoreFlag, *prevStoreFlag)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, wctx)
	}
	return rt.printWorkspaceContext(wctx)
}

func (rt *Runtime) runContextRemote(ctx context.Context, target, revStore, prevStore string, jsonOut bool) error {
	q := url.Values{}
	if revStore != "" {
		q.Set("reviewStore", revStore)
	}
	if prevStore != "" {
		q.Set("previewStore", prevStore)
	}
	ep := fmt.Sprintf("/api/v1/workspaces/%s/context", url.PathEscape(target))
	if enc := q.Encode(); enc != "" {
		ep += "?" + enc
	}
	raw, err := rt.Remote.DoJSON(ctx, http.MethodGet, ep, nil)
	if err != nil {
		return err
	}
	if jsonOut {
		return rt.writeFormattedRawJSON(raw)
	}
	var wctx app.WorkspaceContext
	if json.Unmarshal(raw, &wctx) != nil {
		return rt.writeFormattedRawJSON(raw)
	}
	return rt.printWorkspaceContext(wctx)
}

func (rt *Runtime) printWorkspaceContext(wctx app.WorkspaceContext) error {
	_, _ = fmt.Fprintf(rt.Stdout, "Project: %s (%s, engine=%s, checkout=%s, branch=%s)\n",
		wctx.Name, wctx.ProjectID, wctx.Engine, wctx.ActiveCheckout, wctx.Branch)
	_, _ = fmt.Fprintf(rt.Stdout, "Stores:  review=%s | preview=%s\n", wctx.ReviewStoreURI, wctx.PreviewStoreURI)
	_, _ = fmt.Fprintf(rt.Stdout, "Reviews: total=%d pending=%d revise=%d approved=%d failedGates=%d changedVsHead=%d\n",
		wctx.ReviewSummary.Total, wctx.ReviewSummary.Pending, wctx.ReviewSummary.Revise,
		wctx.ReviewSummary.Approved, wctx.ReviewSummary.FailedGates, wctx.ReviewSummary.ChangedVsHead)
	_, err := fmt.Fprintf(rt.Stdout, "Studio:  %s\n", wctx.StudioURL)
	return err
}

func (rt *Runtime) runObserve(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("observe", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	domFlag := fs.String("domain", "", "optional domain filter")
	revStoreFlag := fs.String("review-store", rt.ReviewStore, "override review store URI")
	qFlag := fs.String("q", "", "optional case-insensitive search substring")
	kindFlag := fs.String("kind", "", "optional case-insensitive asset kind filter")
	presetFlag := fs.String("preset", "", "optional preset filter: all|changed|unreviewed|revise|failed|staged")
	sortFlag := fs.String("sort", "", "optional sort field: name|status|gate|updated|kind|domain")
	orderFlag := fs.String("order", "", "optional sort order: asc|desc")
	pageFlag := fs.Int("page", 0, "optional 1-based page number")
	pageSizeFlag := fs.Int("page-size", 0, "optional page size (1..200)")
	refreshFlag := fs.Bool("refresh", false, "bypass cached workspace observation scan")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	target := defaultWorkspaceArg(*wsFlag)
	opts := app.ObservedListOptions{
		Domain:         *domFlag,
		ReviewStoreURI: *revStoreFlag,
		ListQueryOptions: app.ListQueryOptions{
			Query:    *qFlag,
			Kind:     *kindFlag,
			Preset:   *presetFlag,
			Sort:     *sortFlag,
			Order:    *orderFlag,
			Page:     *pageFlag,
			PageSize: *pageSizeFlag,
			Refresh:  *refreshFlag,
		},
	}
	if rt.Remote != nil {
		return rt.runObserveRemote(ctx, target, opts, *jsonFlag)
	}
	cat, err := rt.App.ListObservedAssetsPage(ctx, target, opts)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, cat)
	}
	rt.printObservedCatalog(cat)
	return nil
}

func (rt *Runtime) runObserveRemote(ctx context.Context, target string, opts app.ObservedListOptions, jsonOut bool) error {
	raw, err := rt.fetchRemoteObserved(ctx, target, opts)
	if err != nil {
		return err
	}
	if jsonOut {
		return rt.writeRawJSON(raw)
	}
	var cat app.ObservedCatalogPage
	if json.Unmarshal(raw, &cat) != nil {
		return rt.writeRawJSON(raw)
	}
	rt.printObservedCatalog(cat)
	return nil
}

func (rt *Runtime) printObservedCatalog(cat app.ObservedCatalogPage) {
	_, _ = fmt.Fprintf(rt.Stdout, "Observed %d/%d assets (page %d/%d, %d warnings):\n", len(cat.Assets), cat.Total, cat.Page, cat.TotalPages, len(cat.Warnings))
	for _, a := range cat.Assets {
		_, _ = fmt.Fprintf(rt.Stdout, "  %-9s %-12s %-8s %s (%s)\n", a.Domain, a.Kind, a.GitStatus, a.CanonicalID, a.RelPath)
	}
}

func (rt *Runtime) fetchRemoteObserved(ctx context.Context, target string, opts app.ObservedListOptions) ([]byte, error) {
	q := url.Values{}
	if opts.Domain != "" {
		q.Set("domain", opts.Domain)
	}
	if opts.ReviewStoreURI != "" {
		q.Set("reviewStore", opts.ReviewStoreURI)
	}
	appendListQueryValues(q, opts.ListQueryOptions)
	ep := fmt.Sprintf("/api/v1/workspaces/%s/observed", url.PathEscape(target))
	if enc := q.Encode(); enc != "" {
		ep += "?" + enc
	}
	return rt.Remote.DoJSON(ctx, "GET", ep, nil)
}

func appendListQueryValues(q url.Values, opts app.ListQueryOptions) {
	if opts.Query != "" {
		q.Set("q", opts.Query)
	}
	if opts.Kind != "" {
		q.Set("kind", opts.Kind)
	}
	if opts.Preset != "" {
		q.Set("preset", opts.Preset)
	}
	if opts.Sort != "" {
		q.Set("sort", opts.Sort)
	}
	if opts.Order != "" {
		q.Set("order", opts.Order)
	}
	if opts.Page > 0 {
		q.Set("page", strconv.Itoa(opts.Page))
	}
	if opts.PageSize > 0 {
		q.Set("pageSize", strconv.Itoa(opts.PageSize))
	}
	if opts.Refresh {
		q.Set("refresh", "true")
	}
}

func (rt *Runtime) writeRawJSON(raw []byte) error {
	_, err := rt.Stdout.Write(append(bytes.TrimRight(raw, "\n"), '\n'))
	return err
}

func (rt *Runtime) runStage(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("stage", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	domFlag := fs.String("domain", "mediaqa", "domain: palette|uichrome|sprite|audio|portrait|mediaqa")
	batchFlag := fs.String("batch", "", "optional batch ID")
	titleFlag := fs.String("title", "", "batch title")
	originFlag := fs.String("origin", "", "origin tag (e.g. worktree:01, scratch, candidate)")
	storeFlag := fs.String("preview-store", rt.PreviewStore, "override preview/blob store URI (cas://local|repo://...|dir://...)")
	modeFlag := fs.String("mode", "", "staging mode: copy (default) or ref")
	pos, err := splitFlagsAndPositionals(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return errors.New("stage requires one or more file paths: gforge stage <file1> [file2...]")
	}
	targetWS := defaultWorkspaceArg(*wsFlag)
	var batch blobstore.StagedBatch
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/staged", url.PathEscape(targetWS))
		body := map[string]any{
			"batchId":      *batchFlag,
			"domain":       *domFlag,
			"title":        *titleFlag,
			"origin":       *originFlag,
			"files":        pos,
			"previewStore": *storeFlag,
			"mode":         *modeFlag,
		}
		if err := rt.Remote.DecodeJSON(ctx, http.MethodPost, ep, body, &batch); err != nil {
			return err
		}
	} else {
		batch, err = rt.App.StageAssets(ctx, targetWS, app.StageAssetsInput{
			BatchID:         *batchFlag,
			Domain:          *domFlag,
			Title:           *titleFlag,
			Origin:          *originFlag,
			Files:           pos,
			PreviewStoreURI: *storeFlag,
			Mode:            *modeFlag,
		})
		if err != nil {
			return err
		}
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, batch)
	}
	_, _ = fmt.Fprintf(rt.Stdout, "Staged batch %s (%d items, store=%s):\n", batch.ID, len(batch.Items), batch.StoreURI)
	for _, it := range batch.Items {
		_, _ = fmt.Fprintf(rt.Stdout, "  %s -> %s (%s, %d B)\n", it.Name, it.PreviewURL, it.Mode, it.ByteSize)
	}
	return nil
}

func (rt *Runtime) runStaged(ctx context.Context, args []string) error {
	sub := "list"
	rest := args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub = args[0]
		rest = args[1:]
	}
	if sub != "list" {
		return fmt.Errorf("unknown staged subcommand %q (expected: list)", sub)
	}
	fs, jsonFlag := newFlagSet("staged list", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	domFlag := fs.String("domain", "", "optional domain filter")
	limitFlag := fs.Int("limit", 50, "maximum batches")
	if _, err := splitFlagsAndPositionals(fs, rest); err != nil {
		return err
	}
	targetWS := defaultWorkspaceArg(*wsFlag)
	var batches []blobstore.StagedBatch
	var err error
	if rt.Remote != nil {
		batches, err = rt.fetchRemoteStagedBatches(ctx, targetWS, *domFlag, *limitFlag)
	} else {
		batches, err = rt.App.ListStagedBatches(ctx, targetWS, *domFlag, *limitFlag)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"batches": batches})
	}
	for _, b := range batches {
		_, _ = fmt.Fprintf(rt.Stdout, "  %s  %-9s  %d items  store=%s  %s\n", b.ID, b.Domain, len(b.Items), b.StoreURI, b.Title)
	}
	return nil
}

func (rt *Runtime) fetchRemoteStagedBatches(ctx context.Context, targetWS, domain string, limit int) ([]blobstore.StagedBatch, error) {
	q := url.Values{}
	if domain != "" {
		q.Set("domain", domain)
	}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	ep := fmt.Sprintf("/api/v1/workspaces/%s/staged", url.PathEscape(targetWS))
	if enc := q.Encode(); enc != "" {
		ep += "?" + enc
	}
	var resp struct {
		Batches []blobstore.StagedBatch `json:"batches"`
	}
	if err := rt.Remote.DecodeJSON(ctx, http.MethodGet, ep, nil, &resp); err != nil {
		return nil, err
	}
	return resp.Batches, nil
}

func (rt *Runtime) runSchema(args []string) error {
	fs, jsonFlag := newFlagSet("schema", rt.JSONOut)
	pos, err := splitFlagsAndPositionals(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 || pos[0] == "list" {
		names := workspace.ListEmbeddedSchemas()
		if *jsonFlag {
			return writeJSON(rt.Stdout, map[string]any{"schemas": names})
		}
		for _, n := range names {
			_, _ = fmt.Fprintln(rt.Stdout, n)
		}
		return nil
	}
	raw, err := workspace.ReadEmbeddedSchema(pos[0])
	if err != nil {
		return err
	}
	var parsed any
	if json.Unmarshal(raw, &parsed) == nil {
		return writeJSON(rt.Stdout, parsed)
	}
	_, err = rt.Stdout.Write(raw)
	return err
}
