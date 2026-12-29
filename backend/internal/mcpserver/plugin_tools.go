// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/plugin"
)

func (s *Server) cachedPlugins(ctx context.Context) []plugin.Info {
	if s.app == nil {
		return nil
	}
	s.pluginCacheMu.Lock()
	defer s.pluginCacheMu.Unlock()
	if !s.pluginCacheAt.IsZero() && time.Since(s.pluginCacheAt) < pluginCacheTTL {
		out := make([]plugin.Info, len(s.pluginCache))
		copy(out, s.pluginCache)
		return out
	}
	plugins := s.app.ListPlugins(ctx, "")
	s.pluginCache = make([]plugin.Info, len(plugins))
	copy(s.pluginCache, plugins)
	s.pluginCacheAt = time.Now()
	return plugins
}

func (s *Server) pluginTools(ctx context.Context, builtIn []toolDefinition) []toolDefinition {
	if s.app == nil {
		return nil
	}
	seen := make(map[string]struct{}, len(builtIn))
	for _, t := range builtIn {
		seen[t.Name] = struct{}{}
	}

	plugins := s.cachedPlugins(ctx)
	var out []toolDefinition
	for _, p := range plugins {
		if p.Status == plugin.TrustStatusUntrusted {
			continue
		}
		for _, spec := range p.MCPTools {
			toolName := strings.TrimSpace(spec.Name)
			if toolName == "" {
				continue
			}
			if _, exists := seen[toolName]; exists {
				continue
			}
			seen[toolName] = struct{}{}
			desc := strings.TrimSpace(spec.Description)
			if desc == "" {
				desc = fmt.Sprintf("External plugin %s tool %s", p.Name, toolName)
			}
			out = append(out, toolDefinition{
				Name:        toolName,
				Description: desc,
				InputSchema: pluginToolSchema(),
				Annotations: &toolAnnotations{OpenWorldHint: boolPtr(true)},
			})
		}
	}
	return out
}

func pluginToolSchema() map[string]any {
	return objSchema(map[string]any{
		"workspace": strProp("Optional workspace slug or directory path"),
		"args": map[string]any{
			"type":        "array",
			"items":       map[string]any{"type": "string"},
			"description": "Optional extra CLI arguments forwarded to the plugin",
		},
		"input": map[string]any{
			"type":        "object",
			"description": "Optional structured JSON payload forwarded to the plugin",
		},
	}, nil)
}

func (s *Server) dispatchPluginTool(ctx context.Context, name string, rawArgs json.RawMessage) (toolCallResult, bool) {
	if s.app == nil {
		return toolCallResult{}, false
	}
	var envelope struct {
		Workspace string   `json:"workspace"`
		Args      []string `json:"args"`
	}
	if len(bytes.TrimSpace(rawArgs)) > 0 {
		if err := json.Unmarshal(rawArgs, &envelope); err != nil {
			return errResult(fmt.Errorf("invalid arguments for tool %s: %w", name, err)), true
		}
	}

	matched, ok := findPluginForMCPTool(s.app.ListPlugins(ctx, envelope.Workspace), name)
	if !ok {
		return toolCallResult{}, false
	}

	wsPath := strings.TrimSpace(envelope.Workspace)
	if wsPath != "" {
		if ws, err := s.app.ResolveWorkspace(ctx, wsPath); err == nil && strings.TrimSpace(ws.Path) != "" {
			wsPath = ws.Path
		}
	}

	cmdArgs := make([]string, 0, 2+len(envelope.Args))
	cmdArgs = append(cmdArgs, "--mcp-tool", name)
	cmdArgs = append(cmdArgs, envelope.Args...)

	stdout, stderr, code, err := plugin.Execute(ctx, matched, cmdArgs, wsPath, rawArgs)
	if err != nil || code != 0 {
		return errResult(formatPluginExecError(matched.Name, name, code, stderr, err)), true
	}
	return formatPluginExecResult(stdout), true
}

func findPluginForMCPTool(plugins []plugin.Info, toolName string) (plugin.Info, bool) {
	for _, p := range plugins {
		if p.Status == plugin.TrustStatusUntrusted {
			continue
		}
		for _, spec := range p.MCPTools {
			if spec.Name == toolName {
				return p, true
			}
		}
	}
	return plugin.Info{}, false
}

func formatPluginExecError(pluginName, toolName string, code int, stderr string, err error) error {
	trimmedErr := strings.TrimSpace(stderr)
	if trimmedErr != "" {
		return fmt.Errorf("plugin %s tool %s failed (exit %d): %s", pluginName, toolName, code, trimmedErr)
	}
	if err != nil {
		return fmt.Errorf("plugin %s tool %s failed (exit %d): %w", pluginName, toolName, code, err)
	}
	return fmt.Errorf("plugin %s tool %s exited with status %d", pluginName, toolName, code)
}

func formatPluginExecResult(stdout []byte) toolCallResult {
	trimmed := bytes.TrimSpace(stdout)
	if len(trimmed) == 0 {
		return okResult(map[string]any{"ok": true})
	}
	var parsed any
	if err := json.Unmarshal(trimmed, &parsed); err == nil {
		return okResult(parsed)
	}
	return toolCallResult{
		Content: []toolContent{{Type: "text", Text: string(trimmed)}},
	}
}
