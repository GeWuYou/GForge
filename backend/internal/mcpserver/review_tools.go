// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mcpserver

import (
	"context"
	"encoding/json"
)

func reviewTools(ro, rw *toolAnnotations) []toolDefinition {
	return []toolDefinition{
		{
			Name:        "gf_list_reviews",
			Description: "List unified cross-domain review queue items across palette, ui-chrome, sprite, audio, portrait, and mediaqa assets.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace slug or path"),
				"domain":    strProp("Optional domain filter: palette, uichrome, sprite, audio, portrait, or mediaqa"),
				"status":    strProp("Optional review status filter: pending, approved, revise, or dropped"),
			}, []string{"workspace"}),
			Annotations: ro,
		},
		{
			Name:        "gf_save_asset_feedback",
			Description: "Save structured human review feedback (status, notes, detailJson) for any asset domain.",
			InputSchema: objSchema(map[string]any{
				"workspace":  strProp("Workspace slug or path"),
				"domain":     strProp("Asset domain: palette, uichrome, sprite, audio, portrait, or mediaqa"),
				"id":         strProp("Target asset ID"),
				"status":     strProp("Review status: pending, approved, revise, or dropped"),
				"notes":      strProp("Review notes"),
				"detailJson": strProp("Optional domain-specific detail JSON"),
			}, []string{"workspace", "domain", "id", "status"}),
			Annotations: rw,
		},
	}
}

func (s *Server) dispatchReviewTool(ctx context.Context, name string, rawArgs json.RawMessage) (toolCallResult, bool) {
	switch name {
	case "gf_list_reviews":
		return s.toolListReviews(ctx, rawArgs), true
	case "gf_save_asset_feedback":
		return s.toolSaveAssetFeedback(ctx, rawArgs), true
	default:
		return toolCallResult{}, false
	}
}

func (s *Server) toolListReviews(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
		Domain    string `json:"domain"`
		Status    string `json:"status"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	res, err := s.app.ListWorkspaceReviews(ctx, a.Workspace, a.Domain, a.Status)
	return wrapKeyOrErr("reviews", res, err)
}

func (s *Server) toolSaveAssetFeedback(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace  string `json:"workspace"`
		Domain     string `json:"domain"`
		ID         string `json:"id"`
		Status     string `json:"status"`
		Notes      string `json:"notes"`
		DetailJSON string `json:"detailJson"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.SaveAssetFeedback(ctx, a.Workspace, a.Domain, a.ID, a.Status, a.Notes, a.DetailJSON))
}
