-- Copyright (c) 2026 GeWuYou
-- SPDX-License-Identifier: Apache-2.0

-- Forward-only migration 005: clean orphaned workspace-scoped rows and add ON DELETE CASCADE
-- foreign keys to project_checkouts, audit_cache, and staged_batches.

DELETE FROM project_checkouts WHERE project_id NOT IN (SELECT slug FROM workspaces);
DELETE FROM audit_cache WHERE project_id NOT IN (SELECT slug FROM workspaces);
DELETE FROM staged_batches WHERE project_id NOT IN (SELECT slug FROM workspaces);

CREATE TABLE project_checkouts_new (
	project_id TEXT NOT NULL,
	checkout_id TEXT NOT NULL,
	label TEXT NOT NULL,
	path TEXT NOT NULL UNIQUE,
	branch TEXT NOT NULL DEFAULT '',
	is_active INTEGER NOT NULL DEFAULT 0,
	is_primary INTEGER NOT NULL DEFAULT 0,
	review_store_uri TEXT NOT NULL DEFAULT '',
	preview_store_uri TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL,
	PRIMARY KEY (project_id, checkout_id),
	FOREIGN KEY (project_id) REFERENCES workspaces (slug) ON DELETE CASCADE
);

INSERT INTO project_checkouts_new
	(project_id, checkout_id, label, path, branch, is_active, is_primary, review_store_uri, preview_store_uri, updated_at)
SELECT project_id, checkout_id, label, path, branch, is_active, is_primary, review_store_uri, preview_store_uri, updated_at
FROM project_checkouts;

DROP TABLE project_checkouts;
ALTER TABLE project_checkouts_new RENAME TO project_checkouts;

CREATE INDEX IF NOT EXISTS idx_project_checkouts_project
	ON project_checkouts (project_id, is_active DESC, updated_at DESC);

CREATE TABLE audit_cache_new (
	project_id TEXT NOT NULL,
	domain TEXT NOT NULL,
	rel_asset_id TEXT NOT NULL,
	content_sha256 TEXT NOT NULL,
	passed INTEGER NOT NULL,
	pass_count INTEGER NOT NULL DEFAULT 0,
	fail_count INTEGER NOT NULL DEFAULT 0,
	summary_json TEXT NOT NULL DEFAULT '{}',
	updated_at TEXT NOT NULL,
	PRIMARY KEY (project_id, domain, rel_asset_id, content_sha256),
	FOREIGN KEY (project_id) REFERENCES workspaces (slug) ON DELETE CASCADE
);

INSERT INTO audit_cache_new
	(project_id, domain, rel_asset_id, content_sha256, passed, pass_count, fail_count, summary_json, updated_at)
SELECT project_id, domain, rel_asset_id, content_sha256, passed, pass_count, fail_count, summary_json, updated_at
FROM audit_cache;

DROP TABLE audit_cache;
ALTER TABLE audit_cache_new RENAME TO audit_cache;

CREATE INDEX IF NOT EXISTS idx_audit_cache_lookup
	ON audit_cache (project_id, domain, rel_asset_id, updated_at DESC);

CREATE TABLE staged_batches_new (
	id TEXT PRIMARY KEY,
	project_id TEXT NOT NULL,
	domain TEXT NOT NULL,
	title TEXT NOT NULL,
	origin TEXT NOT NULL DEFAULT 'staged',
	store_uri TEXT NOT NULL DEFAULT '',
	manifest_json TEXT NOT NULL,
	created_at TEXT NOT NULL,
	FOREIGN KEY (project_id) REFERENCES workspaces (slug) ON DELETE CASCADE
);

INSERT INTO staged_batches_new
	(id, project_id, domain, title, origin, store_uri, manifest_json, created_at)
SELECT id, project_id, domain, title, origin, store_uri, manifest_json, created_at
FROM staged_batches;

DROP TABLE staged_batches;
ALTER TABLE staged_batches_new RENAME TO staged_batches;

CREATE INDEX IF NOT EXISTS idx_staged_batches_project
	ON staged_batches (project_id, created_at DESC);
