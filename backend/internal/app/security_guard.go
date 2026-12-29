// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/store/reviewstore"
	"github.com/GeWuYou/GForge/internal/workspace"
)

type trustWorkspacePluginsKey struct{}

// WithTrustWorkspacePlugins marks ctx to opt in to probing/running workspace-local plugins.
func WithTrustWorkspacePlugins(ctx context.Context) context.Context {
	return context.WithValue(ctx, trustWorkspacePluginsKey{}, true)
}

func isTrustWorkspacePlugins(ctx context.Context) bool {
	v, _ := ctx.Value(trustWorkspacePluginsKey{}).(bool)
	return v
}

// ValidateHTTPStoreURI enforces an allowlist of safe review/preview store URIs over HTTP and HTTP-MCP.
func ValidateHTTPStoreURI(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	lower := strings.ToLower(trimmed)
	switch {
	case trimmed == "cas://local" || trimmed == "local://project" || trimmed == "sqlite://" || trimmed == "sqlite://local":
		return nil
	case strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://"):
		return domain.InvalidInputError("remote http(s) store URIs are not permitted over HTTP", nil)
	case strings.HasPrefix(lower, "file://") || strings.HasPrefix(lower, "dir://"):
		return domain.InvalidInputError("host filesystem store URIs are not permitted over HTTP", nil)
	case strings.HasPrefix(trimmed, "repo://"):
		rel := strings.TrimSpace(strings.TrimPrefix(trimmed, "repo://"))
		if rel == "" {
			return nil
		}
		if strings.ContainsRune(rel, '\x00') || strings.ContainsRune(rel, '\\') || filepath.IsAbs(rel) || strings.HasPrefix(rel, "/") {
			return domain.PathEscapeError(trimmed)
		}
		if len(rel) >= 2 && rel[1] == ':' {
			return domain.PathEscapeError(trimmed)
		}
		cleaned := path.Clean(rel)
		if cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.Contains("/"+rel+"/", "/../") {
			return domain.PathEscapeError(trimmed)
		}
		return nil
	default:
		return domain.InvalidInputError("unsupported store URI over HTTP: "+trimmed, nil)
	}
}

func validateStoreURIForContext(ctx context.Context, raw string) error {
	if !isStrictSlugLookup(ctx) {
		return nil
	}
	return ValidateHTTPStoreURI(raw)
}

// validateWorkspaceConfigStoreURI validates a store URI read from a workspace's gforge.toml
// under strict HTTP/MCP contexts: it keeps the Wave 0 SSRF/host-FS block on http(s)://,
// file://, and dir:// while permitting configured s3:// object stores.
func validateWorkspaceConfigStoreURI(ctx context.Context, raw string) error {
	if !isStrictSlugLookup(ctx) {
		return nil
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "s3://") {
		return nil
	}
	return ValidateHTTPStoreURI(trimmed)
}

func jailPathForContext(ctx context.Context, wsRoot, rawPath string) (string, error) {
	if !isStrictSlugLookup(ctx) {
		return rawPath, nil
	}
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return "", domain.InvalidInputError("workspace file path is required", nil)
	}
	return workspace.ResolveSafePath(wsRoot, trimmed)
}

// resolveWorkspaceOrLocalPath strictly jails all paths inside wsRoot under HTTP/MCP contexts,
// and resolves workspace-relative paths inside wsRoot (while allowing explicit absolute paths) for local CLI calls.
func resolveWorkspaceOrLocalPath(ctx context.Context, wsRoot, rawPath string) (string, error) {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return "", domain.InvalidInputError("file path is required", nil)
	}
	if isStrictSlugLookup(ctx) {
		return workspace.ResolveSafePath(wsRoot, trimmed)
	}
	if filepath.IsAbs(trimmed) {
		return filepath.Clean(trimmed), nil
	}
	return workspace.ResolveSafePath(wsRoot, trimmed)
}

func (a *App) validateWorkspaceRegistrationPath(absPath string) error {
	realPath, err := workspace.ResolveExistingPath(absPath)
	if err != nil {
		return domain.PathEscapeError("cannot resolve workspace path: " + absPath)
	}
	realPath = filepath.Clean(realPath)
	if isForbiddenWorkspaceRoot(realPath) {
		return domain.PathEscapeError("refusing to register sensitive system or home directory: " + absPath)
	}

	roots := a.allowedWorkspaceRoots()
	if len(roots) > 0 {
		allowed := false
		for _, root := range roots {
			absRoot, err := filepath.Abs(strings.TrimSpace(root))
			if err != nil {
				continue
			}
			realRoot, rErr := workspace.ResolveExistingPath(absRoot)
			if rErr != nil {
				continue
			}
			realRoot = filepath.Clean(realRoot)
			if isSubpathOrEqual(realRoot, realPath) {
				allowed = true
				break
			}
		}
		if !allowed {
			return domain.PathEscapeError("workspace path is outside configured allowed workspace roots: " + absPath)
		}
	}
	return nil
}

