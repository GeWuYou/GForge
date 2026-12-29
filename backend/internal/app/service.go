// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package app provides unified in-process application services shared across HTTP Studio handlers,
// the gforge CLI, and the JSON-RPC 2.0 MCP server.
package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/GeWuYou/GForge/internal/adapters"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/jobs"
	"github.com/GeWuYou/GForge/internal/plugin"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/selfupdate"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/store/blobstore"
	"github.com/GeWuYou/GForge/internal/store/reviewstore"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// BuildInfo carries compile-time version metadata injected into cmd/gforge.
type BuildInfo struct {
	Version   string
	GitCommit string
	BuildTime string
	StartedAt time.Time
}

// Config configures an App instance.
type Config struct {
	Build                 BuildInfo
	Paths                 daemon.Paths
	StudioBase            string // e.g. http://127.0.0.1:4173
	Store                 store.Store
	Broker                *realtime.Broker
	Watcher               *realtime.HybridWatcher
	IPCClient             *daemon.Client
	InDaemon              bool
	TrustWorkspacePlugins bool
	AllowedWorkspaceRoots []string
	RequestRestart        func()
}

type strictSlugLookupKey struct{}

// WithStrictSlugLookup marks ctx so ResolveWorkspace resolves strictly by registered slug
// without auto-registering CWD directories or mutating SQLite.
func WithStrictSlugLookup(ctx context.Context) context.Context {
	return context.WithValue(ctx, strictSlugLookupKey{}, true)
}

// IsStrictSlugLookup reports whether ctx enforces strict slug-only lookup and HTTP/MCP safety guards.
func IsStrictSlugLookup(ctx context.Context) bool {
	v, _ := ctx.Value(strictSlugLookupKey{}).(bool)
	return v
}

func isStrictSlugLookup(ctx context.Context) bool {
	return IsStrictSlugLookup(ctx)
}

// App coordinates all GForge domain operations across CLI, MCP, and Studio HTTP surfaces.
type App struct {
	build                 BuildInfo
	paths                 daemon.Paths
	studioBase            string
	store                 store.Store
	broker                *realtime.Broker
	watcher               *realtime.HybridWatcher
	jobRunner             *jobs.Runner
	observeCache          *observeCatalogCache
	ipc                   *daemon.Client
	inDaemon              bool
	trustWorkspacePlugins bool
	allowedRoots          []string
	requestRestart        func()

	updateFlightMu sync.Mutex
	updateFlights  map[string]*updateFlight
	updateApplyMu  sync.Mutex
	updateRunner   func(context.Context, selfupdate.Options) (selfupdate.Result, error)
}

// New constructs an App with explicit dependency injection.
func New(cfg Config) *App {
	base := strings.TrimRight(strings.TrimSpace(cfg.StudioBase), "/")
	if base == "" {
		base = fmt.Sprintf("http://%s:%d", daemon.DefaultHost, daemon.DefaultPort)
	}
	ipc := cfg.IPCClient
	if ipc == nil {
		ipc = daemon.NewClient()
	}
	build := cfg.Build
	if strings.TrimSpace(build.Version) == "" {
		build.Version = "dev"
	}
	if build.StartedAt.IsZero() {
		build.StartedAt = time.Now().UTC()
	}
	appInst := &App{
		build:                 build,
		paths:                 cfg.Paths,
		studioBase:            base,
		store:                 cfg.Store,
		broker:                cfg.Broker,
		watcher:               cfg.Watcher,
		observeCache:          newObserveCatalogCache(defaultObserveCacheTTL, nil),
		ipc:                   ipc,
		inDaemon:              cfg.InDaemon,
		trustWorkspacePlugins: cfg.TrustWorkspacePlugins,
		allowedRoots:          append([]string(nil), cfg.AllowedWorkspaceRoots...),
		requestRestart:        cfg.RequestRestart,
		updateFlights:         make(map[string]*updateFlight),
	}
	if cfg.Store != nil {
		appInst.initJobRunner()
	}
	return appInst
}

// Close releases background application resources such as the async job worker pool.
func (a *App) Close() {
	if a.jobRunner != nil {
		a.jobRunner.Close()
	}
}

// Build returns compile-time version and startup metadata.
func (a *App) Build() BuildInfo { return a.build }

// Paths returns resolved local data/state paths.
func (a *App) Paths() daemon.Paths { return a.paths }

// StudioBaseURL resolves the active Studio URL, preferring a live daemon when invoked from CLI/MCP.
func (a *App) StudioBaseURL(ctx context.Context) string {
	if a.inDaemon {
		return a.studioBase
	}
	st := daemon.InspectStatus(ctx, a.paths)
	if st.Running && strings.TrimSpace(st.URL) != "" {
		return strings.TrimRight(st.URL, "/")
	}
	return a.studioBase
}

// PublishTopics notifies in-process SSE subscribers and, in CLI/MCP mode, nudges any live daemon.
func (a *App) PublishTopics(ctx context.Context, topics ...realtime.Topic) {
	a.PublishScoped(ctx, realtime.ScopedScope{}, topics...)
}

