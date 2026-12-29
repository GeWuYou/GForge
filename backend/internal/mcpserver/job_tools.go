// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mcpserver

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/GeWuYou/GForge/internal/jobs"
)

func jobTools(ro, rwNonIdem, del *toolAnnotations) []toolDefinition {
	return []toolDefinition{
		{
			Name:        "gf_jobs",
			Description: "List async jobs or submit a new async job (audio_render|ui_bake|trailer_probe|trailer_contact_sheet|plugin_exec).",
			InputSchema: objSchema(map[string]any{
				"action":     strProp("list (default) or run"),
				"workspace":  strProp("Workspace slug or path"),
				"status":     strProp("Optional status filter for list"),
				"limit":      intProp("Maximum jobs to return"),
				"kind":       strProp("Job kind when action=run"),
				"targetId":   strProp("Target asset or plugin ID when action=run"),
				"timeoutSec": intProp("Optional per-job timeout in seconds"),
				"params":     map[string]any{"type": "object", "description": "Optional job parameters"},
			}, nil),
			Annotations: rwNonIdem,
		},
		{
			Name:        "gf_job_status",
			Description: "Fetch live status, progress percentage, logs, and result of an async job by ID.",
			InputSchema: objSchema(map[string]any{
				"id": strProp("Async job ID"),
			}, []string{"id"}),
			Annotations: ro,
		},
		{
			Name:        "gf_job_cancel",
			Description: "Cancel a queued or running async job by ID.",
			InputSchema: objSchema(map[string]any{
				"id": strProp("Async job ID"),
			}, []string{"id"}),
			Annotations: del,
		},
	}
}

func (s *Server) dispatchJobTool(ctx context.Context, name string, rawArgs json.RawMessage) (toolCallResult, bool) {
	switch name {
	case "gf_jobs":
		return s.toolJobs(ctx, rawArgs), true
	case "gf_job_status":
		return s.toolJobStatus(ctx, rawArgs), true
	case "gf_job_cancel":
		return s.toolJobCancel(ctx, rawArgs), true
	default:
		return toolCallResult{}, false
	}
}

func (s *Server) toolJobs(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		Action     string         `json:"action"`
		Workspace  string         `json:"workspace"`
		Status     string         `json:"status"`
		Limit      int            `json:"limit"`
		Kind       string         `json:"kind"`
		TargetID   string         `json:"targetId"`
		TimeoutSec int            `json:"timeoutSec"`
		Params     map[string]any `json:"params"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	action := strings.ToLower(strings.TrimSpace(a.Action))
	if action == "run" || action == "submit" || (action == "" && strings.TrimSpace(a.Kind) != "") {
		return resultOrErr(s.app.SubmitJob(ctx, a.Workspace, jobs.SubmitRequest{
			Kind:       a.Kind,
			TargetID:   a.TargetID,
			TimeoutSec: a.TimeoutSec,
			Params:     a.Params,
		}))
	}
	res, err := s.app.ListJobs(ctx, a.Workspace, a.Status, a.Limit)
	return wrapKeyOrErr("jobs", res, err)
}

func (s *Server) toolJobStatus(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		ID string `json:"id"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.GetJob(ctx, a.ID))
}

func (s *Server) toolJobCancel(ctx context.Context, rawArgs json.RawMessage) toolCallResult {
	var a struct {
		ID string `json:"id"`
	}
	if err := unmarshalOptional(rawArgs, &a); err != nil {
		return errResult(err)
	}
	return resultOrErr(s.app.CancelJob(ctx, a.ID))
}
