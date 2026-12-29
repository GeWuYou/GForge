// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/selfupdate"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func TestCheckUpdateTTLCacheSingleflightAndNoTopicLoop(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	st, err := sqlite.Open(ctx, filepath.Join(dataDir, "gforge.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	broker := realtime.NewBroker(realtime.WithCoalesceWindow(0))
	defer broker.Close()
	sub, err := broker.Subscribe(realtime.TopicUpdate)
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	var calls atomic.Int32
	started := make(chan struct{}, 1)
	release := make(chan struct{})

	application := New(Config{
		Build:    BuildInfo{Version: "v0.9.0", GitCommit: "abc123"},
		Paths:    daemon.ResolvePaths(dataDir, dataDir),
		Store:    st,
		Broker:   broker,
		InDaemon: true,
	})
	application.updateRunner = func(_ context.Context, opts selfupdate.Options) (selfupdate.Result, error) {
		n := calls.Add(1)
		if n == 1 {
			started <- struct{}{}
			<-release
		}
		now := time.Now().UTC()
		return selfupdate.Result{
			CurrentVersion:  opts.CurrentVersion,
			LatestVersion:   "0.10.0",
			LatestTag:       "v0.10.0",
			Channel:         opts.Channel,
			CheckedAt:       &now,
			UpdateAvailable: true,
			CanApply:        true,
			Action:          selfupdate.ActionCheckOnly,
			Message:         "Update available: v0.9.0 -> v0.10.0",
		}, nil
	}

	// 1. Concurrent calls coalesce into a single upstream fetch.
	const callers = 5
	var wg sync.WaitGroup
	errCh := make(chan error, callers)
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, cErr := application.CheckUpdate(ctx, "stable", false)
			if cErr != nil {
				errCh <- cErr
				return
			}
			if res.LatestTag != "v0.10.0" || !res.UpdateAvailable {
				errCh <- errors.New("unexpected check result")
			}
		}()
	}
	<-started
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()
	close(errCh)
	for cErr := range errCh {
		t.Fatalf("concurrent CheckUpdate error: %v", cErr)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("expected 1 coalesced upstream call, got %d", got)
	}

	// CheckUpdate MUST NOT emit TopicUpdate (prevents SSE refetch loop).
	select {
	case b := <-sub.Batches():
		t.Fatalf("CheckUpdate unexpectedly published SSE batch: %+v", b)
	case <-time.After(30 * time.Millisecond):
	}

	// 2. Subsequent CheckUpdate within 10m TTL hits SQLite cache without upstream call.
	cachedRes, err := application.CheckUpdate(ctx, "stable", false)
	if err != nil {
		t.Fatalf("cached CheckUpdate: %v", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("expected cached hit without upstream call, got calls=%d", got)
	}
	if !cachedRes.FromCache || cachedRes.CheckError != "" || !cachedRes.UpdateAvailable || !cachedRes.CanApply || cachedRes.LatestTag != "v0.10.0" {
		t.Fatalf("unexpected fresh cached result: %+v", cachedRes)
	}

	// 3. Explicit refresh=true bypasses TTL cache and hits upstream again.
	if _, err := application.CheckUpdate(ctx, "stable", true); err != nil {
		t.Fatalf("refresh CheckUpdate: %v", err)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("expected refresh=true to invoke upstream, got calls=%d", got)
	}
}