func (a *App) allowedWorkspaceRoots() []string {
	if len(a.allowedRoots) > 0 {
		return a.allowedRoots
	}
	raw := strings.TrimSpace(os.Getenv("GFORGE_ALLOWED_WORKSPACE_ROOTS"))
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

func isForbiddenWorkspaceRoot(realPath string) bool {
	cleaned := filepath.Clean(realPath)
	// Reject filesystem root ("/" on Unix or "C:\" on Windows).
	if filepath.Dir(cleaned) == cleaned {
		return true
	}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		realHome := filepath.Clean(home)
		if eval, eErr := filepath.EvalSymlinks(realHome); eErr == nil {
			realHome = filepath.Clean(eval)
		}
		if sameFSPath(cleaned, realHome) {
			return true
		}
		for _, sens := range []string{".ssh", ".gnupg", ".aws"} {
			if isSubpathOrEqual(filepath.Join(realHome, sens), cleaned) {
				return true
			}
		}
	}
	if runtime.GOOS != "windows" {
		for _, sysDir := range []string{"/etc", "/root", "/proc", "/sys", "/dev"} {
			realSys := sysDir
			if eval, eErr := filepath.EvalSymlinks(sysDir); eErr == nil {
				realSys = filepath.Clean(eval)
			}
			if isSubpathOrEqual(realSys, cleaned) || isSubpathOrEqual(sysDir, cleaned) {
				return true
			}
		}
	}
	return false
}

func sameFSPath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

func isSubpathOrEqual(root, target string) bool {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(target))
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) && !filepath.IsAbs(rel)
}

func (a *App) resolveDeliveryWorkspaceSlug(ctx context.Context, in CreateDeliveryInput) (string, error) {
	if wsSlug := strings.TrimSpace(in.WorkspaceSlug); wsSlug != "" {
		return wsSlug, nil
	}
	rawPath := strings.TrimSpace(in.WorkspacePath)
	if rawPath == "" {
		return "", domain.InvalidInputError("workspaceSlug or workspacePath is required", nil)
	}
	absPath, err := filepath.Abs(rawPath)
	if err != nil {
		return "", domain.InvalidInputError("invalid workspacePath", nil)
	}
	if err := a.validateWorkspaceRegistrationPath(absPath); err != nil {
		return "", err
	}
	if existing, err := a.store.GetWorkspaceByPath(ctx, absPath); err == nil {
		return existing.Slug, nil
	}
	if isStrictSlugLookup(ctx) {
		return "", domain.NotFoundError("workspace path is not registered: "+in.WorkspacePath, map[string]string{"path": in.WorkspacePath})
	}
	summary, err := a.RegisterWorkspace(ctx, RegisterWorkspaceInput{Path: absPath, InitIfMissing: false})
	if err != nil {
		return "", err
	}
	return summary.Slug, nil
}

func normalizeDeliveryArtifacts(wsPath string, paths []string) []string {
	relArtifacts := make([]string, 0, len(paths))
	for _, ap := range paths {
		trimmed := strings.TrimSpace(ap)
		if trimmed == "" {
			continue
		}
		if rel, err := filepath.Rel(wsPath, trimmed); err == nil && !strings.HasPrefix(rel, "..") {
			relArtifacts = append(relArtifacts, filepath.ToSlash(rel))
			continue
		}
		relArtifacts = append(relArtifacts, filepath.ToSlash(trimmed))
	}
	return relArtifacts
}

func (a *App) mirrorSavedFeedbackRecords(ctx context.Context, ws store.WorkspaceRecord, storeURI string, saved []reviewstore.ReviewRecord) {
	for _, r := range saved {
		if r.Domain == DomainPalette {
			a.mirrorPaletteFeedbackRecord(ctx, ws, r)
		}
		if a.store == nil || storeURI != reviewstore.DefaultURI {
			continue
		}
		_, _ = a.store.UpsertAssetFeedback(ctx, store.AssetFeedbackRecord{
			WorkspaceSlug: ws.Slug,
			Domain:        r.Domain,
			TargetID:      r.RelAssetID,
			Status:        r.Status,
			Notes:         r.Notes,
			DetailJSON:    r.DetailJSON,
		})
	}
}

func (a *App) mirrorPaletteFeedbackRecord(ctx context.Context, ws store.WorkspaceRecord, r reviewstore.ReviewRecord) {
	if _, _, err := workspace.LoadPalette(ws.Path, r.RelAssetID); err != nil {
		return
	}
	var biomeNotes []palette.FeedbackNote
	if strings.TrimSpace(r.DetailJSON) != "" {
		_ = json.Unmarshal([]byte(r.DetailJSON), &biomeNotes)
	}
	fb := palette.Feedback{
		SchemaVersion: 1,
		PaletteID:     r.RelAssetID,
		UpdatedAt:     r.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		Status:        r.Status,
		Notes:         r.Notes,
		BiomeNotes:    biomeNotes,
	}
	_, _ = workspace.SaveFeedback(ws.Path, fb)
	if a.store == nil {
		return
	}
	notesJSON, _ := json.Marshal(fb.BiomeNotes)
	_, _ = a.store.UpsertFeedback(ctx, store.FeedbackRecord{
		WorkspaceSlug:  ws.Slug,
		PaletteID:      r.RelAssetID,
		Status:         r.Status,
		Notes:          r.Notes,
		BiomeNotesJSON: string(notesJSON),
	})
}
