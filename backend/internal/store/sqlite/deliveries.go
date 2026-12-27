// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sqlite

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/store"
)

// CreateDelivery inserts a new delivery record, generating a UUIDv7 ID if unset.
func (s *Store) CreateDelivery(ctx context.Context, rec store.DeliveryRecord) (store.DeliveryRecord, error) {
	if strings.TrimSpace(rec.WorkspaceSlug) == "" || strings.TrimSpace(rec.TargetID) == "" {
		return store.DeliveryRecord{}, domain.InvalidInputError("delivery workspaceSlug and targetId are required", nil)
	}
	if rec.ID == "" {
		id, err := newUUIDv7()
		if err != nil {
			return store.DeliveryRecord{}, err
		}
		rec.ID = id
	}
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now().UTC()
	}
	if rec.ArtifactPaths == nil {
		rec.ArtifactPaths = []string{}
	}
	artifactsJSON, err := json.Marshal(rec.ArtifactPaths)
	if err != nil {
		return store.DeliveryRecord{}, fmt.Errorf("marshal delivery artifact paths: %w", err)
	}

	const query = `
INSERT INTO deliveries (
	id, workspace_slug, domain, target_id, title, summary, studio_url, artifact_paths_json, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);`
	_, err = s.db.ExecContext(
		ctx, query,
		rec.ID, rec.WorkspaceSlug, rec.Domain, rec.TargetID,
		rec.Title, rec.Summary, rec.StudioURL, string(artifactsJSON),
		formatTimestamp(rec.CreatedAt),
	)
	if err != nil {
		return store.DeliveryRecord{}, fmt.Errorf("create delivery: %w", err)
	}
	return rec, nil
}

// ListDeliveries lists recent deliveries, optionally filtered by workspaceSlug.
func (s *Store) ListDeliveries(ctx context.Context, workspaceSlug string, limit int) ([]store.DeliveryRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}

	var (
		rowsErr error
		out     []store.DeliveryRecord
	)
	if strings.TrimSpace(workspaceSlug) != "" {
		out, rowsErr = s.queryDeliveries(
			ctx,
			`SELECT id, workspace_slug, domain, target_id, title, summary, studio_url, artifact_paths_json, created_at
			 FROM deliveries WHERE workspace_slug = ? ORDER BY created_at DESC, id DESC LIMIT ?;`,
			workspaceSlug, limit,
		)
	} else {
		out, rowsErr = s.queryDeliveries(
			ctx,
			`SELECT id, workspace_slug, domain, target_id, title, summary, studio_url, artifact_paths_json, created_at
			 FROM deliveries ORDER BY created_at DESC, id DESC LIMIT ?;`,
			limit,
		)
	}
	if rowsErr != nil {
		return nil, rowsErr
	}
	return out, nil
}

func (s *Store) queryDeliveries(ctx context.Context, query string, args ...any) ([]store.DeliveryRecord, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list deliveries: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	out := make([]store.DeliveryRecord, 0)
	for rows.Next() {
		var rec store.DeliveryRecord
		var artifactsRaw, createdRaw string
		if err := rows.Scan(
			&rec.ID, &rec.WorkspaceSlug, &rec.Domain, &rec.TargetID,
			&rec.Title, &rec.Summary, &rec.StudioURL, &artifactsRaw, &createdRaw,
		); err != nil {
			return nil, fmt.Errorf("scan delivery: %w", err)
		}
		if err := json.Unmarshal([]byte(artifactsRaw), &rec.ArtifactPaths); err != nil {
			return nil, fmt.Errorf("unmarshal delivery artifact paths: %w", err)
		}
		createdAt, err := parseTimestamp(createdRaw)
		if err != nil {
			return nil, err
		}
		rec.CreatedAt = createdAt
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate deliveries: %w", err)
	}
	return out, nil
}
