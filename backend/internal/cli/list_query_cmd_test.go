// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/cli"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func TestCLIObserveAndReviewInboxKindSortAndRemoteParity(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	application := app.New(app.Config{
		Build: app.BuildInfo{Version: "v0.8.0-test"},
		Paths: daemon.ResolvePaths(t.TempDir(), t.TempDir()),
		Store: st,
	})
	wsDir := t.TempDir()
	if _, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path:          wsDir,
		Slug:          "cli-query",
		Name:          "CLI Query Demo",
		Engine:        "godot4",
		InitIfMissing: true,
	}); err != nil {
		t.Fatalf("register workspace: %v", err)
	}

	// Stage one candidate file so review inbox has kind="staged" alongside managed assets.
	sampleFile := filepath.Join(t.TempDir(), "take01.wav")
	if err := os.WriteFile(sampleFile, []byte("RIFF\x24\x00\x00\x00WAVEfmt test"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := application.StageAssets(ctx, "cli-query", app.StageAssetsInput{
		Domain: app.DomainAudio,
		Title:  "CLI Staged Take",
		Files:  []string{sampleFile},
	}); err != nil {
		t.Fatalf("stage assets: %v", err)
	}

	// 1. Local service mode: review inbox --kind staged --sort domain --order asc
	var out, errBuf bytes.Buffer
	rtLocal := &cli.Runtime{
		App:     application,
		Build:   application.Build(),
		Paths:   application.Paths(),
		Stdout:  &out,
		Stderr:  &errBuf,
		JSONOut: true,
	}
	if err := cli.DispatchCommand(ctx, rtLocal, []string{
		"review", "inbox", "--workspace", "cli-query", "--kind", "staged", "--sort", "domain", "--order", "asc",
	}); err != nil {
		t.Fatalf("local review inbox failed: %v", err)
	}
	var localPage app.ReviewListPage
	if err := json.Unmarshal(out.Bytes(), &localPage); err != nil {
		t.Fatalf("decode local review inbox: %v (raw=%s)", err, out.String())
	}
	if localPage.Total != 1 || len(localPage.Reviews) != 1 || localPage.KindCounts["staged"] != 1 {
		t.Fatalf("unexpected local review inbox page: total=%d len=%d kindCounts=%+v",
			localPage.Total, len(localPage.Reviews), localPage.KindCounts)
	}

	// 2. Local service mode: observe --kind sprite --sort kind --order desc
	out.Reset()
	if err := cli.DispatchCommand(ctx, rtLocal, []string{
		"observe", "--workspace", "cli-query", "--kind", "sprite", "--sort", "kind", "--order", "desc",
	}); err != nil {
		t.Fatalf("local observe failed: %v", err)
	}
	var obsPage app.ObservedCatalogPage
	if err := json.Unmarshal(out.Bytes(), &obsPage); err != nil {
		t.Fatalf("decode local observe: %v (raw=%s)", err, out.String())
	}
	if obsPage.Page != 1 || obsPage.TotalPages != 1 {
		t.Fatalf("unexpected local observe page meta: %+v", obsPage.PageMeta)
	}

	// 3. Remote --server HTTP client mode verifies query forwarding for both observe and review inbox.
	var seenPaths []string
	var seenQueries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPaths = append(seenPaths, r.URL.Path)
		seenQueries = append(seenQueries, r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/workspaces/cli-query/observed" {
			_, _ = w.Write([]byte(`{"assets":[],"total":0,"page":1,"pageSize":10,"totalPages":1,"kindCounts":{"sprite":2}}`))
			return
		}
		_, _ = w.Write([]byte(`{"reviews":[],"total":0,"page":1,"pageSize":10,"totalPages":1,"kindCounts":{"staged":1}}`))
	}))
	defer srv.Close()

	rtRemote := &cli.Runtime{
		Remote:  cli.NewRemoteClient(srv.URL, "tok-test"),
		Stdout:  &out,
		Stderr:  &errBuf,
		JSONOut: true,
	}

	out.Reset()
	if err := cli.DispatchCommand(ctx, rtRemote, []string{
		"observe", "--workspace", "cli-query", "--domain", "sprite", "--kind", "sheet", "--sort", "kind", "--order", "desc", "--page", "2", "--page-size", "10", "--refresh",
	}); err != nil {
		t.Fatalf("remote observe failed: %v", err)
	}
	if !bytes.Contains(out.Bytes(), []byte(`"kindCounts":{"sprite":2}`)) {
		t.Fatalf("remote observe missing kindCounts payload: %s", out.String())
	}

	out.Reset()
	if err := cli.DispatchCommand(ctx, rtRemote, []string{
		"review", "inbox", "--workspace", "cli-query", "--domain", "audio", "--status", "pending", "--changed", "--failed", "--kind", "staged", "--sort", "domain", "--order", "asc", "--page", "1", "--page-size", "25",
	}); err != nil {
		t.Fatalf("remote review inbox failed: %v", err)
	}
	if !bytes.Contains(out.Bytes(), []byte(`"kindCounts":{"staged":1}`)) {
		t.Fatalf("remote review inbox missing kindCounts payload: %s", out.String())
	}

	if len(seenPaths) != 2 {
		t.Fatalf("expected 2 remote HTTP calls, got %d", len(seenPaths))
	}
	if seenPaths[0] != "/api/v1/workspaces/cli-query/observed" {
		t.Fatalf("unexpected remote observe path: %s", seenPaths[0])
	}
	if seenPaths[1] != "/api/v1/workspaces/cli-query/reviews" {
		t.Fatalf("unexpected remote review path: %s", seenPaths[1])
	}
	for _, want := range []string{"domain=sprite", "kind=sheet", "sort=kind", "order=desc", "page=2", "pageSize=10", "refresh=true"} {
		if !bytes.Contains([]byte(seenQueries[0]), []byte(want)) {
			t.Fatalf("remote observe query %q missing %q", seenQueries[0], want)
		}
	}
	for _, want := range []string{"domain=audio", "status=pending", "changedOnly=true", "failedOnly=true", "kind=staged", "sort=domain", "order=asc", "page=1", "pageSize=25"} {
		if !bytes.Contains([]byte(seenQueries[1]), []byte(want)) {
			t.Fatalf("remote review query %q missing %q", seenQueries[1], want)
		}
	}
}
