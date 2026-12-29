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

// CreateSpecSnapshot inserts a new auto-versioned spec snapshot record.
func (s *Store) CreateSpecSnapshot(ctx context.Context, rec store.SpecSnapshotRecord) (store.SpecSnapshotRecord, error) {
	if strings.TrimSpace(rec.WorkspaceSlug) == "" || strings.TrimSpace(rec.Domain) == "" || strings.TrimSpace(rec.TargetID) == "" {
		return store.SpecSnapshotRecord{}, domain.InvalidInputError("workspaceSlug, domain, and targetId are required for snapshot", nil)
	}
	if strings.TrimSpace(rec.ID) == "" {
		id, err := newUUIDv7()
		if err != nil {
			return store.SpecSnapshotRecord{}, err
		}
		rec.ID = id
	}
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now().UTC()
	}
	if strings.TrimSpace(rec.Author) == "" {
		rec.Author = "user"
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return store.SpecSnapshotRecord{}, fmt.Errorf("begin create snapshot tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if rec.Version <= 0 {
		var maxVer sql.NullInt64
		if err := tx.QueryRowContext(
			ctx,
			`SELECT MAX(version) FROM spec_snapshots WHERE workspace_slug = ? AND domain = ? AND target_id = ?`,
			rec.WorkspaceSlug, rec.Domain, rec.TargetID,
		).Scan(&maxVer); err != nil {
			return store.SpecSnapshotRecord{}, fmt.Errorf("query max snapshot version: %w", err)
		}
		rec.Version = int(maxVer.Int64) + 1
	}

	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO spec_snapshots
			(id, workspace_slug, domain, target_id, version, label, author, content_sha256, payload_json, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rec.ID,
		rec.WorkspaceSlug,
		rec.Domain,
		rec.TargetID,
		rec.Version,
		rec.Label,
		rec.Author,
		rec.ContentSHA256,
		rec.PayloadJSON,
		formatTimestamp(rec.CreatedAt),
	)
	if err != nil {
		return store.SpecSnapshotRecord{}, fmt.Errorf("insert spec snapshot: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return store.SpecSnapshotRecord{}, fmt.Errorf("commit spec snapshot: %w", err)
	}
	return rec, nil
}

// GetSpecSnapshot fetches one spec snapshot by ID.
func (s *Store) GetSpecSnapshot(ctx context.Context, id string) (store.SpecSnapshotRecord, error) {
	row := s.db.QueryRowContext(
		ctx,
		`SELECT id, workspace_slug, domain, target_id, version, label, author, content_sha256, payload_json, created_at
		 FROM spec_snapshots WHERE id = ?`,
		strings.TrimSpace(id),
	)
	return scanSpecSnapshot(row)
}

// ListSpecSnapshots lists spec snapshots for a workspace, optionally filtered by domain and targetId.
func (s *Store) ListSpecSnapshots(ctx context.Context, workspaceSlug, domainName, targetID string, limit int) ([]store.SpecSnapshotRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	ws := strings.TrimSpace(workspaceSlug)
	dom := strings.TrimSpace(domainName)
	tid := strings.TrimSpace(targetID)

	var (
		rows *sql.Rows
		err  error
	)
	switch {
	case dom != "" && tid != "":
		rows, err = s.db.QueryContext(
			ctx,
			`SELECT id, workspace_slug, domain, target_id, version, label, author, content_sha256, payload_json, created_at
			 FROM spec_snapshots
			 WHERE workspace_slug = ? AND domain = ? AND target_id = ?
			 ORDER BY version DESC, created_at DESC LIMIT ?`,
			ws, dom, tid, limit,
		)
	case dom != "":
		rows, err = s.db.QueryContext(
			ctx,
			`SELECT id, workspace_slug, domain, target_id, version, label, author, content_sha256, payload_json, created_at
			 FROM spec_snapshots
			 WHERE workspace_slug = ? AND domain = ?
			 ORDER BY created_at DESC, version DESC LIMIT ?`,
			ws, dom, limit,
		)
	default:
		rows, err = s.db.QueryContext(
			ctx,
			`SELECT id, workspace_slug, domain, target_id, version, label, author, content_sha256, payload_json, created_at
			 FROM spec_snapshots
			 WHERE workspace_slug = ?
			 ORDER BY created_at DESC, version DESC LIMIT ?`,
			ws, limit,
		)
	}
	if err != nil {
		return nil, fmt.Errorf("list spec snapshots: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]store.SpecSnapshotRecord, 0)
	for rows.Next() {
		rec, sErr := scanSpecSnapshot(rows)
		if sErr != nil {
			return nil, sErr
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate spec snapshots: %w", err)
	}
	return out, nil
}

// RenameSpecSnapshotTarget cascades an asset rename to versioned spec snapshots.
func (s *Store) RenameSpecSnapshotTarget(ctx context.Context, workspaceSlug, domainName, oldTargetID, newTargetID string) error {
	ws := strings.TrimSpace(workspaceSlug)
	dom := strings.TrimSpace(domainName)
	oldID := strings.TrimSpace(oldTargetID)
	newID := strings.TrimSpace(newTargetID)
	if ws == "" || dom == "" || oldID == "" || newID == "" || oldID == newID {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin rename spec snapshots tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var existingMax sql.NullInt64
	if err := tx.QueryRowContext(
		ctx,
		`SELECT MAX(version) FROM spec_snapshots WHERE workspace_slug = ? AND domain = ? AND target_id = ?`,
		ws, dom, newID,
	).Scan(&existingMax); err != nil {
		return fmt.Errorf("query existing snapshot max version: %w", err)
	}

	if existingMax.Valid && existingMax.Int64 > 0 {
		_, err = tx.ExecContext(
			ctx,
			`UPDATE spec_snapshots
			 SET target_id = ?, version = version + ?
			 WHERE workspace_slug = ? AND domain = ? AND target_id = ?`,
			newID, existingMax.Int64, ws, dom, oldID,
		)
	} else {
		_, err = tx.ExecContext(
			ctx,
			`UPDATE spec_snapshots
			 SET target_id = ?
			 WHERE workspace_slug = ? AND domain = ? AND target_id = ?`,
			newID, ws, dom, oldID,
		)
	}
	if err != nil {
		return fmt.Errorf("rename spec snapshots target: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit rename spec snapshots tx: %w", err)
	}
	return nil
}

// DeleteSpecSnapshotsByTarget deletes all versioned spec snapshots belonging to an asset.
func (s *Store) DeleteSpecSnapshotsByTarget(ctx context.Context, workspaceSlug, domainName, targetID string) error {
	_, err := s.db.ExecContext(
		ctx,
		`DELETE FROM spec_snapshots WHERE workspace_slug = ? AND domain = ? AND target_id = ?`,
		strings.TrimSpace(workspaceSlug),
		strings.TrimSpace(domainName),
		strings.TrimSpace(targetID),
	)
	if err != nil {
		return fmt.Errorf("delete spec snapshots by target: %w", err)
	}
	return nil
}

type snapshotScanner interface {
	Scan(dest ...any) error
}

func scanSpecSnapshot(sc snapshotScanner) (store.SpecSnapshotRecord, error) {
	var (
		rec       store.SpecSnapshotRecord
		createdAt string
	)
	if err := sc.Scan(
		&rec.ID,
		&rec.WorkspaceSlug,
		&rec.Domain,
		&rec.TargetID,
		&rec.Version,
		&rec.Label,
		&rec.Author,
		&rec.ContentSHA256,
		&rec.PayloadJSON,
		&createdAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.SpecSnapshotRecord{}, domain.NotFoundError("spec snapshot not found", nil)
		}
		return store.SpecSnapshotRecord{}, fmt.Errorf("scan spec snapshot: %w", err)
	}
	ts, err := parseTimestamp(createdAt)
	if err != nil {
		return store.SpecSnapshotRecord{}, err
	}
	rec.CreatedAt = ts
	return rec, nil
}
