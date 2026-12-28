// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mcpserver

import (
	"context"
	"encoding/json"

	"github.com/GeWuYou/GForge/internal/app"
)

func spriteTools(ro, rw *toolAnnotations) []toolDefinition {
	return []toolDefinition{
		{
			Name:        "gf_sprite_list",
			Description: "List sprite sheets and standalone sprite PNGs inside a workspace.",
			InputSchema: objSchema(map[string]any{"workspace": strProp("Workspace slug or path")}, []string{"workspace"}),
			Annotations: ro,
		},
		{
			Name:        "gf_sprite_import",
			Description: "Import, generate sample, chroma-key, slice, or double-background-matte a sprite into a workspace.",
			InputSchema: objSchema(map[string]any{
				"workspace":      strProp("Workspace slug or path"),
				"id":             strProp("Target sprite ID"),
				"mode":           strProp("Import mode: sample, raw, sprite, spritesheet, or double_bg_matte"),
				"path":           strProp("Workspace-relative or local input image path"),
				"dataBase64":     strProp("Optional base64 PNG/JPEG image payload"),
				"blackPath":      strProp("Black-background image path (double_bg_matte)"),
				"blackBase64":    strProp("Black-background base64 payload (double_bg_matte)"),
				"whitePath":      strProp("White-background image path (double_bg_matte)"),
				"whiteBase64":    strProp("White-background base64 payload (double_bg_matte)"),
				"cols":           intProp("Grid columns"),
				"rows":           intProp("Grid rows"),
				"targetHeight":   intProp("Target sprite/standing height in pixels"),
				"pad":            intProp("Padding in pixels"),
				"anchorMode":     strProp("Anchor mode: foot or center"),
				"keyColor":       strProp("Chroma key color: green, magenta, or none"),
				"bleedPx":        intProp("Alpha bleed iterations (default 2)"),
				"createDelivery": boolProp("Create a clickable Studio delivery link"),
			}, []string{"workspace"}),
			Annotations: rw,
		},
		{
			Name:        "gf_sprite_get",
			Description: "Load a sprite sheet PNG data URL, SheetMeta, S1-S5 layer audit, walk-gait audit, and review feedback.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace slug or path"),
				"id":        strProp("Sprite ID"),
			}, []string{"workspace", "id"}),
			Annotations: ro,
		},
		{
			Name:        "gf_sprite_adjust",
			Description: "Nudge individual sprite frames by [dx, dy], remove excluded frames, re-bleed alpha, and save.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace slug or path"),
				"id":        strProp("Sprite ID"),
				"offsets":   map[string]any{"type": "object", "description": `Map of "row:col" -> [dx, dy]`},
				"excluded":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				"bleedPx":   intProp("Alpha bleed iterations (default 2)"),
			}, []string{"workspace", "id"}),
			Annotations: rw,
		},
		{
			Name:        "gf_sprite_mirror_row",
			Description: "Mirror a sprite-sheet row horizontally or vertically around its anchor and save.",
			InputSchema: objSchema(map[string]any{
				"workspace":  strProp("Workspace slug or path"),
				"id":         strProp("Sprite ID"),
				"sourceRow":  intProp("Source row index (0-based)"),
				"targetRow":  intProp("Optional target row index (appends if omitted)"),
				"targetName": strProp("Optional animation name for mirrored row"),
				"flipMode":   strProp("Flip mode: horizontal or vertical"),
				"bleedPx":    intProp("Alpha bleed iterations (default 2)"),
			}, []string{"workspace", "id", "sourceRow"}),
			Annotations: rw,
		},
		{
			Name:        "gf_sprite_audit",
			Description: "Run S1-S5 RGBA layer integrity and optional bipedal walk-gait audits on a workspace sprite.",
			InputSchema: objSchema(map[string]any{
				"workspace":     strProp("Workspace slug or path"),
				"id":            strProp("Sprite ID"),
				"checkDarkHalo": boolProp("Fail on S5 dark transparent halo pixels"),
				"includeWalk":   boolProp("Run walk-gait check when a walk row exists (default true)"),
				"walkRow":       intProp("Optional walk row index override"),
			}, []string{"workspace", "id"}),
			Annotations: ro,
		},
	}
}

