// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package reviewstore_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/store/reviewstore"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func TestResolveURIPrecedence(t *testing.T) {
	cfgDir := t.TempDir()
	cfgPath := filepath.Join(cfgDir, "config.toml")
	if err := os.WriteFile(cfgPath, []byte("[review]\nstore = \"dir:///tmp/global\"\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	t.Setenv("GFORGE_REVIEW_STORE", "")

	// Default -> global config -> workspace -> env -> explicit
	if got := reviewstore.ResolveURI(reviewstore.ResolveInput{GlobalCfgPath: filepath.Join(cfgDir, "missing.toml")}); got != reviewstore.DefaultURI {
		t.Fatalf("default URI = %q, want %q", got, reviewstore.DefaultURI)
	}
	if got := reviewstore.ResolveURI(reviewstore.ResolveInput{GlobalCfgPath: cfgPath}); got != "dir:///tmp/global" {
		t.Fatalf("global URI = %q", got)
	}
	if got := reviewstore.ResolveURI(reviewstore.ResolveInput{GlobalCfgPath: cfgPath, WorkspaceURI: "repo://.gforge/reviews"}); got != "repo://.gforge/reviews" {
		t.Fatalf("workspace URI = %q", got)
	}
	t.Setenv("GFORGE_REVIEW_STORE", "dir:///tmp/env")
	if got := reviewstore.ResolveURI(reviewstore.ResolveInput{GlobalCfgPath: cfgPath, WorkspaceURI: "repo://.gforge/reviews"}); got != "dir:///tmp/env" {
		t.Fatalf("env URI = %q", got)
	}
	if got := reviewstore.ResolveURI(reviewstore.ResolveInput{ExplicitURI: "file:///tmp/explicit.json", WorkspaceURI: "repo://.gforge/reviews"}); got != "file:///tmp/explicit.json" {
		t.Fatalf("explicit URI = %q", got)
	}
}

func TestAllLocalDriversAndSync(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	wsDir := t.TempDir()
	customDir := t.TempDir()

	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()
	if _, err := st.UpsertWorkspace(ctx, store.WorkspaceRecord{
		Slug:   "sample-game",
		Name:   "Sample Game",
		Path:   wsDir,
		Engine: "godot4",
	}); err != nil {
		t.Fatalf("seed workspace: %v", err)
	}

	localStore, err := reviewstore.Open(reviewstore.OpenOptions{
		URI:       "local://project",
		ProjectID: "sample-game",
		DataDir:   dataDir,
	})
	if err != nil {
		t.Fatalf("open local store: %v", err)
	}
	_, err = localStore.Upsert(ctx, reviewstore.ReviewRecord{
		ProjectID:     "sample-game",
		Domain:        "audio",
		RelAssetID:    "audio-bank:Hit01",
		ContentSHA256: "aaaa",
		Status:        "revise",
		Notes:         "Trim harsh 4kHz transient",
		Origin:        "worktree:01",
		SubTarget:     map[string]any{"variant": 2},
		UpdatedAt:     time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("upsert local: %v", err)
	}

	// Sync to repo://, dir://, and sqlite:// stores.
	repoStore, err := reviewstore.Open(reviewstore.OpenOptions{
		URI:           "repo://.gforge/reviews",
		ProjectID:     "sample-game",
		WorkspaceRoot: wsDir,
	})
	if err != nil {
		t.Fatalf("open repo store: %v", err)
	}
	if n, err := reviewstore.Sync(ctx, "sample-game", localStore, repoStore); err != nil || n != 1 {
		t.Fatalf("sync local->repo got (%d, %v)", n, err)
	}

	dirStore, err := reviewstore.Open(reviewstore.OpenOptions{
		URI:       "dir://" + customDir,
		ProjectID: "sample-game",
	})
	if err != nil {
		t.Fatalf("open dir store: %v", err)
	}
	if n, err := reviewstore.Sync(ctx, "sample-game", repoStore, dirStore); err != nil || n != 1 {
		t.Fatalf("sync repo->dir got (%d, %v)", n, err)
	}

	sqlBridge, err := reviewstore.Open(reviewstore.OpenOptions{
		URI:         "sqlite://",
		ProjectID:   "sample-game",
		SQLiteStore: st,
	})
	if err != nil {
		t.Fatalf("open sqlite bridge: %v", err)
	}
	if n, err := reviewstore.Sync(ctx, "sample-game", dirStore, sqlBridge); err != nil || n != 1 {
		t.Fatalf("sync dir->sqlite got (%d, %v)", n, err)
	}

	got, ok, err := dirStore.Get(ctx, "sample-game", "audio", "audio-bank:Hit01")
	if err != nil || !ok {
		t.Fatalf("get from dir store: ok=%v err=%v", ok, err)
	}
	if got.Status != "revise" || got.ContentSHA256 != "aaaa" || got.Origin != "worktree:01" {
		t.Fatalf("unexpected record: %+v", got)
	}
}

func TestFileStoreConcurrentInstancesSerializeSafely(t *testing.T) {
	ctx := context.Background()
	target := filepath.Join(t.TempDir(), "reviews.json")

	const workers = 8
	var wg sync.WaitGroup
	errCh := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			fs, err := reviewstore.NewFileStore("local://project", target)
			if err != nil {
				errCh <- err
				return
			}
			_, err = fs.Upsert(ctx, reviewstore.ReviewRecord{
				ProjectID:  "proj",
				Domain:     "sprite",
				RelAssetID: fmt.Sprintf("asset-%02d", idx),
				Status:     "approved",
				UpdatedAt:  time.Now().UTC(),
			})
			if err != nil {
				errCh <- err
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent FileStore.Upsert failed: %v", err)
	}

	verifyStore, err := reviewstore.NewFileStore("local://project", target)
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	recs, err := verifyStore.List(ctx, reviewstore.ListFilter{ProjectID: "proj"})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(recs) != workers {
		t.Fatalf("expected %d persisted records without lost writes, got %d", workers, len(recs))
	}

	// Corrupt JSON must return domain.ErrInvalidInput.
	if err := os.WriteFile(target, []byte("{corrupt json"), 0o600); err != nil {
		t.Fatalf("write corrupt file: %v", err)
	}
	if _, err := verifyStore.List(ctx, reviewstore.ListFilter{ProjectID: "proj"}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected domain.ErrInvalidInput on corrupt reviews.json, got %v", err)
	}
}
