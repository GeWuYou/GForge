// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/workspace"
)

type mcpResource struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MIMEType    string `json:"mimeType,omitempty"`
}

type mcpResourceTemplate struct {
	URITemplate string `json:"uriTemplate"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MIMEType    string `json:"mimeType,omitempty"`
}

type mcpResourceContent struct {
	URI      string `json:"uri"`
	MIMEType string `json:"mimeType,omitempty"`
	Text     string `json:"text"`
}

type mcpPromptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
}

type mcpPrompt struct {
	Name        string              `json:"name"`
	Description string              `json:"description,omitempty"`
	Arguments   []mcpPromptArgument `json:"arguments,omitempty"`
}

type mcpPromptMessage struct {
	Role    string      `json:"role"`
	Content toolContent `json:"content"`
}

func (s *Server) handleResourcesList(ctx context.Context) map[string]any {
	resources := []mcpResource{
		{
			URI:         "gforge://schemas",
			Name:        "GForge Embedded JSON Schemas",
			Description: "List of canonical GForge workspace and asset JSON Schemas.",
			MIMEType:    "application/json",
		},
		{
			URI:         "gforge://workspaces",
			Name:        "Registered GForge Workspaces",
			Description: "Registered local game workspaces and active Studio URLs.",
			MIMEType:    "application/json",
		},
		{
			URI:         "gforge://doctor",
			Name:        "Toolchain & Plugin Doctor Report",
			Description: "Detected external game development tools and gforge-* plugins.",
			MIMEType:    "application/json",
		},
	}
	if s.app != nil {
		if workspaces, err := s.app.ListWorkspaces(ctx); err == nil {
			for _, ws := range workspaces {
				resources = append(resources, mcpResource{
					URI:         fmt.Sprintf("gforge://workspaces/%s/context", ws.Slug),
					Name:        fmt.Sprintf("%s Context Snapshot", ws.Name),
					Description: fmt.Sprintf("Compact AI-native project snapshot for workspace %s.", ws.Slug),
					MIMEType:    "application/json",
				})
			}
		}
	}
	return map[string]any{"resources": resources}
}

func (s *Server) handleResourceTemplatesList() map[string]any {
	templates := []mcpResourceTemplate{
		{
			URITemplate: "gforge://workspaces/{slug}/context",
			Name:        "Workspace Context Snapshot",
			Description: "Compact workspace metadata, domain counts, and review summary.",
			MIMEType:    "application/json",
		},
		{
			URITemplate: "gforge://workspaces/{slug}/reviews",
			Name:        "Workspace Review Queue",
			Description: "Unified cross-domain asset review verdicts and gate statuses.",
			MIMEType:    "application/json",
		},
		{
			URITemplate: "gforge://workspaces/{slug}/snapshots",
			Name:        "Workspace Spec Snapshots",
			Description: "Versioned spec snapshot history for rollback and diff inspection.",
			MIMEType:    "application/json",
		},
		{
			URITemplate: "gforge://schemas/{name}",
			Name:        "Canonical JSON Schema",
			Description: "Read an embedded GForge JSON Schema by name (e.g. workspace.v2).",
			MIMEType:    "application/json",
		},
	}
	return map[string]any{"resourceTemplates": templates}
}

func (s *Server) handleResourcesRead(ctx context.Context, rawParams json.RawMessage) (map[string]any, *rpcError) {
	var params struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(rawParams, &params); err != nil || strings.TrimSpace(params.URI) == "" {
		return nil, &rpcError{Code: -32602, Message: "resources/read requires a non-empty uri"}
	}
	uri := strings.TrimSpace(params.URI)
	if !strings.HasPrefix(uri, "gforge://") {
		return nil, &rpcError{Code: -32602, Message: fmt.Sprintf("unsupported resource URI scheme: %s", uri)}
	}
	trimmed := strings.TrimPrefix(uri, "gforge://")
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")

	var payload any
	switch {
	case trimmed == "schemas":
		payload = map[string]any{"schemas": workspace.ListEmbeddedSchemas()}
	case len(parts) == 2 && parts[0] == "schemas":
		raw, err := workspace.ReadEmbeddedSchema(parts[1])
		if err != nil {
			return nil, &rpcError{Code: -32002, Message: err.Error()}
		}
		return map[string]any{
			"contents": []mcpResourceContent{{URI: uri, MIMEType: "application/json", Text: string(raw)}},
		}, nil
	case trimmed == "doctor":
		if s.app == nil {
			return nil, &rpcError{Code: -32603, Message: "application unavailable"}
		}
		payload = s.app.Doctor(ctx, "")
	case trimmed == "workspaces":
		if s.app == nil {
			return nil, &rpcError{Code: -32603, Message: "application unavailable"}
		}
		ws, err := s.app.ListWorkspaces(ctx)
		if err != nil {
			return nil, &rpcError{Code: -32002, Message: err.Error()}
		}
		payload = map[string]any{"workspaces": ws}
	case len(parts) == 3 && parts[0] == "workspaces":
		resPayload, rpcErr := s.readWorkspaceResource(ctx, parts[1], parts[2])
		if rpcErr != nil {
			return nil, rpcErr
		}
		payload = resPayload
	default:
		return nil, &rpcError{Code: -32002, Message: fmt.Sprintf("resource not found: %s", uri)}
	}

	clean := sanitizePayload(payload)
	encoded, err := marshalNoEscape(clean)
	if err != nil {
		return nil, &rpcError{Code: -32603, Message: err.Error()}
	}
	return map[string]any{
		"contents": []mcpResourceContent{{URI: uri, MIMEType: "application/json", Text: string(encoded)}},
	}, nil
}

func (s *Server) readWorkspaceResource(ctx context.Context, slug, kind string) (any, *rpcError) {
	if s.app == nil {
		return nil, &rpcError{Code: -32603, Message: "application unavailable"}
	}
	switch kind {
	case "context":
		val, err := s.app.GetWorkspaceContext(ctx, slug, "", "")
		if err != nil {
			return nil, &rpcError{Code: -32002, Message: err.Error()}
		}
		return val, nil
	case "reviews":
		val, err := s.app.ListWorkspaceReviewsPage(ctx, slug, app.ReviewListOptions{
			ListQueryOptions: app.ListQueryOptions{Page: 1, PageSize: 50},
		})
		if err != nil {
			return nil, &rpcError{Code: -32002, Message: err.Error()}
		}
		return val, nil
	case "snapshots":
		val, err := s.app.ListSpecSnapshots(ctx, slug, "", "", 50)
		if err != nil {
			return nil, &rpcError{Code: -32002, Message: err.Error()}
		}
		return map[string]any{"snapshots": val}, nil
	default:
		return nil, &rpcError{Code: -32002, Message: fmt.Sprintf("unknown workspace resource kind: %s", kind)}
	}
}

func (s *Server) handlePromptsList() map[string]any {
	prompts := []mcpPrompt{
		{
			Name:        "audit-workspace",
			Description: "Run full cross-domain asset QA CI across a workspace and summarize blocking findings.",
			Arguments: []mcpPromptArgument{
				{Name: "workspace", Description: "Workspace slug or path", Required: true},
			},
		},
		{
			Name:        "triage-reviews",
			Description: "Inspect pending/revise items in the unified review inbox and draft an action plan.",
			Arguments: []mcpPromptArgument{
				{Name: "workspace", Description: "Workspace slug or path", Required: true},
				{Name: "domain", Description: "Optional asset domain filter", Required: false},
			},
		},
		{
			Name:        "export-engine-bundle",
			Description: "Compile and verify deterministic engine export bundles (Godot, Unity, Unreal, CSS, TexturePacker).",
			Arguments: []mcpPromptArgument{
				{Name: "workspace", Description: "Workspace slug or path", Required: true},
				{Name: "target", Description: "Target engine: godot|unity|unreal|css|texturepacker", Required: true},
			},
		},
		{
			Name:        "tileset-qa-review",
			Description: "Audit 47-tile blob or 16-tile Wang tileset completeness, POT atlas fit, and seam bleed.",
			Arguments: []mcpPromptArgument{
				{Name: "workspace", Description: "Workspace slug or path", Required: true},
				{Name: "tilesetId", Description: "Tileset spec ID", Required: true},
			},
		},
		{
			Name:        "localization-overflow-check",
			Description: "Audit glyph coverage, +35% German expansion, CJK line height, RTL flags, and placeholder parity.",
			Arguments: []mcpPromptArgument{
				{Name: "workspace", Description: "Workspace slug or path", Required: true},
				{Name: "typographyId", Description: "Typography spec ID", Required: true},
			},
		},
	}
	return map[string]any{"prompts": prompts}
}

func (s *Server) handlePromptsGet(rawParams json.RawMessage) (map[string]any, *rpcError) {
	var params struct {
		Name      string            `json:"name"`
		Arguments map[string]string `json:"arguments"`
	}
	if err := json.Unmarshal(rawParams, &params); err != nil || strings.TrimSpace(params.Name) == "" {
		return nil, &rpcError{Code: -32602, Message: "prompts/get requires a non-empty prompt name"}
	}
	ws := strings.TrimSpace(params.Arguments["workspace"])
	if ws == "" {
		ws = "<workspace>"
	}
	switch strings.TrimSpace(params.Name) {
	case "audit-workspace":
		return promptResponse(
			"Audit workspace assets and report blocking QA gate failures.",
			fmt.Sprintf("Inspect workspace %q using gf_context and gf_audit (scope=workspace). List every failing gate by domain, summarize root causes, and propose minimal deterministic fixes.", ws),
		), nil
	case "triage-reviews":
		dom := strings.TrimSpace(params.Arguments["domain"])
		domNote := ""
		if dom != "" {
			domNote = fmt.Sprintf(" filtered to domain=%q", dom)
		}
		return promptResponse(
			"Triage pending and revise review items.",
			fmt.Sprintf("Query gf_inbox (workspace=%q, mode=reviews%s) and prioritize items with failed gates or status=revise. Summarize actionable next steps.", ws, domNote),
		), nil
	case "export-engine-bundle":
		target := strings.TrimSpace(params.Arguments["target"])
		if target == "" {
			target = "godot"
		}
		return promptResponse(
			"Export engine-ready assets and verify provenance.",
			fmt.Sprintf("Run `gforge` CLI exports for workspace %q with `--target %s --json`, verify SHA-256 provenance updates in SOURCE.md, and report exported paths.", ws, target),
		), nil
	case "tileset-qa-review":
		tid := strings.TrimSpace(params.Arguments["tilesetId"])
		if tid == "" {
			tid = "<tilesetId>"
		}
		return promptResponse(
			"Audit tileset bitmask completeness and seam safety.",
			fmt.Sprintf("Run gf_audit (workspace=%q, domain=tileset, id=%q) and inspect missing bitmasks, POT atlas fit, and edge-bleed extrusion.", ws, tid),
		), nil
	case "localization-overflow-check":
		tid := strings.TrimSpace(params.Arguments["typographyId"])
		if tid == "" {
			tid = "<typographyId>"
		}
		return promptResponse(
			"Audit typography glyph coverage and localization overflow.",
			fmt.Sprintf("Run gf_audit (workspace=%q, domain=typography, id=%q) and report missing glyphs, placeholder mismatches, and strings overflowing under +35%% expansion or CJK line height.", ws, tid),
		), nil
	default:
		return nil, &rpcError{Code: -32602, Message: fmt.Sprintf("unknown prompt: %s", params.Name)}
	}
}

func promptResponse(description, text string) map[string]any {
	return map[string]any{
		"description": description,
		"messages": []mcpPromptMessage{
			{
				Role:    "user",
				Content: toolContent{Type: "text", Text: text},
			},
		},
	}
}
