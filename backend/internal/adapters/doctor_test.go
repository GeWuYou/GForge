// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseVersionLine(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: "empty", raw: "", want: ""},
		{name: "whitespace only", raw: "   \n\t\r\n  ", want: ""},
		{name: "single line", raw: "ffmpeg version 7.1 Copyright (c) 2000-2024\n", want: "ffmpeg version 7.1 Copyright (c) 2000-2024"},
		{name: "leading blanks and crlf", raw: "\r\n  \r\n  Python 3.12.4  \r\nextra info\r\n", want: "Python 3.12.4"},
		{name: "truncates huge line", raw: strings.Repeat("a", 250), want: strings.Repeat("a", maxVersionLineLen)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ParseVersionLine(tc.raw); got != tc.want {
				t.Fatalf("ParseVersionLine(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

func TestProbeToolsReturnsExpectedMetadata(t *testing.T) {
	probes := ProbeTools(context.Background())
	wantOrder := []struct {
		name    string
		license string
	}{
		{"godot", "MIT"},
		{"aseprite", "EULA/Source-Available"},
		{"blender", "GPL-3.0"},
		{"ffmpeg", "LGPL/GPL"},
		{"ffprobe", "LGPL/GPL"},
		{"resvg", "MPL-2.0"},
		{"msdf-atlas-gen", "MIT"},
		{"cwebp", "BSD-3-Clause"},
		{"toktx", "Apache-2.0"},
		{"basisu", "Apache-2.0"},
		{"python3", "PSF"},
		{"dotnet", "MIT"},
	}
	if len(probes) != len(wantOrder) {
		t.Fatalf("ProbeTools returned %d entries, want %d", len(probes), len(wantOrder))
	}
	for i, w := range wantOrder {
		got := probes[i]
		if got.Name != w.name {
			t.Errorf("probe[%d].Name = %q, want %q", i, got.Name, w.name)
		}
		if got.License != w.license {
			t.Errorf("probe[%d].License = %q, want %q", i, got.License, w.license)
		}
		if got.Status != StatusAvailable && got.Status != StatusMissing {
			t.Errorf("probe[%d].Status = %q, want available or missing", i, got.Status)
		}
		if got.Status == StatusAvailable && got.Path == "" {
			t.Errorf("probe[%d] is available but Path is empty", i)
		}
	}
}

func TestProbeSpecsDetectsCustomToolAndFallback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script fixture requires POSIX sh")
	}

	tmpDir := t.TempDir()
	fakeGodot := filepath.Join(tmpDir, "godot4")
	script := "#!/bin/sh\necho '4.3.stable.official.77dcf97d8'\necho 'second line'\n"
	if err := os.WriteFile(fakeGodot, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake godot4: %v", err)
	}

	t.Setenv("PATH", tmpDir)
	specs := []toolSpec{
		{
			name:        "godot",
			candidates:  []string{"godot4", "godot"},
			versionArgs: []string{"--version"},
			license:     "MIT",
		},
		{
			name:        "missingtool",
			candidates:  []string{"definitely-not-installed-xyz"},
			versionArgs: []string{"--version"},
			license:     "Apache-2.0",
		},
	}

	probes := probeSpecs(context.Background(), specs)
	if probes[0].Status != StatusAvailable {
		t.Fatalf("godot status = %q, want available", probes[0].Status)
	}
	if probes[0].Path != fakeGodot {
		t.Fatalf("godot path = %q, want %q", probes[0].Path, fakeGodot)
	}
	if probes[0].Version != "4.3.stable.official.77dcf97d8" {
		t.Fatalf("godot version = %q, want 4.3.stable.official.77dcf97d8", probes[0].Version)
	}
	if probes[1].Status != StatusMissing {
		t.Fatalf("missingtool status = %q, want missing", probes[1].Status)
	}
}
