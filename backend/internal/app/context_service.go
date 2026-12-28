// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/store/blobstore"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// WorkspaceContext is a compact (~300-600 token) AI-native project snapshot.
type WorkspaceContext struct {
	ProjectID       string                        `json:"projectId"`
	Name            string                        `json:"name"`
	Engine          string                        `json:"engine"`
	ActiveCheckout  string                        `json:"activeCheckout"`
	Branch          string                        `json:"branch,omitempty"`
	StyleBible      string                        `json:"styleBible,omitempty"`
	Provenance      string                        `json:"provenance,omitempty"`
	Theme           string                        `json:"theme,omitempty"`
	ReviewStoreURI  string                        `json:"reviewStoreUri"`
	PreviewStoreURI string                        `json:"previewStoreUri"`
	StudioPath      string                        `json:"studioPath"`
	StudioURL       string                        `json:"studioUrl"`
	CountsByDomain  map[string]int                `json:"countsByDomain"`
	ReviewSummary   ReviewSummary                 `json:"reviewSummary"`
	StagedBatches   int                           `json:"stagedBatches"`
	Checkouts       []store.ProjectCheckoutRecord `json:"checkouts,omitempty"`
	Warnings        []string                      `json:"warnings,omitempty"`
}

// ObservedAssetView enriches workspace.ObservedAsset with relative preview URLs and review status.
type ObservedAssetView struct {
	workspace.ObservedAsset
	PreviewURL     string `json:"previewUrl"`
	HeadPreviewURL string `json:"headPreviewUrl,omitempty"`
	ReviewStatus   string `json:"reviewStatus"`
	ReviewNotes    string `json:"reviewNotes,omitempty"`
	Stale          bool   `json:"stale,omitempty"`
}

// ObservedCatalogView bundles observed assets and discovery warnings.
type ObservedCatalogView struct {
	Assets   []ObservedAssetView `json:"assets"`
	Warnings []string            `json:"warnings,omitempty"`
}

// StageAssetsInput configures staging candidate files from any path into the configured BlobStore.
type StageAssetsInput struct {
	BatchID         string
	Domain          string
	Title           string
	Origin          string
	Files           []string
	PreviewStoreURI string
	Mode            string // copy | ref
}

// GetWorkspaceContext builds a compact, cached AI-native snapshot of a workspace with zero inline base64.
func (a *App) GetWorkspaceContext(ctx context.Context, slugOrPath, reviewStoreURI, previewStoreURI string) (WorkspaceContext, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return WorkspaceContext{}, err
	}
	cfg, _ := workspace.LoadConfig(ws.Path)
	_, resolvedReviewURI, _ := a.OpenReviewStore(ws.Slug, ws.Path, reviewStoreURI)
	_, resolvedPreviewURI, _ := a.OpenBlobStore(ws.Path, previewStoreURI)

	summary, items, warnings, err := a.computeReviewSummaryAndCounts(ctx, ws, reviewStoreURI)
	if err != nil {
		return WorkspaceContext{}, err
	}
	counts := map[string]int{
		DomainPalette:  0,
		DomainUIChrome: 0,
		DomainSprite:   0,
		DomainAudio:    0,
		DomainPortrait: 0,
		DomainMediaQA:  0,
	}
	for _, it := range items {
		counts[it.Domain]++
	}
	checkouts, _ := a.ListProjectCheckouts(ctx, ws.Slug)
	activeCheckout := "primary"
	for _, c := range checkouts {
		if c.IsActive {
			activeCheckout = c.CheckoutID
			break
		}
	}
	stagedCount := 0
	if batches, bErr := a.ListStagedBatches(ctx, ws.Slug, "", 100); bErr == nil {
		stagedCount = len(batches)
	}
	studioPath := RelativeStudioPath(ws.Slug, DomainPalette, "", "")
	return WorkspaceContext{
		ProjectID:       ws.Slug,
		Name:            ws.Name,
		Engine:          ws.Engine,
		ActiveCheckout:  activeCheckout,
		Branch:          workspace.CurrentGitBranch(ctx, ws.Path),
		StyleBible:      cfg.Project.StyleBible,
		Provenance:      cfg.Project.Provenance,
		Theme:           cfg.Project.Theme,
		ReviewStoreURI:  resolvedReviewURI,
		PreviewStoreURI: resolvedPreviewURI,
		StudioPath:      studioPath,
		StudioURL:       assetStudioURL(a.StudioBaseURL(ctx), ws.Slug, DomainPalette, "", ""),
		CountsByDomain:  counts,
		ReviewSummary:   summary,
		StagedBatches:   stagedCount,
		Checkouts:       checkouts,
		Warnings:        warnings,
	}, nil
}

