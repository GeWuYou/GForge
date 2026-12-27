// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

//go:build windows

package selfupdate

import (
	"errors"
	"os"
)

func replaceExecutable(stagedPath, targetPath string, _ os.FileMode) error {
	backupPath := targetPath + ".old"
	_ = os.Remove(backupPath)

	hadOriginal := false
	if _, err := os.Stat(targetPath); err == nil {
		if err := os.Rename(targetPath, backupPath); err != nil {
			return err
		}
		hadOriginal = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	if err := os.Rename(stagedPath, targetPath); err != nil {
		if hadOriginal {
			_ = os.Rename(backupPath, targetPath)
		}
		return err
	}
	_ = os.Remove(backupPath)
	return nil
}
