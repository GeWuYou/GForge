// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/store"
)

// CreateReviewAnnotation inserts a new spatial/timecode/frame/biome review annotation.
func (s *Store) CreateReviewAnnotation(ctx context.Context, rec store.ReviewAnnotationRecord) (store.ReviewAnnotationRecord, error) {
	if strings.TrimSpace(rec.ID) == "" {
		id, err := newUUIDv7()
		if err != nil {
			return store.ReviewAnnotationRecord{}, err
		}
		rec.ID = id
	}
	now := time.Now().UTC()
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = now
	}
	if rec.UpdatedAt.IsZero() {
		rec.UpdatedAt = rec.CreatedAt
	}
	if strings.TrimSpace(rec.Author) == "" {
		rec.Author = "reviewer"
	}
	var frameVal sql.NullInt64
	if rec.Frame != nil {
		frameVal = sql.NullInt64{Int64: int64(*rec.Frame), Valid: true}
	}
	resolvedInt := 0
	if rec.Resolved {
		resolvedInt = 1
	}

	_, err := s.db.ExecContext(ctx, `
INSERT INTO review_annotations
	(id, workspace_slug, domain, target_id, author, kind, coords_json, range_ms_json, frame, biome, body, resolved, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rec.ID,
		rec.WorkspaceSlug,
		rec.Domain,
		rec.TargetID,
		rec.Author,
		rec.Kind,
		rec.CoordsJSON,
		rec.RangeMsJSON,
		frameVal,
		rec.Biome,
		rec.Body,
		resolvedInt,
		formatTimestamp(rec.CreatedAt),
		formatTimestamp(rec.UpdatedAt),
	)
	if err != nil {
		return store.ReviewAnnotationRecord{}, fmt.Errorf("create review annotation: %w", err)
	}
	return rec, nil
}

// GetReviewAnnotation fetches one review annotation by ID.
func (s *Store) GetReviewAnnotation(ctx context.Context, id string) (store.ReviewAnnotationRecord, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, workspace_slug, domain, target_id, author, kind, coords_json, range_ms_json, frame, biome, body, resolved, created_at, updated_at
FROM review_annotations
WHERE id = ?`, id)
	rec, err := scanReviewAnnotation(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.ReviewAnnotationRecord{}, domain.NotFoundError("review annotation not found: "+id, nil)
		}
		return store.ReviewAnnotationRecord{}, fmt.Errorf("get review annotation %s: %w", id, err)
	}
	return rec, nil
}

