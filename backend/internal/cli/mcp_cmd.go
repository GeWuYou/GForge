// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/GeWuYou/GForge/internal/mcpserver"
)

func (rt *Runtime) runMCP(ctx context.Context, args []string) error {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "install-config":
			return rt.runMCPInstallConfig(ctx, args[1:])
		case "help":
			return rt.printMCPHelp()
		default:
			return fmt.Errorf("unknown mcp subcommand %q (expected: install-config or stdio server flags)", args[0])
		}
	}
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		return rt.printMCPHelp()
	}

	fs, _ := newFlagSet("mcp", rt.JSONOut)
	profileFlag := fs.String("profile", "", "optional comma-separated MCP tool profiles (core,system,palette,uichrome,sprite,audio,portrait,tileset,typography,mediaqa,review,jobs)")
	allToolsFlag := fs.Bool("all-tools", false, "expose the full legacy tool catalog instead of the 6-tool Core Facade")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	var profiles []string
	for _, p := range strings.Split(*profileFlag, ",") {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			profiles = append(profiles, trimmed)
		}
	}
	srv := mcpserver.NewWithOptions(rt.App, mcpserver.Options{
		Profiles: profiles,
		AllTools: *allToolsFlag,
	})
	return srv.Serve(ctx, rt.Stdin, rt.Stdout)
}

func (rt *Runtime) printMCPHelp() error {
	_, err := fmt.Fprint(rt.Stdout, `Usage:
  gforge mcp [--profile <csv>] [--all-tools]
      Start the built-in JSON-RPC 2.0 MCP server over stdio.
      By default exposes the lean 6-tool Core Facade (< 4 KB schema budget):
      gf_context, gf_inbox, gf_feedback, gf_audit, gf_deliver, gf_schema.

  gforge mcp install-config [--client claude|cursor|antigravity|codex|json] [--transport stdio|http] [--url <endpoint>] [--profile <csv>] [--all-tools] [--json]
      Print a ready-to-use MCP client configuration snippet for GForge.
`)
	return err
}

func (rt *Runtime) runMCPInstallConfig(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("mcp install-config", rt.JSONOut)
	clientFlag := fs.String("client", "json", "target client: claude|cursor|antigravity|codex|json")
	transportFlag := fs.String("transport", "stdio", "MCP transport: stdio|http")
	urlFlag := fs.String("url", "", "HTTP MCP endpoint URL (default: <studio-url>/mcp)")
	profileFlag := fs.String("profile", "", "optional comma-separated MCP profiles for stdio mode")
	allToolsFlag := fs.Bool("all-tools", false, "include --all-tools in generated stdio config")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}

	client := strings.ToLower(strings.TrimSpace(*clientFlag))
	transport := strings.ToLower(strings.TrimSpace(*transportFlag))
	if transport != "stdio" && transport != "http" {
		return fmt.Errorf("unsupported --transport %q (expected: stdio|http)", transport)
	}
	endpoint := strings.TrimSpace(*urlFlag)
	if endpoint == "" {
		base := "http://127.0.0.1:4173"
		if rt.App != nil {
			base = rt.App.StudioBaseURL(ctx)
		}
		endpoint = strings.TrimRight(base, "/") + "/mcp"
	}

	stdioArgs := []string{"mcp"}
	if strings.TrimSpace(*profileFlag) != "" {
		stdioArgs = append(stdioArgs, "--profile", strings.TrimSpace(*profileFlag))
	}
	if *allToolsFlag {
		stdioArgs = append(stdioArgs, "--all-tools")
	}

	entry := buildMCPServerEntry(transport, endpoint, stdioArgs)
	snippet, targetPath, err := formatMCPClientSnippet(client, transport, endpoint, entry, stdioArgs)
	if err != nil {
		return err
	}

	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{
			"client":     client,
			"transport":  transport,
			"targetPath": targetPath,
			"config":     map[string]any{"mcpServers": map[string]any{"gforge": entry}},
			"snippet":    snippet,
		})
	}
	_, err = fmt.Fprintln(rt.Stdout, snippet)
	return err
}

func buildMCPServerEntry(transport, endpoint string, stdioArgs []string) map[string]any {
	if transport == "http" {
		return map[string]any{
			"type": "http",
			"url":  endpoint,
		}
	}
	return map[string]any{
		"command": "gforge",
		"args":    stdioArgs,
	}
}

func formatMCPClientSnippet(client, transport, endpoint string, entry map[string]any, stdioArgs []string) (string, string, error) {
	switch client {
	case "json":
		raw, err := marshalPrettyJSON(map[string]any{"mcpServers": map[string]any{"gforge": entry}})
		return raw, "", err
	case "claude":
		raw, err := marshalPrettyJSON(map[string]any{"mcpServers": map[string]any{"gforge": entry}})
		return raw, "~/.claude.json", err
	case "cursor":
		raw, err := marshalPrettyJSON(map[string]any{"mcpServers": map[string]any{"gforge": entry}})
		return raw, "~/.cursor/mcp.json", err
	case "antigravity":
		raw, err := marshalPrettyJSON(map[string]any{"mcpServers": map[string]any{"gforge": entry}})
		return raw, "~/.gemini/antigravity/mcp_config.json", err
	case "codex":
		if transport == "http" {
			return fmt.Sprintf("[mcp_servers.gforge]\nurl = %q", endpoint), "~/.codex/config.toml", nil
		}
		quoted := make([]string, len(stdioArgs))
		for i, a := range stdioArgs {
			quoted[i] = fmt.Sprintf("%q", a)
		}
		return fmt.Sprintf("[mcp_servers.gforge]\ncommand = \"gforge\"\nargs = [%s]", strings.Join(quoted, ", ")), "~/.codex/config.toml", nil
	default:
		return "", "", fmt.Errorf("unsupported --client %q (expected: claude|cursor|antigravity|codex|json)", client)
	}
}

func marshalPrettyJSON(v any) (string, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b), nil
}
