// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain/mediaqa"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// DeliverableMediaURLs carries workspace-relative working-tree streaming and git-HEAD compare URLs.
type DeliverableMediaURLs struct {
	PreviewURL     string `json:"previewUrl,omitempty"`
	HeadPreviewURL string `json:"headPreviewUrl,omitempty"`
}

func buildTrailerDeliverableURLs(slug, wsRoot string, manifest mediaqa.TrailerManifest) map[string]DeliverableMediaURLs {
	trailersDir, _ := workspace.ResolveTrailersDir(wsRoot)
	out := make(map[string]DeliverableMediaURLs, len(manifest.Deliverables))
	for key, spec := range manifest.Deliverables {
		rel := resolveTrailerDeliverableRelPath(wsRoot, trailersDir, manifest.ID, spec.Path)
		if rel == "" {
			continue
		}
		out[key] = DeliverableMediaURLs{
			PreviewURL:     blobPreviewURL(slug, workspace.EncodeRelBlobRef(rel), ""),
			HeadPreviewURL: headBlobPreviewURL(slug, rel),
		}
	}
	return out
}

func resolveTrailerDeliverableRelPath(wsRoot, trailersDir, manifestID, specPath string) string {
	if resolved, ok := resolveTrailerDeliverablePath(wsRoot, trailersDir, manifestID, specPath); ok {
		if rootReal, err := workspace.ResolveSafePath(wsRoot, "."); err == nil {
			if rel, rErr := filepath.Rel(rootReal, resolved); rErr == nil && !strings.HasPrefix(rel, "..") {
				return filepath.ToSlash(rel)
			}
		}
	}
	return normalizeMediaRelPath(specPath)
}

func resolveVfxSpecimenRelPath(wsRoot, manifestID, specPath string) string {
	vfxDir, err := workspace.ResolveVfxDir(wsRoot)
	if err != nil {
		return normalizeMediaRelPath(specPath)
	}
	rootReal, rErr := workspace.ResolveSafePath(wsRoot, ".")
	if rErr != nil {
		return normalizeMediaRelPath(specPath)
	}
	relSlash := filepath.FromSlash(strings.TrimSpace(specPath))
	candidates := []string{
		filepath.Join(vfxDir, manifestID, relSlash),
		filepath.Join(vfxDir, relSlash),
		relSlash,
	}
	for _, cand := range candidates {
		if rel, ok := existingWorkspaceRelFile(wsRoot, rootReal, cand); ok {
			return rel
		}
	}
	return normalizeMediaRelPath(specPath)
}

func existingWorkspaceRelFile(wsRoot, rootReal, cand string) (string, bool) {
	safe, err := workspace.ResolveSafePath(wsRoot, cand)
	if err != nil {
		return "", false
	}
	info, err := os.Stat(safe)
	if err != nil || info.IsDir() {
		return "", false
	}
	rel, err := filepath.Rel(rootReal, safe)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

func normalizeMediaRelPath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	clean := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(trimmed)), "/")
	if clean == "." || strings.HasPrefix(clean, "../") {
		return ""
	}
	return clean
}
