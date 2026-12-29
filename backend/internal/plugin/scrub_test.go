// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScrubEnvStripsSensitiveCredentials(t *testing.T) {
	in := []string{
		"PATH=/usr/bin:/bin",
		"HOME=/home/dev",
		"GFORGE_WORKSPACE=/tmp/ws",
		"GITHUB_TOKEN=ghp_secret",
		"GH_TOKEN=gho_secret",
		"AWS_SECRET_ACCESS_KEY=aws_secret",
		"AWS_SESSION_TOKEN=aws_sess",
		"OPENAI_API_KEY=sk-123",
		"ANTHROPIC_API_KEY=ant-123",
		"GEMINI_API_KEY=gem-123",
		"SSH_AUTH_SOCK=/tmp/ssh.sock",
		"CUSTOM_SECRET_VALUE=nope",
		"SERVICE_TOKEN=nope",
		"SIGNING_KEY=nope",
	}
	got := ScrubEnv(in)
	joined := strings.Join(got, "\n")
	for _, keep := range []string{"PATH=/usr/bin:/bin", "HOME=/home/dev", "GFORGE_WORKSPACE=/tmp/ws"} {
		if !strings.Contains(joined, keep) {
			t.Fatalf("expected %q to be preserved in ScrubEnv output: %v", keep, got)
		}
	}
	for _, drop := range []string{
		"GITHUB_TOKEN", "GH_TOKEN", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN",
		"OPENAI_API_KEY", "ANTHROPIC_API_KEY", "GEMINI_API_KEY", "SSH_AUTH_SOCK",
		"CUSTOM_SECRET_VALUE", "SERVICE_TOKEN", "SIGNING_KEY",
	} {
		if strings.Contains(joined, drop) {
			t.Fatalf("expected sensitive env var %q to be stripped, got %v", drop, got)
		}
	}
}

func TestTrustRegistryValidatesSHA256(t *testing.T) {
	dir := t.TempDir()
	regPath := filepath.Join(dir, "trusted-plugins.json")
	binPath := filepath.Join(dir, "gforge-demo")
	if err := os.WriteFile(binPath, []byte("#!/bin/sh\necho v1\n"), 0o755); err != nil {
		t.Fatalf("write plugin: %v", err)
	}

	entry, err := TrustFile(regPath, binPath)
	if err != nil {
		t.Fatalf("TrustFile: %v", err)
	}
	if entry.SHA256 == "" {
		t.Fatalf("expected non-empty SHA-256")
	}

	reg, err := LoadTrustRegistry(regPath)
	if err != nil {
		t.Fatalf("LoadTrustRegistry: %v", err)
	}
	if ok, _ := reg.IsTrusted(binPath); !ok {
		t.Fatalf("expected unmodified plugin to be trusted")
	}

	// Mutating binary contents invalidates trust even at the same path.
	if err := os.WriteFile(binPath, []byte("#!/bin/sh\necho tampered\n"), 0o755); err != nil {
		t.Fatalf("tamper plugin: %v", err)
	}
	if ok, _ := reg.IsTrusted(binPath); ok {
		t.Fatalf("expected modified plugin to fail SHA-256 trust verification")
	}
}
