// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package daemon

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	defaultStartupTimeout = 5 * time.Second
	defaultStopTimeout    = 5 * time.Second
	lifecyclePollInterval = 100 * time.Millisecond
)

// SecurityOptions carries daemon HTTP security configuration across process starts and restart handoffs.
// BearerToken is always forwarded via GFORGE_BEARER_TOKEN in process env, never in argv.
type SecurityOptions struct {
	Mode           string
	BearerToken    string
	AllowedOrigins []string
}

// StartOptions configures starting a detached GForge Studio daemon process.
type StartOptions struct {
	ExecutablePath string
	Host           string
	Port           int
	Paths          Paths
	Security       SecurityOptions
	StartupTimeout time.Duration
	Client         *Client
}

// Start ensures a local GForge Studio daemon is running and healthy.
// If a healthy daemon is already running for opts.Paths, its State is returned without spawning a duplicate.
func Start(ctx context.Context, opts StartOptions) (State, error) {
	opts = normalizeStartOptions(opts)
	client := opts.Client

	unlock, lockErr := AcquireLock(daemonStartLockPath(opts.Paths), false)
	if lockErr == nil {
		defer unlock()
	}

	if existing, ok := probeHealthyState(ctx, client, opts.Paths.StateFile); ok {
		return existing, nil
	}
	_ = RemoveState(opts.Paths.StateFile)

	if err := os.MkdirAll(opts.Paths.DataDir, 0o750); err != nil {
		return State{}, fmt.Errorf("create daemon data dir: %w", err)
	}
	if err := os.MkdirAll(opts.Paths.StateDir, 0o750); err != nil {
		return State{}, fmt.Errorf("create daemon state dir: %w", err)
	}

	exePath := strings.TrimSpace(opts.ExecutablePath)
	if exePath == "" {
		resolved, err := os.Executable()
		if err != nil {
			return State{}, fmt.Errorf("resolve executable path: %w", err)
		}
		exePath = resolved
	}

	logFile, err := os.OpenFile(opts.Paths.LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600) //nolint:gosec // G304: opens configured daemon log file
	if err != nil {
		return State{}, fmt.Errorf("open daemon log file %s: %w", opts.Paths.LogFile, err)
	}

	args := []string{
		"daemon", "run",
		"--foreground",
		"--host", opts.Host,
		"--port", strconv.Itoa(opts.Port),
		"--data-dir", opts.Paths.DataDir,
		"--state-dir", opts.Paths.StateDir,
	}
	args = appendSecurityArgs(args, opts.Security)
	cmd := exec.Command(exePath, args...) //nolint:noctx // detached daemon intentionally outlives start ctx
	cmd.Env = BuildRestartHandoffEnv(os.Environ(), opts.Security)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	ConfigureDetached(cmd)

	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return State{}, fmt.Errorf("spawn detached daemon: %w", err)
	}
	childPID := cmd.Process.Pid
	_ = logFile.Close()
	_ = cmd.Process.Release()

	baseURL := formatBaseURL(opts.Host, opts.Port)
	return waitForDaemonReady(ctx, client, opts, childPID, baseURL)
}

// BuildRestartHandoffArgs builds the CLI argv for a replacement daemon handoff,
// preserving --security-mode and --allowed-origins while never exposing bearer tokens on argv.
func BuildRestartHandoffArgs(host string, port int, paths Paths, waitPID int, sec SecurityOptions) []string {
	paths = ensurePaths(paths)
	if strings.TrimSpace(host) == "" {
		host = DefaultHost
	}
	if port <= 0 {
		port = DefaultPort
	}
	args := []string{
		"daemon", "run",
		"--foreground",
		"--wait-pid", strconv.Itoa(waitPID),
		"--host", host,
		"--port", strconv.Itoa(port),
		"--data-dir", paths.DataDir,
		"--state-dir", paths.StateDir,
	}
	return appendSecurityArgs(args, sec)
}

func appendSecurityArgs(args []string, sec SecurityOptions) []string {
	if mode := strings.ToLower(strings.TrimSpace(sec.Mode)); mode != "" {
		args = append(args, "--security-mode", mode)
	}
	var cleanedOrigins []string
	for _, origin := range sec.AllowedOrigins {
		if trimmed := strings.TrimSpace(origin); trimmed != "" {
			cleanedOrigins = append(cleanedOrigins, trimmed)
		}
	}
	if len(cleanedOrigins) > 0 {
		args = append(args, "--allowed-origins", strings.Join(cleanedOrigins, ","))
	}
	return args
}

