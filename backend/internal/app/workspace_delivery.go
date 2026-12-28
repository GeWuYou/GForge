// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/workspace"
)

var nonSlugChars = regexp.MustCompile(`[^a-z0-9-]+`)

// WorkspaceSummary is the rich view of a registered local game workspace.
type WorkspaceSummary struct {
	Slug          string    `json:"slug"`
	Name          string    `json:"name"`
	Path          string    `json:"path"`
	Engine        string    `json:"engine"`
	PaletteCount  int       `json:"paletteCount"`
	UIChromeCount int       `json:"uiChromeCount"`
	SpriteCount   int       `json:"spriteCount"`
	AudioCount    int       `json:"audioCount"`
	PortraitCount int       `json:"portraitCount"`
	MediaQaCount  int       `json:"mediaQaCount"`
	StudioURL     string    `json:"studioUrl"`
	RegisteredAt  time.Time `json:"registeredAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// RegisterWorkspaceInput describes parameters for registering a local workspace.
type RegisterWorkspaceInput struct {
	Path          string
	Slug          string
	Name          string
	Engine        string
	InitIfMissing bool
}

// CreateDeliveryInput describes parameters for recording a clickable delivery link.
type CreateDeliveryInput struct {
	WorkspaceSlug string
	WorkspacePath string
	Domain        string
	TargetID      string
	Title         string
	Summary       string
	ArtifactPaths []string
}

// ListWorkspaces lists all workspaces registered in SQLite along with palette counts.
func (a *App) ListWorkspaces(ctx context.Context) ([]WorkspaceSummary, error) {
	if a.store == nil {
		return []WorkspaceSummary{}, nil
	}
	records, err := a.store.ListWorkspaces(ctx)
	if err != nil {
		return nil, err
	}
	base := a.StudioBaseURL(ctx)
	out := make([]WorkspaceSummary, 0, len(records))
	for _, rec := range records {
		out = append(out, a.summarizeWorkspace(ctx, rec, base))
	}
	return out, nil
}

// GetWorkspace fetches one registered workspace by slug.
func (a *App) GetWorkspace(ctx context.Context, slug string) (WorkspaceSummary, error) {
	if a.store == nil {
		return WorkspaceSummary{}, domain.InvalidInputError("workspace store is not configured", nil)
	}
	rec, err := a.store.GetWorkspace(ctx, slug)
	if err != nil {
		return WorkspaceSummary{}, err
	}
	return a.summarizeWorkspace(ctx, rec, a.StudioBaseURL(ctx)), nil
}

// ResolveWorkspaceBySlug locates a registered workspace strictly by slug without auto-registering
// CWD directories or mutating SQLite, and propagates non-ErrNotFound storage errors.
func (a *App) ResolveWorkspaceBySlug(ctx context.Context, slug string) (store.WorkspaceRecord, error) {
	if a.store == nil {
		return store.WorkspaceRecord{}, domain.InvalidInputError("workspace store is not configured", nil)
	}
	trimmed := strings.TrimSpace(slug)
	if trimmed == "" {
		return store.WorkspaceRecord{}, domain.InvalidInputError("workspace slug is required", nil)
	}
	rec, err := a.store.GetWorkspace(ctx, trimmed)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return store.WorkspaceRecord{}, domain.NotFoundError("workspace not found: "+trimmed, map[string]string{"resource": "workspace", "id": trimmed})
		}
		return store.WorkspaceRecord{}, err
	}
	return rec, nil
}

// ResolveWorkspace locates a registered workspace by slug or filesystem path.
// When ctx carries WithStrictSlugLookup (HTTP requests), only registered slugs are resolved.
func (a *App) ResolveWorkspace(ctx context.Context, slugOrPath string) (store.WorkspaceRecord, error) {
	if a.store == nil {
		return store.WorkspaceRecord{}, domain.InvalidInputError("workspace store is not configured", nil)
	}
	trimmed := strings.TrimSpace(slugOrPath)
	if trimmed == "" {
		return store.WorkspaceRecord{}, domain.InvalidInputError("workspace slug or path is required", nil)
	}
	rec, err := a.store.GetWorkspace(ctx, trimmed)
	if err == nil {
		return rec, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return store.WorkspaceRecord{}, err
	}
	if isStrictSlugLookup(ctx) {
		return store.WorkspaceRecord{}, domain.NotFoundError("workspace not found: "+trimmed, map[string]string{"resource": "workspace", "id": trimmed})
	}
	if rec, ok := a.resolveWorkspaceByDir(ctx, trimmed); ok {
		return rec, nil
	}
	return store.WorkspaceRecord{}, domain.NotFoundError("workspace not found: "+trimmed, map[string]string{"resource": "workspace", "id": trimmed})
}

func (a *App) resolveWorkspaceByDir(ctx context.Context, raw string) (store.WorkspaceRecord, bool) {
	if a.store == nil {
		return store.WorkspaceRecord{}, false
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		return store.WorkspaceRecord{}, false
	}
	if cfgRoot, found := workspace.FindConfigRoot(abs); found {
		abs = cfgRoot
	}
	if rec, err := a.store.GetWorkspaceByPath(ctx, abs); err == nil {
		return rec, true
	}
	info, statErr := os.Stat(abs)
	if statErr != nil || !info.IsDir() {
		return store.WorkspaceRecord{}, false
	}
	summary, regErr := a.RegisterWorkspace(ctx, RegisterWorkspaceInput{Path: abs})
	if regErr != nil {
		return store.WorkspaceRecord{}, false
	}
	rec, err := a.store.GetWorkspace(ctx, summary.Slug)
	return rec, err == nil
}

// RegisterWorkspace validates, optionally initializes, registers, and starts watching a workspace.
func (a *App) RegisterWorkspace(ctx context.Context, in RegisterWorkspaceInput) (WorkspaceSummary, error) {
	if a.store == nil {
		return WorkspaceSummary{}, domain.InvalidInputError("workspace store is not configured", nil)
	}
	rawPath := strings.TrimSpace(in.Path)
	if rawPath == "" {
		return WorkspaceSummary{}, domain.InvalidInputError("workspace path is required", nil)
	}
	absPath, err := filepath.Abs(rawPath)
	if err != nil {
		return WorkspaceSummary{}, domain.InvalidInputError("invalid workspace path", nil)
	}
	info, err := os.Stat(absPath)
	if err != nil || !info.IsDir() {
		return WorkspaceSummary{}, domain.InvalidInputError(fmt.Sprintf("workspace directory not found: %s", absPath), map[string]string{"path": absPath})
	}

	slug, name, engine, err := resolveWorkspaceIdentity(absPath, in)
	if err != nil {
		return WorkspaceSummary{}, err
	}
	rec, err := a.store.UpsertWorkspace(ctx, store.WorkspaceRecord{
		Slug:   slug,
		Name:   name,
		Path:   absPath,
		Engine: engine,
	})
	if err != nil {
		return WorkspaceSummary{}, err
	}
	a.recordProjectCheckout(ctx, rec, absPath)
	if a.watcher != nil {
		_ = a.watcher.Watch(rec.Slug, rec.Path)
	}
	a.PublishScoped(ctx, realtime.ScopedScope{
		WorkspaceSlug: rec.Slug,
		ProjectID:     rec.Slug,
	}, realtime.TopicWorkspace)
	return a.summarizeWorkspace(ctx, rec, a.StudioBaseURL(ctx)), nil
}

func (a *App) recordProjectCheckout(ctx context.Context, rec store.WorkspaceRecord, absPath string) {
	if a.store == nil {
		return
	}
	checkoutID, label, isPrimary := inferCheckoutIdentity(absPath)
	cfg, _ := workspace.LoadConfig(absPath)
	reviewURI := ""
	if cfg.Review != nil {
		reviewURI = cfg.Review.Store
	}
	previewURI := ""
	if cfg.Preview != nil {
		previewURI = cfg.Preview.Store
	}
	_, _ = a.store.UpsertProjectCheckout(ctx, store.ProjectCheckoutRecord{
		ProjectID:       rec.Slug,
		CheckoutID:      checkoutID,
		Label:           label,
		Path:            absPath,
		Branch:          workspace.CurrentGitBranch(ctx, absPath),
		IsActive:        true,
		IsPrimary:       isPrimary,
		ReviewStoreURI:  reviewURI,
		PreviewStoreURI: previewURI,
	})
}

func inferCheckoutIdentity(absPath string) (string, string, bool) {
	slash := filepath.ToSlash(filepath.Clean(absPath))
	if idx := strings.LastIndex(slash, "/.worktrees/"); idx >= 0 {
		slot := strings.Trim(slash[idx+len("/.worktrees/"):], "/")
		if slot != "" {
			id := "wt-" + normalizeSlug(slot)
			return id, "wt/" + slot, false
		}
	}
	return "primary", "primary", true
}

func resolveWorkspaceIdentity(absPath string, in RegisterWorkspaceInput) (string, string, string, error) {
	cfg, cfgErr := workspace.LoadConfig(absPath)
	slug := normalizeSlug(in.Slug)
	name := strings.TrimSpace(in.Name)
	engine := strings.TrimSpace(in.Engine)

	if cfgErr == nil {
		slug = firstNonEmpty(slug, normalizeSlug(cfg.Project.ID), normalizeSlug(filepath.Base(absPath)), "workspace")
		name = firstNonEmpty(name, cfg.Project.Name, filepath.Base(absPath))
		engine = firstNonEmpty(engine, cfg.Project.Engine, "gframework")
		return slug, name, engine, nil
	}

	slug = firstNonEmpty(slug, normalizeSlug(filepath.Base(absPath)), "workspace")
	name = firstNonEmpty(name, filepath.Base(absPath))
	engine = firstNonEmpty(engine, "gframework")
	if in.InitIfMissing {
		if _, initErr := workspace.InitWorkspace(absPath, slug, name, engine); initErr != nil {
			return "", "", "", initErr
		}
	}
	return slug, name, engine, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// DeleteWorkspace unregisters a workspace from daemon SQLite without touching disk files.
func (a *App) DeleteWorkspace(ctx context.Context, slug string) error {
	if a.store == nil {
		return domain.InvalidInputError("workspace store is not configured", nil)
	}
	if err := a.store.DeleteWorkspace(ctx, slug); err != nil {
		return err
	}
	if a.watcher != nil {
		a.watcher.Unwatch(slug)
	}
	a.PublishTopics(ctx, realtime.TopicWorkspace)
	return nil
}

// ListDeliveries returns recent delivery links optionally filtered by workspace slug.
func (a *App) ListDeliveries(ctx context.Context, workspaceSlug string, limit int) ([]store.DeliveryRecord, error) {
	if a.store == nil {
		return []store.DeliveryRecord{}, nil
	}
	if limit <= 0 {
		limit = 50
	}
	return a.store.ListDeliveries(ctx, strings.TrimSpace(workspaceSlug), limit)
}

// CreateDelivery records a delivery and returns a clickable Studio URL.
func (a *App) CreateDelivery(ctx context.Context, in CreateDeliveryInput) (store.DeliveryRecord, error) {
	if a.store == nil {
		return store.DeliveryRecord{}, domain.InvalidInputError("workspace store is not configured", nil)
	}
	dom := strings.TrimSpace(in.Domain)
	if dom == "" {
		dom = "palette"
	}
	if !isValidAssetDomain(dom) {
		return store.DeliveryRecord{}, domain.InvalidInputError("unsupported delivery domain: "+dom, map[string]string{"domain": dom})
	}
	targetID := strings.TrimSpace(in.TargetID)
	if targetID == "" {
		return store.DeliveryRecord{}, domain.InvalidInputError("delivery targetId is required", nil)
	}

	wsSlug := strings.TrimSpace(in.WorkspaceSlug)
	if wsSlug == "" && strings.TrimSpace(in.WorkspacePath) != "" {
		summary, err := a.RegisterWorkspace(ctx, RegisterWorkspaceInput{
			Path:          in.WorkspacePath,
			InitIfMissing: true,
		})
		if err != nil {
			return store.DeliveryRecord{}, err
		}
		wsSlug = summary.Slug
	}
	if wsSlug == "" {
		return store.DeliveryRecord{}, domain.InvalidInputError("workspaceSlug or workspacePath is required", nil)
	}
	wsRec, err := a.store.GetWorkspace(ctx, wsSlug)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return store.DeliveryRecord{}, domain.NotFoundError("workspace not found: "+wsSlug, map[string]string{"resource": "workspace", "id": wsSlug})
		}
		return store.DeliveryRecord{}, err
	}

	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = fmt.Sprintf("%s / %s", wsSlug, targetID)
	}
	deliveryID := ""
	if u, idErr := uuid.NewV7(); idErr == nil {
		deliveryID = u.String()
	}
	relArtifacts := make([]string, 0, len(in.ArtifactPaths))
	for _, ap := range in.ArtifactPaths {
		trimmed := strings.TrimSpace(ap)
		if trimmed == "" {
			continue
		}
		if rel, rErr := filepath.Rel(wsRec.Path, trimmed); rErr == nil && !strings.HasPrefix(rel, "..") {
			relArtifacts = append(relArtifacts, filepath.ToSlash(rel))
		} else {
			relArtifacts = append(relArtifacts, filepath.ToSlash(trimmed))
		}
	}
	// Persist transport-independent relative studioPath; HTTP/CLI callers may resolve against StudioBaseURL.
	created, err := a.store.CreateDelivery(ctx, store.DeliveryRecord{
		ID:            deliveryID,
		WorkspaceSlug: wsSlug,
		Domain:        dom,
		TargetID:      targetID,
		Title:         title,
		Summary:       strings.TrimSpace(in.Summary),
		StudioURL:     RelativeStudioPath(wsSlug, dom, targetID, deliveryID),
		ArtifactPaths: relArtifacts,
	})
	if err != nil {
		return store.DeliveryRecord{}, err
	}
	a.PublishScoped(ctx, realtime.ScopedScope{
		WorkspaceSlug: wsSlug,
		ProjectID:     wsSlug,
		Domain:        dom,
		TargetID:      targetID,
	}, realtime.TopicDelivery)
	return created, nil
}

// AttachAllWorkspacesToWatcher loads registered workspaces from SQLite and starts watching them.
func (a *App) AttachAllWorkspacesToWatcher(ctx context.Context) {
	a.SyncWorkspaceWatchers(ctx)
}

// SyncWorkspaceWatchers reconciles HybridWatcher entries against registered workspaces in SQLite,
// attaching newly CLI-registered workspaces and unwatching removed ones.
func (a *App) SyncWorkspaceWatchers(ctx context.Context) {
	if a.watcher == nil || a.store == nil {
		return
	}
	workspaces, err := a.store.ListWorkspaces(ctx)
	if err != nil {
		return
	}
	active := make(map[string]struct{}, len(workspaces))
	for _, ws := range workspaces {
		active[ws.Slug] = struct{}{}
		_ = a.watcher.Watch(ws.Slug, ws.Path)
	}
	for _, watchedSlug := range a.watcher.WatchedSlugs() {
		if _, ok := active[watchedSlug]; !ok {
			a.watcher.Unwatch(watchedSlug)
		}
	}
}

func (a *App) summarizeWorkspace(ctx context.Context, rec store.WorkspaceRecord, baseURL string) WorkspaceSummary {
	paletteCount := 0
	if items, err := workspace.ListPalettes(rec.Path); err == nil {
		paletteCount = len(items)
	}
	uiChromeCount := 0
	if items, err := workspace.ListUIChromes(rec.Path); err == nil {
		uiChromeCount = len(items)
	}
	spriteCount := 0
	if items, err := workspace.ListSprites(rec.Path); err == nil {
		spriteCount = len(items)
	}
	audioCount := 0
	if items, err := workspace.ListAudioPacks(rec.Path); err == nil {
		audioCount = len(items)
	}
	portraitCount := 0
	if items, err := workspace.ListPortraits(rec.Path); err == nil {
		portraitCount = len(items)
	}
	mediaQaCount := 0
	if items, err := workspace.ListVfxManifests(rec.Path); err == nil {
		mediaQaCount += len(items)
	}
	if items, err := workspace.ListTrailerManifests(rec.Path); err == nil {
		mediaQaCount += len(items)
	}
	if cat, err := a.observeWorkspaceCached(ctx, rec.Path, "", false); err == nil {
		for _, a := range cat.Assets {
			switch a.Domain {
			case DomainPalette:
				paletteCount++
			case DomainUIChrome:
				uiChromeCount++
			case DomainSprite:
				spriteCount++
			case DomainAudio:
				audioCount++
			case DomainPortrait:
				portraitCount++
			case DomainMediaQA:
				mediaQaCount++
			}
		}
	}
	return WorkspaceSummary{
		Slug:          rec.Slug,
		Name:          rec.Name,
		Path:          rec.Path,
		Engine:        rec.Engine,
		PaletteCount:  paletteCount,
		UIChromeCount: uiChromeCount,
		SpriteCount:   spriteCount,
		AudioCount:    audioCount,
		PortraitCount: portraitCount,
		MediaQaCount:  mediaQaCount,
		StudioURL:     paletteStudioURL(baseURL, rec.Slug, "", ""),
		RegisteredAt:  rec.RegisteredAt,
		UpdatedAt:     rec.UpdatedAt,
	}
}

func normalizeSlug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, "_", "-")
	s = nonSlugChars.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 64 {
		s = strings.Trim(s[:64], "-")
	}
	return s
}
