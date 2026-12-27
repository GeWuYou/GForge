-- Copyright (c) 2026 GeWuYou
-- SPDX-License-Identifier: Apache-2.0

CREATE TABLE IF NOT EXISTS asset_feedback (
    workspace_slug TEXT NOT NULL,
    domain TEXT NOT NULL,
    target_id TEXT NOT NULL,
    status TEXT NOT NULL,
    notes TEXT NOT NULL,
    detail_json TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (workspace_slug, domain, target_id),
    FOREIGN KEY (workspace_slug) REFERENCES workspaces (slug) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_asset_feedback_workspace_updated
    ON asset_feedback (workspace_slug, updated_at DESC);

CREATE TABLE IF NOT EXISTS asset_audit_runs (
    id TEXT PRIMARY KEY,
    workspace_slug TEXT NOT NULL,
    domain TEXT NOT NULL,
    target_id TEXT NOT NULL,
    passed INTEGER NOT NULL,
    pass_count INTEGER NOT NULL,
    fail_count INTEGER NOT NULL,
    report_json TEXT NOT NULL,
    created_at TEXT NOT NULL,
    FOREIGN KEY (workspace_slug) REFERENCES workspaces (slug) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_asset_audit_runs_workspace_target_created
    ON asset_audit_runs (workspace_slug, domain, target_id, created_at DESC);
