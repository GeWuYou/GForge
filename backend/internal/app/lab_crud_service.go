// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// AssetMutationResult summarizes a rename or duplicate operation across any lab domain.
type AssetMutationResult struct {
	Domain    string `json:"domain"`
	OldID     string `json:"oldId,omitempty"`
	NewID     string `json:"newId"`
	Name      string `json:"name,omitempty"`
	FilePath  string `json:"filePath"`
	StudioURL string `json:"studioUrl"`
}

// DeletePalette removes a managed palette spec and cleans up indexed feedback/tags.
func (a *App) DeletePalette(ctx context.Context, slugOrPath, id string) error {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return err
	}
	if err := workspace.DeletePalette(ws.Path, id); err != nil {
		return err
	}
	a.cleanupDeletedAssetState(ctx, ws, DomainPalette, id)
	a.PublishScoped(ctx, realtime.ScopedScope{WorkspaceSlug: ws.Slug, ProjectID: ws.Slug, Domain: DomainPalette, TargetID: id}, realtime.TopicPalette, realtime.TopicWorkspace)
	return nil
}

// DeleteUIChrome removes a managed UI chrome spec and cleans up indexed feedback/tags.
func (a *App) DeleteUIChrome(ctx context.Context, slugOrPath, id string) error {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return err
	}
	if err := workspace.DeleteUIChrome(ws.Path, id); err != nil {
		return err
	}
	a.cleanupDeletedAssetState(ctx, ws, DomainUIChrome, id)
	a.PublishScoped(ctx, realtime.ScopedScope{WorkspaceSlug: ws.Slug, ProjectID: ws.Slug, Domain: DomainUIChrome, TargetID: id}, realtime.TopicUIChrome, realtime.TopicWorkspace)
	return nil
}

// DeleteSprite removes a managed sprite PNG + metadata and cleans up indexed feedback/tags.
func (a *App) DeleteSprite(ctx context.Context, slugOrPath, id string) error {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return err
	}
	if err := workspace.DeleteSprite(ws.Path, id); err != nil {
		return err
	}
	a.cleanupDeletedAssetState(ctx, ws, DomainSprite, id)
	a.PublishScoped(ctx, realtime.ScopedScope{WorkspaceSlug: ws.Slug, ProjectID: ws.Slug, Domain: DomainSprite, TargetID: id}, realtime.TopicSprite, realtime.TopicWorkspace)
	return nil
}

// DeleteAudioPack removes a managed audio recipe pack and cleans up indexed feedback/tags.
func (a *App) DeleteAudioPack(ctx context.Context, slugOrPath, id string) error {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return err
	}
	if err := workspace.DeleteAudioPack(ws.Path, id); err != nil {
		return err
	}
	a.cleanupDeletedAssetState(ctx, ws, DomainAudio, id)
	a.PublishScoped(ctx, realtime.ScopedScope{WorkspaceSlug: ws.Slug, ProjectID: ws.Slug, Domain: DomainAudio, TargetID: id}, realtime.TopicAudio, realtime.TopicWorkspace)
	return nil
}

// DeletePortrait removes a managed portrait rig spec and cleans up indexed feedback/tags.
func (a *App) DeletePortrait(ctx context.Context, slugOrPath, id string) error {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return err
	}
	if err := workspace.DeletePortrait(ws.Path, id); err != nil {
		return err
	}
	a.cleanupDeletedAssetState(ctx, ws, DomainPortrait, id)
	a.PublishScoped(ctx, realtime.ScopedScope{WorkspaceSlug: ws.Slug, ProjectID: ws.Slug, Domain: DomainPortrait, TargetID: id}, realtime.TopicPortrait, realtime.TopicWorkspace)
	return nil
}

// DeleteVfxManifest removes a managed VFX preview manifest and cleans up indexed feedback/tags.
func (a *App) DeleteVfxManifest(ctx context.Context, slugOrPath, id string) error {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return err
	}
	if err := workspace.DeleteVfxManifest(ws.Path, id); err != nil {
		return err
	}
	a.cleanupDeletedAssetState(ctx, ws, DomainMediaQA, id, "vfx")
	a.PublishScoped(ctx, realtime.ScopedScope{WorkspaceSlug: ws.Slug, ProjectID: ws.Slug, Domain: DomainMediaQA, TargetID: id}, realtime.TopicMediaQA, realtime.TopicWorkspace)
	return nil
}

