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

// CreateJob inserts a new async job record into SQLite.
func (s *Store) CreateJob(ctx context.Context, rec store.JobRecord) (store.JobRecord, error) {
	if strings.TrimSpace(rec.ID) == "" {
		id, err := newUUIDv7()
		if err != nil {
			return store.JobRecord{}, err
		}
		rec.ID = id
	}
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now().UTC()
	}
	if strings.TrimSpace(rec.LogsJSON) == "" {
		rec.LogsJSON = "[]"
	}
	started := formatOptionalTimestamp(rec.StartedAt)
	finished := formatOptionalTimestamp(rec.FinishedAt)

	_, err := s.db.ExecContext(ctx, `
INSERT INTO jobs
	(id, workspace_slug, kind, target_id, params_json, status, progress_pct, message, result_json, error, logs_json, created_at, started_at, finished_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rec.ID,
		rec.WorkspaceSlug,
		rec.Kind,
		rec.TargetID,
		rec.ParamsJSON,
		rec.Status,
		rec.ProgressPct,
		rec.Message,
		rec.ResultJSON,
		rec.Error,
		rec.LogsJSON,
		formatTimestamp(rec.CreatedAt),
		started,
		finished,
	)
	if err != nil {
		return store.JobRecord{}, fmt.Errorf("create job %s: %w", rec.ID, err)
	}
	return rec, nil
}

// UpdateJob updates status, progress, logs, result, error, and lifecycle timestamps for a non-terminal job.
// Terminal states ('cancelled', 'succeeded', 'failed') are immutable in SQLite; if already terminal,
// UpdateJob returns the existing persisted terminal record without overwriting it.
func (s *Store) UpdateJob(ctx context.Context, rec store.JobRecord) (store.JobRecord, error) {
	if strings.TrimSpace(rec.LogsJSON) == "" {
		rec.LogsJSON = "[]"
	}
	res, err := s.db.ExecContext(ctx, `
UPDATE jobs
SET status = ?, progress_pct = ?, message = ?, result_json = ?, error = ?, logs_json = ?, started_at = ?, finished_at = ?
WHERE id = ? AND status NOT IN ('cancelled', 'succeeded', 'failed')`,
		rec.Status,
		rec.ProgressPct,
		rec.Message,
		rec.ResultJSON,
		rec.Error,
		rec.LogsJSON,
		formatOptionalTimestamp(rec.StartedAt),
		formatOptionalTimestamp(rec.FinishedAt),
		rec.ID,
	)
	if err != nil {
		return store.JobRecord{}, fmt.Errorf("update job %s: %w", rec.ID, err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		existing, gErr := s.GetJob(ctx, rec.ID)
		if gErr != nil {
			return store.JobRecord{}, gErr
		}
		return existing, nil
	}
	return rec, nil
}

// FailOrphanedJobs transitions any leftover queued/running jobs to failed after a daemon crash/restart.
func (s *Store) FailOrphanedJobs(ctx context.Context, reason string, finishedAt time.Time) (int64, error) {
	if finishedAt.IsZero() {
		finishedAt = time.Now().UTC()
	}
	if strings.TrimSpace(reason) == "" {
		reason = "interrupted by daemon restart"
	}
	res, err := s.db.ExecContext(ctx, `
UPDATE jobs
SET status = 'failed', message = 'failed', error = ?, finished_at = ?
WHERE status IN ('queued', 'running')`,
		reason,
		formatTimestamp(finishedAt),
	)
	if err != nil {
		return 0, fmt.Errorf("fail orphaned jobs: %w", err)
	}
	affected, _ := res.RowsAffected()
	return affected, nil
}

// GetJob fetches a single job by ID.
func (s *Store) GetJob(ctx context.Context, id string) (store.JobRecord, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, workspace_slug, kind, target_id, params_json, status, progress_pct, message, result_json, error, logs_json, created_at, started_at, finished_at
FROM jobs
WHERE id = ?`, id)
	rec, err := scanJobRow(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.JobRecord{}, domain.NotFoundError("job not found: "+id, nil)
		}
		return store.JobRecord{}, fmt.Errorf("get job %s: %w", id, err)
	}
	return rec, nil
}

// ListJobs lists recent jobs optionally filtered by workspace slug and status.
func (s *Store) ListJobs(ctx context.Context, workspaceSlug, status string, limit int) ([]store.JobRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	ws := strings.TrimSpace(workspaceSlug)
	st := strings.TrimSpace(status)

	var rows *sql.Rows
	var err error
	switch {
	case ws != "" && st != "":
		rows, err = s.db.QueryContext(ctx, `
SELECT id, workspace_slug, kind, target_id, params_json, status, progress_pct, message, result_json, error, logs_json, created_at, started_at, finished_at
FROM jobs
WHERE workspace_slug = ? AND status = ?
ORDER BY created_at DESC
LIMIT ?`, ws, st, limit)
	case ws != "":
		rows, err = s.db.QueryContext(ctx, `
SELECT id, workspace_slug, kind, target_id, params_json, status, progress_pct, message, result_json, error, logs_json, created_at, started_at, finished_at
FROM jobs
WHERE workspace_slug = ?
ORDER BY created_at DESC
LIMIT ?`, ws, limit)
	case st != "":
		rows, err = s.db.QueryContext(ctx, `
SELECT id, workspace_slug, kind, target_id, params_json, status, progress_pct, message, result_json, error, logs_json, created_at, started_at, finished_at
FROM jobs
WHERE status = ?
ORDER BY created_at DESC
LIMIT ?`, st, limit)
	default:
		rows, err = s.db.QueryContext(ctx, `
SELECT id, workspace_slug, kind, target_id, params_json, status, progress_pct, message, result_json, error, logs_json, created_at, started_at, finished_at
FROM jobs
ORDER BY created_at DESC
LIMIT ?`, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("list jobs: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]store.JobRecord, 0)
	for rows.Next() {
		rec, scanErr := scanJobRow(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

type jobScanner interface {
	Scan(dest ...any) error
}

func scanJobRow(sc jobScanner) (store.JobRecord, error) {
	var rec store.JobRecord
	var createdRaw, startedRaw, finishedRaw string
	if err := sc.Scan(
		&rec.ID,
		&rec.WorkspaceSlug,
		&rec.Kind,
		&rec.TargetID,
		&rec.ParamsJSON,
		&rec.Status,
		&rec.ProgressPct,
		&rec.Message,
		&rec.ResultJSON,
		&rec.Error,
		&rec.LogsJSON,
		&createdRaw,
		&startedRaw,
		&finishedRaw,
	); err != nil {
		return store.JobRecord{}, err
	}
	created, err := parseTimestamp(createdRaw)
	if err != nil {
		return store.JobRecord{}, err
	}
	rec.CreatedAt = created
	rec.StartedAt = parseOptionalTimestamp(startedRaw)
	rec.FinishedAt = parseOptionalTimestamp(finishedRaw)
	return rec, nil
}

func formatOptionalTimestamp(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return formatTimestamp(*t)
}

func parseOptionalTimestamp(raw string) *time.Time {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	t, err := parseTimestamp(trimmed)
	if err != nil {
		return nil
	}
	return &t
}
