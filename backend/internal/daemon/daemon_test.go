// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package daemon

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestStatePersistenceAndDefaultPaths(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	stateDir := filepath.Join(t.TempDir(), "state")
	t.Setenv("GFORGE_DATA_DIR", dataDir)
	t.Setenv("GFORGE_STATE_DIR", stateDir)

	paths := DefaultPaths()
	if paths.DataDir != dataDir || paths.StateDir != stateDir {
		t.Fatalf("unexpected paths: %+v", paths)
	}
	if paths.DBPath != filepath.Join(dataDir, "gforge.db") {
		t.Fatalf("DBPath = %q", paths.DBPath)
	}
	if paths.StateFile != filepath.Join(stateDir, "daemon.json") {
		t.Fatalf("StateFile = %q", paths.StateFile)
	}

	now := time.Now().UTC().Truncate(time.Second)
	want := State{
		PID:       os.Getpid(),
		Host:      DefaultHost,
		Port:      4173,
		URL:       "http://127.0.0.1:4173",
		Version:   "0.1.0",
		DataDir:   dataDir,
		StateDir:  stateDir,
		StartedAt: now,
	}
	if err := SaveState(paths.StateFile, want); err != nil {
		t.Fatalf("SaveState failed: %v", err)
	}
	got, err := LoadState(paths.StateFile)
	if err != nil {
		t.Fatalf("LoadState failed: %v", err)
	}
	if got.PID != want.PID || got.URL != want.URL || got.Version != want.Version || !got.StartedAt.Equal(want.StartedAt) {
		t.Fatalf("LoadState mismatch: got %+v, want %+v", got, want)
	}

	if err := RemoveState(paths.StateFile); err != nil {
		t.Fatalf("RemoveState failed: %v", err)
	}
	if err := RemoveState(paths.StateFile); err != nil {
		t.Fatalf("second RemoveState should be idempotent, got %v", err)
	}
}

