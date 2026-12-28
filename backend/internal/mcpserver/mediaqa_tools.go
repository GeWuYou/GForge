// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mcpserver

import (
	"context"
	"encoding/json"

	"github.com/GeWuYou/GForge/internal/app"
)

func mediaQATools(ro, rw *toolAnnotations) []toolDefinition {
	return []toolDefinition{
		{
			Name:        "gf_mediaqa_list",
			Description: "List VFX craft preview manifests and trailer deliverable manifests inside a workspace.",
			InputSchema: objSchema(map[string]any{"workspace": strProp("Workspace slug or path")}, []string{"workspace"}),
			Annotations: ro,
		},
		{
			Name:        "gf_mediaqa_vfx_get",
			Description: "Load a VFX craft preview manifest with specimen PNG data URLs, live VFX001-VFX005 audit, and feedback.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace slug or path"),
				"id":        strProp("VFX preview manifest ID"),
			}, []string{"workspace", "id"}),
			Annotations: ro,
		},
		{
			Name:        "gf_mediaqa_vfx_audit",
			Description: "Run VFX001-VFX005 silhouette/luminance craft gates and golden-frame SHA-256 verification.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace slug or path"),
				"id":        strProp("VFX preview manifest ID"),
			}, []string{"workspace", "id"}),
			Annotations: ro,
		},
		{
			Name:        "gf_mediaqa_vfx_sample",
			Description: "Generate and save a starter VFX craft preview manifest with procedural specimen PNGs.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace slug or path"),
				"id":        strProp("Optional VFX preview manifest ID"),
				"name":      strProp("Optional VFX preview manifest display name"),
			}, []string{"workspace"}),
			Annotations: rw,
		},
		{
			Name:        "gf_mediaqa_trailer_get",
			Description: "Load a trailer deliverable manifest with its latest recorded TRL001-TRL005 audit and feedback.",
			InputSchema: objSchema(map[string]any{
				"workspace": strProp("Workspace slug or path"),
				"id":        strProp("Trailer manifest ID"),
			}, []string{"workspace", "id"}),
			Annotations: ro,
		},
		{
			Name:        "gf_mediaqa_trailer_audit",
			Description: "Probe trailer deliverables via ffprobe/ffmpeg and evaluate TRL001-TRL005 quantitative QA gates.",
			InputSchema: objSchema(map[string]any{
				"workspace":   strProp("Workspace slug or path"),
				"id":          strProp("Trailer manifest ID"),
				"checkVolume": boolProp("Run ffmpeg volumedetect loudness checks (default true)"),
				"rawDir":      strProp("Optional raw capture directory containing shot_meta.json"),
			}, []string{"workspace", "id"}),
			Annotations: ro,
		},
	}
}

func (s *Server) dispatchMediaQATool(ctx context.Context, name string, rawArgs json.RawMessage) (toolCallResult, bool) {
	handlers := map[string]func(context.Context, json.RawMessage) toolCallResult{
		"gf_mediaqa_list":          s.toolMediaQAList,
		"gf_mediaqa_vfx_get":       s.toolMediaQAVfxGet,
		"gf_mediaqa_vfx_audit":     s.toolMediaQAVfxAudit,
		"gf_mediaqa_vfx_sample":    s.toolMediaQAVfxSample,
		"gf_mediaqa_trailer_get":   s.toolMediaQATrailerGet,
		"gf_mediaqa_trailer_audit": s.toolMediaQATrailerAudit,
	}
	fn, ok := handlers[name]
	if !ok {
		return toolCallResult{}, false
	}
	return fn(ctx, rawArgs), true
}

func (s *Server) toolMediaQAList(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.ListMediaQA(ctx, a.Workspace))
}

func (s *Server) toolMediaQAVfxGet(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
		ID        string `json:"id"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.GetVfxManifest(ctx, a.Workspace, a.ID))
}

func (s *Server) toolMediaQAVfxAudit(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
		ID        string `json:"id"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.AuditVfxManifest(ctx, a.Workspace, a.ID))
}

func (s *Server) toolMediaQAVfxSample(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
		ID        string `json:"id"`
		Name      string `json:"name"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.CreateSampleVfxManifest(ctx, a.Workspace, a.ID, a.Name))
}

func (s *Server) toolMediaQATrailerGet(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace string `json:"workspace"`
		ID        string `json:"id"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.GetTrailerManifest(ctx, a.Workspace, a.ID))
}

func (s *Server) toolMediaQATrailerAudit(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Workspace   string   `json:"workspace"`
		ID          string   `json:"id"`
		CheckVolume *bool    `json:"checkVolume"`
		DurationTol *float64 `json:"durationTol"`
		MinMeanDB   *float64 `json:"minMeanDb"`
		MaxMeanDB   *float64 `json:"maxMeanDb"`
		MaxPeakDB   *float64 `json:"maxPeakDb"`
		MinWavPeak  *float64 `json:"minWavPeak"`
		RawDir      string   `json:"rawDir"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.AuditTrailerManifest(ctx, a.Workspace, a.ID, app.AuditTrailerInput{
		CheckVolume: a.CheckVolume,
		DurationTol: a.DurationTol,
		MinMeanDB:   a.MinMeanDB,
		MaxMeanDB:   a.MaxMeanDB,
		MaxPeakDB:   a.MaxPeakDB,
		MinWavPeak:  a.MinWavPeak,
		RawDir:      a.RawDir,
	}))
}
