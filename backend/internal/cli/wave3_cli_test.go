// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/router"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func TestWave3CLICommandsLocalAndRemote(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	broker := realtime.NewBroker()
	defer broker.Close()

	tmp := t.TempDir()
	application := app.New(app.Config{
		Build:  app.BuildInfo{Version: "0.13.0-test"},
		Paths:  daemon.ResolvePaths(tmp, tmp),
		Store:  st,
		Broker: broker,
	})
	defer application.Close()

	wsDir := t.TempDir()
	ws, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path: wsDir, Slug: "w3-cli", Name: "Wave3 CLI", InitIfMissing: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := application.SavePalette(ctx, ws.Slug, "pal-cli", palette.SampleThemeSpec("pal-cli", "CLI Pal")); err != nil {
		t.Fatal(err)
	}
	if _, err := application.CreateSampleSprite(ctx, ws.Slug, "hero-cli"); err != nil {
		t.Fatal(err)
	}

	run := func(remote *RemoteClient, args ...string) string {
		t.Helper()
		var out, errBuf bytes.Buffer
		rt := &Runtime{
			App:    application,
			Build:  application.Build(),
			Remote: remote,
			Stdout: &out,
			Stderr: &errBuf,
		}
		if err := DispatchCommand(ctx, rt, args); err != nil {
			t.Fatalf("command %v failed: %v (stderr=%s)", args, err, errBuf.String())
		}
		return out.String()
	}

	// Local CLI: build, sbom export, budgets, engine-kit export, sprite pack.
	buildJSON := run(nil, "build", "--workspace", ws.Slug, "--json")
	if !strings.Contains(buildJSON, `"passed": true`) {
		t.Fatalf("unexpected build JSON: %s", buildJSON)
	}
	sbomFile := filepath.Join(t.TempDir(), "bom.cdx.json")
	sbomJSON := run(nil, "sbom", "export", "--workspace", ws.Slug, "--format", "cyclonedx", "--out", sbomFile, "--json")
	if !strings.Contains(sbomJSON, `"cyclonedx"`) {
		t.Fatalf("unexpected sbom JSON: %s", sbomJSON)
	}
	if raw, err := os.ReadFile(sbomFile); err != nil || !strings.Contains(string(raw), `"CycloneDX"`) {
		t.Fatalf("expected written CycloneDX file at %s, err=%v", sbomFile, err)
	}
	budgetsJSON := run(nil, "budgets", "--workspace", ws.Slug, "--json")
	if !strings.Contains(budgetsJSON, `"totalVramBytes"`) {
		t.Fatalf("unexpected budgets JSON: %s", budgetsJSON)
	}

	kitDir := filepath.Join(t.TempDir(), "godot-kit")
	kitJSON := run(nil, "engine-kit", "export", "--engine", "godot", "--out", kitDir, "--json")
	if !strings.Contains(kitJSON, `addons/gforge_bridge/gforge_bridge.gd`) {
		t.Fatalf("unexpected engine-kit export JSON: %s", kitJSON)
	}
	if _, err := os.Stat(filepath.Join(kitDir, "addons", "gforge_bridge", "gforge_bridge.gd")); err != nil {
		t.Fatalf("expected exported godot bridge script: %v", err)
	}

	packJSON := run(nil, "sprite", "pack", "--workspace", ws.Slug, "--atlas-id", "cli-atlas", "--sprites", "hero-cli", "--pot", "--json")
	var packRes map[string]any
	if err := json.Unmarshal([]byte(packJSON), &packRes); err != nil || packRes["atlasId"] != "cli-atlas" {
		t.Fatalf("unexpected sprite pack JSON: %s err=%v", packJSON, err)
	}

	// Remote --server verification via httptest server.
	srv := httptest.NewServer(router.New(router.Options{App: application, Broker: broker}))
	defer srv.Close()
	remote := NewRemoteClient(srv.URL, "")
	remoteBuild := run(remote, "build", "--workspace", ws.Slug, "--dry-run", "--json")
	if !strings.Contains(remoteBuild, `"dryRun": true`) {
		t.Fatalf("unexpected remote build JSON: %s", remoteBuild)
	}
	remoteSbom := run(remote, "sbom", "export", "--workspace", ws.Slug, "--format", "spdx", "--json")
	if !strings.Contains(remoteSbom, `"SPDX-2.3"`) {
		t.Fatalf("unexpected remote sbom JSON: %s", remoteSbom)
	}
	remoteBudgets := run(remote, "budgets", "--workspace", ws.Slug, "--json")
	if !strings.Contains(remoteBudgets, `"vramFormat"`) {
		t.Fatalf("unexpected remote budgets JSON: %s", remoteBudgets)
	}
}
