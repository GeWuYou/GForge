// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

//go:build linux

package daemon

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// UserServiceUnitPath returns ~/.config/systemd/user/gforge.service (honoring XDG_CONFIG_HOME).
func UserServiceUnitPath() (string, error) {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(filepath.Clean(xdg), "systemd", "user", "gforge.service"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", errors.New("cannot determine user home directory for systemd unit")
	}
	return filepath.Join(home, ".config", "systemd", "user", "gforge.service"), nil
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
