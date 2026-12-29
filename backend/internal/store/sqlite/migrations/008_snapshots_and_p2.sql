-- Copyright (c) 2026 GeWuYou
-- SPDX-License-Identifier: Apache-2.0

-- Forward-only migration 008: versioned spec snapshot history & rollback support.

CREATE TABLE IF NOT EXISTS spec_snapshots (
	id TEXT PRIMARY KEY,
	workspace_slug TEXT NOT NULL,
	domain TEXT NOT NULL,
	target_id TEXT NOT NULL,
	version INTEGER NOT NULL,
	label TEXT NOT NULL DEFAULT '',
	author TEXT NOT NULL DEFAULT 'user',
	content_sha256 TEXT NOT NULL,
	payload_json TEXT NOT NULL,
	created_at TEXT NOT NULL,
	FOREIGN KEY (workspace_slug) REFERENCES workspaces (slug) ON DELETE CASCADE
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_spec_snapshots_unique_version
	ON spec_snapshots (workspace_slug, domain, target_id, version);

CREATE INDEX IF NOT EXISTS idx_spec_snapshots_lookup
	ON spec_snapshots (workspace_slug, domain, target_id, version DESC, created_at DESC);
