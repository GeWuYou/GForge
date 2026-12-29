// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/audio"
	"github.com/GeWuYou/GForge/internal/domain/mediaqa"
	"github.com/GeWuYou/GForge/internal/domain/palette"
	"github.com/GeWuYou/GForge/internal/domain/portrait"
	"github.com/GeWuYou/GForge/internal/domain/uichrome"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/store/reviewstore"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// AddAnnotationInput describes a new spatial, timecode, frame, or biome review annotation.
type AddAnnotationInput struct {
	Author         string
	Kind           string // pin | rect | timecode | frame | biome
	Coords         *reviewstore.AnnotationCoords
	RangeMs        []float64
	Frame          *int
	Biome          string
	Body           string
	ReviewStoreURI string
}

// ReplyAnnotationInput describes a threaded reply under an existing review annotation.
type ReplyAnnotationInput struct {
	Author         string
	Body           string
	ReviewStoreURI string
}

// AddReviewAnnotation creates a typed annotation on an asset review and syncs it to SQLite and ReviewStore.
func (a *App) AddReviewAnnotation(ctx context.Context, slugOrPath, domainName, targetID string, in AddAnnotationInput) (reviewstore.ReviewAnnotation, error) {
	dom := strings.TrimSpace(domainName)
	if !isValidAssetDomain(dom) {
		return reviewstore.ReviewAnnotation{}, domain.InvalidInputError("unsupported review domain: "+dom, nil)
	}
	tid := strings.TrimSpace(targetID)
	if tid == "" {
		return reviewstore.ReviewAnnotation{}, domain.InvalidInputError("review targetId is required", nil)
	}
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if !isValidAnnotationKind(kind) {
		return reviewstore.ReviewAnnotation{}, domain.InvalidInputError("unsupported annotation kind: "+in.Kind, nil)
	}
	body := strings.TrimSpace(in.Body)
	if body == "" {
		return reviewstore.ReviewAnnotation{}, domain.InvalidInputError("annotation body is required", nil)
	}
	if len(in.RangeMs) > 0 && len(in.RangeMs) != 2 {
		return reviewstore.ReviewAnnotation{}, domain.InvalidInputError("rangeMs must contain exactly 2 timestamps [startMs, endMs]", nil)
	}
	if err := validateStoreURIForContext(ctx, in.ReviewStoreURI); err != nil {
		return reviewstore.ReviewAnnotation{}, err
	}

	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return reviewstore.ReviewAnnotation{}, err
	}
	author := strings.TrimSpace(in.Author)
	if author == "" {
		author = "reviewer"
	}
	now := time.Now().UTC()
	id := newAnnotationID()
	ann := reviewstore.ReviewAnnotation{
		ID:        id,
		Author:    author,
		Kind:      kind,
		Coords:    in.Coords,
		RangeMs:   in.RangeMs,
		Frame:     in.Frame,
		Biome:     strings.TrimSpace(in.Biome),
		Body:      body,
		Resolved:  false,
		CreatedAt: now,
		Replies:   []reviewstore.ReviewReply{},
	}

	if a.store != nil {
		coordsJSON, rangeJSON := marshalAnnotationAnchors(ann.Coords, ann.RangeMs)
		if _, err := a.store.CreateReviewAnnotation(ctx, store.ReviewAnnotationRecord{
			ID:            ann.ID,
			WorkspaceSlug: ws.Slug,
			Domain:        dom,
			TargetID:      tid,
			Author:        ann.Author,
			Kind:          ann.Kind,
			CoordsJSON:    coordsJSON,
			RangeMsJSON:   rangeJSON,
			Frame:         ann.Frame,
			Biome:         ann.Biome,
			Body:          ann.Body,
			Resolved:      false,
			CreatedAt:     now,
			UpdatedAt:     now,
		}); err != nil {
			return reviewstore.ReviewAnnotation{}, err
		}
	}

	a.syncAnnotationToReviewStore(ctx, ws, dom, tid, in.ReviewStoreURI, func(existing []reviewstore.ReviewAnnotation) []reviewstore.ReviewAnnotation {
		return append(existing, ann)
	})
	a.PublishScoped(ctx, realtime.ScopedScope{
		WorkspaceSlug: ws.Slug, ProjectID: ws.Slug, Domain: dom, TargetID: tid,
	}, topicForDomain(dom), realtime.TopicDelivery)
	return ann, nil
}

