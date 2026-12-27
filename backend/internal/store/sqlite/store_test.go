// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/store"
)

func TestSQLiteStoreMemoryCRUD(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("Open(:memory:) failed: %v", err)
	}
	defer func() { _ = st.Close() }()

	if err := st.Ping(ctx); err != nil {
		t.Fatalf("Ping failed: %v", err)
	}

	ws, err := st.UpsertWorkspace(ctx, store.WorkspaceRecord{
		Slug:   "alpha-game",
		Name:   "Alpha Game",
		Path:   "/tmp/alpha-game",
		Engine: "godot4",
	})
	if err != nil {
		t.Fatalf("UpsertWorkspace failed: %v", err)
	}
	if ws.Slug != "alpha-game" || ws.RegisteredAt.IsZero() {
		t.Fatalf("unexpected workspace record: %+v", ws)
	}

	byPath, err := st.GetWorkspaceByPath(ctx, "/tmp/alpha-game")
	if err != nil || byPath.Slug != "alpha-game" {
		t.Fatalf("GetWorkspaceByPath failed: %+v err=%v", byPath, err)
	}

	list, err := st.ListWorkspaces(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListWorkspaces failed: len=%d err=%v", len(list), err)
	}

	del, err := st.CreateDelivery(ctx, store.DeliveryRecord{
		WorkspaceSlug: "alpha-game",
		Domain:        "palette",
		TargetID:      "overworld",
		Title:         "Overworld Palette",
		Summary:       "Initial 3-biome pass",
		StudioURL:     "http://127.0.0.1:4173/w/alpha-game/palettes/overworld",
		ArtifactPaths: []string{"exports/gforge/overworld/meadow_lut_32.png"},
	})
	if err != nil {
		t.Fatalf("CreateDelivery failed: %v", err)
	}
	if del.ID == "" {
		t.Fatal("expected generated UUIDv7 delivery ID")
	}

	deliveries, err := st.ListDeliveries(ctx, "alpha-game", 10)
	if err != nil || len(deliveries) != 1 || len(deliveries[0].ArtifactPaths) != 1 {
		t.Fatalf("ListDeliveries failed: %+v err=%v", deliveries, err)
	}

	fb, err := st.UpsertFeedback(ctx, store.FeedbackRecord{
		WorkspaceSlug:  "alpha-game",
		PaletteID:      "overworld",
		Status:         "approved",
		Notes:          "Ready to export",
		BiomeNotesJSON: `[{"biomeId":"meadow","status":"approved","note":"Good"}]`,
	})
	if err != nil {
		t.Fatalf("UpsertFeedback failed: %v", err)
	}
	gotFB, err := st.GetFeedback(ctx, "alpha-game", "overworld")
	if err != nil || gotFB.Status != fb.Status {
		t.Fatalf("GetFeedback failed: %+v err=%v", gotFB, err)
	}

	run, err := st.RecordAuditRun(ctx, store.AuditRunRecord{
		WorkspaceSlug: "alpha-game",
		PaletteID:     "overworld",
		Passed:        true,
		PassCount:     49,
		FailCount:     0,
		ReportJSON:    `{"passed":true}`,
	})
	if err != nil || run.ID == "" {
		t.Fatalf("RecordAuditRun failed: %+v err=%v", run, err)
	}

	cacheIn := store.UpdateCacheRecord{
		Channel:       "stable",
		LatestVersion: "0.2.0",
		LatestTag:     "v0.2.0",
		ReleaseURL:    "https://github.com/GeWuYou/GForge/releases/tag/v0.2.0",
		AssetName:     "gforge_linux_amd64.tar.gz",
		AssetSHA256:   "abcdef0123456789",
		CheckedAt:     time.Now().UTC().Truncate(time.Millisecond),
	}
	if err := st.SaveUpdateCache(ctx, cacheIn); err != nil {
		t.Fatalf("SaveUpdateCache failed: %v", err)
	}
	gotCache, err := st.GetUpdateCache(ctx, "stable")
	if err != nil || gotCache.LatestVersion != "0.2.0" {
		t.Fatalf("GetUpdateCache failed: %+v err=%v", gotCache, err)
	}

	if err := st.DeleteWorkspace(ctx, "alpha-game"); err != nil {
		t.Fatalf("DeleteWorkspace failed: %v", err)
	}
	if _, err := st.GetWorkspace(ctx, "alpha-game"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}

