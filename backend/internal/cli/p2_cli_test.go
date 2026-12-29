// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func TestP2CLICommands(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	tmp := t.TempDir()
	paths := daemon.Paths{DataDir: tmp, StateDir: tmp}
	application := app.New(app.Config{
		Build: app.BuildInfo{Version: "0.12.0"},
		Paths: paths,
		Store: st,
	})
	defer application.Close()

	wsDir := t.TempDir()
	if _, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path: wsDir, Slug: "cli-p2", Name: "CLI P2", InitIfMissing: true,
	}); err != nil {
		t.Fatalf("RegisterWorkspace: %v", err)
	}

	run := func(args ...string) string {
		t.Helper()
		var out, errBuf bytes.Buffer
		rt := &Runtime{
			App:     application,
			Build:   app.BuildInfo{Version: "0.12.0"},
			Paths:   paths,
			Stdout:  &out,
			Stderr:  &errBuf,
			JSONOut: true,
		}
		if err := DispatchCommand(ctx, rt, args); err != nil {
			t.Fatalf("command %v failed: %v (stderr=%s)", args, err, errBuf.String())
		}
		return out.String()
	}

	// 1. doctor --fix & --apply
	fixOut := run("doctor", "--fix", "--apply", "--workspace", wsDir)
	var fixPlan map[string]any
	if err := json.Unmarshal([]byte(fixOut), &fixPlan); err != nil || fixPlan["applied"] != true {
		t.Fatalf("unexpected doctor --fix output: %s", fixOut)
	}

	// 2. plugin init | trust | doctor
	plugDir := filepath.Join(wsDir, ".gforge", "plugins")
	initOut := run("plugin", "init", "my-exporter", "--dir", plugDir)
	var initRes map[string]any
	if err := json.Unmarshal([]byte(initOut), &initRes); err != nil {
		t.Fatalf("plugin init json: %v", err)
	}
	exePath, _ := initRes["executable"].(string)
	if _, err := os.Stat(exePath); err != nil {
		t.Fatalf("scaffolded plugin missing: %v", err)
	}
	_ = run("plugin", "trust", exePath)
	docOut := run("plugin", "doctor", "--workspace", wsDir)
	if !bytes.Contains([]byte(docOut), []byte(`"discovered"`)) {
		t.Fatalf("unexpected plugin doctor output: %s", docOut)
	}

	// 3. tileset sample | audit | export
	_ = run("tileset", "sample", "--workspace", wsDir, "--id", "ts1")
	_ = run("tileset", "audit", "--workspace", wsDir, "ts1")
	_ = run("tileset", "export", "--workspace", wsDir, "--target", "godot,unity", "ts1")

	// 4. typography sample | audit | export
	_ = run("typography", "sample", "--workspace", wsDir, "--id", "ty1")
	_ = run("typography", "audit", "--workspace", wsDir, "ty1")
	_ = run("typography", "export", "--workspace", wsDir, "--target", "bmfont,godot,unity,css", "ty1")

	// 5. snapshot create | list | diff | rollback
	snapOut := run("snapshot", "create", "--workspace", wsDir, "--domain", "tileset", "--target", "ts1", "--label", "init")
	var snap map[string]any
	if err := json.Unmarshal([]byte(snapOut), &snap); err != nil {
		t.Fatalf("snapshot create json: %v", err)
	}
	snapID, _ := snap["id"].(string)
	_ = run("snapshot", "list", "--workspace", wsDir, "--domain", "tileset", "--target", "ts1")
	_ = run("snapshot", "diff", "--workspace", wsDir, snapID)
	_ = run("snapshot", "rollback", "--workspace", wsDir, snapID)

	// 6. pack export | merge
	packOut := run("pack", "export", "--workspace", wsDir)
	var packRes map[string]any
	if err := json.Unmarshal([]byte(packOut), &packRes); err != nil {
		t.Fatalf("pack export json: %v", err)
	}
	packFile, _ := packRes["outPath"].(string)
	_ = run("pack", "merge", "--workspace", wsDir, "--strategy", "strictest", packFile)

	// 7. Local `gforge job run` without --server defaults to waiting for terminal state
	// and rejects explicit --wait=false instead of cancelling immediately on exit.
	if _, err := application.CreateSampleUIChrome(ctx, wsDir, "hud-job", "HUD Job", "", ""); err != nil {
		t.Fatalf("CreateSampleUIChrome: %v", err)
	}
	jobOut := run("job", "run", "--workspace", wsDir, "--kind", "ui_bake", "--target", "hud-job")
	var jobRes map[string]any
	if err := json.Unmarshal([]byte(jobOut), &jobRes); err != nil {
		t.Fatalf("job run json: %v", err)
	}
	if jobRes["status"] != "succeeded" {
		t.Fatalf("expected local job run without --wait to wait until succeeded, got %+v", jobRes)
	}
	var out2, err2 bytes.Buffer
	rtDetach := &Runtime{
		App:     application,
		Build:   app.BuildInfo{Version: "0.12.0"},
		Paths:   paths,
		Stdout:  &out2,
		Stderr:  &err2,
		JSONOut: true,
	}
	if err := DispatchCommand(ctx, rtDetach, []string{"job", "run", "--workspace", wsDir, "--kind", "ui_bake", "--target", "hud-job", "--wait=false"}); err == nil {
		t.Fatal("expected local job run with --wait=false to return an explicit error")
	}
}
