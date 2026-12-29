// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/jobs"
)

func (rt *Runtime) runJob(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("job requires a subcommand: list|get|run|cancel|watch")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list":
		return rt.runJobList(ctx, rest)
	case "get":
		return rt.runJobGet(ctx, rest)
	case "run":
		return rt.runJobSubmit(ctx, rest)
	case "cancel":
		return rt.runJobCancel(ctx, rest)
	case "watch":
		return rt.runJobWatch(ctx, rest)
	default:
		return fmt.Errorf("unknown job subcommand %q (expected: list|get|run|cancel|watch)", sub)
	}
}

func (rt *Runtime) runJobList(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("job list", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "optional workspace slug filter")
	statusFlag := fs.String("status", "", "optional status filter: queued|running|succeeded|failed|cancelled")
	limitFlag := fs.Int("limit", 50, "maximum jobs to return")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}

	var items []jobs.Job
	var err error
	if rt.Remote != nil {
		items, err = rt.fetchRemoteJobs(ctx, *wsFlag, *statusFlag, *limitFlag)
	} else {
		items, err = rt.App.ListJobs(ctx, *wsFlag, *statusFlag, *limitFlag)
	}
	if err != nil {
		return err
	}

	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"jobs": items})
	}
	for _, j := range items {
		_, _ = fmt.Fprintf(rt.Stdout, "  %-36s %-16s %-10s %3d%%  %s\n",
			j.ID, j.Kind, j.Status, j.ProgressPct, j.Message)
	}
	return nil
}

func (rt *Runtime) fetchRemoteJobs(ctx context.Context, ws, status string, limit int) ([]jobs.Job, error) {
	q := url.Values{}
	if ws != "" {
		q.Set("workspace", ws)
	}
	if status != "" {
		q.Set("status", status)
	}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	ep := "/api/v1/jobs"
	if enc := q.Encode(); enc != "" {
		ep += "?" + enc
	}
	var resp struct {
		Jobs []jobs.Job `json:"jobs"`
	}
	if err := rt.Remote.DecodeJSON(ctx, http.MethodGet, ep, nil, &resp); err != nil {
		return nil, err
	}
	return resp.Jobs, nil
}

func (rt *Runtime) runJobGet(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("job get", rt.JSONOut)
	pos, err := requirePositionals(fs, args, 1, "job get requires <id>")
	if err != nil {
		return err
	}
	job, err := rt.fetchJob(ctx, pos[0])
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, job)
	}
	rt.printJobSummary(job)
	return nil
}

func (rt *Runtime) runJobSubmit(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("job run", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	kindFlag := fs.String("kind", "", "job kind: audio_render|ui_bake|trailer_probe|trailer_contact_sheet|plugin_exec|aseprite_export|resvg_rasterize|godot_headless|blender_render")
	targetFlag := fs.String("target", "", "optional target asset or plugin ID")
	timeoutFlag := fs.Int("timeout", 0, "optional job timeout in seconds")
	paramsFlag := fs.String("params", "", "optional JSON object of job parameters")
	waitFlag := fs.Bool("wait", false, "wait until the job reaches a terminal state (always enabled locally without --server)")
	pos, err := splitFlagsAndPositionals(fs, args)
	if err != nil {
		return err
	}
	waitExplicit := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "wait" {
			waitExplicit = true
		}
	})
	kind := strings.TrimSpace(*kindFlag)
	if kind == "" && len(pos) > 0 {
		kind = strings.TrimSpace(pos[0])
	}
	if kind == "" {
		return errors.New("job run requires --kind <audio_render|ui_bake|trailer_probe|trailer_contact_sheet|plugin_exec|aseprite_export|resvg_rasterize|godot_headless|blender_render>")
	}
	if rt.Remote == nil && waitExplicit && !*waitFlag {
		return errors.New("local 'gforge job run' without --server cannot detach with --wait=false; pass --server <url> to submit to a running daemon or omit --wait=false")
	}
	shouldWait := *waitFlag || rt.Remote == nil

	var params map[string]any
	if strings.TrimSpace(*paramsFlag) != "" {
		if err := json.Unmarshal([]byte(*paramsFlag), &params); err != nil {
			return fmt.Errorf("parse --params JSON: %w", err)
		}
	}
	targetWS := defaultWorkspaceArg(*wsFlag)
	req := jobs.SubmitRequest{
		Kind:       kind,
		TargetID:   strings.TrimSpace(*targetFlag),
		TimeoutSec: *timeoutFlag,
		Params:     params,
	}

	var job jobs.Job
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/jobs", url.PathEscape(targetWS))
		if err := rt.Remote.DecodeJSON(ctx, http.MethodPost, ep, req, &job); err != nil {
			return err
		}
	} else {
		job, err = rt.App.SubmitJob(ctx, targetWS, req)
		if err != nil {
			return err
		}
	}
	if shouldWait {
		job, err = rt.waitForJob(ctx, job.ID, 150*time.Millisecond, false)
		if err != nil {
			return err
		}
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, job)
	}
	rt.printJobSummary(job)
	return nil
}

