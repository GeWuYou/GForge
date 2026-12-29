// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"os"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// ListProjectCheckouts returns all valid checkouts/worktrees for a project, auto-pruning vanished directories.
func (a *App) ListProjectCheckouts(ctx context.Context, slugOrPath string) ([]store.ProjectCheckoutRecord, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return nil, err
	}
	if a.store == nil {
		return nil, nil
	}
	recs, err := a.store.ListProjectCheckouts(ctx, ws.Slug)
	if err != nil {
		return nil, err
	}
	valid := make([]store.ProjectCheckoutRecord, 0, len(recs))
	for _, r := range recs {
		if info, sErr := os.Stat(r.Path); sErr != nil || !info.IsDir() {
			_ = a.store.DeleteProjectCheckout(ctx, ws.Slug, r.CheckoutID)
			continue
		}
		if b := workspace.CurrentGitBranch(ctx, r.Path); b != "" {
			r.Branch = b
		}
		valid = append(valid, r)
	}
	if len(valid) == 0 {
		// Ensure primary workspace checkout always has a record.
		rec, uErr := a.store.UpsertProjectCheckout(ctx, store.ProjectCheckoutRecord{
			ProjectID:  ws.Slug,
			CheckoutID: "primary",
			Label:      "primary",
			Path:       ws.Path,
			Branch:     workspace.CurrentGitBranch(ctx, ws.Path),
			IsActive:   true,
			IsPrimary:  true,
		})
		if uErr == nil {
			valid = append(valid, rec)
		}
	}
	return valid, nil
}

// ActivateProjectCheckout switches the active checkout/worktree for a logical project and updates watchers.
func (a *App) ActivateProjectCheckout(ctx context.Context, slugOrPath, checkoutID string) (store.ProjectCheckoutRecord, error) {
	if a.store == nil {
		return store.ProjectCheckoutRecord{}, domain.InvalidInputError("workspace store is not configured", nil)
	}
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return store.ProjectCheckoutRecord{}, err
	}
	rec, err := a.store.ActivateProjectCheckout(ctx, ws.Slug, strings.TrimSpace(checkoutID))
	if err != nil {
		return store.ProjectCheckoutRecord{}, err
	}
	if a.watcher != nil {
		_ = a.watcher.Watch(ws.Slug, rec.Path)
	}
	a.InvalidateObserveCache(ws.Path)
	a.InvalidateObserveCache(rec.Path)
	a.PublishScoped(ctx, realtime.ScopedScope{
		WorkspaceSlug: ws.Slug,
		ProjectID:     ws.Slug,
		CheckoutID:    rec.CheckoutID,
	}, realtime.TopicWorkspace)
	return rec, nil
}
