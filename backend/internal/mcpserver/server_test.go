// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mcpserver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/mcpserver"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func TestMCPInitializeListAndDoctorCall(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	application := app.New(app.Config{
		Build: app.BuildInfo{Version: "v0.1.0-test"},
		Paths: daemon.ResolvePaths(t.TempDir(), t.TempDir()),
		Store: st,
	})
	srv := mcpserver.New(application)

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"gf_doctor","arguments":{}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := srv.Serve(ctx, strings.NewReader(input), &out); err != nil {
		t.Fatalf("serve mcp: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 responses, got %d: %s", len(lines), out.String())
	}

	var listResp struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &listResp); err != nil {
		t.Fatalf("decode tools/list: %v", err)
	}
	if len(listResp.Result.Tools) != 47 {
		t.Fatalf("expected 47 registered MCP tools, got %d", len(listResp.Result.Tools))
	}
}

func TestMCPDynamicPluginToolsListAndCall(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell plugin script test runs on Unix")
	}

	binDir := t.TempDir()
	xdgDir := t.TempDir()
	wsDir := t.TempDir()

	pluginScript := `#!/bin/sh
if [ "$1" = "--gforge-manifest" ]; then
  printf '%s' '{"schemaVersion":1,"name":"demo","version":"0.2.0","license":"MIT","description":"Demo plugin","commands":[{"name":"echo","summary":"Echo payload"}],"mcpTools":[{"name":"gf_plugin_demo_echo","description":"Echo MCP payload from demo plugin"}]}'
  exit 0
fi
payload="$(cat)"
printf '{"args":"%s","stdin":%s}\n' "$*" "${payload:-null}"
`
	pluginPath := filepath.Join(binDir, "gforge-demo")
	if err := os.WriteFile(pluginPath, []byte(pluginScript), 0o755); err != nil {
		t.Fatalf("write fake plugin: %v", err)
	}

	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("XDG_CONFIG_HOME", xdgDir)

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
		Slug:          "demo-ws",
		Name:          "Demo WS",
		Engine:        "godot4",
		InitIfMissing: true,
	}); err != nil {
		t.Fatalf("register workspace: %v", err)
	}

	srv := mcpserver.New(application)
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"gf_plugin_demo_echo","arguments":{"workspace":"demo-ws","args":["--mode","fast"],"input":{"hello":"world"}}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := srv.Serve(ctx, strings.NewReader(input), &out); err != nil {
		t.Fatalf("serve mcp: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 responses, got %d: %s", len(lines), out.String())
	}

	var listResp struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &listResp); err != nil {
		t.Fatalf("decode tools/list: %v", err)
	}
	toolNames := make([]string, 0, len(listResp.Result.Tools))
	for _, tool := range listResp.Result.Tools {
		toolNames = append(toolNames, tool.Name)
	}
	if !slices.Contains(toolNames, "gf_plugin_demo_echo") {
		t.Fatalf("expected tools/list to include gf_plugin_demo_echo, got %v", toolNames)
	}

	var callResp struct {
		Result struct {
			IsError           bool `json:"isError"`
			StructuredContent struct {
				Args  string         `json:"args"`
				Stdin map[string]any `json:"stdin"`
			} `json:"structuredContent"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &callResp); err != nil {
		t.Fatalf("decode tools/call: %v", err)
	}
	if callResp.Result.IsError {
		t.Fatalf("expected plugin tool call to succeed, raw response: %s", lines[1])
	}
	wantArgs := "--mcp-tool gf_plugin_demo_echo --mode fast --workspace " + wsDir
	if callResp.Result.StructuredContent.Args != wantArgs {
		t.Fatalf("plugin args = %q, want %q", callResp.Result.StructuredContent.Args, wantArgs)
	}
	nested, ok := callResp.Result.StructuredContent.Stdin["input"].(map[string]any)
	if !ok || nested["hello"] != "world" {
		t.Fatalf("unexpected plugin stdin payload: %+v", callResp.Result.StructuredContent.Stdin)
	}
}
