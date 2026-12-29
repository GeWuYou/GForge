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
	objOut := map[string]any{"type": "object"}
	s := func(d string) map[string]any { return strProp(d) }
	return []toolDefinition{
		{
			Name:        "gf_context",
			Description: "Workspace snapshot, checkouts, stores, counts.",
			InputSchema: objSchema(map[string]any{
				"workspace":    s("Slug/path"),
				"reviewStore":  s("Review URI"),
				"previewStore": s("Preview URI"),
			}, []string{"workspace"}),
			OutputSchema: objOut,
			Annotations:  ro,
		},
		{
			Name:        "gf_inbox",
			Description: "Query reviews, summary, observed, or staged.",
			InputSchema: objSchema(map[string]any{
				"workspace":   s("Slug/path"),
				"mode":        s("reviews|summary|observed|staged"),
				"domain":      s("Domain"),
				"status":      s("pending|revise|approved|dropped"),
				"q":           s("Search"),
				"kind":        s("Kind"),
				"preset":      s("all|changed|unreviewed|revise|failed|staged"),
				"sort":        s("name|status|gate|updated|kind|domain"),
				"order":       s("asc|desc"),
				"refresh":     boolProp("Refresh"),
				"changedOnly": boolProp("Changed"),
				"failedOnly":  boolProp("Failed"),
				"limit":       intProp("Limit"),
				"reviewStore": s("Review URI"),
			}, []string{"workspace"}),
			OutputSchema: objOut,
			Annotations:  ro,
		},
		{
			Name:        "gf_feedback",
			Description: "Save single or batch review verdicts.",
			InputSchema: objSchema(map[string]any{
				"workspace":     s("Slug/path"),
				"domain":        s("Domain"),
				"id":            s("ID"),
				"status":        s("pending|approved|revise|dropped"),
				"notes":         s("Notes"),
				"contentSha256": s("SHA"),
				"reviewStore":   s("Review URI"),
				"items":         map[string]any{"type": "array", "items": objOut},
			}, []string{"workspace"}),
			OutputSchema: objOut,
			Annotations:  rw,
		},
		{
			Name:        "gf_audit",
			Description: "Run quantitative gates for a domain asset.",
			InputSchema: objSchema(map[string]any{
				"workspace":     s("Slug/path"),
				"domain":        s("palette|uichrome|sprite|audio|portrait|vfx|trailer"),
				"id":            s("ID"),
				"checkDarkHalo": boolProp("S5"),
				"walkRow":       intProp("Row"),
			}, []string{"workspace", "domain", "id"}),
			OutputSchema: objOut,
			Annotations:  ro,
		},
		{
			Name:        "gf_deliver",
			Description: "Stage files or create Studio delivery link.",
			InputSchema: objSchema(map[string]any{
				"workspace":    s("Slug/path"),
				"action":       s("deliver|stage"),
				"domain":       s("Domain"),
				"targetId":     s("Target"),
				"title":        s("Title"),
				"summary":      s("Summary"),
				"files":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				"mode":         s("copy|ref"),
				"origin":       s("Origin"),
				"previewStore": s("Preview URI"),
			}, []string{"workspace"}),
			OutputSchema: objOut,
			Annotations:  rw,
		},
		{
			Name:        "gf_schema",
			Description: "Inspect CLI, stores, schemas, or doctor.",
			InputSchema: objSchema(map[string]any{
				"topic":     s("cli|stores|schemas|doctor"),
				"name":      s("Schema"),
				"workspace": s("Workspace"),
			}, nil),
			OutputSchema: objOut,
			Annotations:  ro,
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
		Q           string `json:"q"`
		Kind        string `json:"kind"`
		Preset      string `json:"preset"`
		Sort        string `json:"sort"`
		Order       string `json:"order"`
		Refresh     bool   `json:"refresh"`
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
	pageSize := a.Limit
	if pageSize <= 0 {
		pageSize = 50
	}
	if pageSize > 200 {
		pageSize = 200
	}
	queryOpts := app.ListQueryOptions{
		Query:    a.Q,
		Kind:     a.Kind,
		Preset:   a.Preset,
		Sort:     a.Sort,
		Order:    a.Order,
		Page:     1,
		PageSize: pageSize,
		Refresh:  a.Refresh,
	}
	switch mode {
	case "summary":
		return resultOrErr(s.app.GetWorkspaceReviewSummary(ctx, a.Workspace, a.ReviewStore))
	case "observed":
		return resultOrErr(s.app.ListObservedAssetsPage(ctx, a.Workspace, app.ObservedListOptions{
			Domain:           a.Domain,
			ReviewStoreURI:   a.ReviewStore,
			ListQueryOptions: queryOpts,
		}))
	case "staged":
		res, err := s.app.ListStagedBatches(ctx, a.Workspace, a.Domain, pageSize)
		return wrapKeyOrErr("batches", res, err)
	case "reviews":
		page, err := s.app.ListWorkspaceReviewsPage(ctx, a.Workspace, app.ReviewListOptions{
			Domain:           a.Domain,
			Status:           a.Status,
			ChangedOnly:      a.ChangedOnly,
			FailedOnly:       a.FailedOnly,
			ReviewStoreURI:   a.ReviewStore,
			ListQueryOptions: queryOpts,
		})
		if err != nil {
			return errResult(err)
		}
		return okResult(page)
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
