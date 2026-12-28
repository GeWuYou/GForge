// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/cli"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func TestCLIUIChromeSpriteAndReviewFlow(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	application := app.New(app.Config{
		Build: app.BuildInfo{Version: "v0.3.0-test"},
		Paths: daemon.ResolvePaths(t.TempDir(), t.TempDir()),
		Store: st,
	})
	wsDir := t.TempDir()
	if _, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path:          wsDir,
		Slug:          "cli-demo",
		Name:          "CLI Demo",
		Engine:        "godot4",
		InitIfMissing: true,
	}); err != nil {
		t.Fatalf("register workspace: %v", err)
	}

	run := func(args ...string) string {
		t.Helper()
		var out, errBuf bytes.Buffer
		rt := &cli.Runtime{
			App:     application,
			Build:   application.Build(),
			Paths:   application.Paths(),
			Stdout:  &out,
			Stderr:  &errBuf,
			JSONOut: true,
		}
		if err := cli.DispatchCommand(ctx, rt, args); err != nil {
			t.Fatalf("command %v failed: %v (stderr=%s)", args, err, errBuf.String())
		}
		return out.String()
	}

	// UI Chrome sample, audit, export, and standalone PNG directory audit.
	run("ui", "sample", "--workspace", "cli-demo", "--id", "hud-core")
	uiAudit := run("ui", "audit", "--workspace", "cli-demo", "hud-core")
	if !strings.Contains(uiAudit, `"passed": true`) {
		t.Fatalf("ui audit failed: %s", uiAudit)
	}
	run("ui", "export", "--workspace", "cli-demo", "hud-core", "--targets", "all", "--out", "exports/ui")
	standaloneAudit := run("ui", "audit", filepath.Join(wsDir, "exports", "ui", "hud-core"), "--margins", "12,10,12,10")
	if !strings.Contains(standaloneAudit, `"passed": true`) {
		t.Fatalf("standalone ui audit failed: %s", standaloneAudit)
	}

	// Sprite sample, audit, standalone audit-layers & audit-walk.
	run("sprite", "sample", "--workspace", "cli-demo", "--id", "hero")
	spAudit := run("sprite", "audit", "--workspace", "cli-demo", "hero", "--check-dark-halo")
	if !strings.Contains(spAudit, `"passed": true`) {
		t.Fatalf("sprite audit failed: %s", spAudit)
	}
	spritePNG := filepath.Join(wsDir, ".gforge", "sprites", "hero.png")
	layerAudit := run("sprite", "audit-layers", spritePNG, "--check-dark-halo")
	if !strings.Contains(layerAudit, `"passed": true`) {
		t.Fatalf("standalone audit-layers failed: %s", layerAudit)
	}
	walkAudit := run("sprite", "audit-walk", spritePNG)
	if !strings.Contains(walkAudit, `"passed": true`) {
		t.Fatalf("standalone audit-walk failed: %s", walkAudit)
	}

	// Review set & list.
	run("review", "set", "--workspace", "cli-demo", "uichrome", "hud-core", "--status", "approved", "--notes", "Ready")
	revList := run("review", "list", "--workspace", "cli-demo", "--domain", "uichrome", "--status", "approved")
	if !strings.Contains(revList, `"hud-core"`) {
		t.Fatalf("review list missing hud-core: %s", revList)
	}
}
