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

// CoreFacadeToolNames lists the 6 default MCP tools advertised by gforge mcp.
var CoreFacadeToolNames = []string{
	"gf_context",
	"gf_inbox",
	"gf_feedback",
	"gf_audit",
	"gf_deliver",
	"gf_schema",
}

func coreFacadeTools(ro, rw *toolAnnotations) []toolDefinition {
	return []toolDefinition{
		{
			Name:        "gf_context",
			Description: "Compact workspace snapshot, active checkouts, review/preview store URIs, and counts.",
			InputSchema: objSchema(map[string]any{
				"workspace":    strProp("Slug or path"),
				"reviewStore":  strProp("Optional review store URI"),
				"previewStore": strProp("Optional preview store URI"),
			}, []string{"workspace"}),
			Annotations: ro,
		},
		{
			Name:        "gf_inbox",
			Description: "Query workspace review queue, summary counts, observed assets, or staged batches.",
			InputSchema: objSchema(map[string]any{
				"workspace":   strProp("Slug or path"),
				"mode":        strProp("reviews|summary|observed|staged"),
				"domain":      strProp("Optional domain filter"),
				"status":      strProp("pending|revise|approved|dropped"),
				"changedOnly": boolProp("Changed vs git HEAD only"),
				"failedOnly":  boolProp("Failing audit gates only"),
				"limit":       intProp("Max items"),
				"reviewStore": strProp("Optional review store URI"),
			}, []string{"workspace"}),
			Annotations: ro,
		},
		{
			Name:        "gf_feedback",
			Description: "Save single or batch human review verdicts to the active ReviewStore.",
			InputSchema: objSchema(map[string]any{
				"workspace":     strProp("Slug or path"),
				"domain":        strProp("Single item domain"),
				"id":            strProp("Single item ID"),
				"status":        strProp("pending|approved|revise|dropped"),
				"notes":         strProp("Review notes"),
				"contentSha256": strProp("Optional content hash"),
				"reviewStore":   strProp("Optional review store URI"),
				"items":         map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
			}, []string{"workspace"}),
			Annotations: rw,
		},
		{
			Name:        "gf_audit",
			Description: "Run quantitative craft or acoustic gates for any asset domain.",
			InputSchema: objSchema(map[string]any{
				"workspace":     strProp("Slug or path"),
				"domain":        strProp("palette|uichrome|sprite|audio|portrait|vfx|trailer"),
				"id":            strProp("Target asset ID"),
				"checkDarkHalo": boolProp("Sprite S5 dark halo check"),
				"walkRow":       intProp("Sprite walk row index"),
			}, []string{"workspace", "domain", "id"}),
			Annotations: ro,
		},
		{
			Name:        "gf_deliver",
			Description: "Stage candidate preview files into BlobStore or create a clickable Studio delivery link.",
			InputSchema: objSchema(map[string]any{
				"workspace":    strProp("Slug or path"),
				"action":       strProp("deliver|stage"),
				"domain":       strProp("Asset domain"),
				"targetId":     strProp("Target asset ID (deliver)"),
				"title":        strProp("Title"),
				"summary":      strProp("Summary"),
				"files":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				"mode":         strProp("copy|ref (stage)"),
				"origin":       strProp("Origin label (stage)"),
				"previewStore": strProp("Optional preview store URI"),
			}, []string{"workspace"}),
			Annotations: rw,
		},
		{
			Name:        "gf_schema",
			Description: "Inspect GForge CLI commands, pluggable store URIs, JSON schemas, or external tool doctor.",
			InputSchema: objSchema(map[string]any{
				"topic":     strProp("cli|stores|schemas|doctor"),
				"name":      strProp("Optional schema filename"),
				"workspace": strProp("Optional workspace for doctor"),
			}, nil),
			Annotations: ro,
		},
	}
}

func (s *Server) dispatchFacadeTool(ctx context.Context, name string, rawArgs json.RawMessage) (toolCallResult, bool) {
	switch name {
	case "gf_context":
		return s.toolContext(ctx, rawArgs), true
	case "gf_inbox":
		return s.toolFacadeInbox(ctx, rawArgs), true
	case "gf_feedback":
		return s.toolFacadeFeedback(ctx, rawArgs), true
	case "gf_audit":
		return s.toolFacadeAudit(ctx, rawArgs), true
	case "gf_deliver":
		return s.toolFacadeDeliver(ctx, rawArgs), true
	case "gf_schema":
		return s.toolFacadeSchema(ctx, rawArgs), true
	default:
		return toolCallResult{}, false
	}
}

