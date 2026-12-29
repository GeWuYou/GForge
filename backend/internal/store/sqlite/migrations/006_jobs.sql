-- Copyright (c) 2026 GeWuYou
-- SPDX-License-Identifier: Apache-2.0

-- Forward-only migration 006: persistent async job runner table.

CREATE TABLE IF NOT EXISTS jobs (
	id TEXT PRIMARY KEY,
	workspace_slug TEXT NOT NULL,
	kind TEXT NOT NULL,
	status TEXT NOT NULL,
	progress_pct INTEGER NOT NULL DEFAULT 0,
	message TEXT NOT NULL DEFAULT '',
	result_json TEXT NOT NULL DEFAULT '',
	error TEXT NOT NULL DEFAULT '',
	logs_json TEXT NOT NULL DEFAULT '[]',
	created_at TEXT NOT NULL,
	started_at TEXT NOT NULL DEFAULT '',
	finished_at TEXT NOT NULL DEFAULT '',
	FOREIGN KEY (workspace_slug) REFERENCES workspaces (slug) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_jobs_workspace_created
	ON jobs (workspace_slug, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_jobs_status_created
	ON jobs (status, created_at DESC);
