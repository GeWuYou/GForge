// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain"
)

type annotationPresets struct {
	ro           *toolAnnotations
	rw           *toolAnnotations
	rwNonIdem    *toolAnnotations
	del          *toolAnnotations
	destrNonIdem *toolAnnotations
}

func (s *Server) allTools(ctx context.Context) []toolDefinition {
	ann := annotationPresets{
		ro:           &toolAnnotations{ReadOnlyHint: boolPtr(true), DestructiveHint: boolPtr(false), IdempotentHint: boolPtr(true)},
		rw:           &toolAnnotations{ReadOnlyHint: boolPtr(false), DestructiveHint: boolPtr(false), IdempotentHint: boolPtr(true)},
		rwNonIdem:    &toolAnnotations{ReadOnlyHint: boolPtr(false), DestructiveHint: boolPtr(false), IdempotentHint: boolPtr(false)},
		del:          &toolAnnotations{ReadOnlyHint: boolPtr(false), DestructiveHint: boolPtr(true), IdempotentHint: boolPtr(true)},
		destrNonIdem: &toolAnnotations{ReadOnlyHint: boolPtr(false), DestructiveHint: boolPtr(true), IdempotentHint: boolPtr(false)},
	}

	builtIn := coreFacadeTools(ann.ro, ann.rw, ann.rwNonIdem)
	if s.opts.AllTools {
		builtIn = appendUniqueTools(builtIn,
			coreTools(ann),
			paletteTools(ann.ro, ann.rw),
			uiChromeTools(ann.ro, ann.rw),
			spriteTools(ann.ro, ann.rw),
			audioTools(ann.ro, ann.rw),
			portraitTools(ann.ro, ann.rw),
			mediaQATools(ann.ro, ann.rw),
			reviewTools(ann.ro, ann.rw, ann.rwNonIdem),
			jobTools(ann.ro, ann.rwNonIdem, ann.del),
			tilesetTools(ann.ro, ann.rw),
			typographyTools(ann.ro, ann.rw),
		)
	} else if len(s.opts.Profiles) > 0 {
		builtIn = s.appendProfileTools(builtIn, ann)
	}
	return append(builtIn, s.pluginTools(ctx, builtIn)...)
}

func (s *Server) appendProfileTools(base []toolDefinition, ann annotationPresets) []toolDefinition {
	groups := map[string]func() []toolDefinition{
		"system":     func() []toolDefinition { return coreTools(ann) },
		"palette":    func() []toolDefinition { return paletteTools(ann.ro, ann.rw) },
		"uichrome":   func() []toolDefinition { return uiChromeTools(ann.ro, ann.rw) },
		"sprite":     func() []toolDefinition { return spriteTools(ann.ro, ann.rw) },
		"audio":      func() []toolDefinition { return audioTools(ann.ro, ann.rw) },
		"portrait":   func() []toolDefinition { return portraitTools(ann.ro, ann.rw) },
		"mediaqa":    func() []toolDefinition { return mediaQATools(ann.ro, ann.rw) },
		"review":     func() []toolDefinition { return reviewTools(ann.ro, ann.rw, ann.rwNonIdem) },
		"jobs":       func() []toolDefinition { return jobTools(ann.ro, ann.rwNonIdem, ann.del) },
		"tileset":    func() []toolDefinition { return tilesetTools(ann.ro, ann.rw) },
		"typography": func() []toolDefinition { return typographyTools(ann.ro, ann.rw) },
	}
	out := base
	for _, raw := range s.opts.Profiles {
		name := strings.ToLower(strings.TrimSpace(raw))
		if name == "" || name == "core" {
			continue
		}
		if name == "all" {
			return appendUniqueTools(out,
				coreTools(ann), paletteTools(ann.ro, ann.rw), uiChromeTools(ann.ro, ann.rw),
				spriteTools(ann.ro, ann.rw), audioTools(ann.ro, ann.rw), portraitTools(ann.ro, ann.rw),
				mediaQATools(ann.ro, ann.rw), reviewTools(ann.ro, ann.rw, ann.rwNonIdem), jobTools(ann.ro, ann.rwNonIdem, ann.del),
				tilesetTools(ann.ro, ann.rw), typographyTools(ann.ro, ann.rw),
			)
		}
		if fn, ok := groups[name]; ok {
			out = appendUniqueTools(out, fn())
		}
	}
	return out
}