// BuildRestartHandoffEnv builds the child environment for a replacement daemon handoff,
// forwarding GFORGE_BEARER_TOKEN strictly via environment variable (never argv).
func BuildRestartHandoffEnv(baseEnv []string, sec SecurityOptions) []string {
	token := strings.TrimSpace(sec.BearerToken)
	if token == "" {
		return append([]string(nil), baseEnv...)
	}
	out := make([]string, 0, len(baseEnv)+1)
	replaced := false
	for _, kv := range baseEnv {
		if key, _, ok := strings.Cut(kv, "="); ok && key == "GFORGE_BEARER_TOKEN" {
			out = append(out, "GFORGE_BEARER_TOKEN="+token)
			replaced = true
			continue
		}
		out = append(out, kv)
	}
	if !replaced {
		out = append(out, "GFORGE_BEARER_TOKEN="+token)
	}
	return out
}

// SpawnRestartHandoff launches a detached replacement daemon that waits for waitPID to exit
// before binding host:port, preserving security mode, allowed origins, and bearer token via env.
func SpawnRestartHandoff(exePath, host string, port int, paths Paths, waitPID int, sec SecurityOptions) error {
	paths = ensurePaths(paths)
	if strings.TrimSpace(host) == "" {
		host = DefaultHost
	}
	if port <= 0 {
		port = DefaultPort
	}
	exe := strings.TrimSpace(exePath)
	if exe == "" {
		resolved, err := os.Executable()
		if err != nil {
			return fmt.Errorf("resolve executable path: %w", err)
		}
		if canonical, evalErr := filepath.EvalSymlinks(resolved); evalErr == nil {
			resolved = canonical
		}
		exe = strings.TrimSuffix(resolved, " (deleted)")
	}
	if err := os.MkdirAll(paths.StateDir, 0o750); err != nil {
		return err
	}
	logFile, err := os.OpenFile(paths.LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600) //nolint:gosec // G304: opens configured daemon log file
	if err != nil {
		return fmt.Errorf("open daemon log file %s: %w", paths.LogFile, err)
	}
	args := BuildRestartHandoffArgs(host, port, paths, waitPID, sec)
	cmd := exec.Command(exe, args...) //nolint:noctx // detached replacement daemon outlives current process
	cmd.Env = BuildRestartHandoffEnv(os.Environ(), sec)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	ConfigureDetached(cmd)
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return fmt.Errorf("spawn restart handoff daemon: %w", err)
	}
	_ = logFile.Close()
	_ = cmd.Process.Release()
	return nil
}

func waitForDaemonReady(ctx context.Context, client *Client, opts StartOptions, childPID int, baseURL string) (State, error) {
	deadline := time.Now().Add(opts.StartupTimeout)
	ticker := time.NewTicker(lifecyclePollInterval)
	defer ticker.Stop()

	for {
		if st, ok := checkReadyOnce(ctx, client, opts, childPID, baseURL); ok {
			return st, nil
		}
		if time.Now().After(deadline) {
			return State{}, fmt.Errorf("daemon (pid %d) did not become healthy at %s within %s (check %s)", childPID, baseURL, opts.StartupTimeout, opts.Paths.LogFile)
		}
		select {
		case <-ctx.Done():
			return State{}, ctx.Err()
		case <-ticker.C:
		}
	}
}

func checkReadyOnce(ctx context.Context, client *Client, opts StartOptions, childPID int, baseURL string) (State, bool) {
	if persisted, err := LoadState(opts.Paths.StateFile); err == nil && persisted.PID > 0 && persisted.URL != "" {
		if _, hErr := client.HealthDetails(ctx, persisted.URL); hErr == nil {
			return persisted, true
		}
	}
	if opts.Port == 0 {
		return State{}, false
	}
	health, err := client.HealthDetails(ctx, baseURL)
	if err != nil {
		return State{}, false
	}
	startedAt := health.StartedAt
	if startedAt.IsZero() {
		startedAt = time.Now().UTC()
	}
	return State{
		PID:       childPID,
		Host:      opts.Host,
		Port:      opts.Port,
		URL:       baseURL,
		Version:   health.Version,
		DataDir:   opts.Paths.DataDir,
		StateDir:  opts.Paths.StateDir,
		StartedAt: startedAt,
	}, true
}