func TestSQLiteStoreFileWALAndMigrationIdempotency(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "state", "gforge.db")

	st1, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("Open #1 failed: %v", err)
	}
	var journalMode string
	if err := st1.db.QueryRowContext(ctx, "PRAGMA journal_mode;").Scan(&journalMode); err != nil {
		t.Fatalf("query journal_mode: %v", err)
	}
	if journalMode != "wal" {
		t.Fatalf("expected WAL journal_mode, got %q", journalMode)
	}
	if _, err := st1.UpsertWorkspace(ctx, store.WorkspaceRecord{
		Slug:   "persisted",
		Name:   "Persisted",
		Path:   "/tmp/persisted",
		Engine: "gframework",
	}); err != nil {
		t.Fatalf("UpsertWorkspace failed: %v", err)
	}
	if err := st1.CheckpointWAL(ctx); err != nil {
		t.Fatalf("CheckpointWAL failed: %v", err)
	}
	if err := st1.Close(); err != nil {
		t.Fatalf("Close #1 failed: %v", err)
	}

	// Reopening the same DB must cleanly skip already-applied migrations and preserve data.
	st2, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("Open #2 failed: %v", err)
	}
	defer func() { _ = st2.Close() }()

	ws, err := st2.GetWorkspace(ctx, "persisted")
	if err != nil || ws.Engine != "gframework" {
		t.Fatalf("expected persisted workspace after reopen, got %+v err=%v", ws, err)
	}
}

