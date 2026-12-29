// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/store/reviewstore"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func newTestAppWithWorkspace(t *testing.T) (*App, string, string) {
	t.Helper()
	ctx := context.Background()
	dataDir := t.TempDir()
	wsDir := t.TempDir()

	cfg := workspace.Config{
		SchemaVersion: 2,
		Project: workspace.ProjectConfig{
			ID:     "demo-proj",
			Name:   "Demo Project",
			Engine: "generic",
		},
	}
	if err := workspace.SaveConfig(wsDir, cfg); err != nil {
		t.Fatalf("save gforge.toml: %v", err)
	}

	dbPath := filepath.Join(dataDir, "gforge.db")
	st, err := sqlite.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	application := New(Config{
		Paths: daemon.Paths{
			DataDir:  dataDir,
			StateDir: dataDir,
			DBPath:   dbPath,
		},
		Store: st,
	})
	ws, err := application.RegisterWorkspace(ctx, RegisterWorkspaceInput{
		Path: wsDir,
		Name: "Demo Project",
	})
	if err != nil {
		t.Fatalf("register workspace: %v", err)
	}
	return application, ws.Slug, ws.Path
}

func boolPtr(b bool) *bool { return &b }

func sampleObservedCatalog() workspace.ObservedCatalog {
	return workspace.ObservedCatalog{
		Assets: []workspace.ObservedAsset{
			{
				CanonicalID: "art:zeta_hero",
				Domain:      DomainSprite,
				SourceID:    "art",
				Kind:        "sprite",
				Name:        "Zeta Hero",
				RelPath:     "assets/sprites/zeta_hero.png",
				MIMEType:    "image/png",
				ByteSize:    1024,
				SHA256:      "sha-zeta",
				GitStatus:   "modified",
				AuditPassed: boolPtr(true),
				FailCount:   0,
			},
			{
				CanonicalID: "art:alpha_slime",
				Domain:      DomainSprite,
				SourceID:    "art",
				Kind:        "sheet",
				Name:        "Alpha Slime",
				RelPath:     "assets/sprites/alpha_slime.png",
				MIMEType:    "image/png",
				ByteSize:    2048,
				SHA256:      "sha-alpha",
				GitStatus:   "clean",
				AuditPassed: boolPtr(false),
				FailCount:   3,
			},
			{
				CanonicalID: "audio:hit_01",
				Domain:      DomainAudio,
				SourceID:    "audio",
				Kind:        "audio_cue",
				Name:        "Bravo Hit",
				RelPath:     "assets/audio/hit_01.wav",
				MIMEType:    "audio/wav",
				ByteSize:    4096,
				SHA256:      "sha-hit",
				GitStatus:   "untracked",
				AuditPassed: boolPtr(false),
				FailCount:   1,
			},
			{
				CanonicalID: "media:screen_01",
				Domain:      DomainMediaQA,
				SourceID:    "media",
				Kind:        "ui_audit",
				Name:        "Charlie Title Screen",
				RelPath:     "artifacts/ui/title.png",
				MIMEType:    "image/png",
				ByteSize:    8192,
				SHA256:      "sha-title",
				GitStatus:   "clean",
				AuditPassed: boolPtr(true),
				FailCount:   0,
			},
		},
		Warnings: []string{"sample-warning"},
	}
}

