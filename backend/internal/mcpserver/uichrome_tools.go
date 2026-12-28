// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mcpserver

import (
	"context"
	"encoding/json"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain/uichrome"
)

func uiChromeTools(ro, rw *toolAnnotations) []toolDefinition {
	return []toolDefinition{
		{
			Name:        "gf_ui_list",
			Description: "List UI chrome 9-slice specifications inside a workspace.",
			InputSchema: objSchema(map[string]any{"workspace": strProp("Workspace slug or path")}, []string{"workspace"}),
			Annotations: ro,
		},
		{
			Name:        "gf_ui_get",
			Description: "Load a UI chrome spec with resolved ramp, baked PNG previews, UIB001-UIB005 audit, and feedback.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace slug or path"),
				"id":        strProp("UI chrome ID"),
			}, []string{"workspace", "id"}),
			Annotations: ro,
		},
		{
			Name:        "gf_ui_save",
			Description: "Validate and atomically write a UI chrome 9-slice spec JSON to disk and refresh Studio over SSE.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace slug or path"),
				"id":        strProp("UI chrome ID"),
				"spec":      map[string]any{"type": "object", "description": "UIChromeSpec v1 payload"},
			}, []string{"workspace", "id", "spec"}),
			Annotations: rw,
		},
		{
			Name:        "gf_ui_audit",
			Description: "Run UIB001-UIB005 border visibility, symmetry, closure, and 9-slice margin gates on a UI chrome spec.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace slug or path"),
				"id":        strProp("UI chrome ID"),
			}, []string{"workspace", "id"}),
			Annotations: ro,
		},
		{
			Name:        "gf_ui_export",
			Description: "Deterministically export 9-slice PNGs, Godot .import files, StyleBoxTexture .tres, and Theme .tres assets.",
			InputSchema: objSchema(map[string]any{
				"workspace":      strProp("Workspace slug or path"),
				"id":             strProp("UI chrome ID"),
				"targets":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				"outDir":         strProp("Optional relative export directory"),
				"createDelivery": boolProp("Create a clickable Studio delivery link after export"),
			}, []string{"workspace", "id", "targets"}),
			Annotations: rw,
		},
	}
}

func (s *Server) dispatchUIChromeTool(ctx context.Context, name string, rawArgs json.RawMessage) (toolCallResult, bool) {
	handlers := map[string]func(context.Context, json.RawMessage) toolCallResult{
		"gf_ui_list":   s.toolUIList,
		"gf_ui_get":    s.toolUIGet,
		"gf_ui_save":   s.toolUISave,
		"gf_ui_audit":  s.toolUIAudit,
		"gf_ui_export": s.toolUIExport,
	}
	fn, ok := handlers[name]
	if !ok {
		return toolCallResult{}, false
	}
	return fn(ctx, rawArgs), true
}

func (s *Server) toolUIList(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	res, err := s.app.ListUIChromes(ctx, a.Workspace)
	return wrapKeyOrErr("uiChromes", res, err)
}

func (s *Server) toolUIGet(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
		ID        string `json:"id"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.GetUIChrome(ctx, a.Workspace, a.ID))
}

func (s *Server) toolUISave(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string              `json:"workspace"`
		ID        string              `json:"id"`
		Spec      uichrome.ChromeSpec `json:"spec"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.SaveUIChrome(ctx, a.Workspace, a.ID, a.Spec))
}

func (s *Server) toolUIAudit(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
		ID        string `json:"id"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.AuditUIChrome(ctx, a.Workspace, a.ID))
}

func (s *Server) toolUIExport(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace      string   `json:"workspace"`
		ID             string   `json:"id"`
		Targets        []string `json:"targets"`
		OutDir         string   `json:"outDir"`
		CreateDelivery bool     `json:"createDelivery"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.ExportUIChrome(ctx, a.Workspace, a.ID, app.ExportUIChromeInput{
		Targets: a.Targets, OutDir: a.OutDir, CreateDelivery: a.CreateDelivery,
	}))
}
