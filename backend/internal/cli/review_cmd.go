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
	"github.com/GeWuYou/GForge/internal/domain/palette"
)

func (rt *Runtime) runReview(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("review requires a subcommand: inbox|list|summary|set|batch|annotate|reply|resolve|sync|export")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list", "inbox":
		return rt.runReviewList(ctx, rest)
	case "summary":
		return rt.runReviewSummary(ctx, rest)
	case "set":
		return rt.runReviewSet(ctx, rest)
	case "batch":
		return rt.runReviewBatch(ctx, rest)
	case "annotate":
		return rt.runReviewAnnotate(ctx, rest)
	case "reply":
		return rt.runReviewReply(ctx, rest)
	case "resolve":
		return rt.runReviewResolve(ctx, rest)
	case "sync":
		return rt.runReviewSync(ctx, rest)
	case "export":
		return rt.runReviewExport(ctx, rest)
	default:
		return fmt.Errorf("unknown review subcommand %q", sub)
	}
}

func (rt *Runtime) runReviewList(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("review inbox", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	domainFlag := fs.String("domain", "", "optional domain filter: palette|uichrome|sprite|audio|portrait|mediaqa")
	statusFlag := fs.String("status", "", "optional status filter: pending|approved|revise|dropped")
	changedFlag := fs.Bool("changed", false, "only show assets modified/added/untracked vs git HEAD")
	failedFlag := fs.Bool("failed", false, "only show assets with failing audit gates")
	storeFlag := fs.String("review-store", rt.ReviewStore, "override review store URI")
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
	opts := app.ReviewListOptions{
		Domain:         *domainFlag,
		Status:         *statusFlag,
		ChangedOnly:    *changedFlag,
		FailedOnly:     *failedFlag,
		ReviewStoreURI: *storeFlag,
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
		return rt.runReviewListRemote(ctx, target, opts, *jsonFlag)
	}
	page, err := rt.App.ListWorkspaceReviewsPage(ctx, target, opts)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, page)
	}
	rt.printReviewPage(page)
	return nil
}

func (rt *Runtime) runReviewListRemote(ctx context.Context, target string, opts app.ReviewListOptions, jsonOut bool) error {
	raw, err := rt.fetchRemoteReviews(ctx, target, opts)
	if err != nil {
		return err
	}
	if jsonOut {
		return rt.writeRawJSON(raw)
	}
	var page app.ReviewListPage
	if json.Unmarshal(raw, &page) != nil {
		return rt.writeRawJSON(raw)
	}
	rt.printReviewPage(page)
	return nil
}

func (rt *Runtime) printReviewPage(page app.ReviewListPage) {
	for _, it := range page.Reviews {
		_, _ = fmt.Fprintf(rt.Stdout, "  %-9s %-28s status=%-8s git=%-9s audit=%v  %s\n",
			it.Domain, it.TargetID, it.Status, it.GitStatus, it.AuditPassed, it.StudioPath)
	}
}

func (rt *Runtime) fetchRemoteReviews(ctx context.Context, target string, opts app.ReviewListOptions) ([]byte, error) {
	q := url.Values{}
	if opts.Domain != "" {
		q.Set("domain", opts.Domain)
	}
	if opts.Status != "" {
		q.Set("status", opts.Status)
	}
	if opts.ChangedOnly {
		q.Set("changedOnly", "true")
	}
	if opts.FailedOnly {
		q.Set("failedOnly", "true")
	}
	if opts.ReviewStoreURI != "" {
		q.Set("reviewStore", opts.ReviewStoreURI)
	}
	appendListQueryValues(q, opts.ListQueryOptions)
	ep := fmt.Sprintf("/api/v1/workspaces/%s/reviews", url.PathEscape(target))
	if enc := q.Encode(); enc != "" {
		ep += "?" + enc
	}
	return rt.Remote.DoJSON(ctx, "GET", ep, nil)
}

func (rt *Runtime) runReviewSummary(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("review summary", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	storeFlag := fs.String("review-store", rt.ReviewStore, "override review store URI")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	targetWS := defaultWorkspaceArg(*wsFlag)
	var sum app.ReviewSummary
	var err error
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/reviews/summary", url.PathEscape(targetWS))
		if *storeFlag != "" {
			ep += "?reviewStore=" + url.QueryEscape(*storeFlag)
		}
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, ep, nil, &sum)
	} else {
		sum, err = rt.App.GetWorkspaceReviewSummary(ctx, targetWS, *storeFlag)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, sum)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Total=%d pending=%d revise=%d approved=%d dropped=%d failed=%d changed=%d stale=%d (store=%s)\n",
		sum.Total, sum.Pending, sum.Revise, sum.Approved, sum.Dropped, sum.FailedGates, sum.ChangedVsHead, sum.Stale, sum.StoreURI)
	return err
}

