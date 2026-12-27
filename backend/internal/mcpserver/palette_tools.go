// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mcpserver

import (
	"context"
	"encoding/json"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain/palette"
)

func paletteTools(ro, rw *toolAnnotations) []toolDefinition {
	return []toolDefinition{
		{
			Name:        "gf_list_palettes",
			Description: "List biome color theme specifications inside a workspace.",
			InputSchema: objSchema(map[string]any{"workspace": strProp("Workspace slug or path")}, []string{"workspace"}),
			Annotations: ro,
		},
		{
			Name:        "gf_get_palette",
			Description: "Load a biome theme spec along with synthesized Hue-Shifted Ramps, PAL001-PAL004 audit report, and human feedback.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace slug or path"),
				"id":        strProp("Palette ID"),
			}, []string{"workspace", "id"}),
			Annotations: ro,
		},
		{
			Name:        "gf_extract_palette",
			Description: "Extract deterministic OKLCH clusters, key profile, and suggested biome anchors from reference screenshots.",
			InputSchema: objSchema(map[string]any{
				"workspace":    strProp("Workspace slug or path"),
				"paletteId":    strProp("Suggested palette ID"),
				"paletteName":  strProp("Suggested palette name"),
				"clusterCount": intProp("Number of OKLab clusters (4..16, default 8)"),
				"images":       map[string]any{"type": "array", "description": "Reference image inputs (path or dataBase64)"},
			}, []string{"workspace", "images"}),
			Annotations: ro,
		},
		{
			Name:        "gf_save_palette",
			Description: "Validate and atomically write a biome theme specification JSON to disk and refresh Studio over SSE.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace slug or path"),
				"id":        strProp("Palette ID"),
				"spec":      map[string]any{"type": "object", "description": "BiomeThemeSpec v1 payload"},
			}, []string{"workspace", "id", "spec"}),
			Annotations: rw,
		},
		{
			Name:        "gf_audit_palette",
			Description: "Run PAL001-PAL004 figure-ground, APCA/WCAG UI contrast, Brettel CVD, and saturation/area budget gates.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace slug or path"),
				"id":        strProp("Palette ID"),
			}, []string{"workspace", "id"}),
			Annotations: ro,
		},
		{
			Name:        "gf_export_palette",
			Description: "Deterministically export 3D LUT PNG, Palette Ramp PNG, Godot .tres, Aseprite .gpl, and GFramework YAML assets.",
			InputSchema: objSchema(map[string]any{
				"workspace":      strProp("Workspace slug or path"),
				"id":             strProp("Palette ID"),
				"targets":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				"outDir":         strProp("Optional relative export directory"),
				"createDelivery": boolProp("Create a clickable Studio delivery link after export"),
			}, []string{"workspace", "id", "targets"}),
			Annotations: rw,
		},
		{
			Name:        "gf_get_palette_feedback",
			Description: "Read structured human review status and notes saved from Studio Palette Lab.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace slug or path"),
				"id":        strProp("Palette ID"),
			}, []string{"workspace", "id"}),
			Annotations: ro,
		},
		{
			Name:        "gf_save_palette_feedback",
			Description: "Save structured review status (pending/approved/revise/dropped) and notes for a palette.",
			InputSchema: objSchema(map[string]any{
				"workspace":  strProp("Workspace slug or path"),
				"id":         strProp("Palette ID"),
				"status":     strProp("Review status: pending, approved, revise, or dropped"),
				"notes":      strProp("Overall review notes"),
				"biomeNotes": map[string]any{"type": "array", "description": "Optional per-biome review notes"},
			}, []string{"workspace", "id", "status"}),
			Annotations: rw,
		},
	}
}

func (s *Server) dispatchPaletteTool(ctx context.Context, name string, rawArgs json.RawMessage) (toolCallResult, bool) {
	handlers := map[string]func(context.Context, json.RawMessage) toolCallResult{
		"gf_list_palettes":         s.toolListPalettes,
		"gf_get_palette":           s.toolGetPalette,
		"gf_extract_palette":       s.toolExtractPalette,
		"gf_save_palette":          s.toolSavePalette,
		"gf_audit_palette":         s.toolAuditPalette,
		"gf_export_palette":        s.toolExportPalette,
		"gf_get_palette_feedback":  s.toolGetPaletteFeedback,
		"gf_save_palette_feedback": s.toolSavePaletteFeedback,
	}
	fn, ok := handlers[name]
	if !ok {
		return toolCallResult{}, false
	}
	return fn(ctx, rawArgs), true
}

func (s *Server) toolListPalettes(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	res, err := s.app.ListPalettes(ctx, a.Workspace)
	return wrapKeyOrErr("palettes", res, err)
}

func (s *Server) toolGetPalette(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
		ID        string `json:"id"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.GetPalette(ctx, a.Workspace, a.ID))
}

func (s *Server) toolExtractPalette(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace    string                  `json:"workspace"`
		PaletteID    string                  `json:"paletteId"`
		PaletteName  string                  `json:"paletteName"`
		ClusterCount int                     `json:"clusterCount"`
		Images       []app.ExtractImageInput `json:"images"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.ExtractPalette(ctx, a.Workspace, app.ExtractPaletteInput{
		PaletteID: a.PaletteID, PaletteName: a.PaletteName, ClusterCount: a.ClusterCount, Images: a.Images,
	}))
}

func (s *Server) toolSavePalette(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string                 `json:"workspace"`
		ID        string                 `json:"id"`
		Spec      palette.BiomeThemeSpec `json:"spec"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.SavePalette(ctx, a.Workspace, a.ID, a.Spec))
}

func (s *Server) toolAuditPalette(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
		ID        string `json:"id"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.AuditPalette(ctx, a.Workspace, a.ID))
}

func (s *Server) toolExportPalette(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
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
	return resultOrErr(s.app.ExportPalette(ctx, a.Workspace, a.ID, app.ExportPaletteInput{
		Targets: a.Targets, OutDir: a.OutDir, CreateDelivery: a.CreateDelivery,
	}))
}

func (s *Server) toolGetPaletteFeedback(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
		ID        string `json:"id"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.GetPaletteFeedback(ctx, a.Workspace, a.ID))
}

func (s *Server) toolSavePaletteFeedback(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace  string                 `json:"workspace"`
		ID         string                 `json:"id"`
		Status     string                 `json:"status"`
		Notes      string                 `json:"notes"`
		BiomeNotes []palette.FeedbackNote `json:"biomeNotes"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.SavePaletteFeedback(ctx, a.Workspace, a.ID, palette.Feedback{
		Status: a.Status, Notes: a.Notes, BiomeNotes: a.BiomeNotes,
	}))
}