// DeleteTrailerManifest removes a managed trailer deliverable manifest and cleans up indexed feedback/tags.
func (a *App) DeleteTrailerManifest(ctx context.Context, slugOrPath, id string) error {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return err
	}
	if err := workspace.DeleteTrailerManifest(ws.Path, id); err != nil {
		return err
	}
	a.cleanupDeletedAssetState(ctx, ws, DomainMediaQA, id, "trailer")
	a.PublishScoped(ctx, realtime.ScopedScope{WorkspaceSlug: ws.Slug, ProjectID: ws.Slug, Domain: DomainMediaQA, TargetID: id}, realtime.TopicMediaQA, realtime.TopicWorkspace)
	return nil
}

// RenameAsset renames a managed asset across any of the 6 lab domains (palette|uichrome|sprite|audio|portrait|vfx|trailer|mediaqa).
func (a *App) RenameAsset(ctx context.Context, slugOrPath, domainName, oldID, newID, newName string) (AssetMutationResult, error) {
	return a.mutateLabAsset(ctx, slugOrPath, domainName, oldID, newID, newName, true)
}

// DuplicateAsset clones a managed asset under newID across any of the 6 lab domains.
func (a *App) DuplicateAsset(ctx context.Context, slugOrPath, domainName, srcID, newID, newName string) (AssetMutationResult, error) {
	return a.mutateLabAsset(ctx, slugOrPath, domainName, srcID, newID, newName, false)
}

func (a *App) mutateLabAsset(ctx context.Context, slugOrPath, domainName, srcID, newID, newName string, removeOriginal bool) (AssetMutationResult, error) {
	cleanOld := strings.TrimSpace(srcID)
	cleanNew := strings.TrimSpace(newID)
	if cleanOld == "" || cleanNew == "" {
		return AssetMutationResult{}, domain.InvalidInputError("source id and newId are required", nil)
	}
	if cleanOld == cleanNew {
		return AssetMutationResult{}, domain.InvalidInputError("newId must differ from source id", nil)
	}
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return AssetMutationResult{}, err
	}
	dom := strings.ToLower(strings.TrimSpace(domainName))
	if dom == DomainMediaQA {
		if _, _, _, lErr := workspace.LoadVfxManifest(ws.Path, cleanOld); lErr == nil {
			dom = "vfx"
		} else {
			dom = "trailer"
		}
	}

	var filePath, finalName, reviewDom string
	var topic realtime.Topic
	switch dom {
	case DomainPalette:
		reviewDom, topic = DomainPalette, realtime.TopicPalette
		filePath, finalName, err = copyPaletteAsset(ws.Path, cleanOld, cleanNew, newName, removeOriginal)
	case DomainUIChrome:
		reviewDom, topic = DomainUIChrome, realtime.TopicUIChrome
		filePath, finalName, err = copyUIChromeAsset(ws.Path, cleanOld, cleanNew, newName, removeOriginal)
	case DomainSprite:
		reviewDom, topic = DomainSprite, realtime.TopicSprite
		filePath, finalName, err = copySpriteAsset(ws.Path, cleanOld, cleanNew, removeOriginal)
	case DomainAudio:
		reviewDom, topic = DomainAudio, realtime.TopicAudio
		filePath, finalName, err = copyAudioAsset(ws.Path, cleanOld, cleanNew, newName, removeOriginal)
	case DomainPortrait:
		reviewDom, topic = DomainPortrait, realtime.TopicPortrait
		filePath, finalName, err = copyPortraitAsset(ws.Path, cleanOld, cleanNew, newName, removeOriginal)
	case "vfx":
		reviewDom, topic = DomainMediaQA, realtime.TopicMediaQA
		filePath, finalName, err = copyVfxAsset(ws.Path, cleanOld, cleanNew, newName, removeOriginal)
	case "trailer":
		reviewDom, topic = DomainMediaQA, realtime.TopicMediaQA
		filePath, finalName, err = copyTrailerAsset(ws.Path, cleanOld, cleanNew, newName, removeOriginal)
	case DomainTileset:
		reviewDom, topic = DomainTileset, realtime.TopicTileset
		filePath, finalName, err = copyTilesetAsset(ws.Path, cleanOld, cleanNew, newName, removeOriginal)
	case DomainTypography:
		reviewDom, topic = DomainTypography, realtime.TopicTypography
		filePath, finalName, err = copyTypographyAsset(ws.Path, cleanOld, cleanNew, newName, removeOriginal)
	default:
		return AssetMutationResult{}, domain.InvalidInputError("unsupported asset domain: "+domainName, nil)
	}
	if err != nil {
		return AssetMutationResult{}, err
	}

	if removeOriginal {
		a.cascadeRenamedAssetState(ctx, ws, dom, reviewDom, cleanOld, cleanNew)
	}

	a.PublishScoped(ctx, realtime.ScopedScope{
		WorkspaceSlug: ws.Slug, ProjectID: ws.Slug, Domain: reviewDom, TargetID: cleanNew,
	}, topic, realtime.TopicWorkspace)
	return AssetMutationResult{
		Domain:    reviewDom,
		OldID:     cleanOld,
		NewID:     cleanNew,
		Name:      finalName,
		FilePath:  filePath,
		StudioURL: assetStudioURL(a.StudioBaseURL(ctx), ws.Slug, reviewDom, cleanNew, ""),
	}, nil
}

