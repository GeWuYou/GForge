// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mcpserver_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/mcpserver"
)

func TestMCPStructuredErrorsOnErrResult(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	ctx := context.Background()
	application := newTestApp(t)
	srv := mcpserver.New(application)

	cases := []struct {
		name       string
		req        string
		wantCode   string
		wantStatus int
	}{
		{
			name:       "not_found_workspace",
			req:        `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"gf_context","arguments":{"workspace":"no-such-ws"}}}`,
			wantCode:   "not_found",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "invalid_inbox_mode",
			req:        `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"gf_inbox","arguments":{"workspace":"ws","mode":"bogus"}}}`,
			wantCode:   "invalid_input",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "disabled_tool",
			req:        `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"gf_doctor","arguments":{}}}`,
			wantCode:   "not_found",
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, _, _, _, _ := srv.HandleMessage(ctx, []byte(tc.req))
			var resp struct {
				Result struct {
					IsError bool `json:"isError"`
					Content []struct {
						Type string `json:"type"`
						Text string `json:"text"`
					} `json:"content"`
					StructuredContent struct {
						Code       string `json:"code"`
						Message    string `json:"message"`
						HTTPStatus int    `json:"httpStatus"`
					} `json:"structuredContent"`
				} `json:"result"`
			}
			if err := json.Unmarshal(raw, &resp); err != nil {
				t.Fatalf("unmarshal response: %v (raw=%s)", err, string(raw))
			}
			if !resp.Result.IsError {
				t.Fatalf("expected isError=true, raw=%s", string(raw))
			}
			if len(resp.Result.Content) == 0 || strings.TrimSpace(resp.Result.Content[0].Text) == "" {
				t.Fatalf("expected non-empty text content on error, raw=%s", string(raw))
			}
			sc := resp.Result.StructuredContent
			if sc.Code != tc.wantCode || sc.HTTPStatus != tc.wantStatus || strings.TrimSpace(sc.Message) == "" {
				t.Fatalf("structuredContent = %+v, want code=%q httpStatus=%d non-empty message (raw=%s)",
					sc, tc.wantCode, tc.wantStatus, string(raw))
			}
		})
	}
}

