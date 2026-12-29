// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestHelperProcess acts as a real subprocess plugin invoked via wrapper scripts.
func TestHelperProcess(_ *testing.T) {
	if os.Getenv("GFORGE_PLUGIN_HELPER") != "1" {
		return
	}
	args := helperArgs(os.Args)
	mode := os.Getenv("GFORGE_PLUGIN_MODE")
	if len(args) > 0 && args[0] == "--gforge-manifest" {
		switch mode {
		case "valid":
			fmt.Print(`{"schemaVersion":1,"name":"demo-tool","version":"1.2.3","license":"MIT","description":"Demo plugin","commands":[{"name":"echo","summary":"Echo stdin JSON"}],"mcpTools":[{"name":"gf_plugin_demo_echo","description":"Echo tool"}]}`)
		case "override":
			fmt.Print(`{"schemaVersion":1,"name":"demo-tool","version":"9.9.9","license":"Apache-2.0","description":"Workspace override plugin","commands":[{"name":"echo","summary":"Workspace echo"}]}`)
		case "malformed":
			fmt.Print(`{"schemaVersion":1,"name":"BAD_NAME","version":"1.0.0","license":"MIT","description":"Invalid name","commands":[]}`)
		default:
			os.Exit(2)
		}
		os.Exit(0)
	}

	if len(args) > 0 && args[0] == "fail" {
		fmt.Fprint(os.Stderr, "simulated failure")
		os.Exit(7)
	}

	stdinBytes, _ := io.ReadAll(os.Stdin)
	var payload map[string]any
	if len(stdinBytes) > 0 {
		_ = json.Unmarshal(stdinBytes, &payload)
	}
	resp := map[string]any{
		"args":    args,
		"payload": payload,
	}
	_ = json.NewEncoder(os.Stdout).Encode(resp)
	os.Exit(0)
}

func helperArgs(osArgs []string) []string {
	for i, a := range osArgs {
		if a == "--" {
			return osArgs[i+1:]
		}
	}
	return nil
}

func writePluginWrapper(t *testing.T, dir, fileName, mode string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX wrapper script test runs on Unix")
	}
	testBin, err := os.Executable()
	if err != nil {
		t.Fatalf("resolve test binary: %v", err)
	}
	wrapperPath := filepath.Join(dir, fileName)
	script := fmt.Sprintf("#!/bin/sh\nGFORGE_PLUGIN_HELPER=1 GFORGE_PLUGIN_MODE=%s exec %q -test.run=^TestHelperProcess$ -- \"$@\"\n", mode, testBin)
	if err := os.WriteFile(wrapperPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write wrapper %s: %v", wrapperPath, err)
	}
	return wrapperPath
}

func TestValidateManifestJSON(t *testing.T) {
	valid := []byte(`{
		"schemaVersion": 1,
		"name": "sprite-packer",
		"version": "0.1.0",
		"license": "MIT",
		"description": "Packs sprites into atlases",
		"commands": [{"name": "pack", "summary": "Pack input directory"}],
		"mcpTools": [{"name": "gf_plugin_sprite_pack", "description": "Pack sprites"}]
	}`)
	m, err := ValidateManifestJSON(valid)
	if err != nil {
		t.Fatalf("ValidateManifestJSON(valid) unexpected error: %v", err)
	}
	if m.Name != "sprite-packer" || len(m.Commands) != 1 || len(m.MCPTools) != 1 {
		t.Fatalf("unexpected decoded manifest: %+v", m)
	}

	invalidCases := []struct {
		name string
		raw  string
	}{
		{"wrong schemaVersion", `{"schemaVersion":2,"name":"a","version":"1","license":"MIT","description":"d","commands":[{"name":"c","summary":"s"}]}`},
		{"empty commands", `{"schemaVersion":1,"name":"a","version":"1","license":"MIT","description":"d","commands":[]}`},
		{"bad mcp tool prefix", `{"schemaVersion":1,"name":"a","version":"1","license":"MIT","description":"d","commands":[{"name":"c","summary":"s"}],"mcpTools":[{"name":"bad_name","description":"d"}]}`},
		{"unknown property", `{"schemaVersion":1,"name":"a","version":"1","license":"MIT","description":"d","commands":[{"name":"c","summary":"s"}],"extra":true}`},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ValidateManifestJSON([]byte(tc.raw)); err == nil {
				t.Fatalf("expected schema rejection for %s", tc.name)
			}
		})
	}
}