func TestApplyUpdateMutexConflictAndTopicPublish(t *testing.T) {
	ctx := context.Background()
	broker := realtime.NewBroker(realtime.WithCoalesceWindow(0))
	defer broker.Close()
	sub, err := broker.Subscribe(realtime.TopicUpdate)
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	started := make(chan struct{})
	release := make(chan struct{})
	application := New(Config{
		Build:    BuildInfo{Version: "v0.9.0"},
		Paths:    daemon.ResolvePaths(t.TempDir(), t.TempDir()),
		Broker:   broker,
		InDaemon: true,
	})
	application.updateRunner = func(_ context.Context, opts selfupdate.Options) (selfupdate.Result, error) {
		close(started)
		<-release
		return selfupdate.Result{
			CurrentVersion: opts.CurrentVersion,
			LatestVersion:  "0.10.0",
			LatestTag:      "v0.10.0",
			Updated:        true,
			Action:         selfupdate.ActionUpdated,
			Message:        "Updated",
		}, nil
	}

	done := make(chan error, 1)
	go func() {
		_, aErr := application.ApplyUpdate(ctx, ApplyUpdateInput{Channel: "stable"})
		done <- aErr
	}()

	<-started
	if _, cErr := application.ApplyUpdate(ctx, ApplyUpdateInput{Channel: "stable"}); !errors.Is(cErr, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict on concurrent ApplyUpdate, got %v", cErr)
	}
	close(release)
	if aErr := <-done; aErr != nil {
		t.Fatalf("first ApplyUpdate failed: %v", aErr)
	}

	select {
	case batch := <-sub.Batches():
		if len(batch.Topics) != 1 || batch.Topics[0] != realtime.TopicUpdate {
			t.Fatalf("unexpected SSE batch after ApplyUpdate: %+v", batch)
		}
	case <-time.After(time.Second):
		t.Fatal("expected TopicUpdate SSE batch after ApplyUpdate")
	}
}

func TestStrictSlugLookupDoesNotAutoRegisterCWDAndNilStoreSafe(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	st, err := sqlite.Open(ctx, filepath.Join(dataDir, "gforge.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	broker := realtime.NewBroker(realtime.WithCoalesceWindow(0))
	defer broker.Close()
	sub, err := broker.Subscribe(realtime.TopicWorkspace)
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	application := New(Config{
		Build:    BuildInfo{Version: "v0.10.0"},
		Paths:    daemon.ResolvePaths(dataDir, dataDir),
		Store:    st,
		Broker:   broker,
		InDaemon: true,
	})

	// Create a local directory in CWD-relative temp space and chdir to verify strict HTTP slug lookup ignores it.
	tmpWork := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tmpWork, "phantom-dir"), 0o750); err != nil {
		t.Fatal(err)
	}
	origWD, _ := os.Getwd()
	if err := os.Chdir(tmpWork); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	if _, err := application.ResolveWorkspace(WithStrictSlugLookup(ctx), "phantom-dir"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for unregistered slug matching CWD dir, got %v", err)
	}
	wsList, err := st.ListWorkspaces(ctx)
	if err != nil || len(wsList) != 0 {
		t.Fatalf("expected 0 auto-registered workspaces, got len=%d err=%v", len(wsList), err)
	}
	select {
	case b := <-sub.Batches():
		t.Fatalf("strict slug lookup must not emit TopicWorkspace: %+v", b)
	case <-time.After(30 * time.Millisecond):
	}

	// Nil-store app must not panic.
	nilApp := New(Config{Build: BuildInfo{Version: "v0.10.0"}, Paths: daemon.ResolvePaths(dataDir, dataDir)})
	if list, lErr := nilApp.ListWorkspaces(ctx); lErr != nil || len(list) != 0 {
		t.Fatalf("nil-store ListWorkspaces = (%d, %v)", len(list), lErr)
	}
	if _, gErr := nilApp.GetWorkspace(ctx, "demo"); !errors.Is(gErr, domain.ErrInvalidInput) {
		t.Fatalf("nil-store GetWorkspace = %v", gErr)
	}
	if _, rErr := nilApp.ResolveWorkspaceBySlug(ctx, "demo"); !errors.Is(rErr, domain.ErrInvalidInput) {
		t.Fatalf("nil-store ResolveWorkspaceBySlug = %v", rErr)
	}
	if _, cErr := nilApp.ActivateProjectCheckout(ctx, "demo", "primary"); !errors.Is(cErr, domain.ErrInvalidInput) {
		t.Fatalf("nil-store ActivateProjectCheckout = %v", cErr)
	}
}