func appendUniqueTools(base []toolDefinition, lists ...[]toolDefinition) []toolDefinition {
	seen := make(map[string]struct{}, len(base))
	for _, t := range base {
		seen[t.Name] = struct{}{}
	}
	out := base
	for _, list := range lists {
		for _, t := range list {
			if _, ok := seen[t.Name]; ok {
				continue
			}
			seen[t.Name] = struct{}{}
			out = append(out, t)
		}
	}
	return out
}

func coreTools(ann annotationPresets) []toolDefinition {
	return []toolDefinition{
		{
			Name:        "gf_doctor",
			Description: "Probe installed external game tools (Godot, Aseprite, Blender, FFmpeg, resvg, Python, .NET), plugins, and optionally plan or apply safe workspace fixes.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Optional workspace slug or path"),
				"fix":       boolProp("Plan safe workspace repairs and OS-specific install commands"),
				"apply":     boolProp("Apply safe workspace auto-fixes (implies fix)"),
			}, nil),
			Annotations: ann.rw,
		},
		{
			Name:        "gf_list_plugins",
			Description: "List discovered external gforge-<name> plugins and their manifests.",
			InputSchema: objSchema(map[string]any{"workspace": strProp("Optional workspace slug or path")}, nil),
			Annotations: ann.ro,
		},
		{
			Name:        "gf_list_workspaces",
			Description: "List registered local game workspaces in the GForge daemon index.",
			InputSchema: objSchema(nil, nil),
			Annotations: ann.ro,
		},
		{
			Name:        "gf_register_workspace",
			Description: "Register or refresh a local game workspace directory in the GForge daemon index.",
			InputSchema: objSchema(map[string]any{
				"path":          strProp("Local directory path of the game workspace"),
				"slug":          strProp("Optional workspace slug"),
				"name":          strProp("Optional display name"),
				"engine":        strProp("Target engine: godot4, gframework, or generic"),
				"initIfMissing": boolProp("Initialize gforge.toml if missing"),
			}, []string{"path"}),
			Annotations: ann.rw,
		},
		{
			Name:        "gf_get_workspace",
			Description: "Fetch summary and Studio URL for one registered workspace.",
			InputSchema: objSchema(map[string]any{"slug": strProp("Workspace slug")}, []string{"slug"}),
			Annotations: ann.ro,
		},
		{
			Name:        "gf_remove_workspace",
			Description: "Unregister a workspace from the daemon index without deleting project files.",
			InputSchema: objSchema(map[string]any{"slug": strProp("Workspace slug")}, []string{"slug"}),
			Annotations: ann.del,
		},
		{
			Name:        "gf_list_deliveries",
			Description: "List recent clickable Studio delivery deep-links.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Optional workspace slug filter"),
				"limit":     intProp("Maximum items to return (default 50)"),
			}, nil),
			Annotations: ann.ro,
		},
		{
			Name:        "gf_create_delivery",
			Description: "Record a delivery and return a clickable local Studio URL for human inspection or tweaking.",
			InputSchema: objSchema(map[string]any{
				"workspaceSlug": strProp("Registered workspace slug"),
				"workspacePath": strProp("Local workspace directory path (auto-registers if provided)"),
				"domain":        strProp("Delivery domain: palette, uichrome, sprite, audio, portrait, or mediaqa"),
				"targetId":      strProp("Target asset or palette ID"),
				"title":         strProp("Optional delivery title"),
				"summary":       strProp("Optional summary"),
			}, []string{"targetId"}),
			Annotations: ann.rwNonIdem,
		},
		{
			Name:        "gf_daemon_status",
			Description: "Inspect local GForge Studio daemon process status, bound URL, and watched workspaces.",
			InputSchema: objSchema(nil, nil),
			Annotations: ann.ro,
		},
		{
			Name:        "gf_check_update",
			Description: "Check GitHub Releases for a newer GForge binary.",
			InputSchema: objSchema(map[string]any{"channel": strProp("Release channel: stable or beta")}, nil),
			Annotations: ann.ro,
		},
		{
			Name:        "gf_apply_update",
			Description: "Download, SHA-256 verify, smoke-test, and atomically replace the GForge binary.",
			InputSchema: objSchema(map[string]any{
				"channel":       strProp("Release channel: stable or beta"),
				"targetVersion": strProp("Optional explicit tag to install"),
				"force":         boolProp("Force overwrite of dev builds"),
				"restartDaemon": boolProp("Restart running daemon after upgrade"),
			}, nil),
			Annotations: ann.destrNonIdem,
		},
	}
}

