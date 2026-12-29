// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mcpserver

import (
	"context"
	"encoding/json"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain/tileset"
	"github.com/GeWuYou/GForge/internal/domain/typography"
)

func tilesetTools(ro, rw *toolAnnotations) []toolDefinition {
	return []toolDefinition{
		{
			Name:        "gf_tileset_list",
			Description: "List tileset & autotile specs in a workspace.",
			InputSchema: objSchema(map[string]any{"workspace": strProp("Workspace slug or path")}, []string{"workspace"}),
			Annotations: ro,
		},
		{
			Name:        "gf_tileset_get",
			Description: "Get a tileset spec and TIL001-TIL004 audit report.",
			InputSchema: objSchema(map[string]any{"workspace": strProp("Workspace"), "id": strProp("Tileset ID")}, []string{"workspace", "id"}),
			Annotations: ro,
		},
		{
			Name:        "gf_tileset_save",
			Description: "Save a tileset spec.",
			InputSchema: objSchema(map[string]any{"workspace": strProp("Workspace"), "id": strProp("Tileset ID"), "spec": map[string]any{"type": "object"}}, []string{"workspace", "id", "spec"}),
			Annotations: rw,
		},
		{
			Name:        "gf_tileset_audit",
			Description: "Audit a tileset spec for 47-tile blob / 16-tile Wang completeness, POT atlas fit, and seam bleed.",
			InputSchema: objSchema(map[string]any{"workspace": strProp("Workspace"), "id": strProp("Tileset ID")}, []string{"workspace", "id"}),
			Annotations: ro,
		},
		{
			Name:        "gf_tileset_export",
			Description: "Export a tileset to Godot TileSet (.tres) or Unity RuleTile JSON.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace"),
				"id":        strProp("Tileset ID"),
				"targets":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				"outDir":    strProp("Optional relative output directory"),
			}, []string{"workspace", "id"}),
			Annotations: rw,
		},
	}
}

func typographyTools(ro, rw *toolAnnotations) []toolDefinition {
	return []toolDefinition{
		{
			Name:        "gf_typography_list",
			Description: "List typography & localization QA specs in a workspace.",
			InputSchema: objSchema(map[string]any{"workspace": strProp("Workspace slug or path")}, []string{"workspace"}),
			Annotations: ro,
		},
		{
			Name:        "gf_typography_get",
			Description: "Get a typography spec and TYP001-TYP004 audit report.",
			InputSchema: objSchema(map[string]any{"workspace": strProp("Workspace"), "id": strProp("Typography ID")}, []string{"workspace", "id"}),
			Annotations: ro,
		},
		{
			Name:        "gf_typography_save",
			Description: "Save a typography & localization spec.",
			InputSchema: objSchema(map[string]any{"workspace": strProp("Workspace"), "id": strProp("Typography ID"), "spec": map[string]any{"type": "object"}}, []string{"workspace", "id", "spec"}),
			Annotations: rw,
		},
		{
			Name:        "gf_typography_audit",
			Description: "Audit glyph coverage, string overflow, missing keys, and placeholder parity.",
			InputSchema: objSchema(map[string]any{"workspace": strProp("Workspace"), "id": strProp("Typography ID")}, []string{"workspace", "id"}),
			Annotations: ro,
		},
		{
			Name:        "gf_typography_export",
			Description: "Export BMFont/SDF font metrics and locale typography bundles.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace"),
				"id":        strProp("Typography ID"),
				"targets":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				"outDir":    strProp("Optional relative output directory"),
			}, []string{"workspace", "id"}),
			Annotations: rw,
		},
	}
}

func (s *Server) dispatchP2Tool(ctx context.Context, name string, rawArgs json.RawMessage) (toolCallResult, bool) {
	switch name {
	case "gf_tileset_list":
		var a struct {
			Workspace string `json:"workspace"`
		}
		if err := unmarshalOptional(rawArgs, &a); err != nil {
			return errResult(err), true
		}
		res, err := s.app.ListTilesets(ctx, a.Workspace)
		return wrapKeyOrErr("tilesets", res, err), true
	case "gf_tileset_get":
		var a struct{ Workspace, ID string }
		if err := unmarshalOptional(rawArgs, &a); err != nil {
			return errResult(err), true
		}
		return resultOrErr(s.app.GetTileset(ctx, a.Workspace, a.ID)), true
	case "gf_tileset_save":
		var a struct {
			Workspace string              `json:"workspace"`
			ID        string              `json:"id"`
			Spec      tileset.TilesetSpec `json:"spec"`
		}
		if err := unmarshalOptional(rawArgs, &a); err != nil {
			return errResult(err), true
		}
		return resultOrErr(s.app.SaveTileset(ctx, a.Workspace, a.ID, a.Spec)), true
	case "gf_tileset_audit":
		var a struct{ Workspace, ID string }
		if err := unmarshalOptional(rawArgs, &a); err != nil {
			return errResult(err), true
		}
		return resultOrErr(s.app.AuditTileset(ctx, a.Workspace, a.ID)), true
	case "gf_tileset_export":
		var a struct {
			Workspace string   `json:"workspace"`
			ID        string   `json:"id"`
			Targets   []string `json:"targets"`
			OutDir    string   `json:"outDir"`
		}
		if err := unmarshalOptional(rawArgs, &a); err != nil {
			return errResult(err), true
		}
		return resultOrErr(s.app.ExportTileset(ctx, a.Workspace, a.ID, app.ExportTilesetInput{Targets: a.Targets, OutDir: a.OutDir})), true
	case "gf_typography_list":
		var a struct {
			Workspace string `json:"workspace"`
		}
		if err := unmarshalOptional(rawArgs, &a); err != nil {
			return errResult(err), true
		}
		res, err := s.app.ListTypography(ctx, a.Workspace)
		return wrapKeyOrErr("typography", res, err), true
	case "gf_typography_get":
		var a struct{ Workspace, ID string }
		if err := unmarshalOptional(rawArgs, &a); err != nil {
			return errResult(err), true
		}
		return resultOrErr(s.app.GetTypography(ctx, a.Workspace, a.ID)), true
	case "gf_typography_save":
		var a struct {
			Workspace string                    `json:"workspace"`
			ID        string                    `json:"id"`
			Spec      typography.TypographySpec `json:"spec"`
		}
		if err := unmarshalOptional(rawArgs, &a); err != nil {
			return errResult(err), true
		}
		return resultOrErr(s.app.SaveTypography(ctx, a.Workspace, a.ID, a.Spec)), true
	case "gf_typography_audit":
		var a struct{ Workspace, ID string }
		if err := unmarshalOptional(rawArgs, &a); err != nil {
			return errResult(err), true
		}
		return resultOrErr(s.app.AuditTypography(ctx, a.Workspace, a.ID)), true
	case "gf_typography_export":
		var a struct {
			Workspace string   `json:"workspace"`
			ID        string   `json:"id"`
			Targets   []string `json:"targets"`
			OutDir    string   `json:"outDir"`
		}
		if err := unmarshalOptional(rawArgs, &a); err != nil {
			return errResult(err), true
		}
		return resultOrErr(s.app.ExportTypography(ctx, a.Workspace, a.ID, app.ExportTypographyInput{Targets: a.Targets, OutDir: a.OutDir})), true
	default:
		return toolCallResult{}, false
	}
}
