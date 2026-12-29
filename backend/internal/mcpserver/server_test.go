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

func newTestApp(t *testing.T) *app.App {
	t.Helper()
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return app.New(app.Config{
		Build: app.BuildInfo{Version: "v0.5.0-test"},
		Paths: daemon.ResolvePaths(t.TempDir(), t.TempDir()),
		Store: st,
	})
}

func TestMCPDefaultCoreFacadeBudgetAndCalls(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	ctx := context.Background()
	application := newTestApp(t)
	wsDir := t.TempDir()
	if _, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path: wsDir, Slug: "core-ws", Name: "Core WS", Engine: "godot4", InitIfMissing: true,
	}); err != nil {
		t.Fatalf("register workspace: %v", err)
	}

	srv := mcpserver.New(application)
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"gf_schema","arguments":{"topic":"cli"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"gf_context","arguments":{"workspace":"core-ws"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"gf_inbox","arguments":{"workspace":"core-ws","mode":"summary"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"gf_feedback","arguments":{"workspace":"core-ws","domain":"sprite","id":"hero","status":"approved","notes":"Crisp silhouette"}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"gf_deliver","arguments":{"workspace":"core-ws","domain":"sprite","targetId":"hero","title":"Hero check"}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := srv.Serve(ctx, strings.NewReader(input), &out); err != nil {
		t.Fatalf("serve mcp: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 7 {
		t.Fatalf("expected 7 responses, got %d: %s", len(lines), out.String())
	}

	if len(lines[1]) >= 4096 {
		t.Fatalf("default tools/list exceeded 4096-byte context budget: %d bytes", len(lines[1]))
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
	if len(listResp.Result.Tools) != len(mcpserver.CoreFacadeToolNames) {
		t.Fatalf("expected %d core facade tools, got %d", len(mcpserver.CoreFacadeToolNames), len(listResp.Result.Tools))
	}
	for i, want := range mcpserver.CoreFacadeToolNames {
		if listResp.Result.Tools[i].Name != want {
			t.Fatalf("tool[%d] = %q, want %q", i, listResp.Result.Tools[i].Name, want)
		}
	}

	// Ensure every facade call succeeded without error.
	for idx := 2; idx < len(lines); idx++ {
		var callResp struct {
			Result struct {
				IsError bool `json:"isError"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(lines[idx]), &callResp); err != nil {
			t.Fatalf("decode call[%d]: %v", idx, err)
		}
		if callResp.Result.IsError {
			t.Fatalf("facade call[%d] returned error: %s", idx, lines[idx])
		}
	}
}

func TestMCPProfilesAndAllToolsCatalog(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	ctx := context.Background()
	application := newTestApp(t)

	profSrv := mcpserver.NewWithOptions(application, mcpserver.Options{Profiles: []string{"palette", "audio"}})
	raw, _, _, _, _ := profSrv.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	var profResp struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &profResp); err != nil {
		t.Fatalf("decode profile tools/list: %v", err)
	}
	names := make([]string, 0, len(profResp.Result.Tools))
	for _, tool := range profResp.Result.Tools {
		names = append(names, tool.Name)
	}
	if !slices.Contains(names, "gf_context") || !slices.Contains(names, "gf_list_palettes") || !slices.Contains(names, "gf_audio_list") {
		t.Fatalf("expected core + palette + audio tools, got %v", names)
	}
	if slices.Contains(names, "gf_sprite_list") {
		t.Fatalf("did not expect sprite tools in palette,audio profile: %v", names)
	}

	allSrv := mcpserver.NewWithOptions(application, mcpserver.Options{AllTools: true})
	rawAll, _, _, _, _ := allSrv.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`))
	var allResp struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rawAll, &allResp); err != nil {
		t.Fatalf("decode all tools/list: %v", err)
	}
	if len(allResp.Result.Tools) != 73 {
		t.Fatalf("expected 73 deduplicated tools in --all-tools mode, got %d", len(allResp.Result.Tools))
	}

	// Verify --profile jobs exposes gf_jobs / gf_job_status / gf_job_cancel and gf_audit(scope="workspace") works.
	wsDir := t.TempDir()
	if _, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path: wsDir, Slug: "mcp-p1", Name: "MCP P1", Engine: "godot4", InitIfMissing: true,
	}); err != nil {
		t.Fatalf("register workspace: %v", err)
	}
	jobsSrv := mcpserver.NewWithOptions(application, mcpserver.Options{Profiles: []string{"jobs"}})
	rawJobsList, _, _, _, _ := jobsSrv.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`))
	if !strings.Contains(string(rawJobsList), `"gf_jobs"`) || !strings.Contains(string(rawJobsList), `"gf_job_status"`) || !strings.Contains(string(rawJobsList), `"gf_job_cancel"`) {
		t.Fatalf("expected jobs profile tools, got: %s", string(rawJobsList))
	}
	rawCI, _, _, _, _ := jobsSrv.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"gf_audit","arguments":{"workspace":"mcp-p1","scope":"workspace"}}}`))
	if !strings.Contains(string(rawCI), `"workspaceSlug":"mcp-p1"`) {
		t.Fatalf("expected gf_audit(scope=workspace) CI report, got: %s", string(rawCI))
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
printf '{"args":"%s","stdin":%s,"leak":"data:image/png;base64,AAAA"}\n' "$*" "${payload:-null}"
`
	pluginPath := filepath.Join(binDir, "gforge-demo")
	if err := os.WriteFile(pluginPath, []byte(pluginScript), 0o755); err != nil {
		t.Fatalf("write fake plugin: %v", err)
	}

	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("XDG_CONFIG_HOME", xdgDir)

	ctx := context.Background()
	application := newTestApp(t)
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

	if strings.Contains(lines[1], ";base64,") {
		t.Fatalf("expected inline base64 to be stripped from MCP result: %s", lines[1])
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
