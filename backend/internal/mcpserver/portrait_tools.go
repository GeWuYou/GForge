// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mcpserver

import (
	"context"
	"encoding/json"

	"github.com/GeWuYou/GForge/internal/domain/portrait"
)

func portraitTools(ro, rw *toolAnnotations) []toolDefinition {
	return []toolDefinition{
		{
			Name:        "gf_portrait_list",
			Description: "List layered live portrait rig specifications inside a workspace.",
			InputSchema: objSchema(map[string]any{"workspace": strProp("Workspace slug or path")}, []string{"workspace"}),
			Annotations: ro,
		},
		{
			Name:        "gf_portrait_get",
			Description: "Load a portrait rig spec with live QA Gate A/B/C/F/U/S6/G audit and review feedback.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace slug or path"),
				"id":        strProp("Portrait rig ID"),
			}, []string{"workspace", "id"}),
			Annotations: ro,
		},
		{
			Name:        "gf_portrait_save",
			Description: "Validate and atomically save a portrait rig spec JSON to disk and refresh Studio over SSE.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace slug or path"),
				"id":        strProp("Portrait rig ID"),
				"spec":      map[string]any{"type": "object", "description": "PortraitRigSpec v1 payload"},
			}, []string{"workspace", "id", "spec"}),
			Annotations: rw,
		},
		{
			Name:        "gf_portrait_audit",
			Description: "Run portrait mesh deformation QA Gates A, B, C, F, U, S6, and advisory Gate G with optional custom phases/grid.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace slug or path"),
				"id":        strProp("Portrait rig ID"),
				"phases":    intProp("Phase samples across [0,1) (default 12)"),
				"grid":      intProp("Mesh grid subdivision (default 12)"),
			}, []string{"workspace", "id"}),
			Annotations: ro,
		},
	}
}

func (s *Server) dispatchPortraitTool(ctx context.Context, name string, rawArgs json.RawMessage) (toolCallResult, bool) {
	handlers := map[string]func(context.Context, json.RawMessage) toolCallResult{
		"gf_portrait_list":  s.toolPortraitList,
		"gf_portrait_get":   s.toolPortraitGet,
		"gf_portrait_save":  s.toolPortraitSave,
		"gf_portrait_audit": s.toolPortraitAudit,
	}
	fn, ok := handlers[name]
	if !ok {
		return toolCallResult{}, false
	}
	return fn(ctx, rawArgs), true
}

func (s *Server) toolPortraitList(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	res, err := s.app.ListPortraits(ctx, a.Workspace)
	return wrapKeyOrErr("portraits", res, err)
}

func (s *Server) toolPortraitGet(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
		ID        string `json:"id"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.GetPortrait(ctx, a.Workspace, a.ID))
}

func (s *Server) toolPortraitSave(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string           `json:"workspace"`
		ID        string           `json:"id"`
		Spec      portrait.RigSpec `json:"spec"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.SavePortrait(ctx, a.Workspace, a.ID, a.Spec))
}

func (s *Server) toolPortraitAudit(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
		ID        string `json:"id"`
		Phases    int    `json:"phases"`
		Grid      int    `json:"grid"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.AuditPortrait(ctx, a.Workspace, a.ID, a.Phases, a.Grid))
}