func TestObserveCacheSingleflightAndFeedbackInvariant(t *testing.T) {
	ctx := context.Background()
	application, slug, wsPath := newTestAppWithWorkspace(t)

	var scanCount atomic.Int32
	scanStarted := make(chan struct{}, 1)
	releaseScan := make(chan struct{})

	application.observeCache.setScanFunc(func(_ context.Context, _ string) (workspace.ObservedCatalog, error) {
		n := scanCount.Add(1)
		if n == 1 {
			scanStarted <- struct{}{}
			<-releaseScan
		}
		return sampleObservedCatalog(), nil
	})

	// Launch 5 concurrent callers across mixed domains; singleflight must coalesce into 1 scan.
	const callers = 5
	domains := []string{"", DomainSprite, DomainAudio, DomainMediaQA, ""}
	var wg sync.WaitGroup
	errCh := make(chan error, callers)
	counts := make([]int, callers)

	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			cat, err := application.ListObservedAssets(ctx, slug, domains[idx], "")
			if err != nil {
				errCh <- err
				return
			}
			counts[idx] = len(cat.Assets)
		}(i)
	}

	<-scanStarted
	time.Sleep(25 * time.Millisecond)
	close(releaseScan)
	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Fatalf("concurrent ListObservedAssets failed: %v", err)
	}
	if got := scanCount.Load(); got != 1 {
		t.Fatalf("expected 1 coalesced scan for %d concurrent callers, got %d", callers, got)
	}
	if counts[0] != 4 || counts[1] != 2 || counts[2] != 1 || counts[3] != 1 || counts[4] != 4 {
		t.Fatalf("unexpected domain-filtered counts: %v", counts)
	}

	// CRITICAL INVARIANT: SaveAssetFeedback must NOT invalidate observeCache, while fresh verdicts overlay.
	_, err := application.SaveAssetFeedbackWithOptions(ctx, slug, DomainSprite, "art:zeta_hero", "revise", "tighten outline", "", SaveFeedbackOptions{
		ContentSHA256: "sha-zeta",
	})
	if err != nil {
		t.Fatalf("SaveAssetFeedbackWithOptions failed: %v", err)
	}

	obsPage, err := application.ListObservedAssetsPage(ctx, slug, ObservedListOptions{Domain: DomainSprite})
	if err != nil {
		t.Fatalf("ListObservedAssetsPage after feedback: %v", err)
	}
	if got := scanCount.Load(); got != 1 {
		t.Fatalf("SaveAssetFeedback must not invalidate observeCache: scanCount=%d, want 1", got)
	}
	foundRevise := false
	for _, a := range obsPage.Assets {
		if a.CanonicalID == "art:zeta_hero" && a.ReviewStatus == "revise" && a.ReviewNotes == "tighten outline" {
			foundRevise = true
		}
	}
	if !foundRevise {
		t.Fatalf("expected fresh review overlay on cached observed asset, got %+v", obsPage.Assets)
	}

	// Explicit invalidation MUST trigger a new scan.
	application.InvalidateObserveCache(wsPath)
	if _, err := application.ListObservedAssets(ctx, slug, "", ""); err != nil {
		t.Fatalf("ListObservedAssets after invalidate: %v", err)
	}
	if got := scanCount.Load(); got != 2 {
		t.Fatalf("expected scanCount=2 after InvalidateObserveCache, got %d", got)
	}

	// Explicit refresh=true MUST bypass cache and trigger a new scan.
	if _, err := application.ListWorkspaceReviewsPage(ctx, slug, ReviewListOptions{
		ListQueryOptions: ListQueryOptions{Refresh: true},
	}); err != nil {
		t.Fatalf("ListWorkspaceReviewsPage(refresh=true): %v", err)
	}
	if got := scanCount.Load(); got != 3 {
		t.Fatalf("expected scanCount=3 after refresh=true, got %d", got)
	}
}