// ListObservedAssets discovers read-only repo assets declared in gforge.toml v2 and attaches preview URLs & review status.
func (a *App) ListObservedAssets(ctx context.Context, slugOrPath, domainFilter, reviewStoreURI string) (ObservedCatalogView, error) {
	page, err := a.ListObservedAssetsPage(ctx, slugOrPath, ObservedListOptions{
		Domain:         domainFilter,
		ReviewStoreURI: reviewStoreURI,
	})
	if err != nil {
		return ObservedCatalogView{}, err
	}
	return ObservedCatalogView{
		Assets:   page.Assets,
		Warnings: page.Warnings,
	}, nil
}

// ListObservedAssetsPage discovers read-only repo assets with additive search, preset, sort, and pagination.
func (a *App) ListObservedAssetsPage(ctx context.Context, slugOrPath string, opts ObservedListOptions) (ObservedCatalogPage, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return ObservedCatalogPage{}, err
	}
	domFilter := strings.TrimSpace(opts.Domain)
	if domFilter != "" && !isValidAssetDomain(domFilter) {
		return ObservedCatalogPage{}, domain.InvalidInputError("unsupported observed domain filter: "+domFilter, nil)
	}
	if err := validateListQueryOptions(opts.ListQueryOptions); err != nil {
		return ObservedCatalogPage{}, err
	}
	catalog, err := a.observeWorkspaceCached(ctx, ws.Path, domFilter, opts.Refresh)
	if err != nil {
		return ObservedCatalogPage{}, err
	}
	reviewMap := a.loadReviewMap(ctx, ws, opts.ReviewStoreURI)

	entries := make([]observedViewEntry, 0, len(catalog.Assets))
	for _, asset := range catalog.Assets {
		prevURL := blobPreviewURL(ws.Slug, workspace.EncodeRelBlobRef(asset.RelPath), "")
		headURL := ""
		if asset.GitStatus == "modified" {
			headURL = headBlobPreviewURL(ws.Slug, asset.RelPath)
		}
		status := "pending"
		notes := ""
		updatedAt := ""
		stale := false
		if rev, ok := reviewMap[asset.Domain+"\x00"+asset.CanonicalID]; ok {
			if rev.Status != "" {
				status = rev.Status
			}
			notes = rev.Notes
			if !rev.UpdatedAt.IsZero() {
				updatedAt = rev.UpdatedAt.UTC().Format(time.RFC3339)
			}
			if rev.ContentSHA256 != "" && asset.SHA256 != "" && rev.ContentSHA256 != asset.SHA256 {
				stale = true
			}
		}
		entries = append(entries, observedViewEntry{
			view: ObservedAssetView{
				ObservedAsset:  asset,
				PreviewURL:     prevURL,
				HeadPreviewURL: headURL,
				ReviewStatus:   status,
				ReviewNotes:    notes,
				Stale:          stale,
			},
			updatedAt: updatedAt,
		})
	}
	return applyObservedListQuery(entries, catalog.Warnings, opts), nil
}

