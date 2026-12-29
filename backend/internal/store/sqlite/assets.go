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

// UpsertAssetFeedback inserts or updates human review feedback for any asset domain.
func (s *Store) UpsertAssetFeedback(ctx context.Context, rec store.AssetFeedbackRecord) (store.AssetFeedbackRecord, error) {
	if strings.TrimSpace(rec.WorkspaceSlug) == "" || strings.TrimSpace(rec.Domain) == "" || strings.TrimSpace(rec.TargetID) == "" {
		return store.AssetFeedbackRecord{}, domain.InvalidInputError("asset feedback workspaceSlug, domain, and targetId are required", nil)
	}
	if rec.UpdatedAt.IsZero() {
		rec.UpdatedAt = time.Now().UTC()
	}
	if rec.DetailJSON == "" {
		rec.DetailJSON = "{}"
	}

	const query = `
INSERT INTO asset_feedback (workspace_slug, domain, target_id, status, notes, detail_json, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(workspace_slug, domain, target_id) DO UPDATE SET
	status = excluded.status,
	notes = excluded.notes,
	detail_json = excluded.detail_json,
	updated_at = excluded.updated_at;`

	_, err := s.db.ExecContext(
		ctx, query,
		rec.WorkspaceSlug, rec.Domain, rec.TargetID, rec.Status, rec.Notes, rec.DetailJSON,
		formatTimestamp(rec.UpdatedAt),
	)
	if err != nil {
		return store.AssetFeedbackRecord{}, fmt.Errorf("upsert asset feedback: %w", err)
	}
	return s.GetAssetFeedback(ctx, rec.WorkspaceSlug, rec.Domain, rec.TargetID)
}

// GetAssetFeedback retrieves stored review feedback for a single asset target.
func (s *Store) GetAssetFeedback(ctx context.Context, workspaceSlug, domainName, targetID string) (store.AssetFeedbackRecord, error) {
	const query = `
SELECT workspace_slug, domain, target_id, status, notes, detail_json, updated_at
FROM asset_feedback
WHERE workspace_slug = ? AND domain = ? AND target_id = ?;`
	var rec store.AssetFeedbackRecord
	var updRaw string
	err := s.db.QueryRowContext(ctx, query, workspaceSlug, domainName, targetID).Scan(
		&rec.WorkspaceSlug, &rec.Domain, &rec.TargetID, &rec.Status, &rec.Notes, &rec.DetailJSON, &updRaw,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.AssetFeedbackRecord{}, domain.NotFoundError("asset feedback not found", map[string]string{
				"workspace": workspaceSlug,
				"domain":    domainName,
				"targetId":  targetID,
			})
		}
		return store.AssetFeedbackRecord{}, fmt.Errorf("get asset feedback: %w", err)
	}
	updAt, err := parseTimestamp(updRaw)
	if err != nil {
		return store.AssetFeedbackRecord{}, err
	}
	rec.UpdatedAt = updAt
	return rec, nil
}

// ListAssetFeedback lists review feedback records for a workspace, optionally filtered by domain.
// When limit <= 0, all matching records are returned without truncation.
func (s *Store) ListAssetFeedback(ctx context.Context, workspaceSlug, domainName string, limit int) ([]store.AssetFeedbackRecord, error) {
	hasDomain := strings.TrimSpace(domainName) != ""
	if limit <= 0 {
		if hasDomain {
			const query = `
SELECT workspace_slug, domain, target_id, status, notes, detail_json, updated_at
FROM asset_feedback
WHERE workspace_slug = ? AND domain = ?
ORDER BY updated_at DESC, target_id ASC;`
			return s.queryAssetFeedback(ctx, query, workspaceSlug, domainName)
		}
		const query = `
SELECT workspace_slug, domain, target_id, status, notes, detail_json, updated_at
FROM asset_feedback
WHERE workspace_slug = ?
ORDER BY updated_at DESC, domain ASC, target_id ASC;`
		return s.queryAssetFeedback(ctx, query, workspaceSlug)
	}
	if hasDomain {
		const query = `
SELECT workspace_slug, domain, target_id, status, notes, detail_json, updated_at
FROM asset_feedback
WHERE workspace_slug = ? AND domain = ?
ORDER BY updated_at DESC, target_id ASC
LIMIT ?;`
		return s.queryAssetFeedback(ctx, query, workspaceSlug, domainName, limit)
	}
	const query = `
SELECT workspace_slug, domain, target_id, status, notes, detail_json, updated_at
FROM asset_feedback
WHERE workspace_slug = ?
ORDER BY updated_at DESC, domain ASC, target_id ASC
LIMIT ?;`
	return s.queryAssetFeedback(ctx, query, workspaceSlug, limit)
}

// DeleteAssetFeedback removes one asset feedback record if present.
func (s *Store) DeleteAssetFeedback(ctx context.Context, workspaceSlug, domainName, targetID string) error {
	_, err := s.db.ExecContext(
		ctx,
		`DELETE FROM asset_feedback WHERE workspace_slug = ? AND domain = ? AND target_id = ?;`,
		workspaceSlug, domainName, targetID,
	)
	if err != nil {
		return fmt.Errorf("delete asset feedback: %w", err)
	}
	return nil
}

