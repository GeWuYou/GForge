// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

//go:build windows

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

// UserServiceUnitPath returns %LOCALAPPDATA%\gforge\gforge-task.xml.
func UserServiceUnitPath() (string, error) {
	base := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if base == "" {
		cfgDir, err := os.UserConfigDir()
		if err != nil || strings.TrimSpace(cfgDir) == "" {
			return "", errors.New("cannot determine local app data directory for scheduled task")
		}
		base = cfgDir
	}
	return filepath.Join(base, "gforge", "gforge-task.xml"), nil
}

// InstallUserService writes the Windows Scheduled Task XML file.
func InstallUserService(exePath string, paths Paths, port int) (string, error) {
	xmlPath, err := UserServiceUnitPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(xmlPath), 0o750); err != nil {
		return "", fmt.Errorf("create scheduled task dir: %w", err)
	}
	content := RenderWindowsTaskXML(exePath, paths, port)
	if err := os.WriteFile(xmlPath, []byte(content), 0o600); err != nil {
		return "", fmt.Errorf("write scheduled task xml %s: %w", xmlPath, err)
	}
	return xmlPath, nil
}

// UninstallUserService removes the rendered Windows Scheduled Task XML file if present.
func UninstallUserService() (string, error) {
	xmlPath, err := UserServiceUnitPath()
	if err != nil {
		return "", err
	}
	if err := os.Remove(xmlPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return xmlPath, fmt.Errorf("remove scheduled task xml %s: %w", xmlPath, err)
	}
	return xmlPath, nil
}

// IsUserServiceInstalled reports whether the scheduled task XML exists.
func IsUserServiceInstalled() bool {
	xmlPath, err := UserServiceUnitPath()
	if err != nil {
		return false
	}
	_, err = os.Stat(xmlPath)
	return err == nil
}

// IsUserServiceActive reports whether the scheduled task is registered and running.
func IsUserServiceActive(ctx context.Context) bool {
	if !IsUserServiceInstalled() {
		return false
	}
	if _, err := exec.LookPath("schtasks"); err != nil {
		return false
	}
	out, err := runSchtasks(ctx, "/Query", "/TN", WindowsTaskName)
	return err == nil && strings.Contains(strings.ToLower(out), "running")
}

// ControlUserService executes start|stop|restart against schtasks.
func ControlUserService(ctx context.Context, action string) error {
	switch action {
	case "start":
		_, err := runSchtasks(ctx, "/Run", "/TN", WindowsTaskName)
		return err
	case "stop":
		_, err := runSchtasks(ctx, "/End", "/TN", WindowsTaskName)
		return err
	case "restart":
		_, _ = runSchtasks(ctx, "/End", "/TN", WindowsTaskName)
		_, err := runSchtasks(ctx, "/Run", "/TN", WindowsTaskName)
		return err
	default:
		return fmt.Errorf("unsupported windows task action %q", action)
	}
}

// EnableAndStartUserService imports and starts the Windows Scheduled Task.
func EnableAndStartUserService(ctx context.Context, exePath string, paths Paths, port int) (string, error) {
	paths = ensurePaths(paths)
	if port <= 0 {
		port = DefaultPort
	}
	xmlPath, err := InstallUserService(exePath, paths, port)
	if err != nil {
		return "", err
	}
	if _, err := exec.LookPath("schtasks"); err != nil {
		return xmlPath, fmt.Errorf("wrote %s but schtasks was not found on PATH: %w", xmlPath, err)
	}
	_, _ = Stop(ctx, paths)
	if out, err := runSchtasks(ctx, BuildWindowsTaskCreateArgs(xmlPath)...); err != nil {
		return xmlPath, fmt.Errorf("schtasks /Create failed: %w (%s)", err, strings.TrimSpace(out))
	}
	if out, err := runSchtasks(ctx, "/Run", "/TN", WindowsTaskName); err != nil {
		return xmlPath, fmt.Errorf("schtasks /Run failed: %w (%s)", err, strings.TrimSpace(out))
	}
	opts := normalizeStartOptions(StartOptions{Host: DefaultHost, Port: port, Paths: paths})
	baseURL := formatBaseURL(opts.Host, opts.Port)
	if _, err := waitForDaemonReady(ctx, opts.Client, opts, 0, baseURL); err != nil {
		return xmlPath, err
	}
	return xmlPath, nil
}

// DisableAndStopUserService stops and deletes the Windows Scheduled Task and XML file.
func DisableAndStopUserService(ctx context.Context) (string, error) {
	if _, err := exec.LookPath("schtasks"); err == nil {
		_, _ = runSchtasks(ctx, "/End", "/TN", WindowsTaskName)
		_, _ = runSchtasks(ctx, "/Delete", "/TN", WindowsTaskName, "/F")
	}
	return UninstallUserService()
}

// ReadServiceLogs reads the daemon log file on Windows.
func ReadServiceLogs(_ context.Context, paths Paths, _ int) ([]byte, string, error) {
	raw, err := os.ReadFile(paths.LogFile)
	if err != nil {
		return nil, paths.LogFile, fmt.Errorf("read daemon log %s: %w", paths.LogFile, err)
	}
	return raw, paths.LogFile, nil
}

func runSchtasks(ctx context.Context, args ...string) (string, error) {
	cmdCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cmdCtx, "schtasks", args...).CombinedOutput() //nolint:gosec // G204: fixed schtasks binary with validated task args
	return string(out), err
}