func TestSQLiteStoreMultiDomainAssetsMigration003(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("Open(:memory:) failed: %v", err)
	}
	defer func() { _ = st.Close() }()

	var migrationCount int
	if err := st.db.QueryRowContext(
		ctx,
		`SELECT COUNT(1) FROM schema_migrations WHERE version = '003_multidomain_assets.sql'`,
	).Scan(&migrationCount); err != nil {
		t.Fatalf("query schema_migrations: %v", err)
	}
	if migrationCount != 1 {
		t.Fatalf("expected migration 003_multidomain_assets.sql to be recorded, got %d", migrationCount)
	}

	if _, err := st.UpsertWorkspace(ctx, store.WorkspaceRecord{
		Slug:   "multi-game",
		Name:   "Multi Game",
		Path:   "/tmp/multi-game",
		Engine: "godot4",
	}); err != nil {
		t.Fatalf("UpsertWorkspace failed: %v", err)
	}

	// Missing asset feedback returns ErrNotFound.
	if _, err := st.GetAssetFeedback(ctx, "multi-game", "sprites", "hero"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing asset feedback, got %v", err)
	}

	// Upsert & update asset feedback across multiple domains.
	fb1, err := st.UpsertAssetFeedback(ctx, store.AssetFeedbackRecord{
		WorkspaceSlug: "multi-game",
		Domain:        "palette",
		TargetID:      "overworld",
		Status:        "revise",
		Notes:         "Increase shadow contrast",
		DetailJSON:    `[{"biomeId":"meadow","status":"revise"}]`,
	})
	if err != nil || fb1.Status != "revise" {
		t.Fatalf("UpsertAssetFeedback #1 failed: %+v err=%v", fb1, err)
	}
	fbUpdated, err := st.UpsertAssetFeedback(ctx, store.AssetFeedbackRecord{
		WorkspaceSlug: "multi-game",
		Domain:        "palette",
		TargetID:      "overworld",
		Status:        "approved",
		Notes:         "Looks clean now",
		DetailJSON:    `[{"biomeId":"meadow","status":"approved"}]`,
	})
	if err != nil || fbUpdated.Status != "approved" {
		t.Fatalf("UpsertAssetFeedback update failed: %+v err=%v", fbUpdated, err)
	}
	if _, err := st.UpsertAssetFeedback(ctx, store.AssetFeedbackRecord{
		WorkspaceSlug: "multi-game",
		Domain:        "audio",
		TargetID:      "sword-swing",
		Status:        "approved",
		Notes:         "Crisp transient",
		DetailJSON:    `{"lufs":-14.2}`,
	}); err != nil {
		t.Fatalf("UpsertAssetFeedback audio failed: %v", err)
	}

	gotAudio, err := st.GetAssetFeedback(ctx, "multi-game", "audio", "sword-swing")
	if err != nil || gotAudio.Notes != "Crisp transient" {
		t.Fatalf("GetAssetFeedback audio failed: %+v err=%v", gotAudio, err)
	}
	allFB, err := st.ListAssetFeedback(ctx, "multi-game", "", 20)
	if err != nil || len(allFB) != 2 {
		t.Fatalf("ListAssetFeedback(all) = %d err=%v, want 2", len(allFB), err)
	}
	audioOnly, err := st.ListAssetFeedback(ctx, "multi-game", "audio", 20)
	if err != nil || len(audioOnly) != 1 || audioOnly[0].TargetID != "sword-swing" {
		t.Fatalf("ListAssetFeedback(audio) = %+v err=%v", audioOnly, err)
	}

	// Record & query multi-domain audit runs.
	run1, err := st.RecordAssetAuditRun(ctx, store.AssetAuditRunRecord{
		WorkspaceSlug: "multi-game",
		Domain:        "palette",
		TargetID:      "overworld",
		Passed:        false,
		PassCount:     10,
		FailCount:     2,
		ReportJSON:    `{"passed":false}`,
	})
	if err != nil || run1.ID == "" {
		t.Fatalf("RecordAssetAuditRun #1 failed: %+v err=%v", run1, err)
	}
	run2, err := st.RecordAssetAuditRun(ctx, store.AssetAuditRunRecord{
		WorkspaceSlug: "multi-game",
		Domain:        "uiChrome",
		TargetID:      "hud-frame",
		Passed:        true,
		PassCount:     5,
		FailCount:     0,
		ReportJSON:    `{"passed":true}`,
	})
	if err != nil || run2.ID == "" {
		t.Fatalf("RecordAssetAuditRun #2 failed: %+v err=%v", run2, err)
	}

	allRuns, err := st.ListAssetAuditRuns(ctx, "multi-game", "", "", 20)
	if err != nil || len(allRuns) != 2 {
		t.Fatalf("ListAssetAuditRuns(all) = %d err=%v, want 2", len(allRuns), err)
	}
	uiRuns, err := st.ListAssetAuditRuns(ctx, "multi-game", "uiChrome", "hud-frame", 20)
	if err != nil || len(uiRuns) != 1 || !uiRuns[0].Passed || uiRuns[0].PassCount != 5 {
		t.Fatalf("ListAssetAuditRuns(uiChrome/hud-frame) = %+v err=%v", uiRuns, err)
	}

	// Deleting workspace cascades to multi-domain tables.
	if err := st.DeleteWorkspace(ctx, "multi-game"); err != nil {
		t.Fatalf("DeleteWorkspace failed: %v", err)
	}
	if _, err := st.GetAssetFeedback(ctx, "multi-game", "audio", "sword-swing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected cascade delete of asset_feedback, got %v", err)
	}
	afterRuns, err := st.ListAssetAuditRuns(ctx, "multi-game", "", "", 20)
	if err != nil || len(afterRuns) != 0 {
		t.Fatalf("expected cascade delete of asset_audit_runs, got len=%d err=%v", len(afterRuns), err)
	}
}
