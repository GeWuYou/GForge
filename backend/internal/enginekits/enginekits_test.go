// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package enginekits

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestListAndExportAllEngineKits(t *testing.T) {
	kits := ListKits()
	if len(kits) != 3 {
		t.Fatalf("expected 3 kits (godot, unity, unreal), got %d", len(kits))
	}

	expectedPaths := map[string][]string{
		EngineGodot:  {"addons/gforge_bridge/gforge_bridge.gd", "addons/gforge_bridge/plugin.cfg"},
		EngineUnity:  {"Editor/GForgeAssetPostprocessor.cs"},
		EngineUnreal: {"Content/Python/gforge_import.py"},
	}

	for _, engine := range []string{EngineGodot, EngineUnity, EngineUnreal} {
		outDir := filepath.Join(t.TempDir(), engine)
		res, err := ExportKit(engine, outDir)
		if err != nil {
			t.Fatalf("ExportKit(%s): %v", engine, err)
		}
		if res.Engine != engine || len(res.Files) != len(expectedPaths[engine]) {
			t.Fatalf("unexpected export result for %s: %+v", engine, res)
		}
		for i, wantRel := range expectedPaths[engine] {
			if res.Files[i].RelPath != wantRel || len(res.Files[i].SHA256) != 64 || res.Files[i].Size == 0 {
				t.Fatalf("unexpected exported file entry %+v, want %q", res.Files[i], wantRel)
			}
			full := filepath.Join(outDir, filepath.FromSlash(wantRel))
			raw, err := os.ReadFile(full)
			if err != nil || len(raw) == 0 {
				t.Fatalf("exported kit file missing at %s: %v", full, err)
			}
		}
	}

	// Verify specific key markers in embedded scripts.
	godotOut := t.TempDir()
	_, _ = ExportKit(EngineGodot, godotOut)
	gd, _ := os.ReadFile(filepath.Join(godotOut, "addons", "gforge_bridge", "gforge_bridge.gd"))
	if !strings.Contains(string(gd), "EditorInterface.get_resource_filesystem().scan()") &&
		!strings.Contains(string(gd), "fs.scan()") {
		t.Fatalf("expected Godot bridge to trigger filesystem scan")
	}

	if _, err := ExportKit("unknown-engine", t.TempDir()); err == nil {
		t.Fatal("expected unsupported engine error")
	}
}

func TestValidateBridgeURLStrictLoopbackOnly(t *testing.T) {
	valid := []string{
		"http://127.0.0.1:18742/reload",
		"http://localhost:18743/reload",
		"https://[::1]:18742/reload",
	}
	for _, raw := range valid {
		if u, err := ValidateBridgeURL(raw); err != nil || u == nil {
			t.Fatalf("expected valid loopback URL %q, got err=%v", raw, err)
		}
	}

	rejected := []string{
		"",
		"ftp://127.0.0.1:18742/reload",
		"http://192.168.1.10:18742/reload",
		"http://169.254.169.254/latest/meta-data",
		"http://example.com/reload",
		"http://0.0.0.0:18742/reload",
		"http://127.0.0.2:18742/reload",
		"http://user:pass@127.0.0.1:18742/reload",
		"http://127.0.0.1:99999/reload",
	}
	for _, raw := range rejected {
		if _, err := ValidateBridgeURL(raw); err == nil {
			t.Fatalf("expected non-loopback or invalid URL %q to be rejected", raw)
		}
	}
}

func TestNotifyHotReloadSendsJSONToLoopbackServer(t *testing.T) {
	var received HotReloadEvent
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/reload" {
			http.Error(w, "wrong route", http.StatusNotFound)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"reloading"}`))
	}))
	defer srv.Close()

	ev := HotReloadEvent{
		WorkspaceSlug: "starter-game",
		Artifacts:     []string{"sprites/hero/hero.png", "sprites/hero/hero_frames.tres"},
	}
	if err := NotifyHotReload(context.Background(), srv.URL+"/reload", ev, srv.Client()); err != nil {
		t.Fatalf("NotifyHotReload: %v", err)
	}
	if received.WorkspaceSlug != "starter-game" || received.Event != "export.completed" || received.Timestamp == "" || len(received.Artifacts) != 2 {
		t.Fatalf("unexpected received hot-reload event: %+v", received)
	}

	// Non-2xx returns error.
	if err := NotifyHotReload(context.Background(), srv.URL+"/missing", ev, srv.Client()); err == nil {
		t.Fatal("expected HTTP 404 error from NotifyHotReload")
	}

	// SSRF host rejected before dialing.
	if err := NotifyHotReload(context.Background(), "http://169.254.169.254/reload", ev, nil); err == nil {
		t.Fatal("expected SSRF host rejection")
	}
}
