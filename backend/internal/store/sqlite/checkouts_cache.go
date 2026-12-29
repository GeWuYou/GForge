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

// UpsertProjectCheckout inserts or updates a physical checkout/worktree bound to a logical project.
func (s *Store) UpsertProjectCheckout(ctx context.Context, rec store.ProjectCheckoutRecord) (store.ProjectCheckoutRecord, error) {
	if strings.TrimSpace(rec.ProjectID) == "" || strings.TrimSpace(rec.CheckoutID) == "" || strings.TrimSpace(rec.Path) == "" {
		return store.ProjectCheckoutRecord{}, domain.InvalidInputError("projectId, checkoutId, and path are required", nil)
	}
	now := time.Now().UTC()
	rec.UpdatedAt = now
	if strings.TrimSpace(rec.Label) == "" {
		rec.Label = rec.CheckoutID
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return store.ProjectCheckoutRecord{}, fmt.Errorf("begin upsert checkout: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if rec.IsActive {
		if _, err := tx.ExecContext(ctx, `UPDATE project_checkouts SET is_active = 0 WHERE project_id = ?;`, rec.ProjectID); err != nil {
			return store.ProjectCheckoutRecord{}, fmt.Errorf("clear active checkout: %w", err)
		}
	}

	// Clear any conflicting row that previously owned the same physical path under a different key.
	if _, err := tx.ExecContext(
		ctx,
		`DELETE FROM project_checkouts WHERE path = ? AND NOT (project_id = ? AND checkout_id = ?);`,
		rec.Path, rec.ProjectID, rec.CheckoutID,
	); err != nil {
		return store.ProjectCheckoutRecord{}, fmt.Errorf("clear conflicting checkout path: %w", err)
	}

	const query = `
INSERT INTO project_checkouts
	(project_id, checkout_id, label, path, branch, is_active, is_primary, review_store_uri, preview_store_uri, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(project_id, checkout_id) DO UPDATE SET
	label = excluded.label,
	path = excluded.path,
	branch = excluded.branch,
	is_active = excluded.is_active,
	is_primary = excluded.is_primary,
	review_store_uri = excluded.review_store_uri,
	preview_store_uri = excluded.preview_store_uri,
	updated_at = excluded.updated_at;`

	_, err = tx.ExecContext(
		ctx, query,
		rec.ProjectID, rec.CheckoutID, rec.Label, rec.Path, rec.Branch,
		boolToInt(rec.IsActive), boolToInt(rec.IsPrimary),
		rec.ReviewStoreURI, rec.PreviewStoreURI, formatTimestamp(rec.UpdatedAt),
	)
	if err != nil {
		return store.ProjectCheckoutRecord{}, fmt.Errorf("upsert checkout %s/%s: %w", rec.ProjectID, rec.CheckoutID, err)
	}
	if err := tx.Commit(); err != nil {
		return store.ProjectCheckoutRecord{}, fmt.Errorf("commit upsert checkout: %w", err)
	}
	return rec, nil
}

// ListProjectCheckouts returns all checkouts bound to projectID ordered with active/primary first.
func (s *Store) ListProjectCheckouts(ctx context.Context, projectID string) ([]store.ProjectCheckoutRecord, error) {
	const query = `
SELECT project_id, checkout_id, label, path, branch, is_active, is_primary, review_store_uri, preview_store_uri, updated_at
FROM project_checkouts
WHERE project_id = ?
ORDER BY is_active DESC, is_primary DESC, updated_at DESC, checkout_id ASC;`
	rows, err := s.db.QueryContext(ctx, query, projectID)
	if err != nil {
		return nil, fmt.Errorf("list project checkouts: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]store.ProjectCheckoutRecord, 0)
	for rows.Next() {
		rec, scanErr := scanCheckout(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// ActivateProjectCheckout marks checkoutID active for projectID and updates workspaces.path.
func (s *Store) ActivateProjectCheckout(ctx context.Context, projectID, checkoutID string) (store.ProjectCheckoutRecord, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return store.ProjectCheckoutRecord{}, fmt.Errorf("begin activate checkout: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	const selectQ = `
SELECT project_id, checkout_id, label, path, branch, is_active, is_primary, review_store_uri, preview_store_uri, updated_at
FROM project_checkouts
WHERE project_id = ? AND checkout_id = ?;`
	rec, err := scanCheckout(tx.QueryRowContext(ctx, selectQ, projectID, checkoutID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.ProjectCheckoutRecord{}, domain.NotFoundError("checkout not found", map[string]string{"projectId": projectID, "checkoutId": checkoutID})
		}
		return store.ProjectCheckoutRecord{}, err
	}

	now := time.Now().UTC()
	if _, err := tx.ExecContext(ctx, `UPDATE project_checkouts SET is_active = 0 WHERE project_id = ?;`, projectID); err != nil {
		return store.ProjectCheckoutRecord{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE project_checkouts SET is_active = 1, updated_at = ? WHERE project_id = ? AND checkout_id = ?;`, formatTimestamp(now), projectID, checkoutID); err != nil {
		return store.ProjectCheckoutRecord{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE workspaces SET path = ?, updated_at = ? WHERE slug = ?;`, rec.Path, formatTimestamp(now), projectID); err != nil {
		return store.ProjectCheckoutRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return store.ProjectCheckoutRecord{}, err
	}
	rec.IsActive = true
	rec.UpdatedAt = now
	return rec, nil
}

// DeleteProjectCheckout removes one checkout entry without affecting project reviews.
func (s *Store) DeleteProjectCheckout(ctx context.Context, projectID, checkoutID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM project_checkouts WHERE project_id = ? AND checkout_id = ?;`, projectID, checkoutID)
	if err != nil {
		return fmt.Errorf("delete checkout %s/%s: %w", projectID, checkoutID, err)
	}
	return nil
}

// GetAuditCache looks up a cached domain gate summary by content SHA-256.
func (s *Store) GetAuditCache(ctx context.Context, projectID, domainName, relAssetID, contentSHA256 string) (store.AuditCacheRecord, bool, error) {
	const query = `
SELECT project_id, domain, rel_asset_id, content_sha256, passed, pass_count, fail_count, summary_json, updated_at
FROM audit_cache
WHERE project_id = ? AND domain = ? AND rel_asset_id = ? AND content_sha256 = ?;`
	var rec store.AuditCacheRecord
	var passedInt int
	var updRaw string
	err := s.db.QueryRowContext(ctx, query, projectID, domainName, relAssetID, contentSHA256).Scan(
		&rec.ProjectID, &rec.Domain, &rec.RelAssetID, &rec.ContentSHA256,
		&passedInt, &rec.PassCount, &rec.FailCount, &rec.SummaryJSON, &updRaw,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.AuditCacheRecord{}, false, nil
		}
		return store.AuditCacheRecord{}, false, fmt.Errorf("get audit cache: %w", err)
	}
	rec.Passed = passedInt != 0
	if ts, pErr := parseTimestamp(updRaw); pErr == nil {
		rec.UpdatedAt = ts
	}
	return rec, true, nil
}

// PutAuditCache upserts a cached audit run keyed by content SHA-256.
func (s *Store) PutAuditCache(ctx context.Context, rec store.AuditCacheRecord) error {
	if strings.TrimSpace(rec.ProjectID) == "" || strings.TrimSpace(rec.Domain) == "" ||
		strings.TrimSpace(rec.RelAssetID) == "" || strings.TrimSpace(rec.ContentSHA256) == "" {
		return nil
	}
	now := time.Now().UTC()
	if rec.SummaryJSON == "" {
		rec.SummaryJSON = "{}"
	}
	const query = `
INSERT INTO audit_cache
	(project_id, domain, rel_asset_id, content_sha256, passed, pass_count, fail_count, summary_json, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(project_id, domain, rel_asset_id, content_sha256) DO UPDATE SET
	passed = excluded.passed,
	pass_count = excluded.pass_count,
	fail_count = excluded.fail_count,
	summary_json = excluded.summary_json,
	updated_at = excluded.updated_at;`
	_, err := s.db.ExecContext(
		ctx, query,
		rec.ProjectID, rec.Domain, rec.RelAssetID, rec.ContentSHA256,
		boolToInt(rec.Passed), rec.PassCount, rec.FailCount, rec.SummaryJSON, formatTimestamp(now),
	)
	if err != nil {
		return fmt.Errorf("put audit cache: %w", err)
	}
	return nil
}

// UpsertStagedBatch persists a staged candidate media batch.
func (s *Store) UpsertStagedBatch(ctx context.Context, rec store.StagedBatchRecord) (store.StagedBatchRecord, error) {
	if strings.TrimSpace(rec.ID) == "" {
		id, err := newUUIDv7()
		if err != nil {
			return store.StagedBatchRecord{}, err
		}
		rec.ID = id
	}
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now().UTC()
	}
	const query = `
INSERT INTO staged_batches (id, project_id, domain, title, origin, store_uri, manifest_json, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
	domain = excluded.domain,
	title = excluded.title,
	origin = excluded.origin,
	store_uri = excluded.store_uri,
	manifest_json = excluded.manifest_json;`
	_, err := s.db.ExecContext(
		ctx, query,
		rec.ID, rec.ProjectID, rec.Domain, rec.Title, rec.Origin,
		rec.StoreURI, rec.ManifestJSON, formatTimestamp(rec.CreatedAt),
	)
	if err != nil {
		return store.StagedBatchRecord{}, fmt.Errorf("upsert staged batch: %w", err)
	}
	return rec, nil
}

// ListStagedBatches lists staged preview batches for a project (optionally filtered by domain).
func (s *Store) ListStagedBatches(ctx context.Context, projectID, domainName string, limit int) ([]store.StagedBatchRecord, error) {
	return s.ListStagedBatchesPage(ctx, projectID, domainName, limit, 0)
}

// ListStagedBatchesPage lists staged preview batches with explicit limit and offset pagination.
func (s *Store) ListStagedBatchesPage(ctx context.Context, projectID, domainName string, limit, offset int) ([]store.StagedBatchRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	var rows *sql.Rows
	var err error
	if strings.TrimSpace(domainName) != "" {
		rows, err = s.db.QueryContext(ctx, `
SELECT id, project_id, domain, title, origin, store_uri, manifest_json, created_at
FROM staged_batches
WHERE project_id = ? AND domain = ?
ORDER BY created_at DESC, id DESC
LIMIT ? OFFSET ?;`, projectID, domainName, limit, offset)
	} else {
		rows, err = s.db.QueryContext(ctx, `
SELECT id, project_id, domain, title, origin, store_uri, manifest_json, created_at
FROM staged_batches
WHERE project_id = ?
ORDER BY created_at DESC, id DESC
LIMIT ? OFFSET ?;`, projectID, limit, offset)
	}
	if err != nil {
		return nil, fmt.Errorf("list staged batches: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]store.StagedBatchRecord, 0)
	for rows.Next() {
		rec, scanErr := scanStagedBatch(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// GetStagedBatch fetches one staged preview batch by ID.
func (s *Store) GetStagedBatch(ctx context.Context, id string) (store.StagedBatchRecord, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, project_id, domain, title, origin, store_uri, manifest_json, created_at
FROM staged_batches
WHERE id = ?;`, id)
	rec, err := scanStagedBatch(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.StagedBatchRecord{}, domain.NotFoundError("staged batch not found", map[string]string{"id": id})
		}
		return store.StagedBatchRecord{}, err
	}
	return rec, nil
}

func scanCheckout(sc rowScanner) (store.ProjectCheckoutRecord, error) {
	var rec store.ProjectCheckoutRecord
	var activeInt, primaryInt int
	var updRaw string
	if err := sc.Scan(
		&rec.ProjectID, &rec.CheckoutID, &rec.Label, &rec.Path, &rec.Branch,
		&activeInt, &primaryInt, &rec.ReviewStoreURI, &rec.PreviewStoreURI, &updRaw,
	); err != nil {
		return store.ProjectCheckoutRecord{}, err
	}
	rec.IsActive = activeInt != 0
	rec.IsPrimary = primaryInt != 0
	if ts, err := parseTimestamp(updRaw); err == nil {
		rec.UpdatedAt = ts
	}
	return rec, nil
}

func scanStagedBatch(sc rowScanner) (store.StagedBatchRecord, error) {
	var rec store.StagedBatchRecord
	var createdRaw string
	if err := sc.Scan(
		&rec.ID, &rec.ProjectID, &rec.Domain, &rec.Title,
		&rec.Origin, &rec.StoreURI, &rec.ManifestJSON, &createdRaw,
	); err != nil {
		return store.StagedBatchRecord{}, err
	}
	if ts, err := parseTimestamp(createdRaw); err == nil {
		rec.CreatedAt = ts
	}
	return rec, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
