// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package daemon

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var allowedProxyEnvKeys = map[string]struct{}{
	"HTTP_PROXY":  {},
	"HTTPS_PROXY": {},
	"ALL_PROXY":   {},
	"NO_PROXY":    {},
	"http_proxy":  {},
	"https_proxy": {},
	"all_proxy":   {},
	"no_proxy":    {},
}

// EnvPath returns the optional systemd EnvironmentFile path
// (~/.config/gforge/daemon.env, honoring XDG_CONFIG_HOME).
func EnvPath() string {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(filepath.Clean(xdg), "gforge", "daemon.env")
	}
	if cfgDir, err := os.UserConfigDir(); err == nil && strings.TrimSpace(cfgDir) != "" {
		return filepath.Join(cfgDir, "gforge", "daemon.env")
	}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		return filepath.Join(home, ".config", "gforge", "daemon.env")
	}
	return ""
}

// RenderSystemdUserUnit renders a systemd --user unit file for running GForge Studio
// in the background on Linux workstations.
func RenderSystemdUserUnit(exePath string, paths Paths, port int) string {
	paths = ensurePaths(paths)
	if port <= 0 {
		port = DefaultPort
	}
	exe := strings.TrimSpace(exePath)
	if exe == "" {
		exe = "gforge"
	}
	envFileLine := ""
	if envPath := EnvPath(); envPath != "" {
		envFileLine = fmt.Sprintf("EnvironmentFile=-%s\n", quoteSystemdArg(envPath))
	}
	return fmt.Sprintf(`[Unit]
Description=GForge Local Studio Daemon
After=network.target

[Service]
Type=simple
Environment=GFORGE_MANAGED_SERVICE=systemd
%sExecStart=%s daemon run --foreground --host %s --port %d --data-dir %s --state-dir %s
Restart=on-failure
RestartForceExitStatus=%d
RestartSec=2

[Install]
WantedBy=default.target
`, envFileLine, quoteSystemdArg(exe), DefaultHost, port, quoteSystemdArg(paths.DataDir), quoteSystemdArg(paths.StateDir), ServiceRestartExitCode)
}

// seedProxyEnvFile writes only non-empty proxy environment variables to envPath (0600)
// if the file does not already exist. Credentials such as GITHUB_TOKEN are never persisted.
func seedProxyEnvFile(envPath string, environ []string) error {
	envPath = strings.TrimSpace(envPath)
	if envPath == "" {
		return nil
	}
	if _, err := os.Stat(envPath); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat daemon env file %s: %w", envPath, err)
	}

	var lines []string
	for _, entry := range environ {
		k, v, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if _, allowed := allowedProxyEnvKeys[k]; !allowed {
			continue
		}
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s=%s", k, quoteSystemdEnvValue(trimmed)))
	}
	if len(lines) == 0 {
		return nil
	}

	cleanEnvPath := filepath.Clean(envPath)
	if err := os.MkdirAll(filepath.Dir(cleanEnvPath), 0o750); err != nil {
		return fmt.Errorf("create daemon env dir: %w", err)
	}
	f, err := os.OpenFile(cleanEnvPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // G304: cleanEnvPath is resolved from user config directory
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil
		}
		return fmt.Errorf("create daemon env file %s: %w", cleanEnvPath, err)
	}
	content := strings.Join(lines, "\n") + "\n"
	_, writeErr := f.WriteString(content)
	closeErr := f.Close()
	if writeErr != nil {
		return fmt.Errorf("write daemon env file %s: %w", envPath, writeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close daemon env file %s: %w", envPath, closeErr)
	}
	return nil
}

func quoteSystemdEnvValue(v string) string {
	cleaned := strings.NewReplacer("\r", "", "\n", "").Replace(v)
	escaped := strings.ReplaceAll(cleaned, "\\", "\\\\")
	escaped = strings.ReplaceAll(escaped, "\"", "\\\"")
	return `"` + escaped + `"`
}

func quoteSystemdArg(s string) string {
	if !strings.ContainsAny(s, " \t\"'\\") {
		return s
	}
	escaped := strings.ReplaceAll(s, "\\", "\\\\")
	escaped = strings.ReplaceAll(escaped, "\"", "\\\"")
	return `"` + escaped + `"`
}
