// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package selfupdate

import "os"

func replaceExecutable(stagedPath, targetPath string, mode os.FileMode) error {
	if err := os.Chmod(stagedPath, mode); err != nil {
		return err
	}
	return os.Rename(stagedPath, targetPath)
}