func (s *Server) toolFacadeInbox(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace   string `json:"workspace"`
		Mode        string `json:"mode"`
		Domain      string `json:"domain"`
		Status      string `json:"status"`
		ChangedOnly bool   `json:"changedOnly"`
		FailedOnly  bool   `json:"failedOnly"`
		Limit       int    `json:"limit"`
		ReviewStore string `json:"reviewStore"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	mode := strings.ToLower(strings.TrimSpace(a.Mode))
	if mode == "" {
		mode = "reviews"
	}
	switch mode {
	case "summary":
		return resultOrErr(s.app.GetWorkspaceReviewSummary(ctx, a.Workspace, a.ReviewStore))
	case "observed":
		return resultOrErr(s.app.ListObservedAssets(ctx, a.Workspace, a.Domain, a.ReviewStore))
	case "staged":
		res, err := s.app.ListStagedBatches(ctx, a.Workspace, a.Domain, a.Limit)
		return wrapKeyOrErr("batches", res, err)
	case "reviews":
		res, err := s.app.ListWorkspaceReviewsWithOptions(ctx, a.Workspace, app.ReviewListOptions{
			Domain:         a.Domain,
			Status:         a.Status,
			ChangedOnly:    a.ChangedOnly,
			FailedOnly:     a.FailedOnly,
			ReviewStoreURI: a.ReviewStore,
		})
		if err != nil {
			return errResult(err)
		}
		if a.Limit > 0 && len(res) > a.Limit {
			res = res[:a.Limit]
		}
		return okResult(map[string]any{"reviews": res})
	default:
		return errResult(fmt.Errorf("unsupported gf_inbox mode %q (expected: reviews|summary|observed|staged)", a.Mode))
	}
}

func (s *Server) toolFacadeFeedback(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace     string                  `json:"workspace"`
		Domain        string                  `json:"domain"`
		ID            string                  `json:"id"`
		Status        string                  `json:"status"`
		Notes         string                  `json:"notes"`
		DetailJSON    string                  `json:"detailJson"`
		ContentSHA256 string                  `json:"contentSha256"`
		ReviewStore   string                  `json:"reviewStore"`
		Items         []app.BatchFeedbackItem `json:"items"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	if len(a.Items) > 0 {
		res, err := s.app.BatchSaveAssetFeedback(ctx, a.Workspace, a.Items, a.ReviewStore)
		return wrapKeyOrErr("saved", res, err)
	}
	return resultOrErr(s.app.SaveAssetFeedbackWithOptions(ctx, a.Workspace, a.Domain, a.ID, a.Status, a.Notes, a.DetailJSON, app.SaveFeedbackOptions{
		ContentSHA256:  a.ContentSHA256,
		ReviewStoreURI: a.ReviewStore,
	}))
}