func TestListPaginationPresetsSearchSortAndBackwardCompat(t *testing.T) {
	ctx := context.Background()
	application, slug, wsPath := newTestAppWithWorkspace(t)
	application.observeCache.setScanFunc(func(_ context.Context, _ string) (workspace.ObservedCatalog, error) {
		return sampleObservedCatalog(), nil
	})

	// Seed verdicts with deterministic distinct RFC3339 timestamps & statuses.
	rs, _, err := application.OpenReviewStore(ctx, slug, wsPath, "")
	if err != nil {
		t.Fatalf("open review store: %v", err)
	}
	t1 := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 28, 10, 5, 0, 0, time.UTC)
	if _, err := rs.Upsert(ctx, reviewstore.ReviewRecord{
		ProjectID:  slug,
		Domain:     DomainSprite,
		RelAssetID: "art:zeta_hero",
		Status:     "revise",
		Notes:      "fix silhouette",
		UpdatedAt:  t1,
	}); err != nil {
		t.Fatalf("seed revise feedback: %v", err)
	}
	if _, err := rs.Upsert(ctx, reviewstore.ReviewRecord{
		ProjectID:  slug,
		Domain:     DomainMediaQA,
		RelAssetID: "media:screen_01",
		Status:     "approved",
		Notes:      "looks great",
		UpdatedAt:  t2,
	}); err != nil {
		t.Fatalf("seed approved feedback: %v", err)
	}

	// 1. Unpaginated (page=0, pageSize=0) returns all 4 items for 100% backward compatibility.
	allPage, err := application.ListWorkspaceReviewsPage(ctx, slug, ReviewListOptions{})
	if err != nil {
		t.Fatalf("unpaginated reviews: %v", err)
	}
	if allPage.Total != 4 || len(allPage.Reviews) != 4 || allPage.Page != 1 || allPage.PageSize != 4 || allPage.TotalPages != 1 {
		t.Fatalf("unexpected unpaginated meta: %+v (len=%d)", allPage.PageMeta, len(allPage.Reviews))
	}
	if allPage.PresetCounts["all"] != 4 || allPage.PresetCounts["changed"] != 2 ||
		allPage.PresetCounts["unreviewed"] != 2 || allPage.PresetCounts["revise"] != 1 ||
		allPage.PresetCounts["failed"] != 2 || allPage.PresetCounts["staged"] != 0 {
		t.Fatalf("unexpected presetCounts: %+v", allPage.PresetCounts)
	}

	// 2. Preset + search: presetCounts stay computed on the domain-filtered set BEFORE preset & q.
	filtered, err := application.ListWorkspaceReviewsPage(ctx, slug, ReviewListOptions{
		ListQueryOptions: ListQueryOptions{
			Preset: "changed",
			Query:  "silhouette",
		},
	})
	if err != nil {
		t.Fatalf("filtered reviews: %v", err)
	}
	if filtered.Total != 1 || len(filtered.Reviews) != 1 || filtered.Reviews[0].TargetID != "art:zeta_hero" {
		t.Fatalf("expected 1 match art:zeta_hero, got total=%d items=%+v", filtered.Total, filtered.Reviews)
	}
	if filtered.PresetCounts["all"] != 4 || filtered.PresetCounts["changed"] != 2 {
		t.Fatalf("presetCounts should be pre-filter domain counts, got %+v", filtered.PresetCounts)
	}

	// 3. Sorting: status (revise < pending < dropped < approved), gate (failCount desc), name (asc/desc), updated (desc).
	byStatus, err := application.ListWorkspaceReviewsPage(ctx, slug, ReviewListOptions{
		ListQueryOptions: ListQueryOptions{Sort: "status"},
	})
	if err != nil {
		t.Fatalf("sort status: %v", err)
	}
	if byStatus.Reviews[0].Status != "revise" || byStatus.Reviews[len(byStatus.Reviews)-1].Status != "approved" {
		t.Fatalf("unexpected status sort order: %+v", byStatus.Reviews)
	}

	byGate, err := application.ListObservedAssetsPage(ctx, slug, ObservedListOptions{
		ListQueryOptions: ListQueryOptions{Sort: "gate"},
	})
	if err != nil {
		t.Fatalf("sort gate: %v", err)
	}
	if byGate.Assets[0].CanonicalID != "art:alpha_slime" || byGate.Assets[1].CanonicalID != "audio:hit_01" {
		t.Fatalf("expected failCount desc order [alpha_slime, hit_01, ...], got %s, %s", byGate.Assets[0].CanonicalID, byGate.Assets[1].CanonicalID)
	}

	byNameDesc, err := application.ListObservedAssetsPage(ctx, slug, ObservedListOptions{
		ListQueryOptions: ListQueryOptions{Sort: "name", Order: "desc"},
	})
	if err != nil {
		t.Fatalf("sort name desc: %v", err)
	}
	if byNameDesc.Assets[0].Name != "Zeta Hero" || byNameDesc.Assets[len(byNameDesc.Assets)-1].Name != "Alpha Slime" {
		t.Fatalf("unexpected name desc order: first=%s last=%s", byNameDesc.Assets[0].Name, byNameDesc.Assets[len(byNameDesc.Assets)-1].Name)
	}

	byUpdated, err := application.ListObservedAssetsPage(ctx, slug, ObservedListOptions{
		ListQueryOptions: ListQueryOptions{Sort: "updated"},
	})
	if err != nil {
		t.Fatalf("sort updated: %v", err)
	}
	if byUpdated.Assets[0].CanonicalID != "media:screen_01" || byUpdated.Assets[1].CanonicalID != "art:zeta_hero" {
		t.Fatalf("expected most recently updated first [screen_01, zeta_hero], got %s, %s", byUpdated.Assets[0].CanonicalID, byUpdated.Assets[1].CanonicalID)
	}

	// 4. Pagination + page clamping.
	p1, err := application.ListWorkspaceReviewsPage(ctx, slug, ReviewListOptions{
		ListQueryOptions: ListQueryOptions{Sort: "name", Page: 1, PageSize: 2},
	})
	if err != nil {
		t.Fatalf("page 1: %v", err)
	}
	if p1.Total != 4 || p1.Page != 1 || p1.PageSize != 2 || p1.TotalPages != 2 || len(p1.Reviews) != 2 {
		t.Fatalf("unexpected page 1: meta=%+v len=%d", p1.PageMeta, len(p1.Reviews))
	}
	pClamped, err := application.ListWorkspaceReviewsPage(ctx, slug, ReviewListOptions{
		ListQueryOptions: ListQueryOptions{Sort: "name", Page: 99, PageSize: 2},
	})
	if err != nil {
		t.Fatalf("clamped page: %v", err)
	}
	if pClamped.Page != 2 || len(pClamped.Reviews) != 2 || pClamped.Reviews[1].Name != "Zeta Hero" {
		t.Fatalf("expected clamped page 2 ending with Zeta Hero, got meta=%+v items=%+v", pClamped.PageMeta, pClamped.Reviews)
	}

	// 5. Invalid query enum values return ErrInvalidInput.
	if _, err := application.ListWorkspaceReviewsPage(ctx, slug, ReviewListOptions{
		ListQueryOptions: ListQueryOptions{Preset: "bogus"},
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for bad preset, got %v", err)
	}
}

