// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/store"
	"github.com/GeWuYou/GForge/internal/store/blobstore"
)

// Supported batch tag merge modes.
const (
	BatchTagModeReplace = "replace"
	BatchTagModeAdd     = "add"
	BatchTagModeRemove  = "remove"
)

// BatchTagItem identifies one asset target and optional per-item tags/collection overrides.
type BatchTagItem struct {
	Domain     string   `json:"domain"`
	TargetID   string   `json:"targetId"`
	Tags       []string `json:"tags,omitempty"`
	Collection *string  `json:"collection,omitempty"`
}

// BatchSetAssetTagsInput configures batch tag assignment across multiple workspace assets.
type BatchSetAssetTagsInput struct {
	Mode       string // replace | add | remove (default replace)
	Tags       []string
	Collection *string
	Items      []BatchTagItem
}

// UploadedStagedFile holds one browser-uploaded file payload for staging into the preview BlobStore.
type UploadedStagedFile struct {
	Filename string
	MIMEType string
	Data     []byte
}

// StageUploadedFilesInput configures browser multipart staging for Audio/Tileset/Portrait/VFX/Sprite.
type StageUploadedFilesInput struct {
	BatchID         string
	Domain          string
	Title           string
	Origin          string
	PreviewStoreURI string
	Files           []UploadedStagedFile
}

// BatchSetAssetTags updates tags and optional collection membership across multiple assets in one call.
func (a *App) BatchSetAssetTags(ctx context.Context, slugOrPath string, in BatchSetAssetTagsInput) ([]store.AssetTagsRecord, error) {
	if len(in.Items) == 0 {
		return nil, domain.InvalidInputError("at least one item is required for batch tagging", nil)
	}
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	if mode == "" {
		mode = BatchTagModeReplace
	}
	if mode != BatchTagModeReplace && mode != BatchTagModeAdd && mode != BatchTagModeRemove {
		return nil, domain.InvalidInputError(
			fmt.Sprintf("unsupported batch tag mode %q (expected: replace|add|remove)", in.Mode), nil)
	}

	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return nil, err
	}
	if a.store == nil {
		return nil, domain.InvalidInputError("store is unavailable", nil)
	}

	saved := make([]store.AssetTagsRecord, 0, len(in.Items))
	topicsSeen := make(map[realtime.Topic]bool)
	for _, it := range in.Items {
		dom := strings.ToLower(strings.TrimSpace(it.Domain))
		if dom == "vfx" || dom == "trailer" {
			dom = DomainMediaQA
		}
		if !isValidAssetDomain(dom) {
			return nil, domain.InvalidInputError("unsupported tag domain: "+it.Domain, nil)
		}
		tid := strings.TrimSpace(it.TargetID)
		if tid == "" {
			return nil, domain.InvalidInputError("each batch tag item requires targetId", nil)
		}

		itemTags := it.Tags
		if itemTags == nil {
			itemTags = in.Tags
		}
		existing, hasExisting, _ := a.store.GetAssetTags(ctx, ws.Slug, dom, tid)
		mergedTags := mergeBatchTags(existing.Tags, itemTags, mode)

		collection := existing.Collection
		if !hasExisting {
			collection = ""
		}
		if it.Collection != nil {
			collection = strings.TrimSpace(*it.Collection)
		} else if in.Collection != nil {
			collection = strings.TrimSpace(*in.Collection)
		}

		rec, err := a.store.UpsertAssetTags(ctx, store.AssetTagsRecord{
			WorkspaceSlug: ws.Slug,
			Domain:        dom,
			TargetID:      tid,
			Tags:          mergedTags,
			Collection:    collection,
		})
		if err != nil {
			return nil, err
		}
		saved = append(saved, rec)
		topicsSeen[topicForDomain(dom)] = true
	}

	topics := make([]realtime.Topic, 0, len(topicsSeen))
	for t := range topicsSeen {
		topics = append(topics, t)
	}
	a.PublishTopics(ctx, topics...)
	return saved, nil
}

func mergeBatchTags(existing, delta []string, mode string) []string {
	switch mode {
	case BatchTagModeAdd:
		set := tagSetFromSlice(existing)
		for k := range tagSetFromSlice(delta) {
			set[k] = true
		}
		return sortedTagKeys(set)
	case BatchTagModeRemove:
		set := tagSetFromSlice(existing)
		for k := range tagSetFromSlice(delta) {
			delete(set, k)
		}
		return sortedTagKeys(set)
	default:
		return sortedTagKeys(tagSetFromSlice(delta))
	}
}

func tagSetFromSlice(items []string) map[string]bool {
	set := make(map[string]bool, len(items))
	for _, t := range items {
		if c := strings.TrimSpace(t); c != "" {
			set[c] = true
		}
	}
	return set
}

func sortedTagKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// StageUploadedAssets ingests browser-uploaded candidate files (Audio, Tileset, Portrait, VFX, Sprite)
// into the workspace's configured preview BlobStore and records a browseable staged batch.
func (a *App) StageUploadedAssets(ctx context.Context, slugOrPath string, in StageUploadedFilesInput) (blobstore.StagedBatch, error) {
	if err := validateStoreURIForContext(ctx, in.PreviewStoreURI); err != nil {
		return blobstore.StagedBatch{}, err
	}
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return blobstore.StagedBatch{}, err
	}
	dom := strings.ToLower(strings.TrimSpace(in.Domain))
	if dom == "" {
		dom = DomainMediaQA
	}
	if !isValidAssetDomain(dom) {
		return blobstore.StagedBatch{}, domain.InvalidInputError("unsupported stage domain: "+dom, nil)
	}
	if len(in.Files) == 0 {
		return blobstore.StagedBatch{}, domain.InvalidInputError("at least one uploaded file is required for staging", nil)
	}
	bs, storeURI, err := a.OpenBlobStore(ctx, ws.Path, in.PreviewStoreURI)
	if err != nil {
		return blobstore.StagedBatch{}, err
	}
	batchID := resolveStageBatchID(in.BatchID)
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = fmt.Sprintf("Uploaded %s batch (%d files)", dom, len(in.Files))
	}
	origin := strings.TrimSpace(in.Origin)
	if origin == "" {
		origin = "upload:" + batchID
	}

	items := make([]blobstore.StagedItem, 0, len(in.Files))
	for i, f := range in.Files {
		name := filepath.Base(strings.TrimSpace(f.Filename))
		if name == "" || name == "." || name == "/" {
			name = fmt.Sprintf("upload-%02d.bin", i+1)
		}
		meta, pErr := bs.Put(ctx, f.Data, name, strings.TrimSpace(f.MIMEType))
		if pErr != nil {
			return blobstore.StagedBatch{}, pErr
		}
		items = append(items, blobstore.StagedItem{
			ID:         fmt.Sprintf("staged:%s/%02d-%s", batchID, i+1, name),
			Name:       name,
			RelPath:    name,
			SHA256:     meta.SHA256,
			ByteSize:   meta.ByteSize,
			MIMEType:   meta.MIMEType,
			Mode:       meta.Mode,
			PreviewURL: blobPreviewURL(ws.Slug, meta.SHA256, storeURI),
		})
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