// ReplyReviewAnnotation appends a threaded reply under an existing review annotation.
func (a *App) ReplyReviewAnnotation(ctx context.Context, slugOrPath, domainName, targetID, annotationID string, in ReplyAnnotationInput) (reviewstore.ReviewReply, error) {
	dom := strings.TrimSpace(domainName)
	if !isValidAssetDomain(dom) {
		return reviewstore.ReviewReply{}, domain.InvalidInputError("unsupported review domain: "+dom, nil)
	}
	tid := strings.TrimSpace(targetID)
	aid := strings.TrimSpace(annotationID)
	body := strings.TrimSpace(in.Body)
	if tid == "" || aid == "" || body == "" {
		return reviewstore.ReviewReply{}, domain.InvalidInputError("targetId, annotationId, and reply body are required", nil)
	}
	if err := validateStoreURIForContext(ctx, in.ReviewStoreURI); err != nil {
		return reviewstore.ReviewReply{}, err
	}
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return reviewstore.ReviewReply{}, err
	}
	author := strings.TrimSpace(in.Author)
	if author == "" {
		author = "reviewer"
	}
	now := time.Now().UTC()
	reply := reviewstore.ReviewReply{
		ID:        newAnnotationID(),
		Author:    author,
		Body:      body,
		CreatedAt: now,
	}

	if a.store != nil {
		if _, err := a.store.GetReviewAnnotation(ctx, aid); err != nil {
			return reviewstore.ReviewReply{}, err
		}
		if _, err := a.store.CreateReviewReply(ctx, store.ReviewReplyRecord{
			ID:           reply.ID,
			AnnotationID: aid,
			Author:       reply.Author,
			Body:         reply.Body,
			CreatedAt:    now,
		}); err != nil {
			return reviewstore.ReviewReply{}, err
		}
	}

	a.syncAnnotationToReviewStore(ctx, ws, dom, tid, in.ReviewStoreURI, func(existing []reviewstore.ReviewAnnotation) []reviewstore.ReviewAnnotation {
		for i := range existing {
			if existing[i].ID == aid {
				existing[i].Replies = append(existing[i].Replies, reply)
			}
		}
		return existing
	})
	a.PublishScoped(ctx, realtime.ScopedScope{
		WorkspaceSlug: ws.Slug, ProjectID: ws.Slug, Domain: dom, TargetID: tid,
	}, topicForDomain(dom), realtime.TopicDelivery)
	return reply, nil
}

// ResolveReviewAnnotation marks an annotation resolved or unresolved.
func (a *App) ResolveReviewAnnotation(ctx context.Context, slugOrPath, domainName, targetID, annotationID string, resolved bool, reviewStoreURI string) (reviewstore.ReviewAnnotation, error) {
	dom := strings.TrimSpace(domainName)
	if !isValidAssetDomain(dom) {
		return reviewstore.ReviewAnnotation{}, domain.InvalidInputError("unsupported review domain: "+dom, nil)
	}
	tid := strings.TrimSpace(targetID)
	aid := strings.TrimSpace(annotationID)
	if tid == "" || aid == "" {
		return reviewstore.ReviewAnnotation{}, domain.InvalidInputError("targetId and annotationId are required", nil)
	}
	if err := validateStoreURIForContext(ctx, reviewStoreURI); err != nil {
		return reviewstore.ReviewAnnotation{}, err
	}
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return reviewstore.ReviewAnnotation{}, err
	}

	var updated reviewstore.ReviewAnnotation
	found := false
	if a.store != nil {
		rec, err := a.store.ResolveReviewAnnotation(ctx, aid, resolved)
		if err != nil {
			return reviewstore.ReviewAnnotation{}, err
		}
		replies, _ := a.store.ListReviewReplies(ctx, aid)
		updated = mapSQLiteAnnotation(rec, replies)
		found = true
	}

	a.syncAnnotationToReviewStore(ctx, ws, dom, tid, reviewStoreURI, func(existing []reviewstore.ReviewAnnotation) []reviewstore.ReviewAnnotation {
		for i := range existing {
			if existing[i].ID == aid {
				existing[i].Resolved = resolved
				if !found {
					updated = existing[i]
					found = true
				}
			}
		}
		return existing
	})
	if !found {
		return reviewstore.ReviewAnnotation{}, domain.NotFoundError("review annotation not found: "+aid, nil)
	}
	a.PublishScoped(ctx, realtime.ScopedScope{
		WorkspaceSlug: ws.Slug, ProjectID: ws.Slug, Domain: dom, TargetID: tid,
	}, topicForDomain(dom), realtime.TopicDelivery)
	return updated, nil
}