func (s *Store) queryAssetFeedback(ctx context.Context, query string, args ...any) ([]store.AssetFeedbackRecord, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list asset feedback: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	out := make([]store.AssetFeedbackRecord, 0)
	for rows.Next() {
		var rec store.AssetFeedbackRecord
		var updRaw string
		if err := rows.Scan(
			&rec.WorkspaceSlug, &rec.Domain, &rec.TargetID, &rec.Status, &rec.Notes, &rec.DetailJSON, &updRaw,
		); err != nil {
			return nil, fmt.Errorf("scan asset feedback: %w", err)
		}
		updAt, err := parseTimestamp(updRaw)
		if err != nil {
			return nil, err
		}
		rec.UpdatedAt = updAt
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate asset feedback: %w", err)
	}
	return out, nil
}

// RecordAssetAuditRun inserts an automated audit run for any asset domain, generating a UUIDv7 ID if unset.
func (s *Store) RecordAssetAuditRun(ctx context.Context, rec store.AssetAuditRunRecord) (store.AssetAuditRunRecord, error) {
	if strings.TrimSpace(rec.WorkspaceSlug) == "" || strings.TrimSpace(rec.Domain) == "" || strings.TrimSpace(rec.TargetID) == "" {
		return store.AssetAuditRunRecord{}, domain.InvalidInputError("asset audit run workspaceSlug, domain, and targetId are required", nil)
	}
	if rec.ID == "" {
		id, err := newUUIDv7()
		if err != nil {
			return store.AssetAuditRunRecord{}, err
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
INSERT INTO asset_audit_runs (
	id, workspace_slug, domain, target_id, passed, pass_count, fail_count, report_json, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);`
	_, err := s.db.ExecContext(
		ctx, query,
		rec.ID, rec.WorkspaceSlug, rec.Domain, rec.TargetID,
		passedInt, rec.PassCount, rec.FailCount, rec.ReportJSON,
		formatTimestamp(rec.CreatedAt),
	)
	if err != nil {
		return store.AssetAuditRunRecord{}, fmt.Errorf("record asset audit run: %w", err)
	}
	return rec, nil
}

// ListAssetAuditRuns lists recorded audit runs for a workspace, optionally filtered by domain and targetId.
func (s *Store) ListAssetAuditRuns(ctx context.Context, workspaceSlug, domainName, targetID string, limit int) ([]store.AssetAuditRunRecord, error) {
	limit = clampQueryLimit(limit)
	hasDomain := strings.TrimSpace(domainName) != ""
	hasTarget := strings.TrimSpace(targetID) != ""

	if hasDomain && hasTarget {
		const query = `
SELECT id, workspace_slug, domain, target_id, passed, pass_count, fail_count, report_json, created_at
FROM asset_audit_runs
WHERE workspace_slug = ? AND domain = ? AND target_id = ?
ORDER BY created_at DESC, id DESC
LIMIT ?;`
		return s.queryAssetAuditRuns(ctx, query, workspaceSlug, domainName, targetID, limit)
	}
	if hasDomain {
		const query = `
SELECT id, workspace_slug, domain, target_id, passed, pass_count, fail_count, report_json, created_at
FROM asset_audit_runs
WHERE workspace_slug = ? AND domain = ?
ORDER BY created_at DESC, id DESC
LIMIT ?;`
		return s.queryAssetAuditRuns(ctx, query, workspaceSlug, domainName, limit)
	}
	const query = `
SELECT id, workspace_slug, domain, target_id, passed, pass_count, fail_count, report_json, created_at
FROM asset_audit_runs
WHERE workspace_slug = ?
ORDER BY created_at DESC, id DESC
LIMIT ?;`
	return s.queryAssetAuditRuns(ctx, query, workspaceSlug, limit)
}

func (s *Store) queryAssetAuditRuns(ctx context.Context, query string, args ...any) ([]store.AssetAuditRunRecord, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list asset audit runs: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	out := make([]store.AssetAuditRunRecord, 0)
	for rows.Next() {
		var rec store.AssetAuditRunRecord
		var passedInt int
		var createdRaw string
		if err := rows.Scan(
			&rec.ID, &rec.WorkspaceSlug, &rec.Domain, &rec.TargetID,
			&passedInt, &rec.PassCount, &rec.FailCount, &rec.ReportJSON, &createdRaw,
		); err != nil {
			return nil, fmt.Errorf("scan asset audit run: %w", err)
		}
		rec.Passed = passedInt != 0
		createdAt, err := parseTimestamp(createdRaw)
		if err != nil {
			return nil, err
		}
		rec.CreatedAt = createdAt
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate asset audit runs: %w", err)
	}
	return out, nil
}

func clampQueryLimit(limit int) int {
	if limit <= 0 {
		return 50
	}
	if limit > 200 {
		return 200
	}
	return limit
}