func (s *Server) isToolAllowed(ctx context.Context, name string) bool {
	for _, t := range s.allTools(ctx) {
		if t.Name == name {
			return true
		}
	}
	return false
}

func (s *Server) dispatchTool(ctx context.Context, name string, rawArgs json.RawMessage) toolCallResult {
	if !s.isToolAllowed(ctx, name) {
		return errResult(domain.NotFoundError(fmt.Sprintf("tool %q is not enabled by the active MCP profile", name), map[string]string{"tool": name}))
	}
	if res, handled := s.dispatchFacadeTool(ctx, name, rawArgs); handled {
		return res
	}
	handlers := map[string]func(context.Context, json.RawMessage) toolCallResult{
		"gf_doctor":             s.toolDoctor,
		"gf_list_plugins":       s.toolListPlugins,
		"gf_list_workspaces":    s.toolListWorkspaces,
		"gf_register_workspace": s.toolRegisterWorkspace,
		"gf_get_workspace":      s.toolGetWorkspace,
		"gf_remove_workspace":   s.toolRemoveWorkspace,
		"gf_list_deliveries":    s.toolListDeliveries,
		"gf_create_delivery":    s.toolCreateDelivery,
		"gf_daemon_status":      s.toolDaemonStatus,
		"gf_check_update":       s.toolCheckUpdate,
		"gf_apply_update":       s.toolApplyUpdate,
	}
	if fn, ok := handlers[name]; ok {
		return fn(ctx, rawArgs)
	}
	if res, handled := s.dispatchPaletteTool(ctx, name, rawArgs); handled {
		return res
	}
	if res, handled := s.dispatchUIChromeTool(ctx, name, rawArgs); handled {
		return res
	}
	if res, handled := s.dispatchSpriteTool(ctx, name, rawArgs); handled {
		return res
	}
	if res, handled := s.dispatchAudioTool(ctx, name, rawArgs); handled {
		return res
	}
	if res, handled := s.dispatchPortraitTool(ctx, name, rawArgs); handled {
		return res
	}
	if res, handled := s.dispatchMediaQATool(ctx, name, rawArgs); handled {
		return res
	}
	if res, handled := s.dispatchReviewTool(ctx, name, rawArgs); handled {
		return res
	}
	if res, handled := s.dispatchJobTool(ctx, name, rawArgs); handled {
		return res
	}
	if res, handled := s.dispatchP2Tool(ctx, name, rawArgs); handled {
		return res
	}
	if res, handled := s.dispatchPluginTool(ctx, name, rawArgs); handled {
		return res
	}
	return errResult(domain.NotFoundError(fmt.Sprintf("unknown tool: %s", name), map[string]string{"tool": name}))
}

