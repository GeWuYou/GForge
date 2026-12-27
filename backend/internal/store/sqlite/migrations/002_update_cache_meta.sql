-- Copyright (c) 2026 GeWuYou
-- SPDX-License-Identifier: Apache-2.0

ALTER TABLE update_cache ADD COLUMN manifest_verified INTEGER NOT NULL DEFAULT 0;
ALTER TABLE update_cache ADD COLUMN release_notes TEXT NOT NULL DEFAULT '';
ALTER TABLE update_cache ADD COLUMN published_at TEXT NOT NULL DEFAULT '';