// SetAssetTags sets tags and optional collection membership for any managed or observed asset.
func (a *App) SetAssetTags(ctx context.Context, slugOrPath, domainName, targetID string, tags []string, collection string) (store.AssetTagsRecord, error) {
	dom := strings.ToLower(strings.TrimSpace(domainName))
	if dom == "vfx" || dom == "trailer" {
		dom = DomainMediaQA
	}
	if !isValidAssetDomain(dom) {
		return store.AssetTagsRecord{}, domain.InvalidInputError("unsupported tag domain: "+domainName, nil)
	}
	tid := strings.TrimSpace(targetID)
	if tid == "" {
		return store.AssetTagsRecord{}, domain.InvalidInputError("targetId is required", nil)
	}
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return store.AssetTagsRecord{}, err
	}
	if a.store == nil {
		return store.AssetTagsRecord{}, domain.InvalidInputError("store is unavailable", nil)
	}
	rec, err := a.store.UpsertAssetTags(ctx, store.AssetTagsRecord{
		WorkspaceSlug: ws.Slug,
		Domain:        dom,
		TargetID:      tid,
		Tags:          tags,
		Collection:    strings.TrimSpace(collection),
	})
	if err != nil {
		return store.AssetTagsRecord{}, err
	}
	a.PublishScoped(ctx, realtime.ScopedScope{
		WorkspaceSlug: ws.Slug, ProjectID: ws.Slug, Domain: dom, TargetID: tid,
	}, topicForDomain(dom))
	return rec, nil
}

// ListAssetTags lists stored asset tags/collections for a workspace with optional domain, tag, and collection filters.
func (a *App) ListAssetTags(ctx context.Context, slugOrPath, domainName, tag, collection string) ([]store.AssetTagsRecord, error) {
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return nil, err
	}
	dom := strings.ToLower(strings.TrimSpace(domainName))
	if dom == "vfx" || dom == "trailer" {
		dom = DomainMediaQA
	}
	if dom != "" && !isValidAssetDomain(dom) {
		return nil, domain.InvalidInputError("unsupported tag domain: "+domainName, nil)
	}
	if a.store == nil {
		return []store.AssetTagsRecord{}, nil
	}
	return a.store.ListAssetTags(ctx, ws.Slug, dom, tag, collection)
}

