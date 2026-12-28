// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/GeWuYou/GForge/internal/domain/palette"
)

func (rt *Runtime) runReview(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("review requires a subcommand: list|set")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list":
		return rt.runReviewList(ctx, rest)
	case "set":
		return rt.runReviewSet(ctx, rest)
	default:
		return fmt.Errorf("unknown review subcommand %q", sub)
	}
}

func (rt *Runtime) runReviewList(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("review list", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	domainFlag := fs.String("domain", "", "optional domain filter: palette|uichrome|sprite|audio|portrait|mediaqa")
	statusFlag := fs.String("status", "", "optional status filter: pending|approved|revise|dropped")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	items, err := rt.App.ListWorkspaceReviews(ctx, defaultWorkspaceArg(*wsFlag), *domainFlag, *statusFlag)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"reviews": items})
	}
	for _, it := range items {
		_, _ = fmt.Fprintf(rt.Stdout, "  %-10s %-20s status=%-8s audit=%v  %s\n",
			it.Domain, it.TargetID, it.Status, it.AuditPassed, it.StudioURL)
	}
	return nil
}

func (rt *Runtime) runReviewSet(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("review set", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	statusFlag := fs.String("status", palette.FeedbackApproved, "status: pending|approved|revise|dropped")
	notesFlag := fs.String("notes", "", "review notes")
	detailFlag := fs.String("detail-json", "", "optional structured detail JSON")
	pos, err := splitFlagsAndPositionals(fs, args)
	if err != nil || len(pos) < 2 {
		return errors.New("review set requires <domain> <id>")
	}
	saved, err := rt.App.SaveAssetFeedback(ctx, defaultWorkspaceArg(*wsFlag), pos[0], pos[1], *statusFlag, *notesFlag, *detailFlag)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, saved)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Saved %s review for %s: status=%s\n", saved.Domain, saved.TargetID, saved.Status)
	return err
}
