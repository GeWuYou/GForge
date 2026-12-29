// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package jobs implements a persistent, bounded async worker pool backed by SQLite
// with live SSE progress/log streaming, per-job timeouts, and cancellation.
package jobs

import (
	"context"
	"time"
)

// Job lifecycle status values.
const (
	StatusQueued    = "queued"
	StatusRunning   = "running"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
)

// Supported async job kinds.
const (
	KindAudioRender         = "audio_render"
	KindUIBake              = "ui_bake"
	KindTrailerProbe        = "trailer_probe"
	KindTrailerContactSheet = "trailer_contact_sheet"
	KindPluginExec          = "plugin_exec"
	KindAsepriteExport      = "aseprite_export"
	KindResvgRasterize      = "resvg_rasterize"
	KindGodotHeadless       = "godot_headless"
	KindBlenderRender       = "blender_render"
)

// IsValidKind reports whether kind is a supported async job kind.
func IsValidKind(kind string) bool {
	switch kind {
	case KindAudioRender, KindUIBake, KindTrailerProbe, KindTrailerContactSheet, KindPluginExec,
		KindAsepriteExport, KindResvgRasterize, KindGodotHeadless, KindBlenderRender:
		return true
	default:
		return false
	}
}

// IsTerminalStatus reports whether status is a completed job state.
func IsTerminalStatus(status string) bool {
	switch status {
	case StatusSucceeded, StatusFailed, StatusCancelled:
		return true
	default:
		return false
	}
}

// Job represents an observable persistent async job with progress, logs, and structured result.
type Job struct {
	ID            string         `json:"id"`
	WorkspaceSlug string         `json:"workspaceSlug"`
	Kind          string         `json:"kind"`
	TargetID      string         `json:"targetId,omitempty"`
	Params        map[string]any `json:"params,omitempty"`
	Status        string         `json:"status"`
	ProgressPct   int            `json:"progressPct"`
	Message       string         `json:"message,omitempty"`
	Result        any            `json:"result,omitempty"`
	Error         string         `json:"error,omitempty"`
	Logs          []string       `json:"logs"`
	CreatedAt     time.Time      `json:"createdAt"`
	StartedAt     *time.Time     `json:"startedAt,omitempty"`
	FinishedAt    *time.Time     `json:"finishedAt,omitempty"`
}

// SubmitRequest describes a new async job to enqueue for a workspace.
type SubmitRequest struct {
	WorkspaceSlug string         `json:"workspaceSlug"`
	Kind          string         `json:"kind"`
	TargetID      string         `json:"targetId,omitempty"`
	TimeoutSec    int            `json:"timeoutSec,omitempty"`
	Params        map[string]any `json:"params,omitempty"`
	StrictOrigin  bool           `json:"-"`
}

// Executor runs one job kind inside a worker goroutine using ctx for timeout/cancellation.
type Executor func(ctx context.Context, req SubmitRequest, handle *Handle) (any, error)

// Handle lets a running job report incremental progress percentages and log lines.
type Handle struct {
	runner *Runner
	jobID  string
}

// ReportProgress updates the job's progress percentage (clamped 0..100) and status message.
func (h *Handle) ReportProgress(pct int, msg string) {
	if h == nil || h.runner == nil {
		return
	}
	h.runner.updateProgress(h.jobID, pct, msg)
}

// Log appends a timestamped log line to the job record and publishes an SSE job event.
func (h *Handle) Log(line string) {
	if h == nil || h.runner == nil {
		return
	}
	h.runner.appendLog(h.jobID, line)
}