// Stop gracefully terminates the daemon recorded in paths.StateFile, verifying GForge identity
// via /api/v1/health before signaling, preferring graceful POST /api/v1/daemon/shutdown (Windows-safe),
// waiting up to 5s for exit, and cleaning up daemon.json only if its PID matches.
func Stop(ctx context.Context, paths Paths) (bool, error) {
	paths = ensurePaths(paths)
	st, err := LoadState(paths.StateFile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		_ = RemoveState(paths.StateFile)
		return false, nil
	}
	if !IsProcessAlive(st.PID) {
		_ = RemoveStateIfPID(paths.StateFile, st.PID)
		return false, nil
	}

	client := NewClient()
	health, healthErr := client.HealthDetails(ctx, st.URL)
	if healthErr != nil || !strings.EqualFold(strings.TrimSpace(health.Status), "ok") {
		return false, fmt.Errorf("refusing to signal pid %d: %s failed GForge health identity check (%w)", st.PID, st.URL, healthErr)
	}

	gracefulSent := client.Shutdown(ctx, st.URL) == nil
	if gracefulSent {
		if waitForPIDExit(ctx, st.PID, 2*time.Second) {
			_ = RemoveStateIfPID(paths.StateFile, st.PID)
			return true, nil
		}
	}

	if err := TerminateProcess(st.PID); err != nil {
		if !IsProcessAlive(st.PID) {
			_ = RemoveStateIfPID(paths.StateFile, st.PID)
			return true, nil
		}
		return false, fmt.Errorf("terminate daemon pid %d: %w", st.PID, err)
	}

	if !waitForPIDExit(ctx, st.PID, defaultStopTimeout) {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		return false, fmt.Errorf("daemon pid %d did not exit within %s", st.PID, defaultStopTimeout)
	}
	if err := RemoveStateIfPID(paths.StateFile, st.PID); err != nil {
		return true, err
	}
	return true, nil
}

func waitForPIDExit(ctx context.Context, pid int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(lifecyclePollInterval)
	defer ticker.Stop()

	for IsProcessAlive(pid) {
		if time.Now().After(deadline) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
	}
	return true
}

func daemonStartLockPath(paths Paths) string {
	if strings.TrimSpace(paths.LockFile) != "" {
		return paths.LockFile + ".start"
	}
	return filepath.Join(paths.StateDir, "daemon.start.lock")
}

// InspectStatus reads daemon.json, verifies process liveness and /api/v1/health,
// and cleans stale state files when the recorded PID is dead.
func InspectStatus(ctx context.Context, paths Paths) Status {
	return inspectStatusWithClient(ctx, paths, NewClient())
}

func inspectStatusWithClient(ctx context.Context, paths Paths, client *Client) Status {
	paths = ensurePaths(paths)
	if client == nil {
		client = NewClient()
	}
	offline := Status{
		Running:           false,
		DataDir:           paths.DataDir,
		StateDir:          paths.StateDir,
		WatchedWorkspaces: []string{},
	}

	st, err := LoadState(paths.StateFile)
	if err != nil {
		return offline
	}
	if !IsProcessAlive(st.PID) {
		_ = RemoveState(paths.StateFile)
		return offline
	}

	health, err := client.HealthDetails(ctx, st.URL)
	if err != nil {
		if !IsProcessAlive(st.PID) {
			_ = RemoveState(paths.StateFile)
		}
		return offline
	}

	started := st.StartedAt
	if started.IsZero() && !health.StartedAt.IsZero() {
		started = health.StartedAt
	}
	var startedPtr *time.Time
	if !started.IsZero() {
		startedPtr = &started
	}

	version := st.Version
	if health.Version != "" {
		version = health.Version
	}

	watched := []string{}
	managedBy := ManagedByStandalone
	if liveStatus, err := client.DaemonStatus(ctx, st.URL); err == nil {
		if liveStatus.WatchedWorkspaces != nil {
			watched = liveStatus.WatchedWorkspaces
		}
		if liveStatus.ManagedBy != "" {
			managedBy = liveStatus.ManagedBy
		}
	}
	if managedBy == ManagedByStandalone && paths == DefaultPaths() && IsUserServiceActive(ctx) {
		managedBy = ManagedBySystemd
	}

	return Status{
		Running:           true,
		PID:               st.PID,
		URL:               st.URL,
		Version:           version,
		GitCommit:         health.GitCommit,
		ManagedBy:         managedBy,
		DataDir:           st.DataDir,
		StateDir:          st.StateDir,
		StartedAt:         startedPtr,
		WatchedWorkspaces: watched,
	}
}

func probeHealthyState(ctx context.Context, client *Client, stateFile string) (State, bool) {
	st, err := LoadState(stateFile)
	if err != nil || !IsProcessAlive(st.PID) {
		return State{}, false
	}
	if err := client.Health(ctx, st.URL); err != nil {
		return State{}, false
	}
	return st, true
}

func normalizeStartOptions(opts StartOptions) StartOptions {
	opts.Paths = ensurePaths(opts.Paths)
	if strings.TrimSpace(opts.Host) == "" {
		opts.Host = DefaultHost
	}
	if opts.Port <= 0 {
		opts.Port = DefaultPort
	}
	if opts.StartupTimeout <= 0 {
		opts.StartupTimeout = defaultStartupTimeout
	}
	if opts.Client == nil {
		opts.Client = NewClient()
	}
	return opts
}

func ensurePaths(paths Paths) Paths {
	if strings.TrimSpace(paths.StateFile) != "" {
		return paths
	}
	return ResolvePaths(paths.DataDir, paths.StateDir)
}

func formatBaseURL(host string, port int) string {
	return "http://" + net.JoinHostPort(host, strconv.Itoa(port))
}
