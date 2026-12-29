// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bytes"
	"context"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/GeWuYou/GForge/internal/workspace"
)

func resolveWorkspaceDocBlobURL(slug, wsRoot, rawPath string) string {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return ""
	}
	safe, err := workspace.ResolveSafePath(wsRoot, trimmed)
	if err != nil {
		return ""
	}
	info, err := os.Stat(safe)
	if err != nil || info.IsDir() {
		return ""
	}
	rel, err := workspace.NewLocalFS(wsRoot).Rel(safe)
	if err != nil || rel == "" {
		return ""
	}
	return blobPreviewURL(slug, workspace.EncodeRelBlobRef(rel), "")
}

// ReadWorkspaceDocContent reads up to maxBytes of a jailed UTF-8 workspace document
// (such as StyleBible or SOURCE.md provenance), truncating safely on a UTF-8 rune boundary.
func (a *App) ReadWorkspaceDocContent(ctx context.Context, slugOrPath, relPath string, maxBytes int) (string, bool) {
	trimmed := strings.TrimSpace(relPath)
	if trimmed == "" || maxBytes <= 0 {
		return "", false
	}
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return "", false
	}
	safe, err := workspace.ResolveSafePath(ws.Path, trimmed)
	if err != nil {
		return "", false
	}
	info, err := os.Stat(safe)
	if err != nil || info.IsDir() {
		return "", false
	}
	// #nosec G304 -- safe is strictly jailed within ws.Path via workspace.ResolveSafePath.
	f, err := os.Open(safe)
	if err != nil {
		return "", false
	}
	defer func() { _ = f.Close() }()

	raw, err := io.ReadAll(io.LimitReader(f, int64(maxBytes)))
	if err != nil || bytes.IndexByte(raw, 0) >= 0 {
		return "", false
	}
	raw = trimIncompleteTrailingUTF8(raw)
	if !utf8.Valid(raw) {
		return "", false
	}
	return string(raw), true
}

func trimIncompleteTrailingUTF8(raw []byte) []byte {
	for i := 0; i < utf8.UTFMax-1 && len(raw) > 0 && !utf8.Valid(raw); i++ {
		r, size := utf8.DecodeLastRune(raw)
		if r == utf8.RuneError && size == 1 {
			raw = raw[:len(raw)-1]
			continue
		}
		break
	}
	return raw
}
