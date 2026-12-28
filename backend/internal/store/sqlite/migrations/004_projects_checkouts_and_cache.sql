-- Copyright (c) 2026 GeWuYou
-- SPDX-License-Identifier: Apache-2.0

-- Forward-only migration 004: multi-checkout project bindings, content-addressed audit cache,
-- and staged candidate preview batches.

CREATE TABLE IF NOT EXISTS project_checkouts (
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
	PRIMARY KEY (project_id, checkout_id)
);

CREATE INDEX IF NOT EXISTS idx_project_checkouts_project
	ON project_checkouts (project_id, is_active DESC, updated_at DESC);

CREATE TABLE IF NOT EXISTS audit_cache (
	project_id TEXT NOT NULL,
	domain TEXT NOT NULL,
	rel_asset_id TEXT NOT NULL,
	content_sha256 TEXT NOT NULL,
	passed INTEGER NOT NULL,
	pass_count INTEGER NOT NULL DEFAULT 0,
	fail_count INTEGER NOT NULL DEFAULT 0,
	summary_json TEXT NOT NULL DEFAULT '{}',
	updated_at TEXT NOT NULL,
	PRIMARY KEY (project_id, domain, rel_asset_id, content_sha256)
);

CREATE INDEX IF NOT EXISTS idx_audit_cache_lookup
	ON audit_cache (project_id, domain, rel_asset_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS staged_batches (
	id TEXT PRIMARY KEY,
	project_id TEXT NOT NULL,
	domain TEXT NOT NULL,
	title TEXT NOT NULL,
	origin TEXT NOT NULL DEFAULT 'staged',
	store_uri TEXT NOT NULL DEFAULT '',
	manifest_json TEXT NOT NULL,
	created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_staged_batches_project
	ON staged_batches (project_id, created_at DESC);
