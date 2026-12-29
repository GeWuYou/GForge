// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sqlite_test

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func TestAssetFeedbackUntruncatedListAndDelete(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	if _, err := st.UpsertWorkspace(ctx, store.WorkspaceRecord{
		Slug:   "bulk-ws",
		Name:   "Bulk WS",
		Path:   t.TempDir(),
		Engine: "godot",
	}); err != nil {
		t.Fatalf("upsert workspace: %v", err)
	}

	const total = 235
	for i := 0; i < total; i++ {
		if _, err := st.UpsertAssetFeedback(ctx, store.AssetFeedbackRecord{
			WorkspaceSlug: "bulk-ws",
			Domain:        "sprite",
			TargetID:      fmt.Sprintf("asset-%03d", i),
			Status:        "approved",
			Notes:         "ok",
		}); err != nil {
			t.Fatalf("upsert feedback %d: %v", i, err)
		}
	}

	// limit <= 0 must return ALL rows without silent 200-row clamp.
	rows, err := st.ListAssetFeedback(ctx, "bulk-ws", "sprite", 0)
	if err != nil {
		t.Fatalf("ListAssetFeedback(limit=0): %v", err)
	}
	if len(rows) != total {
		t.Fatalf("ListAssetFeedback(limit=0) len = %d, want %d", len(rows), total)
	}

	if err := st.DeleteAssetFeedback(ctx, "bulk-ws", "sprite", "asset-000"); err != nil {
		t.Fatalf("DeleteAssetFeedback: %v", err)
	}
	rowsAfter, err := st.ListAssetFeedback(ctx, "bulk-ws", "sprite", 0)
	if err != nil {
		t.Fatalf("ListAssetFeedback after delete: %v", err)
	}
	if len(rowsAfter) != total-1 {
		t.Fatalf("after delete len = %d, want %d", len(rowsAfter), total-1)
	}
}

func TestDeleteWorkspaceCascadeAndCheckoutUpsert(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "cascade.db")
	st, err := sqlite.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	wsDir := t.TempDir()
	if _, err := st.UpsertWorkspace(ctx, store.WorkspaceRecord{
		Slug:   "proj-a",
		Name:   "Project A",
		Path:   wsDir,
		Engine: "godot",
	}); err != nil {
		t.Fatalf("upsert ws: %v", err)
	}

	// UpsertProjectCheckout must update path cleanly when (project_id, checkout_id) collides.
	if _, err := st.UpsertProjectCheckout(ctx, store.ProjectCheckoutRecord{
		ProjectID:  "proj-a",
		CheckoutID: "main",
		Label:      "Main",
		Path:       wsDir,
		IsPrimary:  true,
		IsActive:   true,
	}); err != nil {
		t.Fatalf("first UpsertProjectCheckout: %v", err)
	}
	movedDir := filepath.Join(t.TempDir(), "moved-main")
	got, err := st.UpsertProjectCheckout(ctx, store.ProjectCheckoutRecord{
		ProjectID:  "proj-a",
		CheckoutID: "main",
		Label:      "Main Moved",
		Path:       movedDir,
		IsPrimary:  true,
		IsActive:   true,
	})
	if err != nil {
		t.Fatalf("second UpsertProjectCheckout: %v", err)
	}
	if got.Path != movedDir {
		t.Fatalf("checkout path = %q, want %q", got.Path, movedDir)
	}

	if err := st.PutAuditCache(ctx, store.AuditCacheRecord{
		ProjectID:     "proj-a",
		Domain:        "palette",
		RelAssetID:    "p1",
		ContentSHA256: "abc",
		Passed:        true,
	}); err != nil {
		t.Fatalf("PutAuditCache: %v", err)
	}
	if _, err := st.UpsertStagedBatch(ctx, store.StagedBatchRecord{
		ID:           "batch-1",
		ProjectID:    "proj-a",
		Domain:       "sprite",
		Title:        "Test",
		ManifestJSON: "{}",
	}); err != nil {
		t.Fatalf("UpsertStagedBatch: %v", err)
	}

	if err := st.DeleteWorkspace(ctx, "proj-a"); err != nil {
		t.Fatalf("DeleteWorkspace: %v", err)
	}
	checkouts, err := st.ListProjectCheckouts(ctx, "proj-a")
	if err != nil || len(checkouts) != 0 {
		t.Fatalf("expected 0 checkouts after cascade delete, got %d (err=%v)", len(checkouts), err)
	}
	batches, err := st.ListStagedBatches(ctx, "proj-a", "", 10)
	if err != nil || len(batches) != 0 {
		t.Fatalf("expected 0 staged batches after cascade delete, got %d (err=%v)", len(batches), err)
	}
	if _, ok, err := st.GetAuditCache(ctx, "proj-a", "palette", "p1", "abc"); err != nil || ok {
		t.Fatalf("expected audit cache cleared after cascade delete, ok=%v err=%v", ok, err)
	}

	// Reopening database hits PRAGMA user_version fast-path cleanly.
	_ = st.Close()
	st2, err := sqlite.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("reopen sqlite: %v", err)
	}
	_ = st2.Close()
}
