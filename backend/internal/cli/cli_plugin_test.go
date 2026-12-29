// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/cli"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func TestCLIExternalPluginWorkspaceAndStdinForwarding(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell plugin script test runs on Unix")
	}

	wsDir := t.TempDir()
	wsPluginDir := filepath.Join(wsDir, ".gforge", "plugins")
	if err := os.MkdirAll(wsPluginDir, 0o755); err != nil {
		t.Fatalf("mkdir workspace plugins: %v", err)
	}
	pluginScript := `#!/bin/sh
if [ "$1" = "--gforge-manifest" ]; then
  printf '%s' '{"schemaVersion":1,"name":"wsdemo","version":"0.1.0","license":"MIT","description":"Workspace local plugin","commands":[{"name":"echo","summary":"Echo stdin and args"}]}'
  exit 0
fi
payload="$(cat)"
printf '{"args":"%s","stdin":%s}\n' "$*" "${payload:-null}"
`
	if err := os.WriteFile(filepath.Join(wsPluginDir, "gforge-wsdemo"), []byte(pluginScript), 0o755); err != nil {
		t.Fatalf("write workspace plugin: %v", err)
	}

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	application := app.New(app.Config{
		Build: app.BuildInfo{Version: "v0.2.0-test"},
		Paths: daemon.ResolvePaths(t.TempDir(), t.TempDir()),
		Store: st,
	})
	if _, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path:          wsDir,
		Slug:          "ws-demo",
		Name:          "WS Demo",
		Engine:        "godot4",
		InitIfMissing: true,
	}); err != nil {
		t.Fatalf("register workspace: %v", err)
	}

	var stdout, stderr bytes.Buffer
	rt := &cli.Runtime{
		App:    application,
		Paths:  application.Paths(),
		Stdout: &stdout,
		Stderr: &stderr,
		Stdin:  bytes.NewBufferString(`{"action":"ping"}`),
	}

	// Untrusted workspace plugin must be refused without executing.
	if err := cli.DispatchCommand(ctx, rt, []string{"wsdemo", "echo", "--workspace", "ws-demo", "--flag", "1"}); err == nil {
		t.Fatal("expected untrusted workspace plugin to be refused")
	}

	// Explicit --trust-workspace-plugins allows execution with workspace & stdin forwarding.
	err = cli.DispatchCommand(ctx, rt, []string{"wsdemo", "echo", "--workspace", "ws-demo", "--trust-workspace-plugins", "--flag", "1"})
	if err != nil {
		t.Fatalf("DispatchCommand failed: %v (stderr=%q)", err, stderr.String())
	}

	var out struct {
		Args  string         `json:"args"`
		Stdin map[string]any `json:"stdin"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		t.Fatalf("decode plugin output %q: %v", stdout.String(), err)
	}
	wantArgs := "echo --flag 1 --workspace " + wsDir
	if out.Args != wantArgs {
		t.Fatalf("forwarded args = %q, want %q", out.Args, wantArgs)
	}
	if out.Stdin["action"] != "ping" {
		t.Fatalf("forwarded stdin = %+v, want action=ping", out.Stdin)
	}
}