func (a *App) loadAnnotationsByTarget(ctx context.Context, slug, domainName string) map[string][]reviewstore.ReviewAnnotation {
	out := make(map[string][]reviewstore.ReviewAnnotation)
	if a.store == nil {
		return out
	}
	recs, err := a.store.ListReviewAnnotations(ctx, slug, domainName, "")
	if err != nil {
		return out
	}
	for _, r := range recs {
		replies, _ := a.store.ListReviewReplies(ctx, r.ID)
		key := r.Domain + "\x00" + r.TargetID
		out[key] = append(out[key], mapSQLiteAnnotation(r, replies))
	}
	return out
}

func (a *App) enforceApprovalPolicyGate(ctx context.Context, ws store.WorkspaceRecord, dom, tid, status string, force bool, explicitPolicy *bool) error {
	if status != palette.FeedbackApproved || force {
		return nil
	}
	policyEnabled := false
	if explicitPolicy != nil {
		policyEnabled = *explicitPolicy
	} else if cfg, err := workspace.LoadConfig(ws.Path); err == nil && cfg.Review != nil {
		policyEnabled = cfg.Review.BlockApproveOnGateFail
	}
	if !policyEnabled {
		return nil
	}
	passed, reason := a.evaluateAssetGateForApproval(ctx, ws, dom, tid)
	if !passed {
		return domain.ConflictError(
			fmt.Sprintf("approval blocked by blockApproveOnGateFail policy for %s/%s: %s (pass force=true to override)", dom, tid, reason),
			map[string]string{"domain": dom, "targetId": tid},
		)
	}
	return nil
}

func (a *App) evaluateAssetGateForApproval(ctx context.Context, ws store.WorkspaceRecord, dom, tid string) (bool, string) {
	if handled, passed, reason := a.evaluateManagedGateForApproval(ctx, ws, dom, tid); handled {
		return passed, reason
	}
	if cat, err := a.observeWorkspaceCached(ctx, ws.Path, dom, false); err == nil {
		for _, asset := range cat.Assets {
			if asset.CanonicalID == tid && asset.AuditPassed != nil && !*asset.AuditPassed {
				return false, fmt.Sprintf("observed asset failed audit (%d issue(s))", max(1, asset.FailCount))
			}
		}
	}
	return true, ""
}

func (a *App) evaluateManagedGateForApproval(ctx context.Context, ws store.WorkspaceRecord, dom, tid string) (bool, bool, string) {
	switch dom {
	case DomainPalette:
		return evalPaletteApprovalGate(ws.Path, tid)
	case DomainUIChrome:
		return evalUIChromeApprovalGate(ws.Path, tid)
	case DomainSprite:
		return evalSpriteApprovalGate(ws.Path, tid)
	case DomainAudio:
		return a.evalAudioApprovalGate(ctx, ws.Path, tid)
	case DomainPortrait:
		return evalPortraitApprovalGate(ws.Path, tid)
	case DomainMediaQA:
		return a.evalMediaQAApprovalGate(ctx, ws.Slug, ws.Path, tid)
	default:
		return false, true, ""
	}
}

func evalPaletteApprovalGate(wsPath, tid string) (bool, bool, string) {
	spec, _, err := workspace.LoadPalette(wsPath, tid)
	if err != nil {
		return false, true, ""
	}
	rep := palette.AuditTheme(spec)
	if !rep.Passed {
		return true, false, fmt.Sprintf("%d palette gate failure(s)", rep.FailCount)
	}
	return true, true, ""
}

func evalUIChromeApprovalGate(wsPath, tid string) (bool, bool, string) {
	spec, _, err := workspace.LoadUIChrome(wsPath, tid)
	if err != nil {
		return false, true, ""
	}
	rep := uichrome.AuditChromeSpec(spec, resolveChromeRamp(wsPath, spec))
	if !rep.Passed {
		return true, false, fmt.Sprintf("%d ui-chrome gate failure(s)", rep.FailCount)
	}
	return true, true, ""
}

func evalSpriteApprovalGate(wsPath, tid string) (bool, bool, string) {
	if _, _, _, err := workspace.LoadSprite(wsPath, tid); err != nil {
		return false, true, ""
	}
	p, fc := spriteReviewAuditCounts(wsPath, tid)
	if !p {
		return true, false, fmt.Sprintf("%d sprite gate failure(s)", max(1, fc))
	}
	return true, true, ""
}

func (a *App) evalAudioApprovalGate(ctx context.Context, wsPath, tid string) (bool, bool, string) {
	spec, _, err := workspace.LoadAudioPack(wsPath, tid)
	if err != nil {
		return false, true, ""
	}
	variants, _, rErr := audio.RenderPack(spec, a.workspaceAudioLoader(ctx, wsPath))
	if rErr != nil {
		return true, false, rErr.Error()
	}
	rep := audio.AuditRenderedPack(spec, variants, nil)
	if !rep.Passed {
		return true, false, fmt.Sprintf("%d audio gate failure(s)", rep.FailCount)
	}
	return true, true, ""
}

