// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/cli"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/mcpserver"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/router"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func TestCLIRemoteServerBearerTokenIntegration(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	broker := realtime.NewBroker(realtime.WithCoalesceWindow(10 * time.Millisecond))
	t.Cleanup(broker.Close)

	application := app.New(app.Config{
		Build:    app.BuildInfo{Version: "v0.11.0-remote"},
		Paths:    daemon.ResolvePaths(t.TempDir(), t.TempDir()),
		Store:    st,
		Broker:   broker,
		InDaemon: true,
	})
	t.Cleanup(application.Close)

	wsDir := t.TempDir()
	if _, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path: wsDir, Slug: "remote-ws", Name: "Remote WS", Engine: "godot4", InitIfMissing: true,
	}); err != nil {
		t.Fatalf("register ws: %v", err)
	}
	if _, err := application.SavePalette(ctx, "remote-ws", "biomes", app.DefaultSamplePalette("biomes", "Biomes")); err != nil {
		t.Fatalf("save palette: %v", err)
	}
	if _, err := application.CreateSampleUIChrome(ctx, "remote-ws", "hud", "HUD", "biomes", "meadow"); err != nil {
		t.Fatalf("save ui chrome: %v", err)
	}

	const secretToken = "p1-secret-bearer-token"
	secPolicy := router.SecurityPolicy{
		Mode:           router.SecurityModeBearer,
		BearerToken:    secretToken,
		AllowedOrigins: []string{"https://studio.example.com"},
	}
	engine := router.New(router.Options{
		App:      application,
		Broker:   broker,
		MCP:      mcpserver.New(application),
		Security: &secPolicy,
	})
	ts := httptest.NewServer(engine)
	t.Cleanup(ts.Close)

	runRemote := func(token string, args ...string) (string, error) {
		var stdout, stderr bytes.Buffer
		rt := &cli.Runtime{
			Build:  app.BuildInfo{Version: "v0.11.0-cli"},
			Remote: cli.NewRemoteClient(ts.URL, token),
			Stdout: &stdout,
			Stderr: &stderr,
		}
		err := cli.DispatchCommand(ctx, rt, args)
		return stdout.String(), err
	}

	// 1) Missing bearer token must fail with HTTP 401.
	if _, err := runRemote("", "context", "--workspace", "remote-ws", "--json"); err == nil || !strings.Contains(err.Error(), "HTTP 401") {
		t.Fatalf("expected HTTP 401 without bearer token, got %v", err)
	}

	// 2) Authenticated context --json emits formatted JSON; without --json emits human text.
	ctxJSON, err := runRemote(secretToken, "context", "--workspace", "remote-ws", "--json")
	if err != nil {
		t.Fatalf("remote context --json: %v", err)
	}
	var wctx app.WorkspaceContext
	if err := json.Unmarshal([]byte(ctxJSON), &wctx); err != nil || wctx.ProjectID != "remote-ws" {
		t.Fatalf("unexpected remote context json: %s (err=%v)", ctxJSON, err)
	}
	ctxText, err := runRemote(secretToken, "context", "--workspace", "remote-ws")
	if err != nil || !strings.Contains(ctxText, "Project: Remote WS") {
		t.Fatalf("unexpected remote context human text: %q err=%v", ctxText, err)
	}

	// 3) Remote 6-lab CRUD: duplicate -> tag -> list tags -> delete.
	if _, err := runRemote(secretToken, "palette", "duplicate", "--workspace", "remote-ws", "biomes", "biomes-v2", "--json"); err != nil {
		t.Fatalf("remote palette duplicate: %v", err)
	}
	if _, err := runRemote(secretToken, "tag", "set", "--workspace", "remote-ws", "palette", "biomes-v2", "--tags", "v2,bright", "--collection", "season1", "--json"); err != nil {
		t.Fatalf("remote tag set: %v", err)
	}
	tagOut, err := runRemote(secretToken, "tag", "list", "--workspace", "remote-ws", "--collection", "season1", "--json")
	if err != nil || !strings.Contains(tagOut, "biomes-v2") {
		t.Fatalf("remote tag list: %s err=%v", tagOut, err)
	}
	if _, err := runRemote(secretToken, "palette", "delete", "--workspace", "remote-ws", "biomes-v2", "--json"); err != nil {
		t.Fatalf("remote palette delete: %v", err)
	}

	// 4) Remote review thread: annotate -> reply -> resolve.
	annOut, err := runRemote(secretToken, "review", "annotate", "--workspace", "remote-ws", "palette", "biomes", "--kind", "biome", "--biome", "meadow", "--body", "Check saturation", "--json")
	if err != nil {
		t.Fatalf("remote review annotate: %v", err)
	}
	var ann struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(annOut), &ann); err != nil || ann.ID == "" {
		t.Fatalf("decode remote annotation: %s", annOut)
	}
	if _, err := runRemote(secretToken, "review", "reply", "--workspace", "remote-ws", "palette", "biomes", ann.ID, "--body", "Adjusted chroma", "--json"); err != nil {
		t.Fatalf("remote review reply: %v", err)
	}
	if _, err := runRemote(secretToken, "review", "resolve", "--workspace", "remote-ws", "palette", "biomes", ann.ID, "--resolved=true", "--json"); err != nil {
		t.Fatalf("remote review resolve: %v", err)
	}

	// 5) Remote async job run + wait.
	jobOut, err := runRemote(secretToken, "job", "run", "--workspace", "remote-ws", "--kind", "ui_bake", "--target", "hud", "--wait", "--json")
	if err != nil || !strings.Contains(jobOut, `"succeeded"`) {
		t.Fatalf("remote job run --wait: %s err=%v", jobOut, err)
	}

	// 6) Remote graph, gc dry-run, and CI SARIF pass (exit 0) + CI failure exit code 2.
	graphOut, err := runRemote(secretToken, "graph", "--workspace", "remote-ws", "--json")
	if err != nil || !strings.Contains(graphOut, "palette->uichrome") {
		t.Fatalf("remote graph: %s err=%v", graphOut, err)
	}
	if _, err := runRemote(secretToken, "gc", "--workspace", "remote-ws", "--dry-run=true", "--json"); err != nil {
		t.Fatalf("remote gc dry-run: %v", err)
	}
	ciOut, err := runRemote(secretToken, "ci", "--workspace", "remote-ws", "--format", "sarif")
	if err != nil || !strings.Contains(ciOut, `"2.1.0"`) {
		t.Fatalf("remote ci sarif: %s err=%v", ciOut, err)
	}

	// Introduce broken palette ref so remote CI returns deterministic ExitCodeError(2).
	if _, err := application.CreateSampleUIChrome(ctx, "remote-ws", "broken-hud", "Broken", "missing-pal", "meadow"); err != nil {
		t.Fatalf("create broken ui: %v", err)
	}
	_, ciFailErr := runRemote(secretToken, "ci", "--workspace", "remote-ws", "--format", "junit")
	var exitErr *cli.ExitCodeError
	if !errors.As(ciFailErr, &exitErr) || exitErr.Code != 2 {
		t.Fatalf("expected ExitCodeError(2) on CI gate failure, got %v", ciFailErr)
	}
}
