-- Copyright (c) 2026 GeWuYou
-- SPDX-License-Identifier: Apache-2.0

-- Forward-only migration 007: threaded spatial/timecode review annotations, replies, and asset tags/collections.

CREATE TABLE IF NOT EXISTS review_annotations (
	id TEXT PRIMARY KEY,
	workspace_slug TEXT NOT NULL,
	domain TEXT NOT NULL,
	target_id TEXT NOT NULL,
	author TEXT NOT NULL DEFAULT 'reviewer',
	kind TEXT NOT NULL,
	coords_json TEXT NOT NULL DEFAULT '',
	range_ms_json TEXT NOT NULL DEFAULT '',
	frame INTEGER,
	biome TEXT NOT NULL DEFAULT '',
	body TEXT NOT NULL,
	resolved INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	FOREIGN KEY (workspace_slug) REFERENCES workspaces (slug) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_review_annotations_target
	ON review_annotations (workspace_slug, domain, target_id, created_at ASC);

CREATE TABLE IF NOT EXISTS review_replies (
	id TEXT PRIMARY KEY,
	annotation_id TEXT NOT NULL,
	author TEXT NOT NULL DEFAULT 'reviewer',
	body TEXT NOT NULL,
	created_at TEXT NOT NULL,
	FOREIGN KEY (annotation_id) REFERENCES review_annotations (id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_review_replies_annotation
	ON review_replies (annotation_id, created_at ASC);

CREATE TABLE IF NOT EXISTS asset_tags (
	workspace_slug TEXT NOT NULL,
	domain TEXT NOT NULL,
	target_id TEXT NOT NULL,
	tags_json TEXT NOT NULL DEFAULT '[]',
	collection TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL,
	PRIMARY KEY (workspace_slug, domain, target_id),
	FOREIGN KEY (workspace_slug) REFERENCES workspaces (slug) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_asset_tags_workspace_domain
	ON asset_tags (workspace_slug, domain, collection);
