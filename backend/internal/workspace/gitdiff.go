// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const gitCmdTimeout = 3 * time.Second

// GitStatusMap returns a map of workspace-relative POSIX path -> status
// ("modified" | "added" | "untracked") for files changed relative to git HEAD.
// Non-git directories or missing git binaries return an empty map without error.
func GitStatusMap(ctx context.Context, root string) map[string]string {
	out := make(map[string]string)
	if strings.TrimSpace(root) == "" {
		return out
	}
	tctx, cancel := context.WithTimeout(ctx, gitCmdTimeout)
	defer cancel()

	// #nosec G204 -- fixed git binary with bounded read-only porcelain flags.
	cmd := exec.CommandContext(tctx, "git", "-C", root, "status", "--porcelain=v1", "-uall")
	raw, err := cmd.Output()
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if len(line) < 4 {
			continue
		}
		code := line[:2]
		pathPart := strings.TrimSpace(line[3:])
		if idx := strings.LastIndex(pathPart, " -> "); idx >= 0 {
			pathPart = strings.TrimSpace(pathPart[idx+4:])
		}
		pathPart = strings.Trim(pathPart, `"`)
		rel := filepath.ToSlash(pathPart)
		if rel == "" {
			continue
		}
		switch {
		case code == "??":
			out[rel] = "untracked"
		case strings.Contains(code, "A"):
			out[rel] = "added"
		default:
			out[rel] = "modified"
		}
	}
	return out
}

// CurrentGitBranch returns the active branch name (or short HEAD SHA) for root, or "" if not a git repo.
func CurrentGitBranch(ctx context.Context, root string) string {
	if strings.TrimSpace(root) == "" {
		return ""
	}
	tctx, cancel := context.WithTimeout(ctx, gitCmdTimeout)
	defer cancel()

	// #nosec G204 -- fixed git binary with bounded read-only flags.
	cmd := exec.CommandContext(tctx, "git", "-C", root, "rev-parse", "--abbrev-ref", "HEAD")
	raw, err := cmd.Output()
	if err != nil {
		return ""
	}
	branch := strings.TrimSpace(string(raw))
	if branch == "HEAD" {
		// #nosec G204 -- fixed git binary with bounded read-only flags.
		shaCmd := exec.CommandContext(tctx, "git", "-C", root, "rev-parse", "--short", "HEAD")
		if shaRaw, sErr := shaCmd.Output(); sErr == nil {
			return strings.TrimSpace(string(shaRaw))
		}
	}
	return branch
}

// ReadGitHeadBlob reads the raw bytes of relPath at git HEAD for visual/audio before/after diffing.
func ReadGitHeadBlob(ctx context.Context, root, relPath string) ([]byte, error) {
	if strings.TrimSpace(root) == "" || strings.TrimSpace(relPath) == "" {
		return nil, errors.New("root and relPath are required")
	}
	cleanRel := filepath.ToSlash(filepath.Clean(relPath))
	if strings.HasPrefix(cleanRel, "../") || cleanRel == ".." || strings.HasPrefix(cleanRel, "/") {
		return nil, errors.New("invalid relative path for git HEAD lookup")
	}
	tctx, cancel := context.WithTimeout(ctx, gitCmdTimeout)
	defer cancel()

	// #nosec G204 -- fixed git binary with validated workspace-relative object spec.
	cmd := exec.CommandContext(tctx, "git", "-C", root, "show", "HEAD:"+cleanRel)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return stdout.Bytes(), nil
}
