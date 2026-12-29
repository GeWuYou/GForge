// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

//go:build linux

package daemon

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const userServiceName = "gforge.service"

// UserServiceUnitPath returns ~/.config/systemd/user/gforge.service (honoring XDG_CONFIG_HOME).
func UserServiceUnitPath() (string, error) {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(filepath.Clean(xdg), "systemd", "user", userServiceName), nil
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", errors.New("cannot determine user home directory for systemd unit")
	}
	return filepath.Join(home, ".config", "systemd", "user", userServiceName), nil
}

// InstallUserService writes the rendered systemd --user unit file to ~/.config/systemd/user/gforge.service.
func InstallUserService(exePath string, paths Paths, port int) (string, error) {
	unitPath, err := UserServiceUnitPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(unitPath), 0o750); err != nil {
		return "", fmt.Errorf("create systemd user dir: %w", err)
	}
	if err := seedProxyEnvFile(EnvPath(), os.Environ()); err != nil {
		return "", err
	}
	content := RenderSystemdUserUnit(exePath, paths, port)
	if err := os.WriteFile(unitPath, []byte(content), 0o600); err != nil {
		return "", fmt.Errorf("write systemd user unit %s: %w", unitPath, err)
	}
	return unitPath, nil
}

// UninstallUserService removes ~/.config/systemd/user/gforge.service if present.
func UninstallUserService() (string, error) {
	unitPath, err := UserServiceUnitPath()
	if err != nil {
		return "", err
	}
	if err := os.Remove(unitPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return unitPath, fmt.Errorf("remove systemd user unit %s: %w", unitPath, err)
	}
	return unitPath, nil
}

// IsUserServiceInstalled reports whether ~/.config/systemd/user/gforge.service exists.
func IsUserServiceInstalled() bool {
	unitPath, err := UserServiceUnitPath()
	if err != nil {
		return false
	}
	_, err = os.Stat(unitPath)
	return err == nil
}

// IsUserServiceActive reports whether systemd --user reports gforge.service as active.
func IsUserServiceActive(ctx context.Context) bool {
	if !IsUserServiceInstalled() {
		return false
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return false
	}
	checkCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return exec.CommandContext(checkCtx, "systemctl", "--user", "is-active", "--quiet", userServiceName).Run() == nil
}

// ControlUserService executes a systemd --user lifecycle action (start|stop|restart).
func ControlUserService(ctx context.Context, action string) error {
	switch action {
	case "start", "stop", "restart":
	default:
		return fmt.Errorf("unsupported systemd action %q", action)
	}
	out, err := runSystemctl(ctx, action, userServiceName)
	if err != nil {
		return fmt.Errorf("systemctl --user %s %s: %w (%s)", action, userServiceName, err, strings.TrimSpace(out))
	}
	return nil
}

// EnableAndStartUserService writes the systemd --user unit, stops any conflicting standalone
// daemon, reloads systemd, enables & starts gforge.service, and waits for /api/v1/health.
func EnableAndStartUserService(ctx context.Context, exePath string, paths Paths, port int) (string, error) {
	paths = ensurePaths(paths)
	if port <= 0 {
		port = DefaultPort
	}
	unitPath, err := InstallUserService(exePath, paths, port)
	if err != nil {
		return "", err
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return unitPath, fmt.Errorf("wrote %s but systemctl was not found on PATH: %w", unitPath, err)
	}

	// Stop any standalone unmanaged daemon holding the Studio port before systemd starts it.
	if !IsUserServiceActive(ctx) {
		_, _ = Stop(ctx, paths)
	}

	if out, err := runSystemctl(ctx, "daemon-reload"); err != nil {
		return unitPath, fmt.Errorf("systemctl --user daemon-reload failed: %w (%s)", err, strings.TrimSpace(out))
	}
	if out, err := runSystemctl(ctx, "enable", userServiceName); err != nil {
		return unitPath, fmt.Errorf("systemctl --user enable %s failed: %w (%s)", userServiceName, err, strings.TrimSpace(out))
	}
	if out, err := runSystemctl(ctx, "restart", userServiceName); err != nil {
		return unitPath, fmt.Errorf("systemctl --user restart %s failed: %w (%s)", userServiceName, err, strings.TrimSpace(out))
	}

	opts := normalizeStartOptions(StartOptions{Host: DefaultHost, Port: port, Paths: paths})
	baseURL := formatBaseURL(opts.Host, opts.Port)
	if _, err := waitForDaemonReady(ctx, opts.Client, opts, 0, baseURL); err != nil {
		return unitPath, err
	}
	return unitPath, nil
}

// DisableAndStopUserService disables and stops gforge.service via systemd --user, removes
// the unit file, and reloads systemd.
func DisableAndStopUserService(ctx context.Context) (string, error) {
	if _, err := exec.LookPath("systemctl"); err == nil {
		_, _ = runSystemctl(ctx, "disable", "--now", userServiceName)
	}
	unitPath, err := UninstallUserService()
	if err != nil {
		return unitPath, err
	}
	if _, err := exec.LookPath("systemctl"); err == nil {
		_, _ = runSystemctl(ctx, "daemon-reload")
	}
	return unitPath, nil
}

// ReadServiceLogs reads paths.LogFile when non-empty, falling back to `journalctl --user -u gforge.service`.
func ReadServiceLogs(ctx context.Context, paths Paths, lines int) ([]byte, string, error) {
	if lines <= 0 {
		lines = 200
	}
	if raw, err := os.ReadFile(paths.LogFile); err == nil && len(strings.TrimSpace(string(raw))) > 0 {
		return raw, paths.LogFile, nil
	}
	if _, err := exec.LookPath("journalctl"); err == nil {
		cmdCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		out, jErr := exec.CommandContext(cmdCtx, "journalctl", "--user", "-u", userServiceName, "-n", strconv.Itoa(lines), "--no-pager").CombinedOutput() //nolint:gosec // G204: fixed journalctl binary with validated unit and numeric line count
		if jErr == nil {
			return out, "journalctl:" + userServiceName, nil
		}
	}
	raw, err := os.ReadFile(paths.LogFile)
	if err != nil {
		return nil, paths.LogFile, fmt.Errorf("read daemon log %s (and journalctl unavailable): %w", paths.LogFile, err)
	}
	return raw, paths.LogFile, nil
}

func runSystemctl(ctx context.Context, args ...string) (string, error) {
	cmdCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	full := append([]string{"--user"}, args...)
	out, err := exec.CommandContext(cmdCtx, "systemctl", full...).CombinedOutput() //nolint:gosec // G204: fixed systemctl binary with validated unit action args
	return string(out), err
}
