-- Copyright (c) 2026 GeWuYou
-- SPDX-License-Identifier: Apache-2.0

CREATE TABLE IF NOT EXISTS workspaces (
    slug TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    path TEXT NOT NULL UNIQUE,
    engine TEXT NOT NULL,
    registered_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_workspaces_updated_at
    ON workspaces (updated_at DESC);

CREATE TABLE IF NOT EXISTS deliveries (
    id TEXT PRIMARY KEY,
    workspace_slug TEXT NOT NULL,
    domain TEXT NOT NULL,
    target_id TEXT NOT NULL,
    title TEXT NOT NULL,
    summary TEXT NOT NULL,
    studio_url TEXT NOT NULL,
    artifact_paths_json TEXT NOT NULL,
    created_at TEXT NOT NULL,
    FOREIGN KEY (workspace_slug) REFERENCES workspaces (slug) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_deliveries_workspace_created
    ON deliveries (workspace_slug, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_deliveries_created
    ON deliveries (created_at DESC);

CREATE TABLE IF NOT EXISTS palette_feedback (
    workspace_slug TEXT NOT NULL,
    palette_id TEXT NOT NULL,
    status TEXT NOT NULL,
    notes TEXT NOT NULL,
    biome_notes_json TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (workspace_slug, palette_id),
    FOREIGN KEY (workspace_slug) REFERENCES workspaces (slug) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_palette_feedback_updated
    ON palette_feedback (updated_at DESC);

CREATE TABLE IF NOT EXISTS audit_runs (
    id TEXT PRIMARY KEY,
    workspace_slug TEXT NOT NULL,
    palette_id TEXT NOT NULL,
    passed INTEGER NOT NULL,
    pass_count INTEGER NOT NULL,
    fail_count INTEGER NOT NULL,
    report_json TEXT NOT NULL,
    created_at TEXT NOT NULL,
    FOREIGN KEY (workspace_slug) REFERENCES workspaces (slug) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_audit_runs_workspace_palette_created
    ON audit_runs (workspace_slug, palette_id, created_at DESC);

CREATE TABLE IF NOT EXISTS update_cache (
    channel TEXT PRIMARY KEY,
    latest_version TEXT NOT NULL,
    latest_tag TEXT NOT NULL,
    release_url TEXT NOT NULL,
    asset_name TEXT NOT NULL,
    asset_sha256 TEXT NOT NULL,
    checked_at TEXT NOT NULL
);