// OpenWorkspaceBlob opens a seekable stream for either a `rel:<base64url>` workspace asset
// or a content-addressed `<sha256>` preview blob from the pluggable BlobStore.
func (a *App) OpenWorkspaceBlob(ctx context.Context, slugOrPath, ref, storeURI string) (io.ReadSeekCloser, blobstore.BlobMeta, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return nil, blobstore.BlobMeta{}, err
	}
	if relPath, isRel := workspace.DecodeRelBlobRef(ref); isRel {
		resolved, pErr := workspace.ResolveSafePath(ws.Path, relPath)
		if pErr != nil {
			return nil, blobstore.BlobMeta{}, pErr
		}
		info, sErr := os.Stat(resolved)
		if sErr != nil {
			return nil, blobstore.BlobMeta{}, domain.NotFoundError("asset file not found: "+relPath, nil)
		}
		if info.IsDir() {
			return nil, blobstore.BlobMeta{}, domain.InvalidInputError("asset path refers to a directory: "+relPath, nil)
		}
		// #nosec G304 -- resolved is strictly jailed within ws.Path via ResolveSafePath.
		f, oErr := os.Open(resolved)
		if oErr != nil {
			return nil, blobstore.BlobMeta{}, oErr
		}
		var head [512]byte
		n, _ := f.Read(head[:])
		_, _ = f.Seek(0, io.SeekStart)
		etagHash := sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%d", relPath, info.Size(), info.ModTime().UnixNano())))
		return f, blobstore.BlobMeta{
			SHA256:    hex.EncodeToString(etagHash[:]),
			ByteSize:  info.Size(),
			MIMEType:  blobstore.DetectMIME(filepath.Base(relPath), "", head[:n]),
			Filename:  filepath.Base(relPath),
			Mode:      "live",
			CreatedAt: info.ModTime().UTC(),
		}, nil
	}

	bs, _, err := a.OpenBlobStore(ws.Path, storeURI)
	if err != nil {
		return nil, blobstore.BlobMeta{}, err
	}
	return bs.Open(ctx, ref)
}

// StageAssets ingests candidate media files from any local path (worktree, scratch, artifacts)
// into the configured pluggable BlobStore and records a browseable staged batch.
func (a *App) StageAssets(ctx context.Context, slugOrPath string, in StageAssetsInput) (blobstore.StagedBatch, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return blobstore.StagedBatch{}, err
	}
	dom := strings.TrimSpace(in.Domain)
	if dom == "" {
		dom = DomainMediaQA
	}
	if !isValidAssetDomain(dom) {
		return blobstore.StagedBatch{}, domain.InvalidInputError("unsupported stage domain: "+dom, nil)
	}
	if len(in.Files) == 0 {
		return blobstore.StagedBatch{}, domain.InvalidInputError("at least one file path is required for staging", nil)
	}
	mode, err := resolveStageMode(ws.Path, in.Mode)
	if err != nil {
		return blobstore.StagedBatch{}, err
	}
	bs, storeURI, err := a.OpenBlobStore(ws.Path, in.PreviewStoreURI)
	if err != nil {
		return blobstore.StagedBatch{}, err
	}
	batchID := resolveStageBatchID(in.BatchID)
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = fmt.Sprintf("Staged %s batch (%d files)", dom, len(in.Files))
	}
	origin := strings.TrimSpace(in.Origin)
	if origin == "" {
		origin = "staged:" + batchID
	}

	items := make([]blobstore.StagedItem, 0, len(in.Files))
	for i, rawPath := range in.Files {
		item, sErr := stageOneFile(ctx, bs, ws, batchID, storeURI, mode, i, rawPath)
		if sErr != nil {
			return blobstore.StagedBatch{}, sErr
		}
		items = append(items, item)
	}

	batch := blobstore.StagedBatch{
		ID:        batchID,
		ProjectID: ws.Slug,
		Domain:    dom,
		Title:     title,
		Origin:    origin,
		StoreURI:  storeURI,
		Items:     items,
		CreatedAt: time.Now().UTC(),
	}
	if err := a.persistStagedBatch(ctx, batch); err != nil {
		return blobstore.StagedBatch{}, err
	}
	a.PublishScoped(ctx, realtime.ScopedScope{
		WorkspaceSlug: ws.Slug,
		ProjectID:     ws.Slug,
		Domain:        dom,
		TargetID:      batch.ID,
	}, topicForDomain(dom), realtime.TopicDelivery)
	return batch, nil
}