// ListReviewAnnotations lists annotations for a workspace/domain/target (or all workspace annotations when targetID is empty).
func (s *Store) ListReviewAnnotations(ctx context.Context, workspaceSlug, domainName, targetID string) ([]store.ReviewAnnotationRecord, error) {
	var rows *sql.Rows
	var err error
	ws := strings.TrimSpace(workspaceSlug)
	dom := strings.TrimSpace(domainName)
	tid := strings.TrimSpace(targetID)

	switch {
	case dom != "" && tid != "":
		rows, err = s.db.QueryContext(ctx, `
SELECT id, workspace_slug, domain, target_id, author, kind, coords_json, range_ms_json, frame, biome, body, resolved, created_at, updated_at
FROM review_annotations
WHERE workspace_slug = ? AND domain = ? AND target_id = ?
ORDER BY created_at ASC`, ws, dom, tid)
	case dom != "":
		rows, err = s.db.QueryContext(ctx, `
SELECT id, workspace_slug, domain, target_id, author, kind, coords_json, range_ms_json, frame, biome, body, resolved, created_at, updated_at
FROM review_annotations
WHERE workspace_slug = ? AND domain = ?
ORDER BY created_at ASC`, ws, dom)
	default:
		rows, err = s.db.QueryContext(ctx, `
SELECT id, workspace_slug, domain, target_id, author, kind, coords_json, range_ms_json, frame, biome, body, resolved, created_at, updated_at
FROM review_annotations
WHERE workspace_slug = ?
ORDER BY created_at ASC`, ws)
	}
	if err != nil {
		return nil, fmt.Errorf("list review annotations: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]store.ReviewAnnotationRecord, 0)
	for rows.Next() {
		rec, scanErr := scanReviewAnnotation(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// ResolveReviewAnnotation toggles the resolved state of a review annotation.
func (s *Store) ResolveReviewAnnotation(ctx context.Context, id string, resolved bool) (store.ReviewAnnotationRecord, error) {
	resolvedInt := 0
	if resolved {
		resolvedInt = 1
	}
	now := time.Now().UTC()
	res, err := s.db.ExecContext(ctx, `
UPDATE review_annotations
SET resolved = ?, updated_at = ?
WHERE id = ?`, resolvedInt, formatTimestamp(now), id)
	if err != nil {
		return store.ReviewAnnotationRecord{}, fmt.Errorf("resolve review annotation %s: %w", id, err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return store.ReviewAnnotationRecord{}, domain.NotFoundError("review annotation not found: "+id, nil)
	}
	return s.GetReviewAnnotation(ctx, id)
}

// RenameReviewAnnotationTarget cascades an asset rename to stored review annotations.
func (s *Store) RenameReviewAnnotationTarget(ctx context.Context, workspaceSlug, domainName, oldTargetID, newTargetID string) error {
	_, err := s.db.ExecContext(ctx, `
UPDATE review_annotations
SET target_id = ?, updated_at = ?
WHERE workspace_slug = ? AND domain = ? AND target_id = ?`,
		strings.TrimSpace(newTargetID),
		formatTimestamp(time.Now().UTC()),
		strings.TrimSpace(workspaceSlug),
		strings.TrimSpace(domainName),
		strings.TrimSpace(oldTargetID),
	)
	if err != nil {
		return fmt.Errorf("rename review annotations target: %w", err)
	}
	return nil
}

// DeleteReviewAnnotationsByTarget deletes all review annotations (and cascading replies) for an asset.
func (s *Store) DeleteReviewAnnotationsByTarget(ctx context.Context, workspaceSlug, domainName, targetID string) error {
	_, err := s.db.ExecContext(ctx, `
DELETE FROM review_annotations
WHERE workspace_slug = ? AND domain = ? AND target_id = ?`,
		strings.TrimSpace(workspaceSlug),
		strings.TrimSpace(domainName),
		strings.TrimSpace(targetID),
	)
	if err != nil {
		return fmt.Errorf("delete review annotations by target: %w", err)
	}
	return nil
}

// CreateReviewReply inserts a threaded reply under an existing review annotation.
func (s *Store) CreateReviewReply(ctx context.Context, rec store.ReviewReplyRecord) (store.ReviewReplyRecord, error) {
	if strings.TrimSpace(rec.ID) == "" {
		id, err := newUUIDv7()
		if err != nil {
			return store.ReviewReplyRecord{}, err
		}
		rec.ID = id
	}
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now().UTC()
	}
	if strings.TrimSpace(rec.Author) == "" {
		rec.Author = "reviewer"
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO review_replies (id, annotation_id, author, body, created_at)
VALUES (?, ?, ?, ?, ?)`,
		rec.ID,
		rec.AnnotationID,
		rec.Author,
		rec.Body,
		formatTimestamp(rec.CreatedAt),
	)
	if err != nil {
		return store.ReviewReplyRecord{}, fmt.Errorf("create review reply: %w", err)
	}
	return rec, nil
}

// ListReviewReplies returns all threaded replies for annotationID ordered oldest-first.
func (s *Store) ListReviewReplies(ctx context.Context, annotationID string) ([]store.ReviewReplyRecord, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, annotation_id, author, body, created_at
FROM review_replies
WHERE annotation_id = ?
ORDER BY created_at ASC`, annotationID)
	if err != nil {
		return nil, fmt.Errorf("list review replies: %w", err)
	}
	defer func() { _ = rows.Close() }()
	return scanReviewReplies(rows)
}

// ListWorkspaceReviewReplies returns all threaded replies for a workspace (and optional domain)
// in a single JOIN query ordered oldest-first, avoiding N+1 per-annotation lookups.
func (s *Store) ListWorkspaceReviewReplies(ctx context.Context, workspaceSlug, domainName string) ([]store.ReviewReplyRecord, error) {
	ws := strings.TrimSpace(workspaceSlug)
	dom := strings.TrimSpace(domainName)
	var (
		rows *sql.Rows
		err  error
	)
	if dom != "" {
		rows, err = s.db.QueryContext(ctx, `
SELECT r.id, r.annotation_id, r.author, r.body, r.created_at
FROM review_replies r
INNER JOIN review_annotations a ON a.id = r.annotation_id
WHERE a.workspace_slug = ? AND a.domain = ?
ORDER BY r.created_at ASC, r.id ASC`, ws, dom)
	} else {
		rows, err = s.db.QueryContext(ctx, `
SELECT r.id, r.annotation_id, r.author, r.body, r.created_at
FROM review_replies r
INNER JOIN review_annotations a ON a.id = r.annotation_id
WHERE a.workspace_slug = ?
ORDER BY r.created_at ASC, r.id ASC`, ws)
	}
	if err != nil {
		return nil, fmt.Errorf("list workspace review replies: %w", err)
	}
	defer func() { _ = rows.Close() }()
	return scanReviewReplies(rows)
}

func scanReviewReplies(rows *sql.Rows) ([]store.ReviewReplyRecord, error) {
	out := make([]store.ReviewReplyRecord, 0)
	for rows.Next() {
		var rec store.ReviewReplyRecord
		var createdRaw string
		if err := rows.Scan(&rec.ID, &rec.AnnotationID, &rec.Author, &rec.Body, &createdRaw); err != nil {
			return nil, err
		}
		ts, err := parseTimestamp(createdRaw)
		if err != nil {
			return nil, err
		}
		rec.CreatedAt = ts
		out = append(out, rec)
	}
	return out, rows.Err()
}

// UpsertAssetTags saves normalized tags and optional collection for an asset.
func (s *Store) UpsertAssetTags(ctx context.Context, rec store.AssetTagsRecord) (store.AssetTagsRecord, error) {
	rec.Tags = normalizeTagList(rec.Tags)
	rec.Collection = strings.TrimSpace(rec.Collection)
	rec.UpdatedAt = time.Now().UTC()
	tagsBytes, err := json.Marshal(rec.Tags)
	if err != nil {
		return store.AssetTagsRecord{}, err
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO asset_tags (workspace_slug, domain, target_id, tags_json, collection, updated_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (workspace_slug, domain, target_id) DO UPDATE SET
	tags_json = excluded.tags_json,
	collection = excluded.collection,
	updated_at = excluded.updated_at`,
		rec.WorkspaceSlug,
		rec.Domain,
		rec.TargetID,
		string(tagsBytes),
		rec.Collection,
		formatTimestamp(rec.UpdatedAt),
	)
	if err != nil {
		return store.AssetTagsRecord{}, fmt.Errorf("upsert asset tags: %w", err)
	}
	return rec, nil
}

// GetAssetTags fetches stored tags/collection for one asset.
func (s *Store) GetAssetTags(ctx context.Context, workspaceSlug, domainName, targetID string) (store.AssetTagsRecord, bool, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT workspace_slug, domain, target_id, tags_json, collection, updated_at
FROM asset_tags
WHERE workspace_slug = ? AND domain = ? AND target_id = ?`, workspaceSlug, domainName, targetID)
	rec, err := scanAssetTags(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.AssetTagsRecord{}, false, nil
		}
		return store.AssetTagsRecord{}, false, err
	}
	return rec, true, nil
}

// ListAssetTags lists asset tags/collections for a workspace with optional domain, tag, and collection filters.
func (s *Store) ListAssetTags(ctx context.Context, workspaceSlug, domainName, tag, collection string) ([]store.AssetTagsRecord, error) {
	ws := strings.TrimSpace(workspaceSlug)
	dom := strings.TrimSpace(domainName)
	col := strings.TrimSpace(collection)
	wantTag := strings.ToLower(strings.TrimSpace(tag))

	var rows *sql.Rows
	var err error
	if dom != "" {
		rows, err = s.db.QueryContext(ctx, `
SELECT workspace_slug, domain, target_id, tags_json, collection, updated_at
FROM asset_tags
WHERE workspace_slug = ? AND domain = ?
ORDER BY domain ASC, target_id ASC`, ws, dom)
	} else {
		rows, err = s.db.QueryContext(ctx, `
SELECT workspace_slug, domain, target_id, tags_json, collection, updated_at
FROM asset_tags
WHERE workspace_slug = ?
ORDER BY domain ASC, target_id ASC`, ws)
	}
	if err != nil {
		return nil, fmt.Errorf("list asset tags: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]store.AssetTagsRecord, 0)
	for rows.Next() {
		rec, scanErr := scanAssetTags(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		if col != "" && !strings.EqualFold(rec.Collection, col) {
			continue
		}
		if wantTag != "" && !containsTagFold(rec.Tags, wantTag) {
			continue
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// DeleteAssetTags removes tag/collection metadata for one asset.
func (s *Store) DeleteAssetTags(ctx context.Context, workspaceSlug, domainName, targetID string) error {
	_, err := s.db.ExecContext(ctx, `
DELETE FROM asset_tags
WHERE workspace_slug = ? AND domain = ? AND target_id = ?`, workspaceSlug, domainName, targetID)
	return err
}

func scanReviewAnnotation(sc jobScanner) (store.ReviewAnnotationRecord, error) {
	var rec store.ReviewAnnotationRecord
	var frameVal sql.NullInt64
	var resolvedInt int
	var createdRaw, updatedRaw string
	if err := sc.Scan(
		&rec.ID,
		&rec.WorkspaceSlug,
		&rec.Domain,
		&rec.TargetID,
		&rec.Author,
		&rec.Kind,
		&rec.CoordsJSON,
		&rec.RangeMsJSON,
		&frameVal,
		&rec.Biome,
		&rec.Body,
		&resolvedInt,
		&createdRaw,
		&updatedRaw,
	); err != nil {
		return store.ReviewAnnotationRecord{}, err
	}
	if frameVal.Valid {
		f := int(frameVal.Int64)
		rec.Frame = &f
	}
	rec.Resolved = resolvedInt != 0
	var err error
	if rec.CreatedAt, err = parseTimestamp(createdRaw); err != nil {
		return store.ReviewAnnotationRecord{}, err
	}
	if rec.UpdatedAt, err = parseTimestamp(updatedRaw); err != nil {
		return store.ReviewAnnotationRecord{}, err
	}
	return rec, nil
}

func scanAssetTags(sc jobScanner) (store.AssetTagsRecord, error) {
	var rec store.AssetTagsRecord
	var tagsRaw, updatedRaw string
	if err := sc.Scan(&rec.WorkspaceSlug, &rec.Domain, &rec.TargetID, &tagsRaw, &rec.Collection, &updatedRaw); err != nil {
		return store.AssetTagsRecord{}, err
	}
	var tags []string
	if strings.TrimSpace(tagsRaw) != "" {
		_ = json.Unmarshal([]byte(tagsRaw), &tags)
	}
	if tags == nil {
		tags = []string{}
	}
	rec.Tags = tags
	ts, err := parseTimestamp(updatedRaw)
	if err != nil {
		return store.AssetTagsRecord{}, err
	}
	rec.UpdatedAt = ts
	return rec, nil
}

func normalizeTagList(tags []string) []string {
	seen := make(map[string]struct{}, len(tags))
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		clean := strings.TrimSpace(t)
		if clean == "" {
			continue
		}
		key := strings.ToLower(clean)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, clean)
	}
	slices.Sort(out)
	return out
}

func containsTagFold(tags []string, needleLower string) bool {
	for _, t := range tags {
		if strings.ToLower(t) == needleLower {
			return true
		}
	}
	return false
}
