// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mcpserver

import (
	"context"
	"encoding/json"

	"github.com/GeWuYou/GForge/internal/app"
)

func reviewTools(ro, rw, rwNonIdem *toolAnnotations) []toolDefinition {
	out := contextAndStageTools(ro, rw, rwNonIdem)
	return append(out,
		toolDefinition{
			Name:        "gf_list_reviews",
			Description: "List unified cross-domain review queue items across managed, observed, and staged assets.",
			InputSchema: objSchema(map[string]any{
				"workspace":   strProp("Workspace slug or path"),
				"domain":      strProp("Optional domain filter"),
				"status":      strProp("Optional review status filter"),
				"changedOnly": boolProp("Filter to assets changed vs git HEAD"),
				"failedOnly":  boolProp("Filter to assets failing audit gates"),
				"reviewStore": strProp("Optional review store URI override"),
			}, []string{"workspace"}),
			Annotations: ro,
		},
		toolDefinition{
			Name:        "gf_review_summary",
			Description: "Return lightweight aggregate review counts for a workspace.",
			InputSchema: objSchema(map[string]any{
				"workspace":   strProp("Workspace slug or path"),
				"reviewStore": strProp("Optional review store URI override"),
			}, []string{"workspace"}),
			Annotations: ro,
		},
		toolDefinition{
			Name:        "gf_save_asset_feedback",
			Description: "Save structured human review feedback for any asset domain.",
			InputSchema: objSchema(map[string]any{
				"workspace":     strProp("Workspace slug or path"),
				"domain":        strProp("Asset domain"),
				"id":            strProp("Target asset ID"),
				"status":        strProp("Review status: pending, approved, revise, or dropped"),
				"notes":         strProp("Review notes"),
				"detailJson":    strProp("Optional domain-specific detail JSON"),
				"contentSha256": strProp("Optional content SHA-256 anchor"),
				"reviewStore":   strProp("Optional review store URI override"),
			}, []string{"workspace", "domain", "id", "status"}),
			Annotations: rw,
		},
		toolDefinition{
			Name:        "gf_batch_feedback",
			Description: "Save multiple structured review verdicts atomically.",
			InputSchema: objSchema(map[string]any{
				"workspace":   strProp("Workspace slug or path"),
				"reviewStore": strProp("Optional review store URI override"),
				"items":       map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
			}, []string{"workspace", "items"}),
			Annotations: rw,
		},
	)
}

func contextAndStageTools(ro, rw, rwNonIdem *toolAnnotations) []toolDefinition {
	return []toolDefinition{
		{
			Name:        "gf_context",
			Description: "Return compact AI-native project snapshot, counts, active review/preview stores, and Studio path.",
			InputSchema: objSchema(map[string]any{
				"workspace":    strProp("Workspace slug or path"),
				"reviewStore":  strProp("Optional review store URI override"),
				"previewStore": strProp("Optional preview/blob store URI override"),
			}, []string{"workspace"}),
			Annotations: ro,
		},
		{
			Name:        "gf_list_checkouts",
			Description: "List physical checkouts and git worktrees bound to a logical project.",
			InputSchema: objSchema(map[string]any{"workspace": strProp("Workspace slug or path")}, []string{"workspace"}),
			Annotations: ro,
		},
		{
			Name:        "gf_activate_checkout",
			Description: "Switch the active checkout or git worktree for a logical project.",
			InputSchema: objSchema(map[string]any{
				"workspace":  strProp("Workspace slug or path"),
				"checkoutId": strProp("Checkout ID to activate"),
			}, []string{"workspace", "checkoutId"}),
			Annotations: rw,
		},
		{
			Name:        "gf_list_observed",
			Description: "List read-only observed repository assets declared in gforge.toml v2.",
			InputSchema: objSchema(map[string]any{
				"workspace":   strProp("Workspace slug or path"),
				"domain":      strProp("Optional domain filter"),
				"reviewStore": strProp("Optional review store URI override"),
			}, []string{"workspace"}),
			Annotations: ro,
		},
		{
			Name:        "gf_list_staged",
			Description: "List staged candidate preview batches for a project.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace slug or path"),
				"domain":    strProp("Optional domain filter"),
				"limit":     intProp("Maximum batches"),
			}, []string{"workspace"}),
			Annotations: ro,
		},
		{
			Name:        "gf_stage_assets",
			Description: "Stage candidate audio/image/media files into the pluggable preview blob store.",
			InputSchema: objSchema(map[string]any{
				"workspace":    strProp("Workspace slug or path"),
				"domain":       strProp("Asset domain"),
				"title":        strProp("Batch title"),
				"origin":       strProp("Origin label"),
				"previewStore": strProp("Optional preview store URI override"),
				"mode":         strProp("copy or ref"),
				"files":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			}, []string{"workspace", "files"}),
			Annotations: rwNonIdem,
		},
	}
}