func resolveStageMode(wsPath, explicit string) (string, error) {
	mode := strings.TrimSpace(explicit)
	if mode == "" {
		if cfg, err := workspace.LoadConfig(wsPath); err == nil && cfg.Preview != nil && cfg.Preview.Mode != "" {
			mode = cfg.Preview.Mode
		} else {
			mode = "copy"
		}
	}
	if mode != "copy" && mode != "ref" {
		return "", domain.InvalidInputError("stage mode must be copy or ref", nil)
	}
	return mode, nil
}

func resolveStageBatchID(explicit string) string {
	if id := strings.TrimSpace(explicit); id != "" {
		return id
	}
	if u, err := uuid.NewV7(); err == nil {
		return u.String()
	}
	return fmt.Sprintf("batch-%d", time.Now().UTC().UnixNano())
}

func stageOneFile(ctx context.Context, bs blobstore.BlobStore, ws store.WorkspaceRecord, batchID, storeURI, mode string, idx int, rawPath string) (blobstore.StagedItem, error) {
	abs, err := filepath.Abs(strings.TrimSpace(rawPath))
	if err != nil {
		return blobstore.StagedItem{}, domain.InvalidInputError(fmt.Sprintf("invalid file path %s: %v", rawPath, err), nil)
	}
	info, statErr := os.Stat(abs)
	if statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return blobstore.StagedItem{}, domain.NotFoundError("stage file not found: "+rawPath, nil)
		}
		return blobstore.StagedItem{}, domain.InvalidInputError(fmt.Sprintf("invalid stage file %s: %v", rawPath, statErr), nil)
	}
	if info.IsDir() {
		return blobstore.StagedItem{}, domain.InvalidInputError("stage path must be a file, not a directory: "+rawPath, nil)
	}
	var meta blobstore.BlobMeta
	if mode == "ref" {
		meta, err = bs.PutRef(ctx, abs, filepath.Base(abs), "")
	} else {
		// #nosec G304 -- explicit caller-supplied file path for staging into BlobStore.
		raw, rErr := os.ReadFile(abs)
		if rErr != nil {
			if errors.Is(rErr, os.ErrNotExist) {
				return blobstore.StagedItem{}, domain.NotFoundError("stage file not found: "+rawPath, nil)
			}
			return blobstore.StagedItem{}, domain.InvalidInputError(fmt.Sprintf("read %s: %v", rawPath, rErr), nil)
		}
		meta, err = bs.Put(ctx, raw, filepath.Base(abs), "")
	}
	if err != nil {
		return blobstore.StagedItem{}, err
	}
	relPath := filepath.Base(abs)
	if rel, rErr := filepath.Rel(ws.Path, abs); rErr == nil && !strings.HasPrefix(rel, "..") {
		relPath = filepath.ToSlash(rel)
	}
	return blobstore.StagedItem{
		ID:         fmt.Sprintf("staged:%s/%02d-%s", batchID, idx+1, filepath.Base(abs)),
		Name:       filepath.Base(abs),
		RelPath:    relPath,
		SHA256:     meta.SHA256,
		ByteSize:   meta.ByteSize,
		MIMEType:   meta.MIMEType,
		Mode:       meta.Mode,
		PreviewURL: blobPreviewURL(ws.Slug, meta.SHA256, storeURI),
	}, nil
}

