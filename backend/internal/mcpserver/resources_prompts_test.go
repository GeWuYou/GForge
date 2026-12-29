// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mcpserver

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func TestMCPResourcesAndPromptsAndCoreBudget(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	tmp := t.TempDir()
	application := app.New(app.Config{
		Build: app.BuildInfo{Version: "0.12.0"},
		Paths: daemon.Paths{DataDir: tmp, StateDir: tmp},
		Store: st,
	})
	defer application.Close()

	wsDir := t.TempDir()
	ws, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path:          wsDir,
		Slug:          "demo-ws",
		Name:          "Demo WS",
		InitIfMissing: true,
	})
	if err != nil {
		t.Fatalf("RegisterWorkspace: %v", err)
	}

	srv := New(application)

	// 1. Initialize advertises resources & prompts capabilities.
	initRaw, _, _, _, parseErr := srv.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`))
	if parseErr || !strings.Contains(string(initRaw), `"resources"`) || !strings.Contains(string(initRaw), `"prompts"`) {
		t.Fatalf("expected resources & prompts capabilities in initialize: %s", string(initRaw))
	}

	// 2. Default tools/list remains strictly under 4 KB and 6 tools.
	toolsRaw, _, _, _, _ := srv.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`))
	if len(toolsRaw) >= 4096 {
		t.Fatalf("default tools/list exceeded 4 KB budget: %d bytes", len(toolsRaw))
	}

	// 3. resources/list & resources/templates/list & resources/read
	resListRaw, _, _, _, _ := srv.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":3,"method":"resources/list"}`))
	if !strings.Contains(string(resListRaw), "gforge://workspaces/"+ws.Slug+"/context") {
		t.Fatalf("expected workspace context resource in resources/list: %s", string(resListRaw))
	}

	tplRaw, _, _, _, _ := srv.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":4,"method":"resources/templates/list"}`))
	if !strings.Contains(string(tplRaw), "gforge://schemas/{name}") {
		t.Fatalf("expected schema template in resources/templates/list: %s", string(tplRaw))
	}

	readReq, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 5, "method": "resources/read",
		"params": map[string]any{"uri": "gforge://workspaces/" + ws.Slug + "/context"},
	})
	readRaw, _, _, _, _ := srv.HandleMessage(ctx, readReq)
	if !strings.Contains(string(readRaw), `"projectId":"demo-ws"`) && !strings.Contains(string(readRaw), `\"projectId\":\"demo-ws\"`) {
		t.Fatalf("unexpected resources/read payload: %s", string(readRaw))
	}

	// 4. prompts/list & prompts/get
	pListRaw, _, _, _, _ := srv.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":6,"method":"prompts/list"}`))
	if !strings.Contains(string(pListRaw), `"tileset-qa-review"`) || !strings.Contains(string(pListRaw), `"localization-overflow-check"`) {
		t.Fatalf("missing expected prompts: %s", string(pListRaw))
	}

	pGetRaw, _, _, _, _ := srv.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":7,"method":"prompts/get","params":{"name":"audit-workspace","arguments":{"workspace":"demo-ws"}}}`))
	if !strings.Contains(string(pGetRaw), "demo-ws") || !strings.Contains(string(pGetRaw), "gf_audit") {
		t.Fatalf("unexpected prompts/get response: %s", string(pGetRaw))
	}
}
