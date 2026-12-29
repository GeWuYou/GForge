// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/plugin"
)

func (rt *Runtime) runPlugins(ctx context.Context, args []string) error {
	sub := "list"
	rest := args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub = args[0]
		rest = args[1:]
	}
	switch sub {
	case "list":
		return rt.runPluginList(ctx, rest)
	case "init":
		return rt.runPluginInit(rest)
	case "doctor":
		return rt.runPluginDoctor(ctx, rest)
	case "trust":
		return rt.runPluginTrust(rest)
	default:
		return fmt.Errorf("unknown plugin subcommand %q (expected: list|init|doctor|trust)", sub)
	}
}

func (rt *Runtime) runPluginList(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("plugins list", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "optional workspace slug or path")
	trustWSFlag := fs.Bool("trust-workspace-plugins", false, "opt in to probing workspace-local .gforge/plugins binaries")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	if *trustWSFlag {
		ctx = app.WithTrustWorkspacePlugins(ctx)
	}
	var items []plugin.Info
	if rt.Remote != nil {
		ep := "/api/v1/plugins"
		if *wsFlag != "" {
			ep += "?workspace=" + url.QueryEscape(*wsFlag)
		}
		var resp struct {
			Plugins []plugin.Info `json:"plugins"`
		}
		if err := rt.Remote.DecodeJSON(ctx, http.MethodGet, ep, nil, &resp); err != nil {
			return err
		}
		items = resp.Plugins
	} else {
		items = rt.App.ListPlugins(ctx, *wsFlag)
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"plugins": items})
	}
	if len(items) == 0 {
		_, err := fmt.Fprintln(rt.Stdout, "No external gforge-* plugins discovered.")
		return err
	}
	for _, p := range items {
		_, _ = fmt.Fprintf(rt.Stdout, "  %-16s %-10s %-10s (%s) %s\n", p.Name, p.Version, p.Status, p.License, p.Executable)
	}
	return nil
}

func (rt *Runtime) runPluginInit(args []string) error {
	fs, jsonFlag := newFlagSet("plugin init", rt.JSONOut)
	dirFlag := fs.String("dir", ".gforge/plugins", "target output directory")
	descFlag := fs.String("description", "", "plugin description")
	licenseFlag := fs.String("license", "Apache-2.0", "SPDX license identifier")
	pos, err := requirePositionals(fs, args, 1, "plugin init requires <name>")
	if err != nil {
		return err
	}
	name := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(pos[0])), "gforge-")
	if name == "" || strings.ContainsAny(name, `/\ `) {
		return errors.New("plugin name must be a simple slug (e.g. my-tool)")
	}
	desc := strings.TrimSpace(*descFlag)
	if desc == "" {
		desc = fmt.Sprintf("Custom GForge external plugin (%s)", name)
	}
	outDir := filepath.Clean(*dirFlag)
	if err := os.MkdirAll(outDir, 0o750); err != nil {
		return fmt.Errorf("create plugin dir: %w", err)
	}

	binName := "gforge-" + name
	scriptBody := fmt.Sprintf(`#!/usr/bin/env sh
set -eu
if [ "${1:-}" = "--gforge-manifest" ]; then
  cat <<'EOF'
{
  "schemaVersion": 1,
  "name": %q,
  "version": "0.1.0",
  "license": %q,
  "description": %q,
  "commands": [
    { "name": "run", "summary": "Execute %s plugin workflow" }
  ],
  "mcpTools": []
}
EOF
  exit 0
fi
printf '{"plugin":%q,"status":"ok","args":"%%s"}\n' "$*"
`, name, *licenseFlag, desc, name, name)

	scriptPath := filepath.Join(outDir, binName)
	if err := os.WriteFile(scriptPath, []byte(scriptBody), 0o755); err != nil { //nolint:gosec // G306: plugin script must be executable
		return fmt.Errorf("write plugin scaffold: %w", err)
	}
	sum := sha256.Sum256([]byte(scriptBody))
	shaHex := hex.EncodeToString(sum[:])

	result := map[string]any{
		"name":       name,
		"executable": scriptPath,
		"sha256":     shaHex,
		"nextSteps": []string{
			fmt.Sprintf("gforge plugin trust %s", scriptPath),
			"gforge plugin doctor",
		},
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, result)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Scaffolded plugin %s at %s (sha256=%s)\nTrust it with: gforge plugin trust %s\n",
		name, scriptPath, shaHex[:12], scriptPath)
	return err
}

