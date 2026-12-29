// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package blobstore

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// EnvAllowedRefRoots is the opt-in path-list environment variable permitting DirStore
// ref-mode blobs to reference files outside WorkspaceRoot.
const EnvAllowedRefRoots = "GFORGE_ALLOWED_REF_ROOTS"

func (s *DirStore) validateRefSourcePath(sourcePath string) (string, error) {
	if s.disallowRef {
		return "", domain.PathEscapeError("ref mode blobs are not permitted in repo:// stores")
	}
	trimmed := strings.TrimSpace(sourcePath)
	if trimmed == "" || strings.ContainsRune(trimmed, '\x00') {
		return "", domain.PathEscapeError("invalid ref blob source path")
	}
	absSource, err := filepath.Abs(trimmed)
	if err != nil {
		return "", domain.PathEscapeError("invalid ref blob source path")
	}

	// 1. Default jail: allow files inside WorkspaceRoot via symlink-safe ResolveSafePath.
	if wsRoot := strings.TrimSpace(s.workspaceRoot); wsRoot != "" {
		if resolved, rErr := workspace.ResolveSafePath(wsRoot, absSource); rErr == nil {
			return resolved, nil
		}
	}

	// 2. Explicit opt-in allowlist: GFORGE_ALLOWED_REF_ROOTS (canonicalized via EvalSymlinks).
	if roots := allowedRefRoots(); len(roots) > 0 {
		return matchAllowedRefRoot(absSource, roots)
	}

	return "", domain.PathEscapeError("ref blob source path is outside workspace root and allowed ref roots")
}

func matchAllowedRefRoot(absSource string, roots []string) (string, error) {
	realSource, sErr := filepath.EvalSymlinks(absSource)
	if sErr != nil {
		if errors.Is(sErr, os.ErrNotExist) {
			return "", domain.NotFoundError("ref blob content missing", nil)
		}
		return "", domain.PathEscapeError("ref blob source path cannot be resolved")
	}
	realSource = filepath.Clean(realSource)
	for _, root := range roots {
		absRoot, aErr := filepath.Abs(root)
		if aErr != nil {
			continue
		}
		realRoot, eErr := filepath.EvalSymlinks(absRoot)
		if eErr != nil {
			continue
		}
		if isPathWithinRoot(filepath.Clean(realRoot), realSource) {
			return realSource, nil
		}
	}
	return "", domain.PathEscapeError("ref blob source path is outside workspace root and allowed ref roots")
}

func allowedRefRoots() []string {
	raw := strings.TrimSpace(os.Getenv(EnvAllowedRefRoots))
	if raw == "" {
		return nil
	}
	parts := filepath.SplitList(raw)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func isPathWithinRoot(root, candidate string) bool {
	rel, err := filepath.Rel(root, candidate)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return !filepath.IsAbs(rel)
}
