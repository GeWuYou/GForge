// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mcpserver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/mcpserver"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func TestMCPOkResultKeepsFullJSONAndInboxObservedFilter(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	ctx := context.Background()
	application := newTestApp(t)
	wsDir := t.TempDir()
	cfg := workspace.Config{
		SchemaVersion: 2,
		Project:       workspace.ProjectConfig{ID: "obs-ws", Name: "Observed WS", Engine: "godot4"},
		Sources: []workspace.SourceConfig{
			{
				ID:     "sprites-obs",
				Domain: "sprite",
				Mode:   "observe",
				Kind:   "images",
				Paths:  []string{"assets/sprites"},
				Globs:  []string{"*.png"},
			},
		},
	}
	if err := workspace.SaveConfig(wsDir, cfg); err != nil {
		t.Fatalf("save v2 config: %v", err)
	}
	// Create 10 valid observed PNG assets BEFORE RegisterWorkspace so observe cache sees them immediately.
	spritesDir := filepath.Join(wsDir, "assets", "sprites")
	if err := os.MkdirAll(spritesDir, 0o755); err != nil {
		t.Fatalf("mkdir sprites: %v", err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	img.SetNRGBA(4, 4, color.NRGBA{R: 200, G: 120, B: 80, A: 255})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	for _, name := range []string{
		"hero_idle.png", "hero_run.png", "slime_idle.png", "slime_attack.png",
		"boss_idle.png", "boss_walk.png", "npc_guard.png", "npc_merchant.png",
		"prop_barrel.png", "prop_chest.png",
	} {
		if err := os.WriteFile(filepath.Join(spritesDir, name), pngBuf.Bytes(), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if _, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path: wsDir, Slug: "obs-ws", Name: "Observed WS", Engine: "godot4",
	}); err != nil {
		t.Fatalf("register workspace: %v", err)
	}

	srv := mcpserver.New(application)
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"gf_inbox","arguments":{"workspace":"obs-ws","mode":"observed","limit":20}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"gf_inbox","arguments":{"workspace":"obs-ws","mode":"observed","q":"hero","limit":1}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := srv.Serve(ctx, strings.NewReader(input), &out); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 JSON-RPC responses, got %d:\n%s", len(lines), out.String())
	}

	// 1. Large gf_schema payload (> 1024 bytes) MUST still contain valid JSON in content[0].text.
	var schemaResp struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			StructuredContent map[string]any `json:"structuredContent"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &schemaResp); err != nil {
		t.Fatalf("unmarshal schema resp: %v", err)
	}
	if len(schemaResp.Result.Content) == 0 || len(schemaResp.Result.Content[0].Text) <= 1024 {
		t.Fatalf("expected full JSON >1024 bytes in content[0].text, got len=%d", len(schemaResp.Result.Content[0].Text))
	}
	var parsedText map[string]any
	if err := json.Unmarshal([]byte(schemaResp.Result.Content[0].Text), &parsedText); err != nil {
		t.Fatalf("content[0].text is not valid JSON: %v", err)
	}

	// 2. gf_inbox(mode="observed", q="hero", limit=1) applies q and limit cleanly.
	var inboxResp struct {
		Result struct {
			StructuredContent struct {
				Total  int `json:"total"`
				Assets []struct {
					Name string `json:"name"`
				} `json:"assets"`
			} `json:"structuredContent"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &inboxResp); err != nil {
		t.Fatalf("unmarshal inbox resp: %v", err)
	}
	if inboxResp.Result.StructuredContent.Total != 2 {
		t.Fatalf("filtered hero total = %d, want 2", inboxResp.Result.StructuredContent.Total)
	}
	if len(inboxResp.Result.StructuredContent.Assets) != 1 {
		t.Fatalf("bounded assets len = %d, want 1", len(inboxResp.Result.StructuredContent.Assets))
	}
}
