// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package realtime

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// isDrvFSOr9p detects WSL DrvFS (/mnt/<drive>/...) and 9p mounts on Linux where
// inotify events from the host OS are not reliably delivered.
func isDrvFSOr9p(absRoot string) bool {
	if runtime.GOOS != "linux" {
		return false
	}
	if isWSLDriveMountPath(absRoot) {
		return true
	}
	return isMountedAs9pOrDrvFS(absRoot, "/proc/self/mounts")
}

func isWSLDriveMountPath(p string) bool {
	cleaned := filepath.ToSlash(filepath.Clean(p))
	if !strings.HasPrefix(cleaned, "/mnt/") || len(cleaned) < 6 {
		return false
	}
	drive := cleaned[5]
	isLetter := (drive >= 'a' && drive <= 'z') || (drive >= 'A' && drive <= 'Z')
	if !isLetter {
		return false
	}
	return len(cleaned) == 6 || cleaned[6] == '/'
}

func isMountedAs9pOrDrvFS(absRoot, mountsFile string) bool {
	raw, err := os.ReadFile(mountsFile) //nolint:gosec // G304: reads Linux /proc/self/mounts
	if err != nil {
		return false
	}
	cleanedRoot := filepath.ToSlash(filepath.Clean(absRoot))
	bestLen := -1
	bestFS := ""
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		mountPoint := filepath.ToSlash(filepath.Clean(fields[1]))
		fsType := strings.ToLower(fields[2])
		if !pathWithinMount(cleanedRoot, mountPoint) {
			continue
		}
		if len(mountPoint) > bestLen {
			bestLen = len(mountPoint)
			bestFS = fsType
		}
	}
	return bestFS == "9p" || bestFS == "drvfs"
}

func pathWithinMount(target, mountPoint string) bool {
	if mountPoint == "/" {
		return strings.HasPrefix(target, "/")
	}
	return target == mountPoint || strings.HasPrefix(target, mountPoint+"/")
}
