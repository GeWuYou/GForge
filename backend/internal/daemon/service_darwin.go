// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

//go:build darwin

package daemon

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// UserServiceUnitPath returns ~/Library/LaunchAgents/io.gewuyou.gforge.plist.
func UserServiceUnitPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", errors.New("cannot determine user home directory for launchd plist")
	}
	return filepath.Join(home, "Library", "LaunchAgents", LaunchdLabel+".plist"), nil
}

// InstallUserService writes ~/Library/LaunchAgents/io.gewuyou.gforge.plist.
func InstallUserService(exePath string, paths Paths, port int) (string, error) {
	plistPath, err := UserServiceUnitPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(plistPath), 0o750); err != nil {
		return "", fmt.Errorf("create LaunchAgents dir: %w", err)
	}
	content := RenderLaunchdPlist(exePath, paths, port)
	if err := os.WriteFile(plistPath, []byte(content), 0o600); err != nil {
		return "", fmt.Errorf("write launchd plist %s: %w", plistPath, err)
	}
	return plistPath, nil
}

// UninstallUserService removes ~/Library/LaunchAgents/io.gewuyou.gforge.plist if present.
func UninstallUserService() (string, error) {
	plistPath, err := UserServiceUnitPath()
	if err != nil {
		return "", err
	}
	if err := os.Remove(plistPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return plistPath, fmt.Errorf("remove launchd plist %s: %w", plistPath, err)
	}
	return plistPath, nil
}

// IsUserServiceInstalled reports whether the launchd plist exists.
func IsUserServiceInstalled() bool {
	plistPath, err := UserServiceUnitPath()
	if err != nil {
		return false
	}
	_, err = os.Stat(plistPath)
	return err == nil
}

// IsUserServiceActive reports whether launchctl lists the GForge LaunchAgent.
func IsUserServiceActive(ctx context.Context) bool {
	if !IsUserServiceInstalled() {
		return false
	}
	if _, err := exec.LookPath("launchctl"); err != nil {
		return false
	}
	checkCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return exec.CommandContext(checkCtx, "launchctl", "list", LaunchdLabel).Run() == nil
}

// ControlUserService executes start|stop|restart against launchctl.
func ControlUserService(ctx context.Context, action string) error {
	plistPath, err := UserServiceUnitPath()
	if err != nil {
		return err
	}
	switch action {
	case "start":
		_, err = runLaunchctl(ctx, "load", "-w", plistPath)
	case "stop":
		_, err = runLaunchctl(ctx, "unload", plistPath)
	case "restart":
		_, _ = runLaunchctl(ctx, "unload", plistPath)
		_, err = runLaunchctl(ctx, "load", "-w", plistPath)
	default:
		return fmt.Errorf("unsupported launchd action %q", action)
	}
	return err
}

// EnableAndStartUserService writes the launchd plist, loads it with launchctl, and waits for health.
func EnableAndStartUserService(ctx context.Context, exePath string, paths Paths, port int) (string, error) {
	paths = ensurePaths(paths)
	if port <= 0 {
		port = DefaultPort
	}
	plistPath, err := InstallUserService(exePath, paths, port)
	if err != nil {
		return "", err
	}
	if _, err := exec.LookPath("launchctl"); err != nil {
		return plistPath, fmt.Errorf("wrote %s but launchctl was not found on PATH: %w", plistPath, err)
	}
	_, _ = Stop(ctx, paths)
	_, _ = runLaunchctl(ctx, "unload", plistPath)
	if out, err := runLaunchctl(ctx, "load", "-w", plistPath); err != nil {
		return plistPath, fmt.Errorf("launchctl load failed: %w (%s)", err, strings.TrimSpace(out))
	}
	opts := normalizeStartOptions(StartOptions{Host: DefaultHost, Port: port, Paths: paths})
	baseURL := formatBaseURL(opts.Host, opts.Port)
	if _, err := waitForDaemonReady(ctx, opts.Client, opts, 0, baseURL); err != nil {
		return plistPath, err
	}
	return plistPath, nil
}

// DisableAndStopUserService unloads and removes the launchd plist.
func DisableAndStopUserService(ctx context.Context) (string, error) {
	plistPath, err := UserServiceUnitPath()
	if err != nil {
		return "", err
	}
	if _, lookErr := exec.LookPath("launchctl"); lookErr == nil {
		_, _ = runLaunchctl(ctx, "unload", "-w", plistPath)
	}
	return UninstallUserService()
}

// ReadServiceLogs reads the daemon log file on macOS.
func ReadServiceLogs(_ context.Context, paths Paths, _ int) ([]byte, string, error) {
	raw, err := os.ReadFile(paths.LogFile)
	if err != nil {
		return nil, paths.LogFile, fmt.Errorf("read daemon log %s: %w", paths.LogFile, err)
	}
	return raw, paths.LogFile, nil
}

func runLaunchctl(ctx context.Context, args ...string) (string, error) {
	cmdCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cmdCtx, "launchctl", args...).CombinedOutput() //nolint:gosec // G204: fixed launchctl binary with validated plist path
	return string(out), err
}