// PublishScoped notifies in-process SSE subscribers with optional workspace/domain scope metadata.
func (a *App) PublishScoped(ctx context.Context, scope realtime.ScopedScope, topics ...realtime.Topic) {
	if len(topics) == 0 {
		return
	}
	if a.broker != nil {
		a.broker.PublishScoped(scope, topics...)
	}
	if !a.inDaemon && a.ipc != nil {
		st := daemon.InspectStatus(ctx, a.paths)
		if st.Running && st.URL != "" {
			raw := make([]string, len(topics))
			for i, t := range topics {
				raw[i] = string(t)
			}
			_ = a.ipc.NotifyTopics(ctx, st.URL, raw)
		}
	}
}

// OpenReviewStore opens the active pluggable ReviewStore for a project using strict URI precedence.
func (a *App) OpenReviewStore(ctx context.Context, projectID, wsPath, explicitURI string) (reviewstore.ReviewStore, string, error) {
	if err := validateStoreURIForContext(ctx, explicitURI); err != nil {
		return nil, explicitURI, err
	}
	wsURI := ""
	if cfg, err := workspace.LoadConfig(wsPath); err == nil && cfg.Review != nil {
		wsURI = cfg.Review.Store
	}
	if strings.TrimSpace(explicitURI) == "" && strings.TrimSpace(os.Getenv("GFORGE_REVIEW_STORE")) == "" {
		if err := validateWorkspaceConfigStoreURI(ctx, wsURI); err != nil {
			return nil, wsURI, err
		}
	}
	uri := reviewstore.ResolveURI(reviewstore.ResolveInput{
		ExplicitURI:  explicitURI,
		WorkspaceURI: wsURI,
	})
	rs, err := reviewstore.Open(reviewstore.OpenOptions{
		URI:           uri,
		ProjectID:     projectID,
		WorkspaceRoot: wsPath,
		DataDir:       a.paths.DataDir,
		SQLiteStore:   a.store,
	})
	if err != nil {
		return nil, uri, err
	}
	return rs, rs.URI(), nil
}

// OpenBlobStore opens the active pluggable BlobStore/PreviewStore using strict URI precedence.
func (a *App) OpenBlobStore(ctx context.Context, wsPath, explicitURI string) (blobstore.BlobStore, string, error) {
	if err := validateStoreURIForContext(ctx, explicitURI); err != nil {
		return nil, explicitURI, err
	}
	wsURI := ""
	if cfg, err := workspace.LoadConfig(wsPath); err == nil && cfg.Preview != nil {
		wsURI = cfg.Preview.Store
	}
	if strings.TrimSpace(explicitURI) == "" && strings.TrimSpace(os.Getenv("GFORGE_PREVIEW_STORE")) == "" {
		if err := validateWorkspaceConfigStoreURI(ctx, wsURI); err != nil {
			return nil, wsURI, err
		}
	}
	uri := blobstore.ResolveURI(blobstore.ResolveInput{
		ExplicitURI:  explicitURI,
		WorkspaceURI: wsURI,
	})
	bs, err := blobstore.Open(blobstore.OpenOptions{
		URI:           uri,
		WorkspaceRoot: wsPath,
		DataDir:       a.paths.DataDir,
	})
	if err != nil {
		return nil, uri, err
	}
	return bs, bs.URI(), nil
}

// PutWorkspaceBlob stores preview bytes into the workspace BlobStore and returns its relative URL & metadata.
// When the content-addressed blob already exists, it refreshes mtime and reuses metadata without rewriting bytes.
func (a *App) PutWorkspaceBlob(ctx context.Context, slug, wsPath string, data []byte, filename, mimeType string) (string, blobstore.BlobMeta) {
	bs, _, err := a.OpenBlobStore(ctx, wsPath, "")
	if err != nil {
		return "", blobstore.BlobMeta{}
	}
	sum := sha256.Sum256(data)
	shaHex := hex.EncodeToString(sum[:])
	if meta, exists, statErr := bs.Stat(ctx, shaHex); statErr == nil && exists {
		if ds, ok := bs.(*blobstore.DirStore); ok {
			ds.Touch(meta.SHA256)
		}
		return blobPreviewURL(slug, meta.SHA256, ""), meta
	}
	meta, err := bs.Put(ctx, data, filename, mimeType)
	if err != nil {
		return "", blobstore.BlobMeta{}
	}
	return blobPreviewURL(slug, meta.SHA256, ""), meta
}

func blobPreviewURL(slug, ref, storeURI string) string {
	u := fmt.Sprintf("/api/v1/workspaces/%s/blobs/%s", url.PathEscape(slug), ref)
	if strings.TrimSpace(storeURI) != "" && storeURI != blobstore.DefaultURI {
		u += "?store=" + url.QueryEscape(storeURI)
	}
	return u
}

func headBlobPreviewURL(slug, relPath string) string {
	clean := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(relPath)), "/")
	parts := strings.Split(clean, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return fmt.Sprintf("/api/v1/workspaces/%s/blobs/head/%s", url.PathEscape(slug), strings.Join(parts, "/"))
}

