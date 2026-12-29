// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// AcquireLock acquires a cross-process advisory OS lock on lockPath (non-blocking when tryOnly is true).
func AcquireLock(lockPath string, tryOnly bool) (func(), error) {
	dir := filepath.Dir(lockPath)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("create daemon lock dir %s: %w", dir, err)
	}
	// #nosec G304 -- lockPath is derived from configured daemon StateDir.
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open daemon lock %s: %w", lockPath, err)
	}
	how := syscall.LOCK_EX
	if tryOnly {
		how |= syscall.LOCK_NB
	}
	if err := syscall.Flock(int(f.Fd()), how); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("acquire daemon lock %s: %w", lockPath, err)
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}
