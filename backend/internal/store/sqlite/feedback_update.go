// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/store"
)

// UpsertFeedback inserts or updates review feedback for a workspace palette.
func (s *Store) UpsertFeedback(ctx context.Context, rec store.FeedbackRecord) (store.FeedbackRecord, error) {
	if strings.TrimSpace(rec.WorkspaceSlug) == "" || strings.TrimSpace(rec.PaletteID) == "" {
		return store.FeedbackRecord{}, domain.InvalidInputError("feedback workspaceSlug and paletteId are required", nil)
	}
	if rec.UpdatedAt.IsZero() {
		rec.UpdatedAt = time.Now().UTC()
	}
	if rec.BiomeNotesJSON == "" {
		rec.BiomeNotesJSON = "[]"
	}

	const query = `
INSERT INTO palette_feedback (workspace_slug, palette_id, status, notes, biome_notes_json, updated_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(workspace_slug, palette_id) DO UPDATE SET
	status = excluded.status,
	notes = excluded.notes,
	biome_notes_json = excluded.biome_notes_json,
	updated_at = excluded.updated_at;`

	_, err := s.db.ExecContext(
		ctx, query,
		rec.WorkspaceSlug, rec.PaletteID, rec.Status, rec.Notes, rec.BiomeNotesJSON,
		formatTimestamp(rec.UpdatedAt),
	)
	if err != nil {
		return store.FeedbackRecord{}, fmt.Errorf("upsert feedback: %w", err)
	}
	return s.GetFeedback(ctx, rec.WorkspaceSlug, rec.PaletteID)
}

// GetFeedback retrieves stored review feedback for a workspace palette.
func (s *Store) GetFeedback(ctx context.Context, workspaceSlug, paletteID string) (store.FeedbackRecord, error) {
	const query = `
SELECT workspace_slug, palette_id, status, notes, biome_notes_json, updated_at
FROM palette_feedback
WHERE workspace_slug = ? AND palette_id = ?;`
	var rec store.FeedbackRecord
	var updRaw string
	err := s.db.QueryRowContext(ctx, query, workspaceSlug, paletteID).Scan(
		&rec.WorkspaceSlug, &rec.PaletteID, &rec.Status, &rec.Notes, &rec.BiomeNotesJSON, &updRaw,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.FeedbackRecord{}, domain.NotFoundError("palette feedback not found", map[string]string{
				"workspace": workspaceSlug,
				"paletteId": paletteID,
			})
		}
		return store.FeedbackRecord{}, fmt.Errorf("get feedback: %w", err)
	}
	updAt, err := parseTimestamp(updRaw)
	if err != nil {
		return store.FeedbackRecord{}, err
	}
	rec.UpdatedAt = updAt
	return rec, nil
}

// RecordAuditRun inserts a PAL001-PAL004 audit execution record, generating a UUIDv7 ID if unset.
func (s *Store) RecordAuditRun(ctx context.Context, rec store.AuditRunRecord) (store.AuditRunRecord, error) {
	if strings.TrimSpace(rec.WorkspaceSlug) == "" || strings.TrimSpace(rec.PaletteID) == "" {
		return store.AuditRunRecord{}, domain.InvalidInputError("audit run workspaceSlug and paletteId are required", nil)
	}
	if rec.ID == "" {
		id, err := newUUIDv7()
		if err != nil {
			return store.AuditRunRecord{}, err
		}
		rec.ID = id
	}
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now().UTC()
	}
	passedInt := 0
	if rec.Passed {
		passedInt = 1
	}

	const query = `
INSERT INTO audit_runs (
	id, workspace_slug, palette_id, passed, pass_count, fail_count, report_json, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?);`
	_, err := s.db.ExecContext(
		ctx, query,
		rec.ID, rec.WorkspaceSlug, rec.PaletteID, passedInt,
		rec.PassCount, rec.FailCount, rec.ReportJSON, formatTimestamp(rec.CreatedAt),
	)
	if err != nil {
		return store.AuditRunRecord{}, fmt.Errorf("record audit run: %w", err)
	}
	return rec, nil
}

// GetUpdateCache retrieves the cached latest release metadata for a release channel.
func (s *Store) GetUpdateCache(ctx context.Context, channel string) (store.UpdateCacheRecord, error) {
	const query = `
SELECT channel, latest_version, latest_tag, release_url, asset_name, asset_sha256,
       manifest_verified, release_notes, published_at, checked_at
FROM update_cache
WHERE channel = ?;`
	var rec store.UpdateCacheRecord
	var manifestInt int
	var publishedRaw, checkedRaw string
	err := s.db.QueryRowContext(ctx, query, channel).Scan(
		&rec.Channel, &rec.LatestVersion, &rec.LatestTag, &rec.ReleaseURL,
		&rec.AssetName, &rec.AssetSHA256, &manifestInt, &rec.ReleaseNotes, &publishedRaw, &checkedRaw,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.UpdateCacheRecord{}, domain.NotFoundError("update cache entry not found", map[string]string{"channel": channel})
		}
		return store.UpdateCacheRecord{}, fmt.Errorf("get update cache: %w", err)
	}
	rec.ManifestVerified = manifestInt != 0
	if strings.TrimSpace(publishedRaw) != "" {
		if pubAt, pErr := parseTimestamp(publishedRaw); pErr == nil {
			rec.PublishedAt = &pubAt
		}
	}
	checkedAt, err := parseTimestamp(checkedRaw)
	if err != nil {
		return store.UpdateCacheRecord{}, err
	}
	rec.CheckedAt = checkedAt
	return rec, nil
}

// SaveUpdateCache inserts or updates cached release metadata for a release channel.
func (s *Store) SaveUpdateCache(ctx context.Context, rec store.UpdateCacheRecord) error {
	if strings.TrimSpace(rec.Channel) == "" {
		return domain.InvalidInputError("update cache channel is required", nil)
	}
	if rec.CheckedAt.IsZero() {
		rec.CheckedAt = time.Now().UTC()
	}
	manifestInt := 0
	if rec.ManifestVerified {
		manifestInt = 1
	}
	publishedRaw := ""
	if rec.PublishedAt != nil && !rec.PublishedAt.IsZero() {
		publishedRaw = formatTimestamp(*rec.PublishedAt)
	}

	const query = `
INSERT INTO update_cache (
	channel, latest_version, latest_tag, release_url, asset_name, asset_sha256,
	manifest_verified, release_notes, published_at, checked_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(channel) DO UPDATE SET
	latest_version = excluded.latest_version,
	latest_tag = excluded.latest_tag,
	release_url = excluded.release_url,
	asset_name = excluded.asset_name,
	asset_sha256 = excluded.asset_sha256,
	manifest_verified = excluded.manifest_verified,
	release_notes = excluded.release_notes,
	published_at = excluded.published_at,
	checked_at = excluded.checked_at;`

	_, err := s.db.ExecContext(
		ctx, query,
		rec.Channel, rec.LatestVersion, rec.LatestTag, rec.ReleaseURL,
		rec.AssetName, rec.AssetSHA256, manifestInt, rec.ReleaseNotes, publishedRaw,
		formatTimestamp(rec.CheckedAt),
	)
	if err != nil {
		return fmt.Errorf("save update cache: %w", err)
	}
	return nil
}
