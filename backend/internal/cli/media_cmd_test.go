// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/cli"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/domain/audio"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func TestCLIAudioPortraitVfxTrailerAndMCPInstallConfig(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer func() { _ = st.Close() }()

	application := app.New(app.Config{
		Build:      app.BuildInfo{Version: "v0.4.0-test"},
		Paths:      daemon.ResolvePaths(t.TempDir(), t.TempDir()),
		StudioBase: "http://127.0.0.1:4173",
		Store:      st,
	})
	wsDir := t.TempDir()
	if _, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path:          wsDir,
		Slug:          "phasec-cli",
		Name:          "Phase C CLI",
		Engine:        "godot4",
		InitIfMissing: true,
	}); err != nil {
		t.Fatalf("register workspace: %v", err)
	}

	run := func(jsonOut bool, args ...string) string {
		t.Helper()
		var out, errBuf bytes.Buffer
		rt := &cli.Runtime{
			App:     application,
			Build:   application.Build(),
			Paths:   application.Paths(),
			Stdout:  &out,
			Stderr:  &errBuf,
			JSONOut: jsonOut,
		}
		if err := cli.DispatchCommand(ctx, rt, args); err != nil {
			t.Fatalf("command %v failed: %v (stderr=%s)", args, err, errBuf.String())
		}
		return out.String()
	}

	// 1. Audio workspace flow + standalone render & directory audit.
	run(true, "audio", "sample", "--workspace", "phasec-cli", "--id", "combat-sfx")
	auAudit := run(true, "audio", "audit", "--workspace", "phasec-cli", "combat-sfx")
	if !strings.Contains(auAudit, `"passed": true`) {
		t.Fatalf("workspace audio audit failed: %s", auAudit)
	}
	run(true, "audio", "export", "--workspace", "phasec-cli", "combat-sfx", "--out", "exports/sfx")

	recipesPath := filepath.Join(t.TempDir(), "recipes.json")
	packBytes, _ := json.MarshalIndent(audio.SampleAudioPack("standalone-sfx", "Standalone SFX"), "", "  ")
	if err := os.WriteFile(recipesPath, packBytes, 0o600); err != nil {
		t.Fatalf("write recipes: %v", err)
	}
	renderDir := filepath.Join(t.TempDir(), "rendered")
	shaPath := filepath.Join(renderDir, "SHA256SUMS.txt")
	run(true, "audio", "render", recipesPath, "--out", renderDir, "--sha256", shaPath)
	if _, err := os.Stat(shaPath); err != nil {
		t.Fatalf("expected sha256 file at %s: %v", shaPath, err)
	}
	standaloneAu := run(true, "audio", "audit", renderDir)
	if !strings.Contains(standaloneAu, `"passed": true`) {
		t.Fatalf("standalone audio dir audit failed: %s", standaloneAu)
	}

	// 2. Portrait workspace flow + standalone JSON audit.
	run(true, "portrait", "sample", "--workspace", "phasec-cli", "--id", "hero-bust")
	poAudit := run(true, "portrait", "audit", "--workspace", "phasec-cli", "hero-bust")
	if !strings.Contains(poAudit, `"passed": true`) {
		t.Fatalf("workspace portrait audit failed: %s", poAudit)
	}
	portraitFile := filepath.Join(wsDir, ".gforge", "portraits", "hero-bust.json")
	standalonePo := run(true, "portrait", "audit", portraitFile, "--phases", "8", "--grid", "8")
	if !strings.Contains(standalonePo, `"passed": true`) {
		t.Fatalf("standalone portrait audit failed: %s", standalonePo)
	}

	// 3. VFX workspace flow + standalone manifest & PNG audit.
	run(true, "vfx", "sample", "--workspace", "phasec-cli", "--id", "combat-vfx")
	vfxAudit := run(true, "vfx", "audit", "--workspace", "phasec-cli", "combat-vfx")
	if !strings.Contains(vfxAudit, `"passed": true`) {
		t.Fatalf("workspace vfx audit failed: %s", vfxAudit)
	}
	vfxManifestFile := filepath.Join(wsDir, ".gforge", "vfx", "combat-vfx.json")
	standaloneVfx := run(true, "vfx", "audit", vfxManifestFile)
	if !strings.Contains(standaloneVfx, `"passed": true`) {
		t.Fatalf("standalone vfx manifest audit failed: %s", standaloneVfx)
	}
	vfxPNGFile := filepath.Join(wsDir, ".gforge", "vfx", "combat-vfx", "unit_vanguard.png")
	standaloneVfxPNG := run(true, "vfx", "audit", vfxPNGFile, "--bg-rgb", "18,22,30")
	if !strings.Contains(standaloneVfxPNG, `"passed": true`) {
		t.Fatalf("standalone vfx png audit failed: %s", standaloneVfxPNG)
	}

	// 4. Trailer workspace sample/show/audit + standalone raw-dir TRL005 audit.
	run(true, "trailer", "sample", "--workspace", "phasec-cli", "--id", "launch-trailer")
	trlShow := run(true, "trailer", "show", "--workspace", "phasec-cli", "launch-trailer")
	if !strings.Contains(trlShow, `"launch-trailer"`) {
		t.Fatalf("trailer show missing launch-trailer: %s", trlShow)
	}
	var trlOut, trlErr bytes.Buffer
	trlRT := &cli.Runtime{
		App:     application,
		Build:   application.Build(),
		Paths:   application.Paths(),
		Stdout:  &trlOut,
		Stderr:  &trlErr,
		JSONOut: true,
	}
	err = cli.DispatchCommand(ctx, trlRT, []string{"trailer", "audit", "--workspace", "phasec-cli", "launch-trailer", "--skip-volume"})
	var exitErr *cli.ExitCodeError
	if !errors.As(err, &exitErr) || exitErr.Code != 2 {
		t.Fatalf("expected ExitCodeError(2) for failing trailer audit, got %v", err)
	}
	if !strings.Contains(trlOut.String(), `"TRL001"`) {
		t.Fatalf("trailer audit expected TRL001 for missing mp4s: %s", trlOut.String())
	}
	// --no-fail allows exit 0 while still emitting the failing JSON report.
	trlNoFail := run(true, "trailer", "audit", "--workspace", "phasec-cli", "launch-trailer", "--skip-volume", "--no-fail")
	if !strings.Contains(trlNoFail, `"TRL001"`) {
		t.Fatalf("trailer audit --no-fail expected TRL001: %s", trlNoFail)
	}
	rawDir := t.TempDir()
	shotDir := filepath.Join(rawDir, "en", "shot_01")
	if err := os.MkdirAll(shotDir, 0o750); err != nil {
		t.Fatalf("mkdir shot dir: %v", err)
	}
	shotMeta := `{"shot_id":"shot_01","locale":"en","target_frames":60,"captured_png_count":60,"wav_sample_rate":48000,"wav_peak":0.42}`
	if err := os.WriteFile(filepath.Join(shotDir, "shot_meta.json"), []byte(shotMeta), 0o600); err != nil {
		t.Fatalf("write shot_meta.json: %v", err)
	}
	rawAudit := run(true, "trailer", "audit", "--raw-dir", rawDir)
	if !strings.Contains(rawAudit, `"passed": true`) || !strings.Contains(rawAudit, `"rawShotsChecked": 1`) {
		t.Fatalf("standalone trailer raw-dir audit failed: %s", rawAudit)
	}

	// 5. gforge mcp install-config across clients & transports.
	claudeStdio := run(false, "mcp", "install-config", "--client", "claude", "--transport", "stdio")
	if !strings.Contains(claudeStdio, `"command": "gforge"`) {
		t.Fatalf("unexpected claude stdio snippet: %s", claudeStdio)
	}
	codexHTTP := run(false, "mcp", "install-config", "--client", "codex", "--transport", "http")
	if !strings.Contains(codexHTTP, `[mcp_servers.gforge]`) || !strings.Contains(codexHTTP, `/mcp`) {
		t.Fatalf("unexpected codex http snippet: %s", codexHTTP)
	}
	agyJSON := run(true, "mcp", "install-config", "--client", "antigravity", "--transport", "stdio")
	if !strings.Contains(agyJSON, `mcp_config.json`) || !strings.Contains(agyJSON, `"gforge"`) {
		t.Fatalf("unexpected antigravity json output: %s", agyJSON)
	}
}
