// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mcpserver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/mcpserver"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func TestMCPInitializeListAndDoctorCall(t *testing.T) {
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
	if len(listResp.Result.Tools) != 19 {
		t.Fatalf("expected 19 registered MCP tools, got %d", len(listResp.Result.Tools))
	}
}
