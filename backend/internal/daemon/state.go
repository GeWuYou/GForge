// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package daemon manages the local GForge Studio background daemon process,
// persisted state, IPC client calls, and Linux systemd user service files.
package daemon

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Default network binding and service lifecycle constants for the local Studio daemon.
const (
	DefaultHost            = "127.0.0.1"
	DefaultPort            = 4173
	ServiceRestartExitCode = 42
	ManagedBySystemd       = "systemd"
	ManagedByStandalone    = "standalone"
)

// IsManagedBySystemdProcess reports whether the current process is running under systemd --user.
func IsManagedBySystemdProcess() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("GFORGE_MANAGED_SERVICE")), ManagedBySystemd) ||
		strings.TrimSpace(os.Getenv("INVOCATION_ID")) != ""
}

// Paths holds resolved filesystem locations for daemon data, state, database, and logs.
type Paths struct {
	DataDir   string `json:"dataDir"`
	StateDir  string `json:"stateDir"`
	DBPath    string `json:"dbPath"`
	StateFile string `json:"stateFile"`
	LockFile  string `json:"lockFile,omitempty"`
	LogFile   string `json:"logFile"`
}

// State is persisted atomically in daemon.json while the daemon is running.
// Non-secret security policy settings (mode & allowed origins) are recorded so
// CLI-triggered restarts preserve policy; bearer tokens are NEVER persisted to disk.
type State struct {
	PID            int       `json:"pid"`
	Host           string    `json:"host"`
	Port           int       `json:"port"`
	URL            string    `json:"url"`
	Version        string    `json:"version"`
	DataDir        string    `json:"dataDir"`
	StateDir       string    `json:"stateDir"`
	SecurityMode   string    `json:"securityMode,omitempty"`
	AllowedOrigins []string  `json:"allowedOrigins,omitempty"`
	StartedAt      time.Time `json:"startedAt"`
}

// Status summarizes the live daemon state returned by InspectStatus and /api/v1/daemon/status.
type Status struct {
	Running           bool       `json:"running"`
	PID               int        `json:"pid,omitempty"`
	URL               string     `json:"url,omitempty"`
	Version           string     `json:"version"`
	GitCommit         string     `json:"gitCommit,omitempty"`
	ManagedBy         string     `json:"managedBy,omitempty"`
	DataDir           string     `json:"dataDir,omitempty"`
	StateDir          string     `json:"stateDir,omitempty"`
	StartedAt         *time.Time `json:"startedAt,omitempty"`
	WatchedWorkspaces []string   `json:"watchedWorkspaces"`
}

// DefaultPaths resolves GForge data and state locations using environment overrides,
// XDG base directories, and ~/.local/{share,state}/gforge fallbacks.
func DefaultPaths() Paths {
	home, _ := os.UserHomeDir()
	dataDir := resolveDir(
		os.Getenv("GFORGE_DATA_DIR"),
		os.Getenv("XDG_DATA_HOME"),
		home,
		filepath.Join(".local", "share", "gforge"),
		filepath.Join(os.TempDir(), "gforge-data"),
	)
	stateDir := resolveDir(
		os.Getenv("GFORGE_STATE_DIR"),
		os.Getenv("XDG_STATE_HOME"),
		home,
		filepath.Join(".local", "state", "gforge"),
		filepath.Join(os.TempDir(), "gforge-state"),
	)
	return buildPaths(dataDir, stateDir)
}

// ResolvePaths overrides DefaultPaths with any non-empty explicit dataDir or stateDir.
func ResolvePaths(dataDir, stateDir string) Paths {
	base := DefaultPaths()
	if d := strings.TrimSpace(dataDir); d != "" {
		base.DataDir = filepath.Clean(d)
	}
	if s := strings.TrimSpace(stateDir); s != "" {
		base.StateDir = filepath.Clean(s)
	}
	return buildPaths(base.DataDir, base.StateDir)
}

func buildPaths(dataDir, stateDir string) Paths {
	cleanData := filepath.Clean(dataDir)
	cleanState := filepath.Clean(stateDir)
	return Paths{
		DataDir:   cleanData,
		StateDir:  cleanState,
		DBPath:    filepath.Join(cleanData, "gforge.db"),
		StateFile: filepath.Join(cleanState, "daemon.json"),
		LockFile:  filepath.Join(cleanState, "daemon.lock"),
		LogFile:   filepath.Join(cleanState, "daemon.log"),
	}
}

func resolveDir(override, xdgBase, home, homeRel, tempFallback string) string {
	if v := strings.TrimSpace(override); v != "" {
		return filepath.Clean(v)
	}
	if v := strings.TrimSpace(xdgBase); v != "" {
		return filepath.Join(filepath.Clean(v), "gforge")
	}
	if strings.TrimSpace(home) != "" {
		return filepath.Join(home, homeRel)
	}
	return filepath.Clean(tempFallback)
}

// LoadState reads and decodes daemon.json from path.
func LoadState(path string) (State, error) {
	raw, err := os.ReadFile(path) //nolint:gosec // G304: reads daemon state file at configured state path
	if err != nil {
		return State{}, err
	}
	var st State
	if err := json.Unmarshal(raw, &st); err != nil {
		return State{}, fmt.Errorf("decode daemon state %s: %w", path, err)
	}
	return st, nil
}

// SaveState atomically writes st as indented JSON to path.
func SaveState(path string, st State) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create daemon state dir %s: %w", dir, err)
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("encode daemon state: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".daemon-state-*")
	if err != nil {
		return fmt.Errorf("create temp daemon state: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write temp daemon state: %w", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("chmod temp daemon state: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync temp daemon state: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp daemon state: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("rename daemon state into place: %w", err)
	}
	return nil
}

// RemoveState deletes daemon.json if it exists, ignoring os.ErrNotExist.
func RemoveState(path string) error {
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// RemoveStateIfPID deletes daemon.json only when it currently records expectedPID,
// preventing an exiting daemon from clobbering a newly started replacement's state file.
func RemoveStateIfPID(path string, expectedPID int) error {
	if expectedPID <= 0 {
		return RemoveState(path)
	}
	st, err := LoadState(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return nil
	}
	if st.PID != expectedPID {
		return nil
	}
	return RemoveState(path)
}