func (a *App) persistStagedBatch(ctx context.Context, batch blobstore.StagedBatch) error {
	if a.store == nil {
		return nil
	}
	manifestRaw, _ := json.Marshal(batch)
	_, err := a.store.UpsertStagedBatch(ctx, store.StagedBatchRecord{
		ID:           batch.ID,
		ProjectID:    batch.ProjectID,
		Domain:       batch.Domain,
		Title:        batch.Title,
		Origin:       batch.Origin,
		StoreURI:     batch.StoreURI,
		ManifestJSON: string(manifestRaw),
		CreatedAt:    batch.CreatedAt,
	})
	return err
}

// ListStagedBatches returns staged candidate preview batches for a workspace.
func (a *App) ListStagedBatches(ctx context.Context, slugOrPath, domainFilter string, limit int) ([]blobstore.StagedBatch, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return nil, err
	}
	if a.store == nil {
		return []blobstore.StagedBatch{}, nil
	}
	recs, err := a.store.ListStagedBatches(ctx, ws.Slug, strings.TrimSpace(domainFilter), limit)
	if err != nil {
		return nil, err
	}
	out := make([]blobstore.StagedBatch, 0, len(recs))
	for _, r := range recs {
		var batch blobstore.StagedBatch
		if json.Unmarshal([]byte(r.ManifestJSON), &batch) == nil {
			out = append(out, batch)
		}
	}
	return out, nil
}

// ListProjectCheckouts returns all valid checkouts/worktrees for a project, auto-pruning vanished directories.
func (a *App) ListProjectCheckouts(ctx context.Context, slugOrPath string) ([]store.ProjectCheckoutRecord, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return nil, err
	}
	if a.store == nil {
		return nil, nil
	}
	recs, err := a.store.ListProjectCheckouts(ctx, ws.Slug)
	if err != nil {
		return nil, err
	}
	valid := make([]store.ProjectCheckoutRecord, 0, len(recs))
	for _, r := range recs {
		if info, sErr := os.Stat(r.Path); sErr != nil || !info.IsDir() {
			_ = a.store.DeleteProjectCheckout(ctx, ws.Slug, r.CheckoutID)
			continue
		}
		if b := workspace.CurrentGitBranch(ctx, r.Path); b != "" {
			r.Branch = b
		}
		valid = append(valid, r)
	}
	if len(valid) == 0 {
		// Ensure primary workspace checkout always has a record.
		rec, uErr := a.store.UpsertProjectCheckout(ctx, store.ProjectCheckoutRecord{
			ProjectID:  ws.Slug,
			CheckoutID: "primary",
			Label:      "primary",
			Path:       ws.Path,
			Branch:     workspace.CurrentGitBranch(ctx, ws.Path),
			IsActive:   true,
			IsPrimary:  true,
		})
		if uErr == nil {
			valid = append(valid, rec)
		}
	}
	return valid, nil
}

// ActivateProjectCheckout switches the active checkout/worktree for a logical project and updates watchers.
func (a *App) ActivateProjectCheckout(ctx context.Context, slugOrPath, checkoutID string) (store.ProjectCheckoutRecord, error) {
	if a.store == nil {
		return store.ProjectCheckoutRecord{}, domain.InvalidInputError("workspace store is not configured", nil)
	}
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return store.ProjectCheckoutRecord{}, err
	}
	rec, err := a.store.ActivateProjectCheckout(ctx, ws.Slug, strings.TrimSpace(checkoutID))
	if err != nil {
		return store.ProjectCheckoutRecord{}, err
	}
	if a.watcher != nil {
		_ = a.watcher.Watch(ws.Slug, rec.Path)
	}
	a.InvalidateObserveCache(ws.Path)
	a.InvalidateObserveCache(rec.Path)
	a.PublishScoped(ctx, realtime.ScopedScope{
		WorkspaceSlug: ws.Slug,
		ProjectID:     ws.Slug,
		CheckoutID:    rec.CheckoutID,
	}, realtime.TopicWorkspace)
	return rec, nil
}
