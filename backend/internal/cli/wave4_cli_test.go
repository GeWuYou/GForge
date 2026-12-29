// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/router"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func writeWave4TestPNG(t *testing.T, absPath string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(absPath), 0o750); err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 20, 20))
	for y := range 20 {
		for x := range 20 {
			c := color.NRGBA{R: 0, G: 255, B: 0, A: 255}
			if x >= 4 && x < 16 && y >= 4 && y < 16 {
				if x < 10 {
					c = color.NRGBA{R: 230, G: 80, B: 50, A: 255}
				} else {
					c = color.NRGBA{R: 50, G: 130, B: 230, A: 255}
				}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(absPath, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestWave4CLICommandsLocalAndRemote(t *testing.T) {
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
		Build:  app.BuildInfo{Version: "0.15.0-test"},
		Paths:  daemon.ResolvePaths(tmp, tmp),
		Store:  st,
		Broker: broker,
	})
	defer application.Close()

	wsDir := t.TempDir()
	ws, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path: wsDir, Slug: "w4-cli", Name: "Wave4 CLI WS", InitIfMissing: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "")

	writeWave4TestPNG(t, filepath.Join(wsDir, "assets", "raw", "character.png"))
	l10nCSV := filepath.Join(wsDir, "l10n.csv")
	if err := os.WriteFile(l10nCSV, []byte("key,en,de-DE\nhi,Hello,Hallo\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	run := func(remote *RemoteClient, args ...string) string {
		t.Helper()
		var out, errBuf bytes.Buffer
		rt := &Runtime{
			App:    application,
			Build:  application.Build(),
			Paths:  application.Paths(),
			Remote: remote,
			Stdout: &out,
			Stderr: &errBuf,
		}
		if err := DispatchCommand(ctx, rt, args); err != nil {
			t.Fatalf("command %v failed: %v (stderr=%s)", args, err, errBuf.String())
		}
		return out.String()
	}

	// Setup sample typography & palette locally.
	run(nil, "typography", "sample", "--workspace", ws.Slug, "--id", "hud-font", "--json")
	run(nil, "palette", "sample", "--workspace", ws.Slug, "--id", "world-pal", "--json")

	// 1. Local typography import-l10n & subset.
	out := run(nil, "typography", "import-l10n", "hud-font", "--workspace", ws.Slug, "--file", l10nCSV, "--json")
	if !strings.Contains(out, `"importedLocales": 2`) {
		t.Fatalf("expected 2 imported locales, got %s", out)
	}
	out = run(nil, "typography", "subset", "hud-font", "--workspace", ws.Slug, "--apply", "--atlas-mode", "msdf", "--multi-page", "--max-atlas-size", "512", "--json")
	if !strings.Contains(out, `"atlasMode": "msdf"`) {
		t.Fatalf("expected msdf atlasMode in subset output, got %s", out)
	}

	// 2. Local palette swap-lut.
	out = run(nil, "palette", "swap-lut", "world-pal", "--workspace", ws.Slug, "--input", "assets/raw/character.png", "--asset-id", "hero", "--json")
	if !strings.Contains(out, `"indexedPreviewUrl"`) || !strings.Contains(out, `"lutPreviewUrl"`) {
		t.Fatalf("expected swap-lut preview URLs, got %s", out)
	}

	// 3. Local build + cache status/push/prune/pull.
	run(nil, "build", "--workspace", ws.Slug, "--json")
	out = run(nil, "cache", "status", "--workspace", ws.Slug, "--json")
	if !strings.Contains(out, `"entryCount"`) {
		t.Fatalf("unexpected cache status output: %s", out)
	}
	out = run(nil, "cache", "push", "--workspace", ws.Slug, "--remote", "repo://.gforge/cas-remote", "--json")
	if !strings.Contains(out, `"direction": "push"`) {
		t.Fatalf("unexpected cache push output: %s", out)
	}
	out = run(nil, "cache", "prune", "--workspace", ws.Slug, "--max-bytes", "1", "--execute", "--json")
	if !strings.Contains(out, `"dryRun": false`) {
		t.Fatalf("unexpected cache prune output: %s", out)
	}
	out = run(nil, "cache", "pull", "--workspace", ws.Slug, "--remote", "repo://.gforge/cas-remote", "--json")
	if !strings.Contains(out, `"direction": "pull"`) {
		t.Fatalf("unexpected cache pull output: %s", out)
	}

	// 4. Local recipe sample/list/get/execute/save/delete.
	out = run(nil, "recipe", "sample", "--workspace", ws.Slug, "--id", "clean-hero", "--json")
	if !strings.Contains(out, `"topologicalOrder"`) {
		t.Fatalf("unexpected recipe sample output: %s", out)
	}
	out = run(nil, "recipe", "list", "--workspace", ws.Slug, "--json")
	if !strings.Contains(out, `"clean-hero"`) {
		t.Fatalf("unexpected recipe list output: %s", out)
	}
	out = run(nil, "recipe", "execute", "clean-hero", "--workspace", ws.Slug, "--json")
	if !strings.Contains(out, `"previewUrl"`) {
		t.Fatalf("expected recipe previewUrl, got %s", out)
	}

	// 5. Remote HTTP mode exercising every new OpenAPI endpoint & strict handler + If-Match 412.
	srv := httptest.NewServer(router.New(router.Options{App: application, Broker: broker}))
	defer srv.Close()
	remote := NewRemoteClient(srv.URL, "")

	out = run(remote, "typography", "import-l10n", "hud-font", "--workspace", ws.Slug, "--file", l10nCSV, "--json")
	if !strings.Contains(out, `"importedLocales": 2`) {
		t.Fatalf("remote import-l10n failed: %s", out)
	}
	out = run(remote, "typography", "subset", "hud-font", "--workspace", ws.Slug, "--json")
	if !strings.Contains(out, `"subsetGlyphCount"`) {
		t.Fatalf("remote subset failed: %s", out)
	}
	out = run(remote, "palette", "swap-lut", "world-pal", "--workspace", ws.Slug, "--input", "assets/raw/character.png", "--asset-id", "hero2", "--json")
	if !strings.Contains(out, `"lutFile"`) {
		t.Fatalf("remote swap-lut failed: %s", out)
	}
	out = run(remote, "cache", "status", "--workspace", ws.Slug, "--json")
	if !strings.Contains(out, `"stats"`) {
		t.Fatalf("remote cache status failed: %s", out)
	}
	out = run(remote, "cache", "push", "--workspace", ws.Slug, "--remote", "repo://.gforge/cas-remote", "--json")
	if !strings.Contains(out, `"direction": "push"`) {
		t.Fatalf("remote cache push failed: %s", out)
	}
	out = run(remote, "cache", "pull", "--workspace", ws.Slug, "--remote", "repo://.gforge/cas-remote", "--json")
	if !strings.Contains(out, `"direction": "pull"`) {
		t.Fatalf("remote cache pull failed: %s", out)
	}
	out = run(remote, "cache", "prune", "--workspace", ws.Slug, "--dry-run", "--json")
	if !strings.Contains(out, `"dryRun": true`) {
		t.Fatalf("remote cache prune failed: %s", out)
	}

	out = run(remote, "recipe", "sample", "--workspace", ws.Slug, "--id", "remote-rc", "--json")
	var sampleDetail app.RecipeDetail
	if err := json.Unmarshal([]byte(out), &sampleDetail); err != nil {
		t.Fatalf("unmarshal remote recipe sample: %v", err)
	}
	out = run(remote, "recipe", "list", "--workspace", ws.Slug, "--json")
	if !strings.Contains(out, `"remote-rc"`) {
		t.Fatalf("remote recipe list failed: %s", out)
	}
	out = run(remote, "recipe", "get", "remote-rc", "--workspace", ws.Slug, "--json")
	if !strings.Contains(out, `"remote-rc"`) {
		t.Fatalf("remote recipe get failed: %s", out)
	}
	rcFile := filepath.Join(t.TempDir(), "remote-rc.recipe.json")
	rawSpec, _ := json.Marshal(sampleDetail.Spec)
	if err := os.WriteFile(rcFile, rawSpec, 0o600); err != nil {
		t.Fatal(err)
	}
	run(remote, "recipe", "save", rcFile, "--workspace", ws.Slug, "--json")
	out = run(remote, "recipe", "execute", "remote-rc", "--workspace", ws.Slug, "--dry-run", "--json")
	if !strings.Contains(out, `"dryRun": true`) {
		t.Fatalf("remote recipe execute failed: %s", out)
	}

	// Verify If-Match mismatch returns 412 Precondition Failed on PUT /recipes/{id}.
	putReq, err := http.NewRequestWithContext(ctx, http.MethodPut, srv.URL+"/api/v1/workspaces/"+ws.Slug+"/recipes/remote-rc", bytes.NewReader(rawSpec))
	if err != nil {
		t.Fatal(err)
	}
	putReq.Header.Set("Content-Type", "application/json")
	putReq.Header.Set("If-Match", `"stale-etag"`)
	resp, err := http.DefaultClient.Do(putReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusPreconditionFailed {
		t.Fatalf("expected 412 Precondition Failed on stale If-Match, got %d", resp.StatusCode)
	}

	out = run(remote, "recipe", "delete", "remote-rc", "--workspace", ws.Slug, "--json")
	if !strings.Contains(out, `"deleted": true`) {
		t.Fatalf("remote recipe delete failed: %s", out)
	}
}