func (s *Server) dispatchSpriteTool(ctx context.Context, name string, rawArgs json.RawMessage) (toolCallResult, bool) {
	handlers := map[string]func(context.Context, json.RawMessage) toolCallResult{
		"gf_sprite_list":       s.toolSpriteList,
		"gf_sprite_import":     s.toolSpriteImport,
		"gf_sprite_get":        s.toolSpriteGet,
		"gf_sprite_adjust":     s.toolSpriteAdjust,
		"gf_sprite_mirror_row": s.toolSpriteMirrorRow,
		"gf_sprite_audit":      s.toolSpriteAudit,
	}
	fn, ok := handlers[name]
	if !ok {
		return toolCallResult{}, false
	}
	return fn(ctx, rawArgs), true
}

func (s *Server) toolSpriteList(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	res, err := s.app.ListSprites(ctx, a.Workspace)
	return wrapKeyOrErr("sprites", res, err)
}

func (s *Server) toolSpriteImport(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace      string  `json:"workspace"`
		ID             string  `json:"id"`
		Mode           string  `json:"mode"`
		Path           string  `json:"path"`
		DataBase64     string  `json:"dataBase64"`
		BlackPath      string  `json:"blackPath"`
		BlackBase64    string  `json:"blackBase64"`
		WhitePath      string  `json:"whitePath"`
		WhiteBase64    string  `json:"whiteBase64"`
		Cols           int     `json:"cols"`
		Rows           int     `json:"rows"`
		TargetHeight   int     `json:"targetHeight"`
		Pad            int     `json:"pad"`
		AnchorMode     string  `json:"anchorMode"`
		KeyColor       string  `json:"keyColor"`
		KeyLow         float64 `json:"keyLow"`
		KeyHigh        float64 `json:"keyHigh"`
		BleedPx        *int    `json:"bleedPx"`
		Tolerance      float64 `json:"tolerance"`
		EdgeContrast   float64 `json:"edgeContrast"`
		ErodePasses    int     `json:"erodePasses"`
		CropTight      bool    `json:"cropTight"`
		CreateDelivery bool    `json:"createDelivery"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.ImportSprite(ctx, a.Workspace, app.ImportSpriteInput{
		ID: a.ID, Mode: a.Mode, Path: a.Path, DataBase64: a.DataBase64,
		BlackPath: a.BlackPath, BlackBase64: a.BlackBase64, WhitePath: a.WhitePath, WhiteBase64: a.WhiteBase64,
		Cols: a.Cols, Rows: a.Rows, TargetHeight: a.TargetHeight, Pad: a.Pad,
		AnchorMode: a.AnchorMode, KeyColor: a.KeyColor, KeyLow: a.KeyLow, KeyHigh: a.KeyHigh,
		BleedPx: a.BleedPx, Tolerance: a.Tolerance, EdgeContrast: a.EdgeContrast,
		ErodePasses: a.ErodePasses, CropTight: a.CropTight, CreateDelivery: a.CreateDelivery,
	}))
}

func (s *Server) toolSpriteGet(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
		ID        string `json:"id"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.GetSprite(ctx, a.Workspace, a.ID))
}

func (s *Server) toolSpriteAdjust(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string            `json:"workspace"`
		ID        string            `json:"id"`
		Offsets   map[string][2]int `json:"offsets"`
		Excluded  []string          `json:"excluded"`
		BleedPx   *int              `json:"bleedPx"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.AdjustSprite(ctx, a.Workspace, a.ID, app.AdjustSpriteInput{
		Offsets: a.Offsets, Excluded: a.Excluded, BleedPx: a.BleedPx,
	}))
}

func (s *Server) toolSpriteMirrorRow(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace  string `json:"workspace"`
		ID         string `json:"id"`
		SourceRow  int    `json:"sourceRow"`
		TargetRow  *int   `json:"targetRow"`
		TargetName string `json:"targetName"`
		FlipMode   string `json:"flipMode"`
		BleedPx    *int   `json:"bleedPx"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.MirrorSpriteRow(ctx, a.Workspace, a.ID, app.MirrorSpriteRowInput{
		SourceRow: a.SourceRow, TargetRow: a.TargetRow, TargetName: a.TargetName, FlipMode: a.FlipMode, BleedPx: a.BleedPx,
	}))
}

func (s *Server) toolSpriteAudit(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace     string `json:"workspace"`
		ID            string `json:"id"`
		CheckDarkHalo bool   `json:"checkDarkHalo"`
		IncludeWalk   *bool  `json:"includeWalk"`
		WalkRow       *int   `json:"walkRow"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.AuditSprite(ctx, a.Workspace, a.ID, app.AuditSpriteInput{
		CheckDarkHalo: a.CheckDarkHalo, IncludeWalk: a.IncludeWalk, WalkRow: a.WalkRow,
	}))
}