func (s *Server) toolFacadeAudit(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace     string `json:"workspace"`
		Domain        string `json:"domain"`
		ID            string `json:"id"`
		CheckDarkHalo bool   `json:"checkDarkHalo"`
		WalkRow       *int   `json:"walkRow"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	switch strings.ToLower(strings.TrimSpace(a.Domain)) {
	case "palette":
		return resultOrErr(s.app.AuditPalette(ctx, a.Workspace, a.ID))
	case "uichrome":
		return resultOrErr(s.app.AuditUIChrome(ctx, a.Workspace, a.ID))
	case "sprite":
		return resultOrErr(s.app.AuditSprite(ctx, a.Workspace, a.ID, app.AuditSpriteInput{
			CheckDarkHalo: a.CheckDarkHalo,
			WalkRow:       a.WalkRow,
		}))
	case "audio":
		return resultOrErr(s.app.AuditAudioPack(ctx, a.Workspace, a.ID, nil))
	case "portrait":
		return resultOrErr(s.app.AuditPortrait(ctx, a.Workspace, a.ID, 12, 12))
	case "vfx":
		return resultOrErr(s.app.AuditVfxManifest(ctx, a.Workspace, a.ID))
	case "trailer":
		return resultOrErr(s.app.AuditTrailerManifest(ctx, a.Workspace, a.ID, app.AuditTrailerInput{}))
	default:
		return errResult(fmt.Errorf("unsupported gf_audit domain %q (expected: palette|uichrome|sprite|audio|portrait|vfx|trailer)", a.Domain))
	}
}

func (s *Server) toolFacadeDeliver(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace    string   `json:"workspace"`
		Action       string   `json:"action"`
		Domain       string   `json:"domain"`
		TargetID     string   `json:"targetId"`
		Title        string   `json:"title"`
		Summary      string   `json:"summary"`
		Files        []string `json:"files"`
		Mode         string   `json:"mode"`
		Origin       string   `json:"origin"`
		PreviewStore string   `json:"previewStore"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	action := strings.ToLower(strings.TrimSpace(a.Action))
	if action == "stage" || (action == "" && len(a.Files) > 0) {
		return resultOrErr(s.app.StageAssets(ctx, a.Workspace, app.StageAssetsInput{
			Domain:          a.Domain,
			Title:           a.Title,
			Origin:          a.Origin,
			Files:           a.Files,
			PreviewStoreURI: a.PreviewStore,
			Mode:            a.Mode,
		}))
	}
	return resultOrErr(s.app.CreateDelivery(ctx, app.CreateDeliveryInput{
		WorkspaceSlug: a.Workspace,
		Domain:        a.Domain,
		TargetID:      a.TargetID,
		Title:         a.Title,
		Summary:       a.Summary,
	}))
}

func (s *Server) toolFacadeSchema(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Topic     string `json:"topic"`
		Name      string `json:"name"`
		Workspace string `json:"workspace"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	switch strings.ToLower(strings.TrimSpace(a.Topic)) {
	case "", "cli":
		return okResult(map[string]any{
			"cliFirst": true,
			"commands": []string{
				"gforge context [--workspace <slug|path>] --json",
				"gforge observe [--domain <d>] --json",
				"gforge review inbox|summary|set|batch|sync|export --json",
				"gforge stage <files...> [--domain <d>] [--preview-store <uri>] [--mode copy|ref] --json",
				"gforge staged list --json",
				"gforge palette|ui|sprite|audio|portrait|vfx|trailer <action> --json",
				"gforge workspace list|register|checkouts|switch-checkout --json",
				"gforge mcp [--profile <csv>] [--all-tools]",
			},
			"globalFlags": []string{"--json", "--server <url>", "--token <tok>", "--review-store <uri>", "--preview-store <uri>"},
			"profiles":    []string{"core", "system", "palette", "uichrome", "sprite", "audio", "portrait", "mediaqa", "review"},
		})
	case "stores":
		return okResult(map[string]any{
			"reviewStores":  []string{"local://project", "repo://<rel-path>", "file://<path>", "dir://<path>", "sqlite://local", "http(s)://<remote>"},
			"previewStores": []string{"cas://local", "repo://<rel-path>", "dir://<path>", "http(s)://<remote>"},
			"precedence":    []string{"CLI flag (--review-store / --preview-store)", "ENV (GFORGE_REVIEW_STORE / GFORGE_PREVIEW_STORE)", "workspace gforge.toml", "user config (~/.config/gforge/config.toml)", "default (local://project, cas://local)"},
		})
	case "schemas":
		if strings.TrimSpace(a.Name) != "" {
			raw, err := workspace.ReadEmbeddedSchema(a.Name)
			if err != nil {
				return errResult(err)
			}
			var parsed any
			if json.Unmarshal(raw, &parsed) == nil {
				return okResult(parsed)
			}
			return okResult(map[string]any{"name": a.Name, "raw": string(raw)})
		}
		return okResult(map[string]any{"schemas": workspace.ListEmbeddedSchemas()})
	case "doctor":
		return okResult(s.app.Doctor(ctx, a.Workspace))
	default:
		return errResult(fmt.Errorf("unsupported gf_schema topic %q (expected: cli|stores|schemas|doctor)", a.Topic))
	}
}