func TestInspectStatusCleansStalePIDAndDetectsHealthyDaemon(t *testing.T) {
	paths := ResolvePaths(filepath.Join(t.TempDir(), "data"), filepath.Join(t.TempDir(), "state"))

	// 1. Stale dead PID is cleaned up.
	stale := State{
		PID:      99999999,
		Host:     DefaultHost,
		Port:     4173,
		URL:      "http://127.0.0.1:4173",
		Version:  "0.1.0",
		DataDir:  paths.DataDir,
		StateDir: paths.StateDir,
	}
	if err := SaveState(paths.StateFile, stale); err != nil {
		t.Fatalf("SaveState stale failed: %v", err)
	}

	st := InspectStatus(context.Background(), paths)
	if st.Running {
		t.Fatalf("expected stale PID to report Running=false: %+v", st)
	}
	if _, err := os.Stat(paths.StateFile); !os.IsNotExist(err) {
		t.Fatalf("expected stale daemon.json to be cleaned up, stat err=%v", err)
	}

	// 2. Live PID + healthy HTTP server reports Running=true with watched workspaces.
	startedAt := time.Now().UTC().Truncate(time.Second)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/health":
			_ = json.NewEncoder(w).Encode(HealthInfo{
				Status:    "ok",
				Version:   "0.2.0",
				StartedAt: startedAt,
			})
		case "/api/v1/daemon/status":
			_ = json.NewEncoder(w).Encode(Status{
				Running:           true,
				Version:           "0.2.0",
				WatchedWorkspaces: []string{"demo-game"},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	live := State{
		PID:       os.Getpid(),
		Host:      DefaultHost,
		Port:      4173,
		URL:       srv.URL,
		Version:   "0.2.0",
		DataDir:   paths.DataDir,
		StateDir:  paths.StateDir,
		StartedAt: startedAt,
	}
	if err := SaveState(paths.StateFile, live); err != nil {
		t.Fatalf("SaveState live failed: %v", err)
	}

	st = InspectStatus(context.Background(), paths)
	if !st.Running || st.PID != os.Getpid() || st.Version != "0.2.0" {
		t.Fatalf("expected live daemon status, got %+v", st)
	}
	if len(st.WatchedWorkspaces) != 1 || st.WatchedWorkspaces[0] != "demo-game" {
		t.Fatalf("unexpected WatchedWorkspaces: %v", st.WatchedWorkspaces)
	}
}

func TestRenderAndInstallSystemdUserService(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	paths := ResolvePaths("/tmp/gforge data", "/tmp/gforge-state")
	unit := RenderSystemdUserUnit("/usr/local/bin/gforge", paths, 4173)
	for _, want := range []string{
		"[Unit]",
		"[Service]",
		"[Install]",
		"Environment=GFORGE_MANAGED_SERVICE=systemd",
		"EnvironmentFile=-" + quoteSystemdArg(filepath.Join(xdg, "gforge", "daemon.env")),
		"RestartForceExitStatus=42",
		"ExecStart=/usr/local/bin/gforge daemon run --foreground --host 127.0.0.1 --port 4173",
		"--data-dir " + quoteSystemdArg(paths.DataDir),
		"--state-dir " + quoteSystemdArg(paths.StateDir),
		"WantedBy=default.target",
	} {
		if !strings.Contains(unit, want) {
			t.Fatalf("rendered unit missing %q:\n%s", want, unit)
		}
	}
}

func TestInstallUserServiceSeedsProxyEnvOnly(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("systemd user service installation is Linux-only")
	}
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:7890")
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")
	t.Setenv("GITHUB_TOKEN", "ghp_must_never_be_written")
	t.Setenv("GH_TOKEN", "gho_must_never_be_written")

	paths := ResolvePaths("/tmp/gforge data", "/tmp/gforge-state")
	unitPath, err := InstallUserService("/usr/local/bin/gforge", paths, 4173)
	if err != nil {
		t.Fatalf("InstallUserService failed: %v", err)
	}
	if _, err := os.Stat(unitPath); err != nil {
		t.Fatalf("expected installed unit at %s: %v", unitPath, err)
	}

	envPath := EnvPath()
	info, err := os.Stat(envPath)
	if err != nil {
		t.Fatalf("expected seeded daemon.env at %s: %v", envPath, err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("daemon.env perm = %o, want 0600", perm)
	}
	envRaw, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatalf("read daemon.env: %v", err)
	}
	envText := string(envRaw)
	if !strings.Contains(envText, `HTTPS_PROXY="http://127.0.0.1:7890"`) ||
		!strings.Contains(envText, `NO_PROXY="127.0.0.1,localhost"`) {
		t.Fatalf("expected proxy vars in daemon.env, got:\n%s", envText)
	}
	if strings.Contains(envText, "GITHUB_TOKEN") || strings.Contains(envText, "GH_TOKEN") {
		t.Fatalf("secrets leaked into daemon.env:\n%s", envText)
	}

	// Existing daemon.env must not be overwritten on re-install.
	custom := []byte("HTTPS_PROXY=\"http://custom:8080\"\n")
	if err := os.WriteFile(envPath, custom, 0o600); err != nil {
		t.Fatalf("overwrite custom daemon.env: %v", err)
	}
	if _, err := InstallUserService("/usr/local/bin/gforge", paths, 4173); err != nil {
		t.Fatalf("re-InstallUserService failed: %v", err)
	}
	afterRaw, _ := os.ReadFile(envPath)
	if string(afterRaw) != string(custom) {
		t.Fatalf("existing daemon.env was overwritten: got %q", string(afterRaw))
	}

	if _, err := UninstallUserService(); err != nil {
		t.Fatalf("UninstallUserService failed: %v", err)
	}
	if _, err := os.Stat(unitPath); !os.IsNotExist(err) {
		t.Fatalf("expected uninstalled unit to be removed, err=%v", err)
	}
}

func TestSeedProxyEnvFileNoProxyDoesNotCreateFile(t *testing.T) {
	envPath := filepath.Join(t.TempDir(), "gforge", "daemon.env")
	err := seedProxyEnvFile(envPath, []string{
		"GITHUB_TOKEN=ghp_secret",
		"GH_TOKEN=gho_secret",
		"HTTP_PROXY=   ",
		"PATH=/usr/bin",
	})
	if err != nil {
		t.Fatalf("seedProxyEnvFile failed: %v", err)
	}
	if _, err := os.Stat(envPath); !os.IsNotExist(err) {
		t.Fatalf("expected no daemon.env when no proxy vars are set, stat err=%v", err)
	}
}

func TestClientHealthNotifyAndRegisterWorkspace(t *testing.T) {
	var gotNotifyTopics []string
	var gotRegReq RegisterWorkspaceRequest
	var sawHeader bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(HeaderClient) == HeaderClientCLI {
			sawHeader = true
		}
		switch r.URL.Path {
		case "/api/v1/health":
			_ = json.NewEncoder(w).Encode(HealthInfo{Status: "ok", Version: "0.1.0"})
		case "/api/v1/daemon/notify":
			var body struct {
				Topics []string `json:"topics"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotNotifyTopics = body.Topics
			w.WriteHeader(http.StatusNoContent)
		case "/api/v1/workspaces":
			_ = json.NewDecoder(r.Body).Decode(&gotRegReq)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"slug":"sample"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewClient(WithTimeout(2 * time.Second))
	ctx := context.Background()

	if err := client.Health(ctx, srv.URL); err != nil {
		t.Fatalf("Health failed: %v", err)
	}
	if !sawHeader {
		t.Fatalf("expected %s: %s header", HeaderClient, HeaderClientCLI)
	}
	if err := client.NotifyTopics(ctx, srv.URL, []string{"palette", "workspace"}); err != nil {
		t.Fatalf("NotifyTopics failed: %v", err)
	}
	if len(gotNotifyTopics) != 2 || gotNotifyTopics[0] != "palette" {
		t.Fatalf("unexpected notify topics: %v", gotNotifyTopics)
	}
	if err := client.RegisterWorkspace(ctx, srv.URL, RegisterWorkspaceRequest{
		Path:          "/tmp/sample-ws",
		Slug:          "sample",
		Engine:        "godot4",
		InitIfMissing: true,
	}); err != nil {
		t.Fatalf("RegisterWorkspace failed: %v", err)
	}
	if gotRegReq.Path != "/tmp/sample-ws" || gotRegReq.Slug != "sample" || !gotRegReq.InitIfMissing {
		t.Fatalf("unexpected register workspace payload: %+v", gotRegReq)
	}
}