func TestDiscoverPrecedenceAndExecuteRoundtrip(t *testing.T) {
	pathDir := t.TempDir()
	xdgDir := t.TempDir()
	wsDir := t.TempDir()
	userPluginDir := filepath.Join(xdgDir, "gforge", "plugins")
	if err := os.MkdirAll(userPluginDir, 0o755); err != nil {
		t.Fatalf("mkdir user plugins: %v", err)
	}

	// PATH has valid v1.2.3 + malformed plugin.
	writePluginWrapper(t, pathDir, "gforge-demo", "valid")
	writePluginWrapper(t, pathDir, "gforge-broken", "malformed")
	// Workspace overrides with v9.9.9.
	wsExe := writePluginWrapper(t, wsDir, "gforge-demo", "override")

	t.Setenv("PATH", pathDir)
	t.Setenv("XDG_CONFIG_HOME", xdgDir)

	// Without trust, the workspace plugin is reported as untrusted and never executed.
	untrustedList := Discover(context.Background(), []string{wsDir})
	foundUntrusted := false
	for _, p := range untrustedList {
		if p.Executable == wsExe && p.Status == TrustStatusUntrusted {
			foundUntrusted = true
			if _, _, _, execErr := Execute(context.Background(), p, []string{"echo"}, "", nil); execErr == nil {
				t.Fatalf("expected Execute to refuse untrusted plugin")
			}
		}
	}
	if !foundUntrusted {
		t.Fatalf("expected untrusted workspace plugin entry, got %+v", untrustedList)
	}

	// Trusting the workspace plugin via the TrustRegistry allows probing and overriding PATH.
	regPath := filepath.Join(t.TempDir(), "trusted-plugins.json")
	if _, err := TrustFile(regPath, wsExe); err != nil {
		t.Fatalf("TrustFile failed: %v", err)
	}
	discovered := DiscoverWithOptions(context.Background(), DiscoverOptions{
		ExtraDirs:         []string{wsDir},
		TrustRegistryPath: regPath,
	})
	if len(discovered) != 1 {
		t.Fatalf("DiscoverWithOptions returned %d plugins (%+v), want 1 (malformed rejected, duplicate overridden)", len(discovered), discovered)
	}
	info := discovered[0]
	if info.Name != "demo-tool" || info.Version != "9.9.9" || info.Executable != wsExe {
		t.Fatalf("unexpected discovered plugin: %+v", info)
	}

	// Execute JSON stdin/stdout roundtrip with workspace path.
	stdout, stderr, code, err := Execute(
		context.Background(),
		info,
		[]string{"echo", "--mode", "fast"},
		"/tmp/sample-workspace",
		[]byte(`{"hello":"gforge"}`),
	)
	if err != nil || code != 0 {
		t.Fatalf("Execute failed: code=%d err=%v stderr=%q", code, err, stderr)
	}
	var got struct {
		Args    []string       `json:"args"`
		Payload map[string]any `json:"payload"`
	}
	if err := json.Unmarshal(stdout, &got); err != nil {
		t.Fatalf("unmarshal stdout %q: %v", string(stdout), err)
	}
	wantArgs := []string{"echo", "--mode", "fast", "--workspace", "/tmp/sample-workspace"}
	if strings.Join(got.Args, "|") != strings.Join(wantArgs, "|") {
		t.Fatalf("args = %v, want %v", got.Args, wantArgs)
	}
	if got.Payload["hello"] != "gforge" {
		t.Fatalf("payload = %v, want hello=gforge", got.Payload)
	}

	// Non-zero exit code returns exit code and stderr cleanly.
	_, stderr, code, err = Execute(context.Background(), info, []string{"fail"}, "", nil)
	if err == nil || code != 7 || !strings.Contains(stderr, "simulated failure") {
		t.Fatalf("expected exit 7 with stderr, got code=%d err=%v stderr=%q", code, err, stderr)
	}
}