// RelativeStudioPath builds a transport-independent relative Studio route path (cloud-ready seam).
func RelativeStudioPath(slug, domainName, targetID, deliveryID string) string {
	segment := "palette"
	switch domainName {
	case "uichrome":
		segment = "ui-chrome"
	case "sprite":
		segment = "sprites"
	case "audio":
		segment = "audio"
	case "portrait":
		segment = "portraits"
	case "mediaqa":
		segment = "media-qa"
	case "tileset":
		segment = "tilesets"
	case "typography":
		segment = "typography"
	case "recipe":
		segment = "pipeline"
	}
	p := fmt.Sprintf("/w/%s/%s", slug, segment)
	if strings.TrimSpace(targetID) != "" {
		p += "/" + targetID
	}
	if strings.TrimSpace(deliveryID) != "" {
		p += "?delivery=" + deliveryID
	}
	return p
}

// DoctorReport aggregates environment probes and discovered external plugins.
type DoctorReport struct {
	Version    string               `json:"version"`
	GOOS       string               `json:"goos"`
	GOARCH     string               `json:"goarch"`
	CGOEnabled bool                 `json:"cgoEnabled"`
	Tools      []adapters.ToolProbe `json:"tools"`
	Plugins    []plugin.Info        `json:"plugins"`
	CheckedAt  time.Time            `json:"checkedAt"`
}

// Doctor probes installed external tools and discovered gforge-* plugins.
func (a *App) Doctor(ctx context.Context, workspaceSlugOrPath string) DoctorReport {
	return DoctorReport{
		Version:    a.build.Version,
		GOOS:       runtime.GOOS,
		GOARCH:     runtime.GOARCH,
		CGOEnabled: false,
		Tools:      adapters.ProbeTools(ctx),
		Plugins:    a.ListPlugins(ctx, workspaceSlugOrPath),
		CheckedAt:  time.Now().UTC(),
	}
}

// ListPlugins discovers external gforge-<name> plugins, enforcing workspace plugin trust policy.
func (a *App) ListPlugins(ctx context.Context, workspaceSlugOrPath string) []plugin.Info {
	return plugin.DiscoverWithOptions(ctx, plugin.DiscoverOptions{
		ExtraDirs:             a.pluginDirsForWorkspace(ctx, workspaceSlugOrPath),
		TrustRegistryPath:     plugin.DefaultTrustRegistryPath(a.paths.StateDir),
		TrustWorkspacePlugins: a.trustWorkspacePlugins || isTrustWorkspacePlugins(ctx),
	})
}

func (a *App) pluginDirsForWorkspace(ctx context.Context, slugOrPath string) []string {
	trimmed := strings.TrimSpace(slugOrPath)
	if trimmed == "" {
		return nil
	}
	if ws, err := a.ResolveWorkspace(ctx, trimmed); err == nil {
		return []string{filepath.Join(ws.Path, ".gforge", "plugins")}
	}
	if isStrictSlugLookup(ctx) {
		return nil
	}
	if abs, err := filepath.Abs(trimmed); err == nil {
		return []string{filepath.Join(abs, ".gforge", "plugins")}
	}
	return nil
}

// Helper conversions shared across service files.
func assetStudioURL(baseURL, slug, domainName, targetID, deliveryID string) string {
	rel := RelativeStudioPath(slug, domainName, targetID, deliveryID)
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return rel
	}
	return base + rel
}

func paletteStudioURL(baseURL, slug, paletteID, deliveryID string) string {
	return assetStudioURL(baseURL, slug, "palette", paletteID, deliveryID)
}

func uiChromeStudioURL(baseURL, slug, chromeID, deliveryID string) string {
	return assetStudioURL(baseURL, slug, "uichrome", chromeID, deliveryID)
}

func spriteStudioURL(baseURL, slug, spriteID, deliveryID string) string {
	return assetStudioURL(baseURL, slug, "sprite", spriteID, deliveryID)
}

func audioStudioURL(baseURL, slug, packID, deliveryID string) string {
	return assetStudioURL(baseURL, slug, "audio", packID, deliveryID)
}

func portraitStudioURL(baseURL, slug, portraitID, deliveryID string) string {
	return assetStudioURL(baseURL, slug, "portrait", portraitID, deliveryID)
}

func mediaQAStudioURL(baseURL, slug, targetID, deliveryID string) string {
	return assetStudioURL(baseURL, slug, "mediaqa", targetID, deliveryID)
}

// DefaultSamplePalette builds a valid starter palette passing PAL001-PAL004.
func DefaultSamplePalette(id, name string) palette.BiomeThemeSpec {
	return palette.SampleThemeSpec(id, name)
}

// EnsureDomainError wraps unknown errors consistently.
func EnsureDomainError(err error) error {
	if err == nil {
		return nil
	}
	var appErr *domain.AppError
	if ok := asAppError(err, &appErr); ok {
		return appErr
	}
	return err
}

func asAppError(err error, target **domain.AppError) bool {
	return errors.As(err, target)
}

// Unused import anchor for selfupdate used in update_daemon.go.
var _ = selfupdate.DefaultRepo