func TestMCPToolAnnotationsAccuracy(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	ctx := context.Background()
	application := newTestApp(t)
	srv := mcpserver.NewWithOptions(application, mcpserver.Options{AllTools: true})

	raw, _, _, _, _ := srv.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	var listResp struct {
		Result struct {
			Tools []struct {
				Name        string `json:"name"`
				Annotations struct {
					ReadOnlyHint    *bool `json:"readOnlyHint"`
					DestructiveHint *bool `json:"destructiveHint"`
					IdempotentHint  *bool `json:"idempotentHint"`
				} `json:"annotations"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &listResp); err != nil {
		t.Fatalf("unmarshal tools/list: %v", err)
	}

	byName := make(map[string]struct {
		ro, destr, idem *bool
	}, len(listResp.Result.Tools))
	for _, tool := range listResp.Result.Tools {
		byName[tool.Name] = struct{ ro, destr, idem *bool }{
			ro:    tool.Annotations.ReadOnlyHint,
			destr: tool.Annotations.DestructiveHint,
			idem:  tool.Annotations.IdempotentHint,
		}
	}

	for _, name := range []string{"gf_jobs", "gf_create_delivery", "gf_stage_assets", "gf_deliver", "gf_apply_update"} {
		ann, ok := byName[name]
		if !ok {
			t.Fatalf("tool %q missing from --all-tools catalog", name)
		}
		if ann.idem == nil || *ann.idem {
			t.Errorf("tool %q: expected IdempotentHint=false, got %v", name, ann.idem)
		}
	}

	upd := byName["gf_apply_update"]
	if upd.destr == nil || !*upd.destr {
		t.Errorf("gf_apply_update: expected DestructiveHint=true, got %v", upd.destr)
	}
}

func TestMCPAuditCIParamsDoctorFixAndSchemaRegistry(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	ctx := context.Background()
	application := newTestApp(t)
	wsDir := t.TempDir()
	if _, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path: wsDir, Slug: "mcp-w2", Name: "MCP Wave2", Engine: "godot4", InitIfMissing: true,
	}); err != nil {
		t.Fatalf("register workspace: %v", err)
	}

	// 1. Default Core Facade stays < 4096 bytes and exposes gf_audit CI options.
	coreSrv := mcpserver.New(application)
	rawList, _, _, _, _ := coreSrv.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	if len(rawList) >= 4096 {
		t.Fatalf("default core facade tools/list exceeded 4096 bytes: %d", len(rawList))
	}
	for _, param := range []string{`"failOnWarnings"`, `"checkProvenance"`, `"checkCrossDomain"`} {
		if !strings.Contains(string(rawList), param) {
			t.Errorf("expected gf_audit schema to expose %s in core facade tools/list", param)
		}
	}

	// 2. gf_audit passes failOnWarnings, checkProvenance, checkCrossDomain through to app.CIOptions.
	rawAuditPass, _, _, _, _ := coreSrv.HandleMessage(ctx, []byte(
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"gf_audit","arguments":{"workspace":"mcp-w2","scope":"workspace","failOnWarnings":true,"checkProvenance":false,"checkCrossDomain":false}}}`,
	))
	var auditResp struct {
		Result struct {
			IsError           bool `json:"isError"`
			StructuredContent struct {
				WorkspaceSlug string `json:"workspaceSlug"`
				Passed        bool   `json:"passed"`
				WarningCount  int    `json:"warningCount"`
			} `json:"structuredContent"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rawAuditPass, &auditResp); err != nil {
		t.Fatalf("unmarshal gf_audit: %v", err)
	}
	if auditResp.Result.IsError || !auditResp.Result.StructuredContent.Passed || auditResp.Result.StructuredContent.WorkspaceSlug != "mcp-w2" {
		t.Fatalf("unexpected gf_audit response: %s", string(rawAuditPass))
	}

	// 3. gf_schema topic="cli" includes tileset, typography, snapshot, pack commands & tileset/typography profiles.
	rawCLI, _, _, _, _ := coreSrv.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"gf_schema","arguments":{"topic":"cli"}}}`))
	var cliResp struct {
		Result struct {
			IsError           bool `json:"isError"`
			StructuredContent struct {
				Commands []string `json:"commands"`
				Profiles []string `json:"profiles"`
			} `json:"structuredContent"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rawCLI, &cliResp); err != nil {
		t.Fatalf("unmarshal gf_schema cli: %v", err)
	}
	joinedCmds := strings.Join(cliResp.Result.StructuredContent.Commands, "\n")
	for _, tok := range []string{"tileset", "typography", "snapshot", "pack"} {
		if !strings.Contains(joinedCmds, tok) {
			t.Errorf("expected gf_schema topic=cli commands to mention %q, got:\n%s", tok, joinedCmds)
		}
	}
	for _, prof := range []string{"tileset", "typography"} {
		if !slices.Contains(cliResp.Result.StructuredContent.Profiles, prof) {
			t.Errorf("expected gf_schema topic=cli profiles to include %q, got %v", prof, cliResp.Result.StructuredContent.Profiles)
		}
	}

	// 4. gf_schema topic="schemas" reads tileset.v1 and typography.v1 via workspace.ReadEmbeddedSchema.
	for _, schemaName := range []string{"tileset.v1", "typography.v1"} {
		req := `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"gf_schema","arguments":{"topic":"schemas","name":"` + schemaName + `"}}}`
		rawSch, _, _, _, _ := coreSrv.HandleMessage(ctx, []byte(req))
		var schResp struct {
			Result struct {
				IsError           bool           `json:"isError"`
				StructuredContent map[string]any `json:"structuredContent"`
			} `json:"result"`
		}
		if err := json.Unmarshal(rawSch, &schResp); err != nil {
			t.Fatalf("unmarshal schema %s: %v", schemaName, err)
		}
		if schResp.Result.IsError || schResp.Result.StructuredContent["$schema"] == nil {
			t.Fatalf("expected valid embedded JSON schema for %s, got: %s", schemaName, string(rawSch))
		}
	}

	// 5. gf_doctor fix/apply invokes DoctorFix.
	sysSrv := mcpserver.NewWithOptions(application, mcpserver.Options{Profiles: []string{"system"}})
	rawPlan, _, _, _, _ := sysSrv.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"gf_doctor","arguments":{"workspace":"mcp-w2","fix":true}}}`))
	var planResp struct {
		Result struct {
			IsError           bool `json:"isError"`
			StructuredContent struct {
				Applied bool  `json:"applied"`
				Items   []any `json:"items"`
			} `json:"structuredContent"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rawPlan, &planResp); err != nil {
		t.Fatalf("unmarshal gf_doctor fix plan: %v", err)
	}
	if planResp.Result.IsError || planResp.Result.StructuredContent.Applied {
		t.Fatalf("expected gf_doctor fix=true dry-run plan (applied=false), got: %s", string(rawPlan))
	}

	rawApply, _, _, _, _ := sysSrv.HandleMessage(ctx, []byte(`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"gf_doctor","arguments":{"workspace":"mcp-w2","fix":true,"apply":true}}}`))
	var applyResp struct {
		Result struct {
			IsError           bool `json:"isError"`
			StructuredContent struct {
				Applied bool `json:"applied"`
			} `json:"structuredContent"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rawApply, &applyResp); err != nil {
		t.Fatalf("unmarshal gf_doctor apply: %v", err)
	}
	if applyResp.Result.IsError || !applyResp.Result.StructuredContent.Applied {
		t.Fatalf("expected gf_doctor apply=true to apply fixes, got: %s", string(rawApply))
	}
}
