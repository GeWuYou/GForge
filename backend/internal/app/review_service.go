// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/store/reviewstore"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// Asset domain identifiers shared across reviews, deliveries, and audit runs.
const (
	DomainPalette    = "palette"
	DomainUIChrome   = "uichrome"
	DomainSprite     = "sprite"
	DomainAudio      = "audio"
	DomainPortrait   = "portrait"
	DomainMediaQA    = "mediaqa"
	DomainTileset    = "tileset"
	DomainTypography = "typography"
)

// AssetFeedback represents unified human review feedback for any asset domain.
type AssetFeedback struct {
	Domain        string                         `json:"domain"`
	TargetID      string                         `json:"targetId"`
	Status        string                         `json:"status"`
	Notes         string                         `json:"notes,omitempty"`
	DetailJSON    string                         `json:"detailJson,omitempty"`
	ContentSHA256 string                         `json:"contentSha256,omitempty"`
	Origin        string                         `json:"origin,omitempty"`
	SubTarget     map[string]any                 `json:"subTarget,omitempty"`
	Annotations   []reviewstore.ReviewAnnotation `json:"annotations,omitempty"`
	StoreURI      string                         `json:"storeUri,omitempty"`
	UpdatedAt     string                         `json:"updatedAt"`
}

// ReviewItem aggregates status, audit outcome, preview URL, git diff status, and deep-link for any asset.
type ReviewItem struct {
	Domain         string                         `json:"domain"`
	TargetID       string                         `json:"targetId"`
	Name           string                         `json:"name"`
	RelPath        string                         `json:"relPath,omitempty"`
	Kind           string                         `json:"kind,omitempty"`
	Status         string                         `json:"status"`
	Notes          string                         `json:"notes,omitempty"`
	AuditPassed    bool                           `json:"auditPassed"`
	FailCount      int                            `json:"failCount"`
	ContentSHA256  string                         `json:"contentSha256,omitempty"`
	Stale          bool                           `json:"stale,omitempty"`
	GitStatus      string                         `json:"gitStatus,omitempty"`
	Origin         string                         `json:"origin,omitempty"`
	PreviewURL     string                         `json:"previewUrl,omitempty"`
	HeadPreviewURL string                         `json:"headPreviewUrl,omitempty"`
	MIMEType       string                         `json:"mimeType,omitempty"`
	SubTarget      map[string]any                 `json:"subTarget,omitempty"`
	Annotations    []reviewstore.ReviewAnnotation `json:"annotations,omitempty"`
	StoreURI       string                         `json:"storeUri,omitempty"`
	StudioPath     string                         `json:"studioPath,omitempty"`
	StudioURL      string                         `json:"studioUrl"`
	UpdatedAt      string                         `json:"updatedAt"`
}

// ReviewSummary provides fast aggregate review counts for sidebar badges and AI context snapshots.
type ReviewSummary struct {
	Total         int    `json:"total"`
	Pending       int    `json:"pending"`
	Approved      int    `json:"approved"`
	Revise        int    `json:"revise"`
	Dropped       int    `json:"dropped"`
	FailedGates   int    `json:"failedGates"`
	ChangedVsHead int    `json:"changedVsHead"`
	Stale         int    `json:"stale"`
	StoreURI      string `json:"storeUri"`
}

// ReviewListOptions configures filtering and pluggable store selection for review queries.
type ReviewListOptions struct {
	Domain         string
	Status         string
	ChangedOnly    bool
	FailedOnly     bool
	ReviewStoreURI string
	ListQueryOptions
}

// SaveFeedbackOptions configures optional structured anchors, policy override, and pluggable review store target.
type SaveFeedbackOptions struct {
	ContentSHA256          string
	Origin                 string
	SubTarget              map[string]any
	ReviewStoreURI         string
	ForceApprove           bool
	BlockApproveOnGateFail *bool
}

// BatchFeedbackItem describes one verdict inside a batch update request.
type BatchFeedbackItem struct {
	Domain        string         `json:"domain"`
	TargetID      string         `json:"targetId"`
	Status        string         `json:"status"`
	Notes         string         `json:"notes,omitempty"`
	DetailJSON    string         `json:"detailJson,omitempty"`
	ContentSHA256 string         `json:"contentSha256,omitempty"`
	Origin        string         `json:"origin,omitempty"`
	SubTarget     map[string]any `json:"subTarget,omitempty"`
	Force         bool           `json:"force,omitempty"`
}

// ListWorkspaceReviews aggregates managed, observed, and staged assets into a fast cached review queue.
func (a *App) ListWorkspaceReviews(ctx context.Context, slugOrPath, domainFilter, statusFilter string) ([]ReviewItem, error) {
	return a.ListWorkspaceReviewsWithOptions(ctx, slugOrPath, ReviewListOptions{
		Domain: domainFilter,
		Status: statusFilter,
	})
}