func TestListKindFilterKindCountsAndKindDomainSorting(t *testing.T) {
	ctx := context.Background()
	application, slug, _ := newTestAppWithWorkspace(t)
	application.observeCache.setScanFunc(func(_ context.Context, _ string) (workspace.ObservedCatalog, error) {
		return sampleObservedCatalog(), nil
	})

	// 1. Observed: kindCounts computed over preset/search-matched items BEFORE kind filter; case-insensitive kind match.
	obsSheet, err := application.ListObservedAssetsPage(ctx, slug, ObservedListOptions{
		ListQueryOptions: ListQueryOptions{
			Kind: "SHEET",
		},
	})
	if err != nil {
		t.Fatalf("observed kind filter: %v", err)
	}
	if obsSheet.Total != 1 || len(obsSheet.Assets) != 1 || obsSheet.Assets[0].CanonicalID != "art:alpha_slime" {
		t.Fatalf("expected 1 sheet asset art:alpha_slime, got total=%d assets=%+v", obsSheet.Total, obsSheet.Assets)
	}
	if obsSheet.KindCounts["sprite"] != 1 || obsSheet.KindCounts["sheet"] != 1 ||
		obsSheet.KindCounts["audio_cue"] != 1 || obsSheet.KindCounts["ui_audit"] != 1 || len(obsSheet.KindCounts) != 4 {
		t.Fatalf("expected pre-kind kindCounts for all 4 kinds, got %+v", obsSheet.KindCounts)
	}

	// 2. Observed: kindCounts reflect active preset filter (changed -> only sprite + audio_cue) before kind filter.
	obsChangedKind, err := application.ListObservedAssetsPage(ctx, slug, ObservedListOptions{
		ListQueryOptions: ListQueryOptions{
			Preset: "changed",
			Kind:   "audio_cue",
		},
	})
	if err != nil {
		t.Fatalf("observed preset+kind filter: %v", err)
	}
	if obsChangedKind.Total != 1 || obsChangedKind.Assets[0].CanonicalID != "audio:hit_01" {
		t.Fatalf("expected audio:hit_01 for preset=changed&kind=audio_cue, got %+v", obsChangedKind.Assets)
	}
	if len(obsChangedKind.KindCounts) != 2 || obsChangedKind.KindCounts["sprite"] != 1 || obsChangedKind.KindCounts["audio_cue"] != 1 {
		t.Fatalf("expected kindCounts restricted to preset=changed (sprite:1, audio_cue:1), got %+v", obsChangedKind.KindCounts)
	}

	// 3. Reviews: kind filter + pre-kind kindCounts with status/failedOnly filter.
	revFailed, err := application.ListWorkspaceReviewsPage(ctx, slug, ReviewListOptions{
		FailedOnly: true,
		ListQueryOptions: ListQueryOptions{
			Kind: "Sheet",
		},
	})
	if err != nil {
		t.Fatalf("reviews failedOnly+kind: %v", err)
	}
	if revFailed.Total != 1 || len(revFailed.Reviews) != 1 || revFailed.Reviews[0].TargetID != "art:alpha_slime" {
		t.Fatalf("expected art:alpha_slime for failedOnly+kind=Sheet, got %+v", revFailed.Reviews)
	}
	if len(revFailed.KindCounts) != 2 || revFailed.KindCounts["sheet"] != 1 || revFailed.KindCounts["audio_cue"] != 1 {
		t.Fatalf("expected pre-kind kindCounts for failed reviews (sheet:1, audio_cue:1), got %+v", revFailed.KindCounts)
	}

	// 4. Sorting by kind (asc/desc) and domain (asc/desc) with stable secondary tie-breaker by name/canonicalId.
	byKindAsc, err := application.ListObservedAssetsPage(ctx, slug, ObservedListOptions{
		ListQueryOptions: ListQueryOptions{Sort: "kind", Order: "asc"},
	})
	if err != nil {
		t.Fatalf("observed sort=kind asc: %v", err)
	}
	gotKinds := []string{byKindAsc.Assets[0].Kind, byKindAsc.Assets[1].Kind, byKindAsc.Assets[2].Kind, byKindAsc.Assets[3].Kind}
	wantKinds := []string{"audio_cue", "sheet", "sprite", "ui_audit"}
	for i := range wantKinds {
		if gotKinds[i] != wantKinds[i] {
			t.Fatalf("observed sort=kind asc mismatch: got=%v want=%v", gotKinds, wantKinds)
		}
	}

	byKindDesc, err := application.ListWorkspaceReviewsPage(ctx, slug, ReviewListOptions{
		ListQueryOptions: ListQueryOptions{Sort: "kind", Order: "desc"},
	})
	if err != nil {
		t.Fatalf("reviews sort=kind desc: %v", err)
	}
	if byKindDesc.Reviews[0].Kind != "ui_audit" || byKindDesc.Reviews[len(byKindDesc.Reviews)-1].Kind != "audio_cue" {
		t.Fatalf("reviews sort=kind desc unexpected order: first=%s last=%s", byKindDesc.Reviews[0].Kind, byKindDesc.Reviews[len(byKindDesc.Reviews)-1].Kind)
	}

	byDomainAsc, err := application.ListObservedAssetsPage(ctx, slug, ObservedListOptions{
		ListQueryOptions: ListQueryOptions{Sort: "domain", Order: "asc"},
	})
	if err != nil {
		t.Fatalf("observed sort=domain asc: %v", err)
	}
	// Expected: audio (Bravo Hit), mediaqa (Charlie Title Screen), sprite (Alpha Slime, Zeta Hero by secondary name tie-breaker).
	wantDomainIDs := []string{"audio:hit_01", "media:screen_01", "art:alpha_slime", "art:zeta_hero"}
	for i, wantID := range wantDomainIDs {
		if byDomainAsc.Assets[i].CanonicalID != wantID {
			t.Fatalf("observed sort=domain asc[%d]=%s, want %s", i, byDomainAsc.Assets[i].CanonicalID, wantID)
		}
	}

	byDomainReviews, err := application.ListWorkspaceReviewsPage(ctx, slug, ReviewListOptions{
		ListQueryOptions: ListQueryOptions{Sort: "domain", Order: "asc"},
	})
	if err != nil {
		t.Fatalf("reviews sort=domain asc: %v", err)
	}
	for i, wantID := range wantDomainIDs {
		if byDomainReviews.Reviews[i].TargetID != wantID {
			t.Fatalf("reviews sort=domain asc[%d]=%s, want %s", i, byDomainReviews.Reviews[i].TargetID, wantID)
		}
	}
}
