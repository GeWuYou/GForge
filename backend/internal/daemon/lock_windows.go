// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

//go:build windows

package daemon

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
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
	flags := uint32(windows.LOCKFILE_EXCLUSIVE_LOCK)
	if tryOnly {
		flags |= windows.LOCKFILE_FAIL_IMMEDIATELY
	}
	ol := new(windows.Overlapped)
	handle := windows.Handle(f.Fd())
	if err := windows.LockFileEx(handle, flags, 0, 1, 0, ol); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("acquire daemon lock %s: %w", lockPath, err)
	}
	return func() {
		_ = windows.UnlockFileEx(handle, 0, 1, 0, ol)
		_ = f.Close()
	}, nil
}