// ListWorkspaceReviewsWithOptions lists workspace reviews with git-diff, failure, and custom ReviewStore filters.
func (a *App) ListWorkspaceReviewsWithOptions(ctx context.Context, slugOrPath string, opts ReviewListOptions) ([]ReviewItem, error) {
	page, err := a.ListWorkspaceReviewsPage(ctx, slugOrPath, opts)
	if err != nil {
		return nil, err
	}
	return page.Reviews, nil
}

// ListWorkspaceReviewsPage lists workspace reviews with additive search, preset, sort, pagination, and preset counts.
func (a *App) ListWorkspaceReviewsPage(ctx context.Context, slugOrPath string, opts ReviewListOptions) (ReviewListPage, error) {
	if err := validateStoreURIForContext(ctx, opts.ReviewStoreURI); err != nil {
		return ReviewListPage{}, err
	}
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return ReviewListPage{}, err
	}
	domFilter := strings.TrimSpace(opts.Domain)
	if domFilter != "" && !isValidAssetDomain(domFilter) {
		return ReviewListPage{}, domain.InvalidInputError("unsupported review domain filter: "+domFilter, nil)
	}
	stFilter := strings.TrimSpace(opts.Status)
	if stFilter != "" && !isValidReviewStatus(stFilter) {
		return ReviewListPage{}, domain.InvalidInputError("unsupported review status filter: "+stFilter, nil)
	}
	if err := validateListQueryOptions(opts.ListQueryOptions); err != nil {
		return ReviewListPage{}, err
	}

	_, items, _, err := a.collectAllWorkspaceReviewItems(ctx, ws, domFilter, opts.ReviewStoreURI, opts.Refresh)
	if err != nil {
		return ReviewListPage{}, err
	}
	return applyReviewListQuery(items, opts), nil
}

// GetWorkspaceReviewSummary returns lightweight aggregate review counts for sidebar badges and context digests.
func (a *App) GetWorkspaceReviewSummary(ctx context.Context, slugOrPath, reviewStoreURI string) (ReviewSummary, error) {
	if err := validateStoreURIForContext(ctx, reviewStoreURI); err != nil {
		return ReviewSummary{}, err
	}
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return ReviewSummary{}, err
	}
	summary, _, _, err := a.computeReviewSummaryAndCounts(ctx, ws, reviewStoreURI)
	return summary, err
}

func (a *App) computeReviewSummaryAndCounts(ctx context.Context, ws store.WorkspaceRecord, reviewStoreURI string) (ReviewSummary, []ReviewItem, []string, error) {
	storeURI, items, warnings, err := a.collectAllWorkspaceReviewItems(ctx, ws, "", reviewStoreURI, false)
	if err != nil {
		return ReviewSummary{}, nil, nil, err
	}
	sum := ReviewSummary{Total: len(items), StoreURI: storeURI}
	for _, it := range items {
		switch it.Status {
		case palette.FeedbackApproved:
			sum.Approved++
		case palette.FeedbackRevise:
			sum.Revise++
		case palette.FeedbackDropped:
			sum.Dropped++
		default:
			sum.Pending++
		}
		if !it.AuditPassed || it.FailCount > 0 {
			sum.FailedGates++
		}
		if it.GitStatus != "" && it.GitStatus != "clean" {
			sum.ChangedVsHead++
		}
		if it.Stale {
			sum.Stale++
		}
	}
	return sum, items, warnings, nil
}