func (a *App) cascadeRenamedAssetState(ctx context.Context, ws store.WorkspaceRecord, snapshotDom, reviewDom, oldID, newID string) {
	if a.store != nil {
		if existingTags, ok, _ := a.store.GetAssetTags(ctx, ws.Slug, reviewDom, oldID); ok {
			_, _ = a.store.UpsertAssetTags(ctx, store.AssetTagsRecord{
				WorkspaceSlug: ws.Slug, Domain: reviewDom, TargetID: newID,
				Tags: existingTags.Tags, Collection: existingTags.Collection,
			})
			_ = a.store.DeleteAssetTags(ctx, ws.Slug, reviewDom, oldID)
		}
		if fb, fbErr := a.store.GetAssetFeedback(ctx, ws.Slug, reviewDom, oldID); fbErr == nil {
			fb.TargetID = newID
			_, _ = a.store.UpsertAssetFeedback(ctx, fb)
			_ = a.store.DeleteAssetFeedback(ctx, ws.Slug, reviewDom, oldID)
		}
		_ = a.store.RenameReviewAnnotationTarget(ctx, ws.Slug, reviewDom, oldID, newID)
		_ = a.store.RenameSpecSnapshotTarget(ctx, ws.Slug, snapshotDom, oldID, newID)
		if snapshotDom != reviewDom {
			_ = a.store.RenameSpecSnapshotTarget(ctx, ws.Slug, reviewDom, oldID, newID)
		}
	}
	if rs, _, err := a.OpenReviewStore(ctx, ws.Slug, ws.Path, ""); err == nil {
		if rec, exists, gErr := rs.Get(ctx, ws.Slug, reviewDom, oldID); gErr == nil && exists {
			rec.RelAssetID = newID
			_, _ = rs.Upsert(ctx, rec)
			_ = rs.Delete(ctx, ws.Slug, reviewDom, oldID)
		}
	}
}

func (a *App) cleanupDeletedAssetState(ctx context.Context, ws store.WorkspaceRecord, dom, id string, extraSnapshotDomains ...string) {
	if a.store != nil {
		_ = a.store.DeleteAssetFeedback(ctx, ws.Slug, dom, id)
		_ = a.store.DeleteAssetTags(ctx, ws.Slug, dom, id)
		_ = a.store.DeleteReviewAnnotationsByTarget(ctx, ws.Slug, dom, id)
		_ = a.store.DeleteSpecSnapshotsByTarget(ctx, ws.Slug, dom, id)
		for _, snapDom := range extraSnapshotDomains {
			if snapDom != "" && snapDom != dom {
				_ = a.store.DeleteSpecSnapshotsByTarget(ctx, ws.Slug, snapDom, id)
			}
		}
	}
	if rs, _, err := a.OpenReviewStore(ctx, ws.Slug, ws.Path, ""); err == nil {
		_ = rs.Delete(ctx, ws.Slug, dom, id)
	}
}

func ensureTargetMissing(loadErr error, kind, newID string) error {
	if loadErr == nil {
		return domain.ConflictError(fmt.Sprintf("%s %q already exists", kind, newID), nil)
	}
	if errors.Is(loadErr, domain.ErrNotFound) {
		return nil
	}
	return loadErr
}

func copyPaletteAsset(wsPath, oldID, newID, newName string, removeOrig bool) (string, string, error) {
	spec, _, err := workspace.LoadPalette(wsPath, oldID)
	if err != nil {
		return "", "", err
	}
	_, _, checkErr := workspace.LoadPalette(wsPath, newID)
	if err := ensureTargetMissing(checkErr, "palette", newID); err != nil {
		return "", "", err
	}
	spec.ID = newID
	if strings.TrimSpace(newName) != "" {
		spec.Name = strings.TrimSpace(newName)
	}
	p, err := workspace.SavePalette(wsPath, spec)
	if err != nil {
		return "", "", err
	}
	if removeOrig {
		_ = workspace.DeletePalette(wsPath, oldID)
	}
	return p, spec.Name, nil
}

func copyUIChromeAsset(wsPath, oldID, newID, newName string, removeOrig bool) (string, string, error) {
	spec, _, err := workspace.LoadUIChrome(wsPath, oldID)
	if err != nil {
		return "", "", err
	}
	_, _, checkErr := workspace.LoadUIChrome(wsPath, newID)
	if err := ensureTargetMissing(checkErr, "ui-chrome", newID); err != nil {
		return "", "", err
	}
	spec.ID = newID
	if strings.TrimSpace(newName) != "" {
		spec.Name = strings.TrimSpace(newName)
	}
	p, err := workspace.SaveUIChrome(wsPath, spec)
	if err != nil {
		return "", "", err
	}
	if removeOrig {
		_ = workspace.DeleteUIChrome(wsPath, oldID)
	}
	return p, spec.Name, nil
}

