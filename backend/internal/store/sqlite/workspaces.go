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

// UpsertWorkspace inserts or updates a workspace record keyed by slug.
func (s *Store) UpsertWorkspace(ctx context.Context, rec store.WorkspaceRecord) (store.WorkspaceRecord, error) {
	if strings.TrimSpace(rec.Slug) == "" || strings.TrimSpace(rec.Path) == "" {
		return store.WorkspaceRecord{}, domain.InvalidInputError("workspace slug and path are required", nil)
	}
	now := time.Now().UTC()
	if rec.RegisteredAt.IsZero() {
		rec.RegisteredAt = now
	}
	rec.UpdatedAt = now
	if rec.Engine == "" {
		rec.Engine = "godot4"
	}
	if rec.Name == "" {
		rec.Name = rec.Slug
	}

	const query = `
INSERT INTO workspaces (slug, name, path, engine, registered_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(slug) DO UPDATE SET
	name = excluded.name,
	path = excluded.path,
	engine = excluded.engine,
	updated_at = excluded.updated_at;`

	_, err := s.db.ExecContext(
		ctx, query,
		rec.Slug, rec.Name, rec.Path, rec.Engine,
		formatTimestamp(rec.RegisteredAt), formatTimestamp(rec.UpdatedAt),
	)
	if err != nil {
		return store.WorkspaceRecord{}, fmt.Errorf("upsert workspace %q: %w", rec.Slug, err)
	}
	return s.GetWorkspace(ctx, rec.Slug)
}

// GetWorkspace fetches a registered workspace by slug.
func (s *Store) GetWorkspace(ctx context.Context, slug string) (store.WorkspaceRecord, error) {
	const query = `
SELECT slug, name, path, engine, registered_at, updated_at
FROM workspaces
WHERE slug = ?;`
	row := s.db.QueryRowContext(ctx, query, slug)
	rec, err := scanWorkspace(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.WorkspaceRecord{}, domain.NotFoundError("workspace not found", map[string]string{"slug": slug})
		}
		return store.WorkspaceRecord{}, fmt.Errorf("get workspace %q: %w", slug, err)
	}
	return rec, nil
}

// GetWorkspaceByPath fetches a registered workspace by its canonical filesystem path.
func (s *Store) GetWorkspaceByPath(ctx context.Context, path string) (store.WorkspaceRecord, error) {
	const query = `
SELECT slug, name, path, engine, registered_at, updated_at
FROM workspaces
WHERE path = ?;`
	row := s.db.QueryRowContext(ctx, query, path)
	rec, err := scanWorkspace(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.WorkspaceRecord{}, domain.NotFoundError("workspace not found", map[string]string{"path": path})
		}
		return store.WorkspaceRecord{}, fmt.Errorf("get workspace by path: %w", err)
	}
	return rec, nil
}

// ListWorkspaces returns all registered workspaces ordered by updated_at descending, then slug.
func (s *Store) ListWorkspaces(ctx context.Context) ([]store.WorkspaceRecord, error) {
	const query = `
SELECT slug, name, path, engine, registered_at, updated_at
FROM workspaces
ORDER BY updated_at DESC, slug ASC;`
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list workspaces: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	out := make([]store.WorkspaceRecord, 0)
	for rows.Next() {
		rec, err := scanWorkspace(rows)
		if err != nil {
			return nil, fmt.Errorf("scan workspace: %w", err)
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate workspaces: %w", err)
	}
	return out, nil
}

// DeleteWorkspace removes a workspace registration and cleans up dependent workspace-scoped rows.
func (s *Store) DeleteWorkspace(ctx context.Context, slug string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete workspace %q: %w", slug, err)
	}
	defer func() { _ = tx.Rollback() }()

	for _, stmt := range []string{
		`DELETE FROM project_checkouts WHERE project_id = ?;`,
		`DELETE FROM audit_cache WHERE project_id = ?;`,
		`DELETE FROM staged_batches WHERE project_id = ?;`,
	} {
		if _, err := tx.ExecContext(ctx, stmt, slug); err != nil {
			return fmt.Errorf("cleanup workspace %q dependents: %w", slug, err)
		}
	}

	res, err := tx.ExecContext(ctx, `DELETE FROM workspaces WHERE slug = ?;`, slug)
	if err != nil {
		return fmt.Errorf("delete workspace %q: %w", slug, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected deleting workspace %q: %w", slug, err)
	}
	if affected == 0 {
		return domain.NotFoundError("workspace not found", map[string]string{"slug": slug})
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete workspace %q: %w", slug, err)
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanWorkspace(sc rowScanner) (store.WorkspaceRecord, error) {
	var rec store.WorkspaceRecord
	var regRaw, updRaw string
	if err := sc.Scan(&rec.Slug, &rec.Name, &rec.Path, &rec.Engine, &regRaw, &updRaw); err != nil {
		return store.WorkspaceRecord{}, err
	}
	regAt, err := parseTimestamp(regRaw)
	if err != nil {
		return store.WorkspaceRecord{}, err
	}
	updAt, err := parseTimestamp(updRaw)
	if err != nil {
		return store.WorkspaceRecord{}, err
	}
	rec.RegisteredAt = regAt
	rec.UpdatedAt = updAt
	return rec, nil
}