func (rt *Runtime) runJobCancel(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("job cancel", rt.JSONOut)
	pos, err := requirePositionals(fs, args, 1, "job cancel requires <id>")
	if err != nil {
		return err
	}
	var job jobs.Job
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/jobs/%s", url.PathEscape(pos[0]))
		if err := rt.Remote.DecodeJSON(ctx, http.MethodDelete, ep, nil, &job); err != nil {
			return err
		}
	} else {
		job, err = rt.App.CancelJob(ctx, pos[0])
		if err != nil {
			return err
		}
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, job)
	}
	rt.printJobSummary(job)
	return nil
}

func (rt *Runtime) runJobWatch(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("job watch", rt.JSONOut)
	pollMs := fs.Int("poll-ms", 150, "polling fallback interval in milliseconds")
	pos, err := requirePositionals(fs, args, 1, "job watch requires <id>")
	if err != nil {
		return err
	}
	interval := time.Duration(max(25, *pollMs)) * time.Millisecond
	job, err := rt.waitForJob(ctx, pos[0], interval, !*jsonFlag)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, job)
	}
	rt.printJobSummary(job)
	return nil
}

func (rt *Runtime) fetchJob(ctx context.Context, id string) (jobs.Job, error) {
	if rt.Remote != nil {
		var job jobs.Job
		ep := fmt.Sprintf("/api/v1/jobs/%s", url.PathEscape(id))
		if err := rt.Remote.DecodeJSON(ctx, http.MethodGet, ep, nil, &job); err != nil {
			return jobs.Job{}, err
		}
		return job, nil
	}
	return rt.App.GetJob(ctx, id)
}

func (rt *Runtime) waitForJob(ctx context.Context, id string, pollInterval time.Duration, streamText bool) (jobs.Job, error) {
	lastLogs := 0
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		job, err := rt.fetchJob(ctx, id)
		if err != nil {
			return jobs.Job{}, err
		}
		if streamText && len(job.Logs) > lastLogs {
			for _, line := range job.Logs[lastLogs:] {
				_, _ = fmt.Fprintln(rt.Stdout, line)
			}
			lastLogs = len(job.Logs)
		}
		if jobs.IsTerminalStatus(job.Status) {
			return job, nil
		}
		select {
		case <-ctx.Done():
			return job, ctx.Err()
		case <-ticker.C:
		}
	}
}

func (rt *Runtime) printJobSummary(j jobs.Job) {
	_, _ = fmt.Fprintf(rt.Stdout, "Job %s (%s) status=%s progress=%d%% %s\n",
		j.ID, j.Kind, j.Status, j.ProgressPct, j.Message)
	if j.Error != "" {
		_, _ = fmt.Fprintf(rt.Stdout, "Error: %s\n", j.Error)
	}
}