func copySpriteAsset(wsPath, oldID, newID string, removeOrig bool) (string, string, error) {
	pngBytes, meta, _, err := workspace.LoadSprite(wsPath, oldID)
	if err != nil {
		return "", "", err
	}
	_, _, _, checkErr := workspace.LoadSprite(wsPath, newID)
	if err := ensureTargetMissing(checkErr, "sprite", newID); err != nil {
		return "", "", err
	}
	p, _, err := workspace.SaveSprite(wsPath, newID, pngBytes, meta)
	if err != nil {
		return "", "", err
	}
	if removeOrig {
		_ = workspace.DeleteSprite(wsPath, oldID)
	}
	return p, newID, nil
}

func copyAudioAsset(wsPath, oldID, newID, newName string, removeOrig bool) (string, string, error) {
	spec, _, err := workspace.LoadAudioPack(wsPath, oldID)
	if err != nil {
		return "", "", err
	}
	_, _, checkErr := workspace.LoadAudioPack(wsPath, newID)
	if err := ensureTargetMissing(checkErr, "audio pack", newID); err != nil {
		return "", "", err
	}
	spec.ID = newID
	if strings.TrimSpace(newName) != "" {
		spec.Name = strings.TrimSpace(newName)
	}
	p, err := workspace.SaveAudioPack(wsPath, spec)
	if err != nil {
		return "", "", err
	}
	if removeOrig {
		_ = workspace.DeleteAudioPack(wsPath, oldID)
	}
	return p, spec.Name, nil
}

func copyPortraitAsset(wsPath, oldID, newID, newName string, removeOrig bool) (string, string, error) {
	spec, _, err := workspace.LoadPortrait(wsPath, oldID)
	if err != nil {
		return "", "", err
	}
	_, _, checkErr := workspace.LoadPortrait(wsPath, newID)
	if err := ensureTargetMissing(checkErr, "portrait", newID); err != nil {
		return "", "", err
	}
	spec.ID = newID
	if strings.TrimSpace(newName) != "" {
		spec.Name = strings.TrimSpace(newName)
	}
	p, err := workspace.SavePortrait(wsPath, spec)
	if err != nil {
		return "", "", err
	}
	if removeOrig {
		_ = workspace.DeletePortrait(wsPath, oldID)
	}
	return p, spec.Name, nil
}

func copyVfxAsset(wsPath, oldID, newID, newName string, removeOrig bool) (string, string, error) {
	manifest, imgs, _, err := workspace.LoadVfxManifest(wsPath, oldID)
	if err != nil {
		return "", "", err
	}
	_, _, _, checkErr := workspace.LoadVfxManifest(wsPath, newID)
	if err := ensureTargetMissing(checkErr, "vfx manifest", newID); err != nil {
		return "", "", err
	}
	manifest.ID = newID
	if strings.TrimSpace(newName) != "" {
		manifest.Name = strings.TrimSpace(newName)
	}
	p, err := workspace.SaveVfxManifest(wsPath, manifest, imgs)
	if err != nil {
		return "", "", err
	}
	if removeOrig {
		_ = workspace.DeleteVfxManifest(wsPath, oldID)
	}
	return p, manifest.Name, nil
}

func copyTrailerAsset(wsPath, oldID, newID, newName string, removeOrig bool) (string, string, error) {
	manifest, _, err := workspace.LoadTrailerManifest(wsPath, oldID)
	if err != nil {
		return "", "", err
	}
	_, _, checkErr := workspace.LoadTrailerManifest(wsPath, newID)
	if err := ensureTargetMissing(checkErr, "trailer manifest", newID); err != nil {
		return "", "", err
	}
	manifest.ID = newID
	if strings.TrimSpace(newName) != "" {
		manifest.Name = strings.TrimSpace(newName)
	}
	p, err := workspace.SaveTrailerManifest(wsPath, manifest)
	if err != nil {
		return "", "", err
	}
	if removeOrig {
		_ = workspace.DeleteTrailerManifest(wsPath, oldID)
	}
	return p, manifest.Name, nil
}
