// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mcpserver

import (
	"context"
	"encoding/json"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain/audio"
)

func audioTools(ro, rw *toolAnnotations) []toolDefinition {
	return []toolDefinition{
		{
			Name:        "gf_audio_list",
			Description: "List procedural and sample audio recipe packs inside a workspace.",
			InputSchema: objSchema(map[string]any{"workspace": strProp("Workspace slug or path")}, []string{"workspace"}),
			Annotations: ro,
		},
		{
			Name:        "gf_audio_get",
			Description: "Load an audio recipe pack with synthesized WAV previews, 64-bin waveforms, acoustic QA audit, and feedback.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace slug or path"),
				"id":        strProp("Audio pack ID"),
			}, []string{"workspace", "id"}),
			Annotations: ro,
		},
		{
			Name:        "gf_audio_save",
			Description: "Validate and atomically write an audio recipe pack JSON to disk and refresh Studio over SSE.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace slug or path"),
				"id":        strProp("Audio pack ID"),
				"spec":      map[string]any{"type": "object", "description": "AudioRecipePack v1 payload"},
			}, []string{"workspace", "id", "spec"}),
			Annotations: rw,
		},
		{
			Name:        "gf_audio_audit",
			Description: "Render and evaluate acoustic QA gates (DC offset, peak ceiling, RMS band, click edges, loop seam, beat alignment).",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace slug or path"),
				"id":        strProp("Audio pack ID"),
				"vfxBeats":  map[string]any{"type": "object", "description": "Optional map of cueId -> expected peak ms"},
			}, []string{"workspace", "id"}),
			Annotations: ro,
		},
		{
			Name:        "gf_audio_export",
			Description: "Deterministically render WAV variants, write audio_manifest.json, update SOURCE.md provenance, and optionally create a Studio delivery.",
			InputSchema: objSchema(map[string]any{
				"workspace":      strProp("Workspace slug or path"),
				"id":             strProp("Audio pack ID"),
				"outDir":         strProp("Optional relative export directory"),
				"sourcesDir":     strProp("Optional sample sources directory"),
				"createDelivery": boolProp("Create a clickable Studio delivery link after export"),
			}, []string{"workspace", "id"}),
			Annotations: rw,
		},
	}
}

func (s *Server) dispatchAudioTool(ctx context.Context, name string, rawArgs json.RawMessage) (toolCallResult, bool) {
	handlers := map[string]func(context.Context, json.RawMessage) toolCallResult{
		"gf_audio_list":   s.toolAudioList,
		"gf_audio_get":    s.toolAudioGet,
		"gf_audio_save":   s.toolAudioSave,
		"gf_audio_audit":  s.toolAudioAudit,
		"gf_audio_export": s.toolAudioExport,
	}
	fn, ok := handlers[name]
	if !ok {
		return toolCallResult{}, false
	}
	return fn(ctx, rawArgs), true
}

func (s *Server) toolAudioList(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	res, err := s.app.ListAudioPacks(ctx, a.Workspace)
	return wrapKeyOrErr("audioPacks", res, err)
}

func (s *Server) toolAudioGet(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
		ID        string `json:"id"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.GetAudioPack(ctx, a.Workspace, a.ID))
}

func (s *Server) toolAudioSave(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string                `json:"workspace"`
		ID        string                `json:"id"`
		Spec      audio.AudioRecipePack `json:"spec"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.SaveAudioPack(ctx, a.Workspace, a.ID, a.Spec))
}

func (s *Server) toolAudioAudit(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string             `json:"workspace"`
		ID        string             `json:"id"`
		VfxBeats  map[string]float64 `json:"vfxBeats"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.AuditAudioPack(ctx, a.Workspace, a.ID, a.VfxBeats))
}

func (s *Server) toolAudioExport(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace      string `json:"workspace"`
		ID             string `json:"id"`
		OutDir         string `json:"outDir"`
		SourcesDir     string `json:"sourcesDir"`
		CreateDelivery bool   `json:"createDelivery"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.ExportAudioPack(ctx, a.Workspace, a.ID, app.ExportAudioPackInput{
		OutDir: a.OutDir, SourcesDir: a.SourcesDir, CreateDelivery: a.CreateDelivery,
	}))
}
