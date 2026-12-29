// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sqlite_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func TestWorkspaceReviewRepliesJoinAndTargetCascades(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "wave2.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	for _, slug := range []string{"ws-1", "ws-2"} {
		if _, err := st.UpsertWorkspace(ctx, store.WorkspaceRecord{
			Slug: slug, Name: slug, Path: t.TempDir(), Engine: "godot4",
		}); err != nil {
			t.Fatal(err)
		}
	}

	a1, err := st.CreateReviewAnnotation(ctx, store.ReviewAnnotationRecord{
		WorkspaceSlug: "ws-1", Domain: "tileset", TargetID: "old-id", Kind: "pin", Body: "A1",
	})
	if err != nil {
		t.Fatal(err)
	}
	a2, err := st.CreateReviewAnnotation(ctx, store.ReviewAnnotationRecord{
		WorkspaceSlug: "ws-1", Domain: "typography", TargetID: "ty-1", Kind: "pin", Body: "A2",
	})
	if err != nil {
		t.Fatal(err)
	}
	aOther, err := st.CreateReviewAnnotation(ctx, store.ReviewAnnotationRecord{
		WorkspaceSlug: "ws-2", Domain: "tileset", TargetID: "old-id", Kind: "pin", Body: "Other",
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := st.CreateReviewReply(ctx, store.ReviewReplyRecord{AnnotationID: a1.ID, Author: "u", Body: "R1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateReviewReply(ctx, store.ReviewReplyRecord{AnnotationID: a2.ID, Author: "u", Body: "R2"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateReviewReply(ctx, store.ReviewReplyRecord{AnnotationID: aOther.ID, Author: "u", Body: "R3"}); err != nil {
		t.Fatal(err)
	}

	allWS1, err := st.ListWorkspaceReviewReplies(ctx, "ws-1", "")
	if err != nil || len(allWS1) != 2 {
		t.Fatalf("expected 2 replies in ws-1, got %d err=%v", len(allWS1), err)
	}
	tsWS1, err := st.ListWorkspaceReviewReplies(ctx, "ws-1", "tileset")
	if err != nil || len(tsWS1) != 1 || tsWS1[0].AnnotationID != a1.ID {
		t.Fatalf("expected 1 tileset reply in ws-1, got %+v err=%v", tsWS1, err)
	}

	// Rename annotation target & delete by target.
	if err := st.RenameReviewAnnotationTarget(ctx, "ws-1", "tileset", "old-id", "new-id"); err != nil {
		t.Fatal(err)
	}
	moved, err := st.ListReviewAnnotations(ctx, "ws-1", "tileset", "new-id")
	if err != nil || len(moved) != 1 {
		t.Fatalf("expected annotation moved to new-id, got %+v err=%v", moved, err)
	}
	if err := st.DeleteReviewAnnotationsByTarget(ctx, "ws-1", "tileset", "new-id"); err != nil {
		t.Fatal(err)
	}
	tsAfter, _ := st.ListWorkspaceReviewReplies(ctx, "ws-1", "tileset")
	if len(tsAfter) != 0 {
		t.Fatalf("expected replies deleted via FK cascade, got %+v", tsAfter)
	}

	// Snapshot rename (including version-collision shifting) and delete.
	if _, err := st.CreateSpecSnapshot(ctx, store.SpecSnapshotRecord{
		WorkspaceSlug: "ws-1", Domain: "tileset", TargetID: "old-ts", ContentSHA256: "abc", PayloadJSON: "{}",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateSpecSnapshot(ctx, store.SpecSnapshotRecord{
		WorkspaceSlug: "ws-1", Domain: "tileset", TargetID: "new-ts", ContentSHA256: "def", PayloadJSON: "{}",
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.RenameSpecSnapshotTarget(ctx, "ws-1", "tileset", "old-ts", "new-ts"); err != nil {
		t.Fatalf("RenameSpecSnapshotTarget with existing target version: %v", err)
	}
	snaps, err := st.ListSpecSnapshots(ctx, "ws-1", "tileset", "new-ts", 10)
	if err != nil || len(snaps) != 2 {
		t.Fatalf("expected 2 merged snapshots on new-ts, got %+v err=%v", snaps, err)
	}
	if err := st.DeleteSpecSnapshotsByTarget(ctx, "ws-1", "tileset", "new-ts"); err != nil {
		t.Fatal(err)
	}
	snapsAfter, _ := st.ListSpecSnapshots(ctx, "ws-1", "tileset", "new-ts", 10)
	if len(snapsAfter) != 0 {
		t.Fatalf("expected 0 snapshots after delete, got %d", len(snapsAfter))
	}
}