func (s *Server) toolDoctor(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
		Fix       bool   `json:"fix"`
		Apply     bool   `json:"apply"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	if a.Fix || a.Apply {
		return okResult(s.app.DoctorFix(ctx, a.Workspace, a.Apply))
	}
	return okResult(s.app.Doctor(ctx, a.Workspace))
}

func (s *Server) toolListPlugins(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
	}
	_ = unmarshalOptional(rawArgs, &a)
	return okResult(map[string]any{"plugins": s.app.ListPlugins(ctx, a.Workspace)})
}

func (s *Server) toolListWorkspaces(ctx context.Context, _ json.RawMessage) toolCallResult {
	res, err := s.app.ListWorkspaces(ctx)
	return wrapKeyOrErr("workspaces", res, err)
}

func (s *Server) toolRegisterWorkspace(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Path          string `json:"path"`
		Slug          string `json:"slug"`
		Name          string `json:"name"`
		Engine        string `json:"engine"`
		InitIfMissing bool   `json:"initIfMissing"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path: a.Path, Slug: a.Slug, Name: a.Name, Engine: a.Engine, InitIfMissing: a.InitIfMissing,
	}))
}

func (s *Server) toolGetWorkspace(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Slug string `json:"slug"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.GetWorkspace(ctx, a.Slug))
}

func (s *Server) toolRemoveWorkspace(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Slug string `json:"slug"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	if err := s.app.DeleteWorkspace(ctx, a.Slug); err != nil {
		return errResult(err)
	}
	return okResult(map[string]any{"deleted": true})
}

func (s *Server) toolListDeliveries(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
		Limit     int    `json:"limit"`
	}
	_ = unmarshalOptional(rawArgs, &a)
	res, err := s.app.ListDeliveries(ctx, a.Workspace, a.Limit)
	return wrapKeyOrErr("deliveries", res, err)
}

func (s *Server) toolCreateDelivery(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		WorkspaceSlug string   `json:"workspaceSlug"`
		WorkspacePath string   `json:"workspacePath"`
		Domain        string   `json:"domain"`
		TargetID      string   `json:"targetId"`
		Title         string   `json:"title"`
		Summary       string   `json:"summary"`
		ArtifactPaths []string `json:"artifactPaths"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.CreateDelivery(ctx, app.CreateDeliveryInput{
		WorkspaceSlug: a.WorkspaceSlug, WorkspacePath: a.WorkspacePath,
		Domain: a.Domain, TargetID: a.TargetID, Title: a.Title, Summary: a.Summary, ArtifactPaths: a.ArtifactPaths,
	}))
}

func (s *Server) toolDaemonStatus(ctx context.Context, _ json.RawMessage) toolCallResult {
	return okResult(s.app.DaemonStatus(ctx))
}

func (s *Server) toolCheckUpdate(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Channel string `json:"channel"`
		Refresh bool   `json:"refresh"`
	}
	_ = unmarshalOptional(rawArgs, &a)
	return resultOrErr(s.app.CheckUpdate(ctx, a.Channel, a.Refresh))
}

func (s *Server) toolApplyUpdate(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Channel       string `json:"channel"`
		TargetVersion string `json:"targetVersion"`
		Force         bool   `json:"force"`
		RestartDaemon bool   `json:"restartDaemon"`
	}
	_ = unmarshalOptional(rawArgs, &a)
	return resultOrErr(s.app.ApplyUpdate(ctx, app.ApplyUpdateInput{
		Channel: a.Channel, TargetVersion: a.TargetVersion, Force: a.Force, RestartDaemon: a.RestartDaemon,
	}))
}

func resultOrErr[T any](val T, err error) toolCallResult {
	if err != nil {
		return errResult(err)
	}
	return okResult(val)
}

func wrapKeyOrErr[T any](key string, val T, err error) toolCallResult {
	if err != nil {
		return errResult(err)
	}
	return okResult(map[string]any{key: val})
}

func unmarshalOptional(raw json.RawMessage, dst any) error {
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, dst)
}

func objSchema(props map[string]any, required []string) map[string]any {
	if props == nil {
		props = map[string]any{}
	}
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func strProp(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}
func boolProp(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}
func intProp(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}
