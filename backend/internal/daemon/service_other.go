// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

//go:build !linux

package daemon

import (
	"context"
	"errors"
)

// ErrUnsupportedServicePlatform indicates systemd user services are Linux-only.
var ErrUnsupportedServicePlatform = errors.New("systemd user service installation is only supported on Linux")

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

// DisableAndStopUserService returns ErrUnsupportedServicePlatform on non-Linux hosts.
func DisableAndStopUserService(_ context.Context) (string, error) {
	return "", ErrUnsupportedServicePlatform
}
