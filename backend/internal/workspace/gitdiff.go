// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	gitCmdTimeout       = 3 * time.Second
	maxGitHeadBlobBytes = 32 << 20
)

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
	cmd := exec.CommandContext(tctx, "git", "-C", root, "-c", "core.quotePath=false", "status", "--porcelain=v1", "-z", "-uall")
	raw, err := cmd.Output()
	if err != nil {
		return out
	}
	parts := bytes.Split(raw, []byte{0})
	for i := 0; i < len(parts); i++ {
		entry := string(parts[i])
		if len(entry) < 4 {
			continue
		}
		code := entry[:2]
		pathPart := entry[3:]
		// In porcelain v1 -z mode, rename ('R') or copy ('C') entries are followed by an extra NUL-terminated orig path.
		if code[0] == 'R' || code[0] == 'C' || code[1] == 'R' || code[1] == 'C' {
			i++
		}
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
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(io.LimitReader(stdoutPipe, maxGitHeadBlobBytes+1))
	if int64(len(data)) > maxGitHeadBlobBytes {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
		return nil, fmt.Errorf("git HEAD blob %q exceeds %d byte limit", cleanRel, maxGitHeadBlobBytes)
	}
	waitErr := cmd.Wait()
	if readErr != nil {
		return nil, readErr
	}
	if waitErr != nil {
		return nil, waitErr
	}
	return data, nil
}
