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
	if len(args) == 0 {
		srv := mcpserver.New(rt.App)
		return srv.Serve(ctx, rt.Stdin, rt.Stdout)
	}
	switch args[0] {
	case "install-config":
		return rt.runMCPInstallConfig(ctx, args[1:])
	case "-h", "--help", "help":
		_, err := fmt.Fprint(rt.Stdout, `Usage:
  gforge mcp
      Start the built-in JSON-RPC 2.0 MCP server over stdio.

  gforge mcp install-config [--client claude|cursor|antigravity|codex|json] [--transport stdio|http] [--url <endpoint>] [--json]
      Print a ready-to-use MCP client configuration snippet for GForge.
`)
		return err
	default:
		return fmt.Errorf("unknown mcp subcommand %q (expected: install-config or no arguments for stdio server)", args[0])
	}
}

func (rt *Runtime) runMCPInstallConfig(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("mcp install-config", rt.JSONOut)
	clientFlag := fs.String("client", "json", "target client: claude|cursor|antigravity|codex|json")
	transportFlag := fs.String("transport", "stdio", "MCP transport: stdio|http")
	urlFlag := fs.String("url", "", "HTTP MCP endpoint URL (default: <studio-url>/mcp)")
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

	entry := buildMCPServerEntry(transport, endpoint)
	snippet, targetPath, err := formatMCPClientSnippet(client, transport, endpoint, entry)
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

func buildMCPServerEntry(transport, endpoint string) map[string]any {
	if transport == "http" {
		return map[string]any{
			"type": "http",
			"url":  endpoint,
		}
	}
	return map[string]any{
		"command": "gforge",
		"args":    []string{"mcp"},
	}
}

func formatMCPClientSnippet(client, transport, endpoint string, entry map[string]any) (string, string, error) {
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
		return "[mcp_servers.gforge]\ncommand = \"gforge\"\nargs = [\"mcp\"]", "~/.codex/config.toml", nil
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