func (rt *Runtime) runPluginDoctor(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("plugin doctor", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "optional workspace slug or path")
	trustWSFlag := fs.Bool("trust-workspace-plugins", false, "opt in to probing workspace plugins")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	if *trustWSFlag {
		ctx = app.WithTrustWorkspacePlugins(ctx)
	}
	plugins := rt.App.ListPlugins(ctx, *wsFlag)
	regPath := plugin.DefaultTrustRegistryPath(rt.Paths.StateDir)
	reg, _ := plugin.LoadTrustRegistry(regPath)

	type pluginHealth struct {
		Name         string   `json:"name"`
		Executable   string   `json:"executable"`
		Status       string   `json:"status"`
		ExecutableOK bool     `json:"executableOk"`
		Trusted      bool     `json:"trusted"`
		SHA256       string   `json:"sha256,omitempty"`
		Issues       []string `json:"issues"`
	}
	checks := make([]pluginHealth, 0, len(plugins))
	healthy := 0
	for _, p := range plugins {
		issues := make([]string, 0)
		execOK := true
		if info, err := os.Stat(p.Executable); err != nil {
			execOK = false
			issues = append(issues, "executable missing: "+err.Error())
		} else if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
			execOK = false
			issues = append(issues, "file is not executable (chmod +x required)")
		}
		trusted, digest := reg.IsTrusted(p.Executable)
		if p.Status == plugin.TrustStatusUntrusted {
			issues = append(issues, fmt.Sprintf("untrusted workspace plugin; run `gforge plugin trust %s`", p.Executable))
		}
		if len(issues) == 0 {
			healthy++
		}
		checks = append(checks, pluginHealth{
			Name:         p.Name,
			Executable:   p.Executable,
			Status:       p.Status,
			ExecutableOK: execOK,
			Trusted:      trusted || p.Status == plugin.TrustStatusTrusted,
			SHA256:       firstNonEmptyCLI(digest, p.SHA256),
			Issues:       issues,
		})
	}
	report := map[string]any{
		"registryPath":   regPath,
		"trustedEntries": len(reg.Entries),
		"discovered":     len(plugins),
		"healthy":        healthy,
		"passed":         healthy == len(plugins),
		"plugins":        checks,
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, report)
	}
	_, _ = fmt.Fprintf(rt.Stdout, "Plugin Doctor: %d/%d healthy (trusted registry entries=%d)\n", healthy, len(plugins), len(reg.Entries))
	for _, c := range checks {
		_, _ = fmt.Fprintf(rt.Stdout, "  %-16s status=%-9s exec=%v issues=%d\n", c.Name, c.Status, c.ExecutableOK, len(c.Issues))
	}
	return nil
}

func (rt *Runtime) runPluginTrust(args []string) error {
	fs, jsonFlag := newFlagSet("plugin trust", rt.JSONOut)
	listFlag := fs.Bool("list", false, "list trusted plugin digests")
	revokeFlag := fs.String("revoke", "", "revoke trust for executable path")
	pos, err := splitFlagsAndPositionals(fs, args)
	if err != nil {
		return err
	}
	regPath := plugin.DefaultTrustRegistryPath(rt.Paths.StateDir)
	if *listFlag {
		reg, err := plugin.LoadTrustRegistry(regPath)
		if err != nil {
			return err
		}
		if *jsonFlag {
			return writeJSON(rt.Stdout, reg)
		}
		for _, e := range reg.Entries {
			_, _ = fmt.Fprintf(rt.Stdout, "  %s  %s\n", e.SHA256, e.Path)
		}
		return nil
	}
	if strings.TrimSpace(*revokeFlag) != "" {
		removed, err := plugin.UntrustFile(regPath, *revokeFlag)
		if err != nil {
			return err
		}
		if *jsonFlag {
			return writeJSON(rt.Stdout, map[string]any{"revoked": removed, "path": *revokeFlag})
		}
		_, err = fmt.Fprintf(rt.Stdout, "Revoked trust for %s (removed=%v)\n", *revokeFlag, removed)
		return err
	}
	if len(pos) == 0 {
		return errors.New("plugin trust requires <executable-path>, --list, or --revoke <path>")
	}
	entry, err := plugin.TrustFile(regPath, pos[0])
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, entry)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Trusted plugin %s (sha256=%s)\n", entry.Path, entry.SHA256)
	return err
}

func firstNonEmptyCLI(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