func (rt *Runtime) runReviewSet(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("review set", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	statusFlag := fs.String("status", palette.FeedbackApproved, "status: pending|approved|revise|dropped")
	notesFlag := fs.String("notes", "", "review notes")
	detailFlag := fs.String("detail-json", "", "optional structured detail JSON")
	shaFlag := fs.String("sha256", "", "optional content SHA-256 anchor")
	originFlag := fs.String("origin", "", "optional origin tag")
	subTargetFlag := fs.String("sub-target", "", "optional JSON subTarget object (e.g. '{\"frame\":2}')")
	storeFlag := fs.String("review-store", rt.ReviewStore, "override review store URI")
	forceFlag := fs.Bool("force", false, "force approval even when audit gates fail")
	blockFlag := fs.Bool("block-on-gate-fail", false, "enforce blockApproveOnGateFail policy gate")
	pos, err := requirePositionals(fs, args, 2, "review set requires <domain> <id>")
	if err != nil {
		return err
	}
	var subTarget map[string]any
	if *subTargetFlag != "" {
		if uErr := json.Unmarshal([]byte(*subTargetFlag), &subTarget); uErr != nil {
			return fmt.Errorf("parse --sub-target JSON: %w", uErr)
		}
	}
	targetWS := defaultWorkspaceArg(*wsFlag)
	var saved app.AssetFeedback
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/reviews/%s/%s",
			url.PathEscape(targetWS), url.PathEscape(pos[0]), url.PathEscape(pos[1]))
		body := map[string]any{
			"status":        *statusFlag,
			"notes":         *notesFlag,
			"detailJson":    *detailFlag,
			"contentSha256": *shaFlag,
			"origin":        *originFlag,
			"subTarget":     subTarget,
			"reviewStore":   *storeFlag,
			"force":         *forceFlag,
		}
		if *blockFlag {
			body["blockApproveOnGateFail"] = true
		}
		err = rt.Remote.DecodeJSON(ctx, http.MethodPut, ep, body, &saved)
	} else {
		var blockPtr *bool
		if *blockFlag {
			v := true
			blockPtr = &v
		}
		saved, err = rt.App.SaveAssetFeedbackWithOptions(ctx, targetWS, pos[0], pos[1], *statusFlag, *notesFlag, *detailFlag, app.SaveFeedbackOptions{
			ContentSHA256:          *shaFlag,
			Origin:                 *originFlag,
			SubTarget:              subTarget,
			ReviewStoreURI:         *storeFlag,
			ForceApprove:           *forceFlag,
			BlockApproveOnGateFail: blockPtr,
		})
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, saved)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Saved %s review for %s: status=%s (store=%s)\n", saved.Domain, saved.TargetID, saved.Status, saved.StoreURI)
	return err
}

func (rt *Runtime) runReviewBatch(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("review batch", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	fileFlag := fs.String("file", "", "JSON file containing {\"items\":[...]} or [...]")
	storeFlag := fs.String("review-store", rt.ReviewStore, "override review store URI")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	if *fileFlag == "" {
		return errors.New("review batch requires --file <path>")
	}
	// #nosec G304 -- explicit CLI --file argument.
	raw, err := os.ReadFile(*fileFlag)
	if err != nil {
		return err
	}
	var items []app.BatchFeedbackItem
	var wrapper struct {
		Items []app.BatchFeedbackItem `json:"items"`
	}
	if json.Unmarshal(raw, &wrapper) == nil && len(wrapper.Items) > 0 {
		items = wrapper.Items
	} else if err := json.Unmarshal(raw, &items); err != nil {
		return fmt.Errorf("parse batch file: %w", err)
	}
	targetWS := defaultWorkspaceArg(*wsFlag)
	var saved []app.AssetFeedback
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/reviews/batch", url.PathEscape(targetWS))
		var resp struct {
			Saved []app.AssetFeedback `json:"saved"`
		}
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, ep, map[string]any{
			"reviewStore": *storeFlag,
			"items":       items,
		}, &resp)
		saved = resp.Saved
	} else {
		saved, err = rt.App.BatchSaveAssetFeedback(ctx, targetWS, items, *storeFlag)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"saved": saved})
	}
	_, err = fmt.Fprintf(rt.Stdout, "Saved %d review verdicts.\n", len(saved))
	return err
}

func (rt *Runtime) runReviewSync(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("review sync", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	fromFlag := fs.String("from", "", "source review store URI")
	toFlag := fs.String("to", "", "destination review store URI")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	if *fromFlag == "" || *toFlag == "" {
		return errors.New("review sync requires --from <uri> and --to <uri>")
	}
	count, err := rt.App.SyncWorkspaceReviews(ctx, defaultWorkspaceArg(*wsFlag), *fromFlag, *toFlag)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"synced": count, "from": *fromFlag, "to": *toFlag})
	}
	_, err = fmt.Fprintf(rt.Stdout, "Synced %d review record(s) from %s to %s.\n", count, *fromFlag, *toFlag)
	return err
}

func (rt *Runtime) runReviewExport(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("review export", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	fromFlag := fs.String("from", rt.ReviewStore, "source review store URI (defaults to active store)")
	toFlag := fs.String("to", "repo://.gforge/reviews/reviews.json", "destination review store URI")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	count, err := rt.App.SyncWorkspaceReviews(ctx, defaultWorkspaceArg(*wsFlag), *fromFlag, *toFlag)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"exported": count, "to": *toFlag})
	}
	_, err = fmt.Fprintf(rt.Stdout, "Exported %d review record(s) to %s.\n", count, *toFlag)
	return err
}