func (a *App) collectAllWorkspaceReviewItems(ctx context.Context, ws store.WorkspaceRecord, domFilter, reviewStoreURI string, forceRefresh bool) (string, []ReviewItem, []string, error) {
	_, resolvedStoreURI, err := a.OpenReviewStore(ctx, ws.Slug, ws.Path, reviewStoreURI)
	if err != nil {
		return "", nil, nil, err
	}
	revMap := a.loadReviewMap(ctx, ws, reviewStoreURI)
	base := a.StudioBaseURL(ctx)

	items := make([]ReviewItem, 0)
	seen := make(map[string]struct{})
	appendUnique := func(batch []ReviewItem) {
		for _, it := range batch {
			k := it.Domain + "\x00" + it.TargetID
			if _, dup := seen[k]; dup {
				continue
			}
			seen[k] = struct{}{}
			items = append(items, it)
		}
	}

	var warnings []string
	if domFilter == "" || domFilter == DomainPalette {
		batch, w := a.collectPaletteReviewsCached(ctx, ws, base, revMap, resolvedStoreURI)
		appendUnique(batch)
		warnings = append(warnings, w...)
	}
	if domFilter == "" || domFilter == DomainUIChrome {
		batch, w := a.collectUIChromeReviewsCached(ctx, ws, base, revMap, resolvedStoreURI)
		appendUnique(batch)
		warnings = append(warnings, w...)
	}
	if domFilter == "" || domFilter == DomainSprite {
		batch, w := a.collectSpriteReviewsCached(ctx, ws, base, revMap, resolvedStoreURI)
		appendUnique(batch)
		warnings = append(warnings, w...)
	}
	if domFilter == "" || domFilter == DomainAudio {
		batch, w := a.collectAudioReviewsCached(ctx, ws, base, revMap, resolvedStoreURI)
		appendUnique(batch)
		warnings = append(warnings, w...)
	}
	if domFilter == "" || domFilter == DomainPortrait {
		batch, w := a.collectPortraitReviewsCached(ctx, ws, base, revMap, resolvedStoreURI)
		appendUnique(batch)
		warnings = append(warnings, w...)
	}
	if domFilter == "" || domFilter == DomainMediaQA {
		batch, w := a.collectMediaQAReviewsCached(ctx, ws, base, revMap, resolvedStoreURI)
		appendUnique(batch)
		warnings = append(warnings, w...)
	}

	obsItems, obsWarnings := a.collectObservedAndStagedReviews(ctx, ws, domFilter, base, resolvedStoreURI, revMap, forceRefresh)
	appendUnique(obsItems)
	warnings = append(warnings, obsWarnings...)
	annByTarget := a.loadAnnotationsByTarget(ctx, ws.Slug, domFilter)
	for i := range items {
		k := items[i].Domain + "\x00" + items[i].TargetID
		if anns := annByTarget[k]; len(anns) > 0 {
			items[i].Annotations = anns
		} else if rev, ok := revMap[k]; ok && len(rev.Annotations) > 0 {
			items[i].Annotations = rev.Annotations
		}
	}
	return resolvedStoreURI, items, warnings, nil
}

// SaveAssetFeedback saves human review feedback for any supported asset domain.
func (a *App) SaveAssetFeedback(ctx context.Context, slugOrPath, domainName, targetID, status, notes, detailJSON string) (AssetFeedback, error) {
	return a.SaveAssetFeedbackWithOptions(ctx, slugOrPath, domainName, targetID, status, notes, detailJSON, SaveFeedbackOptions{})
}

// SaveAssetFeedbackWithOptions persists structured review feedback to the active pluggable ReviewStore.
func (a *App) SaveAssetFeedbackWithOptions(ctx context.Context, slugOrPath, domainName, targetID, status, notes, detailJSON string, opts SaveFeedbackOptions) (AssetFeedback, error) {
	dom := strings.TrimSpace(domainName)
	if !isValidAssetDomain(dom) {
		return AssetFeedback{}, domain.InvalidInputError("unsupported review domain: "+dom, nil)
	}
	tid := strings.TrimSpace(targetID)
	if tid == "" {
		return AssetFeedback{}, domain.InvalidInputError("review targetId is required", nil)
	}
	st := strings.TrimSpace(status)
	if st == "" {
		st = palette.FeedbackPending
	}
	if !isValidReviewStatus(st) {
		return AssetFeedback{}, domain.InvalidInputError("unsupported review status: "+st, nil)
	}
	if err := validateStoreURIForContext(ctx, opts.ReviewStoreURI); err != nil {
		return AssetFeedback{}, err
	}

	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return AssetFeedback{}, err
	}
	if err := a.enforceApprovalPolicyGate(ctx, ws, dom, tid, st, opts.ForceApprove, opts.BlockApproveOnGateFail); err != nil {
		return AssetFeedback{}, err
	}

	// Keep palette feedback disk JSON in sync when saving a managed palette.
	if dom == DomainPalette {
		if _, _, pErr := workspace.LoadPalette(ws.Path, tid); pErr == nil {
			var biomeNotes []palette.FeedbackNote
			if strings.TrimSpace(detailJSON) != "" {
				_ = json.Unmarshal([]byte(detailJSON), &biomeNotes)
			}
			_, _ = a.SavePaletteFeedback(ctx, slugOrPath, tid, palette.Feedback{
				Status:     st,
				Notes:      notes,
				BiomeNotes: biomeNotes,
			})
		}
	}

	rs, storeURI, err := a.OpenReviewStore(ctx, ws.Slug, ws.Path, opts.ReviewStoreURI)
	if err != nil {
		return AssetFeedback{}, err
	}
	var existingAnns []reviewstore.ReviewAnnotation
	if prev, hasPrev, _ := rs.Get(ctx, ws.Slug, dom, tid); hasPrev {
		existingAnns = prev.Annotations
	}
	rec, err := rs.Upsert(ctx, reviewstore.ReviewRecord{
		ProjectID:     ws.Slug,
		Domain:        dom,
		RelAssetID:    tid,
		ContentSHA256: strings.TrimSpace(opts.ContentSHA256),
		Status:        st,
		Notes:         notes,
		Origin:        strings.TrimSpace(opts.Origin),
		SubTarget:     opts.SubTarget,
		Annotations:   existingAnns,
		DetailJSON:    detailJSON,
		UpdatedAt:     time.Now().UTC(),
	})
	if err != nil {
		return AssetFeedback{}, err
	}

	// Also mirror into legacy SQLite index when using default local store for compatibility.
	if a.store != nil && storeURI == reviewstore.DefaultURI {
		_, _ = a.store.UpsertAssetFeedback(ctx, store.AssetFeedbackRecord{
			WorkspaceSlug: ws.Slug,
			Domain:        dom,
			TargetID:      tid,
			Status:        st,
			Notes:         notes,
			DetailJSON:    detailJSON,
		})
	}

	a.PublishScoped(ctx, realtime.ScopedScope{
		WorkspaceSlug: ws.Slug,
		ProjectID:     ws.Slug,
		Domain:        dom,
		TargetID:      tid,
	}, topicForDomain(dom), realtime.TopicDelivery)

	return AssetFeedback{
		Domain:        dom,
		TargetID:      tid,
		Status:        rec.Status,
		Notes:         rec.Notes,
		DetailJSON:    rec.DetailJSON,
		ContentSHA256: rec.ContentSHA256,
		Origin:        rec.Origin,
		SubTarget:     rec.SubTarget,
		Annotations:   rec.Annotations,
		StoreURI:      storeURI,
		UpdatedAt:     rec.UpdatedAt.UTC().Format(time.RFC3339),
	}, nil
}