func evalPortraitApprovalGate(wsPath, tid string) (bool, bool, string) {
	spec, _, err := workspace.LoadPortrait(wsPath, tid)
	if err != nil {
		return false, true, ""
	}
	rep, aErr := portrait.AuditRig(spec, portrait.DefaultPhases, portrait.DefaultGrid)
	if aErr != nil {
		return true, false, aErr.Error()
	}
	if !rep.Passed {
		_, fc := countPortraitAuditStats(rep)
		return true, false, fmt.Sprintf("%d portrait gate failure(s)", max(1, fc))
	}
	return true, true, ""
}

func (a *App) evalMediaQAApprovalGate(ctx context.Context, slug, wsPath, tid string) (bool, bool, string) {
	if manifest, imgs, _, err := workspace.LoadVfxManifest(wsPath, tid); err == nil {
		rep, aErr := mediaqa.AuditVfxManifest(manifest, imgs)
		if aErr != nil {
			return true, false, aErr.Error()
		}
		if !rep.Passed {
			return true, false, fmt.Sprintf("%d vfx gate failure(s)", rep.FailCount)
		}
		return true, true, ""
	}
	if latest := a.loadLatestTrailerAudit(ctx, slug, tid); latest != nil && !latest.Passed {
		return true, false, fmt.Sprintf("%d trailer gate failure(s)", latest.FailureCount)
	}
	return false, true, ""
}

func (a *App) syncAnnotationToReviewStore(
	ctx context.Context,
	ws store.WorkspaceRecord,
	dom, tid, reviewStoreURI string,
	mutate func([]reviewstore.ReviewAnnotation) []reviewstore.ReviewAnnotation,
) {
	rs, _, err := a.OpenReviewStore(ctx, ws.Slug, ws.Path, reviewStoreURI)
	if err != nil {
		return
	}
	rec, exists, _ := rs.Get(ctx, ws.Slug, dom, tid)
	if !exists {
		rec = reviewstore.ReviewRecord{
			ProjectID:  ws.Slug,
			Domain:     dom,
			RelAssetID: tid,
			Status:     palette.FeedbackPending,
		}
	}
	rec.Annotations = mutate(rec.Annotations)
	rec.UpdatedAt = time.Now().UTC()
	_, _ = rs.Upsert(ctx, rec)
}

func isValidAnnotationKind(kind string) bool {
	switch kind {
	case "pin", "rect", "timecode", "frame", "biome":
		return true
	default:
		return false
	}
}

func newAnnotationID() string {
	if u, err := uuid.NewV7(); err == nil {
		return u.String()
	}
	return fmt.Sprintf("ann-%d", time.Now().UTC().UnixNano())
}

func marshalAnnotationAnchors(coords *reviewstore.AnnotationCoords, rangeMs []float64) (string, string) {
	var coordsJSON, rangeJSON string
	if coords != nil {
		if raw, err := json.Marshal(coords); err == nil {
			coordsJSON = string(raw)
		}
	}
	if len(rangeMs) == 2 {
		if raw, err := json.Marshal(rangeMs); err == nil {
			rangeJSON = string(raw)
		}
	}
	return coordsJSON, rangeJSON
}

func mapSQLiteAnnotation(rec store.ReviewAnnotationRecord, replies []store.ReviewReplyRecord) reviewstore.ReviewAnnotation {
	var coords *reviewstore.AnnotationCoords
	if strings.TrimSpace(rec.CoordsJSON) != "" {
		var c reviewstore.AnnotationCoords
		if json.Unmarshal([]byte(rec.CoordsJSON), &c) == nil {
			coords = &c
		}
	}
	var rangeMs []float64
	if strings.TrimSpace(rec.RangeMsJSON) != "" {
		_ = json.Unmarshal([]byte(rec.RangeMsJSON), &rangeMs)
	}
	mappedReplies := make([]reviewstore.ReviewReply, 0, len(replies))
	for _, rp := range replies {
		mappedReplies = append(mappedReplies, reviewstore.ReviewReply{
			ID:        rp.ID,
			Author:    rp.Author,
			Body:      rp.Body,
			CreatedAt: rp.CreatedAt,
		})
	}
	return reviewstore.ReviewAnnotation{
		ID:        rec.ID,
		Author:    rec.Author,
		Kind:      rec.Kind,
		Coords:    coords,
		RangeMs:   rangeMs,
		Frame:     rec.Frame,
		Biome:     rec.Biome,
		Body:      rec.Body,
		Resolved:  rec.Resolved,
		CreatedAt: rec.CreatedAt,
		Replies:   mappedReplies,
	}
}
