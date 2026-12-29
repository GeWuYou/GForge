-- Copyright (c) 2026 GeWuYou
-- SPDX-License-Identifier: Apache-2.0

-- Forward-only migration 009: persist job target_id and scrubbed params_json.

ALTER TABLE jobs ADD COLUMN target_id TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN params_json TEXT NOT NULL DEFAULT '';
