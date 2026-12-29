// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package daemon

import (
	"slices"
	"strings"
	"testing"
)

func TestRestartHandoffPreservesSecurityWithoutTokenInArgv(t *testing.T) {
	paths := ResolvePaths(t.TempDir(), t.TempDir())
	sec := SecurityOptions{
		Mode:           "bearer",
		BearerToken:    "ultra-secret-handoff-token",
		AllowedOrigins: []string{"https://studio.example", "https://review.example"},
	}

	args := BuildRestartHandoffArgs("0.0.0.0", 4173, paths, 12345, sec)
	joined := strings.Join(args, " ")

	if !slices.Contains(args, "--security-mode") || !slices.Contains(args, "bearer") {
		t.Fatalf("expected --security-mode bearer in restart handoff args: %v", args)
	}
	if !slices.Contains(args, "--allowed-origins") || !slices.Contains(args, "https://studio.example,https://review.example") {
		t.Fatalf("expected --allowed-origins in restart handoff args: %v", args)
	}
	if strings.Contains(joined, "--bearer-token") || strings.Contains(joined, sec.BearerToken) {
		t.Fatalf("bearer token must NEVER appear in restart handoff argv: %v", args)
	}

	env := BuildRestartHandoffEnv([]string{"PATH=/usr/bin", "GFORGE_BEARER_TOKEN=stale"}, sec)
	tokenCount := 0
	for _, kv := range env {
		if strings.HasPrefix(kv, "GFORGE_BEARER_TOKEN=") {
			tokenCount++
			if kv != "GFORGE_BEARER_TOKEN="+sec.BearerToken {
				t.Fatalf("unexpected GFORGE_BEARER_TOKEN env entry: %q", kv)
			}
		}
	}
	if tokenCount != 1 {
		t.Fatalf("expected exactly one GFORGE_BEARER_TOKEN env entry, got %d (%v)", tokenCount, env)
	}
}