func (s *Server) dispatchReviewTool(ctx context.Context, name string, rawArgs json.RawMessage) (toolCallResult, bool) {
	switch name {
	case "gf_context":
		return s.toolContext(ctx, rawArgs), true
	case "gf_list_checkouts":
		return s.toolListCheckouts(ctx, rawArgs), true
	case "gf_activate_checkout":
		return s.toolActivateCheckout(ctx, rawArgs), true
	case "gf_list_observed":
		return s.toolListObserved(ctx, rawArgs), true
	case "gf_list_staged":
		return s.toolListStaged(ctx, rawArgs), true
	case "gf_stage_assets":
		return s.toolStageAssets(ctx, rawArgs), true
	case "gf_list_reviews":
		return s.toolListReviews(ctx, rawArgs), true
	case "gf_review_summary":
		return s.toolReviewSummary(ctx, rawArgs), true
	case "gf_save_asset_feedback":
		return s.toolSaveAssetFeedback(ctx, rawArgs), true
	case "gf_batch_feedback":
		return s.toolBatchFeedback(ctx, rawArgs), true
	default:
		return toolCallResult{}, false
	}
}

func (s *Server) toolContext(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace    string `json:"workspace"`
		ReviewStore  string `json:"reviewStore"`
		PreviewStore string `json:"previewStore"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.GetWorkspaceContext(ctx, a.Workspace, a.ReviewStore, a.PreviewStore))
}

func (s *Server) toolListCheckouts(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	res, err := s.app.ListProjectCheckouts(ctx, a.Workspace)
	return wrapKeyOrErr("checkouts", res, err)
}

func (s *Server) toolActivateCheckout(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace  string `json:"workspace"`
		CheckoutID string `json:"checkoutId"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.ActivateProjectCheckout(ctx, a.Workspace, a.CheckoutID))
}

func (s *Server) toolListObserved(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace   string `json:"workspace"`
		Domain      string `json:"domain"`
		ReviewStore string `json:"reviewStore"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.ListObservedAssets(ctx, a.Workspace, a.Domain, a.ReviewStore))
}

func (s *Server) toolListStaged(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
		Domain    string `json:"domain"`
		Limit     int    `json:"limit"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	res, err := s.app.ListStagedBatches(ctx, a.Workspace, a.Domain, a.Limit)
	return wrapKeyOrErr("batches", res, err)
}

func (s *Server) toolStageAssets(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace    string   `json:"workspace"`
		Domain       string   `json:"domain"`
		Title        string   `json:"title"`
		Origin       string   `json:"origin"`
		PreviewStore string   `json:"previewStore"`
		Mode         string   `json:"mode"`
		Files        []string `json:"files"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.StageAssets(ctx, a.Workspace, app.StageAssetsInput{
		Domain:          a.Domain,
		Title:           a.Title,
		Origin:          a.Origin,
		PreviewStoreURI: a.PreviewStore,
		Mode:            a.Mode,
		Files:           a.Files,
	}))
}

func (s *Server) toolListReviews(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace   string `json:"workspace"`
		Domain      string `json:"domain"`
		Status      string `json:"status"`
		ChangedOnly bool   `json:"changedOnly"`
		FailedOnly  bool   `json:"failedOnly"`
		ReviewStore string `json:"reviewStore"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	res, err := s.app.ListWorkspaceReviewsWithOptions(ctx, a.Workspace, app.ReviewListOptions{
		Domain:         a.Domain,
		Status:         a.Status,
		ChangedOnly:    a.ChangedOnly,
		FailedOnly:     a.FailedOnly,
		ReviewStoreURI: a.ReviewStore,
	})
	return wrapKeyOrErr("reviews", res, err)
}

func (s *Server) toolReviewSummary(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace   string `json:"workspace"`
		ReviewStore string `json:"reviewStore"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.GetWorkspaceReviewSummary(ctx, a.Workspace, a.ReviewStore))
}

func (s *Server) toolSaveAssetFeedback(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace     string         `json:"workspace"`
		Domain        string         `json:"domain"`
		ID            string         `json:"id"`
		Status        string         `json:"status"`
		Notes         string         `json:"notes"`
		DetailJSON    string         `json:"detailJson"`
		ContentSHA256 string         `json:"contentSha256"`
		Origin        string         `json:"origin"`
		SubTarget     map[string]any `json:"subTarget"`
		ReviewStore   string         `json:"reviewStore"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.SaveAssetFeedbackWithOptions(ctx, a.Workspace, a.Domain, a.ID, a.Status, a.Notes, a.DetailJSON, app.SaveFeedbackOptions{
		ContentSHA256:  a.ContentSHA256,
		Origin:         a.Origin,
		SubTarget:      a.SubTarget,
		ReviewStoreURI: a.ReviewStore,
	}))
}

func (s *Server) toolBatchFeedback(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace   string                  `json:"workspace"`
		ReviewStore string                  `json:"reviewStore"`
		Items       []app.BatchFeedbackItem `json:"items"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	res, err := s.app.BatchSaveAssetFeedback(ctx, a.Workspace, a.Items, a.ReviewStore)
	return wrapKeyOrErr("saved", res, err)
}
