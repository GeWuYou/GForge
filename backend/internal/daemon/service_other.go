// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

//go:build !linux && !darwin && !windows

package daemon

import (
	"context"
	"errors"
	"fmt"
	"os"
)

// ErrUnsupportedServicePlatform indicates OS user service installation is unsupported on this host.
var ErrUnsupportedServicePlatform = errors.New("user service installation is only supported on Linux, macOS, and Windows")

// UserServiceUnitPath returns ErrUnsupportedServicePlatform on non-Linux hosts.
func UserServiceUnitPath() (string, error) {
	return "", ErrUnsupportedServicePlatform
}

// InstallUserService returns ErrUnsupportedServicePlatform on non-Linux hosts.
func InstallUserService(_ string, _ Paths, _ int) (string, error) {
	return "", ErrUnsupportedServicePlatform
}

// UninstallUserService returns ErrUnsupportedServicePlatform on non-Linux hosts.
func UninstallUserService() (string, error) {
	return "", ErrUnsupportedServicePlatform
}

// IsUserServiceInstalled always returns false on non-Linux hosts.
func IsUserServiceInstalled() bool { return false }

// IsUserServiceActive always returns false on non-Linux hosts.
func IsUserServiceActive(_ context.Context) bool { return false }

// ControlUserService returns ErrUnsupportedServicePlatform on non-Linux hosts.
func ControlUserService(_ context.Context, _ string) error { return ErrUnsupportedServicePlatform }

// EnableAndStartUserService returns ErrUnsupportedServicePlatform on non-Linux hosts.
func EnableAndStartUserService(_ context.Context, _ string, _ Paths, _ int) (string, error) {
	return "", ErrUnsupportedServicePlatform
}

// DisableAndStopUserService returns ErrUnsupportedServicePlatform on unsupported hosts.
func DisableAndStopUserService(_ context.Context) (string, error) {
	return "", ErrUnsupportedServicePlatform
}

// ReadServiceLogs reads the daemon log file on unsupported service platforms.
func ReadServiceLogs(_ context.Context, paths Paths, _ int) ([]byte, string, error) {
	raw, err := os.ReadFile(paths.LogFile)
	if err != nil {
		return nil, paths.LogFile, fmt.Errorf("read daemon log %s: %w", paths.LogFile, err)
	}
	return raw, paths.LogFile, nil
}