// BatchSaveAssetFeedback persists multiple review verdicts in one atomic store operation.
func (a *App) BatchSaveAssetFeedback(ctx context.Context, slugOrPath string, items []BatchFeedbackItem, reviewStoreURI string) ([]AssetFeedback, error) {
	if err := validateStoreURIForContext(ctx, reviewStoreURI); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return []AssetFeedback{}, nil
	}
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return nil, err
	}
	rs, storeURI, err := a.OpenReviewStore(ctx, ws.Slug, ws.Path, reviewStoreURI)
	if err != nil {
		return nil, err
	}
	recs := make([]reviewstore.ReviewRecord, 0, len(items))
	topicsSet := map[realtime.Topic]struct{}{realtime.TopicDelivery: {}}
	now := time.Now().UTC()
	for _, it := range items {
		dom := strings.TrimSpace(it.Domain)
		if !isValidAssetDomain(dom) {
			return nil, domain.InvalidInputError("unsupported review domain: "+dom, nil)
		}
		tid := strings.TrimSpace(it.TargetID)
		if tid == "" {
			return nil, domain.InvalidInputError("review targetId is required", nil)
		}
		st := strings.TrimSpace(it.Status)
		if st == "" {
			st = palette.FeedbackPending
		}
		if !isValidReviewStatus(st) {
			return nil, domain.InvalidInputError("unsupported review status: "+st, nil)
		}
		if err := a.enforceApprovalPolicyGate(ctx, ws, dom, tid, st, it.Force, nil); err != nil {
			return nil, err
		}
		recs = append(recs, reviewstore.ReviewRecord{
			ProjectID:     ws.Slug,
			Domain:        dom,
			RelAssetID:    tid,
			ContentSHA256: strings.TrimSpace(it.ContentSHA256),
			Status:        st,
			Notes:         it.Notes,
			Origin:        strings.TrimSpace(it.Origin),
			SubTarget:     it.SubTarget,
			DetailJSON:    it.DetailJSON,
			UpdatedAt:     now,
		})
		topicsSet[topicForDomain(dom)] = struct{}{}
	}

	saved, err := rs.BatchUpsert(ctx, recs)
	if err != nil {
		return nil, err
	}
	a.mirrorSavedFeedbackRecords(ctx, ws, storeURI, saved)
	out := make([]AssetFeedback, 0, len(saved))
	for _, r := range saved {
		out = append(out, AssetFeedback{
			Domain:        r.Domain,
			TargetID:      r.RelAssetID,
			Status:        r.Status,
			Notes:         r.Notes,
			DetailJSON:    r.DetailJSON,
			ContentSHA256: r.ContentSHA256,
			Origin:        r.Origin,
			SubTarget:     r.SubTarget,
			StoreURI:      storeURI,
			UpdatedAt:     r.UpdatedAt.UTC().Format(time.RFC3339),
		})
	}
	topics := make([]realtime.Topic, 0, len(topicsSet))
	for t := range topicsSet {
		topics = append(topics, t)
	}
	a.PublishScoped(ctx, realtime.ScopedScope{
		WorkspaceSlug: ws.Slug,
		ProjectID:     ws.Slug,
	}, topics...)
	return out, nil
}
