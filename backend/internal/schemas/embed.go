// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package schemas embeds canonical GForge v1 JSON Schemas into the static binary.
package schemas

import "embed"

// Files embeds all canonical GForge v1 JSON Schemas under files/.
//
//go:embed files/*.json
var Files embed.FS
