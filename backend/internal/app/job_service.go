// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/GeWuYou/GForge/internal/adapters"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/audio"
	"github.com/GeWuYou/GForge/internal/domain/uichrome"
	"github.com/GeWuYou/GForge/internal/jobs"
	"github.com/GeWuYou/GForge/internal/plugin"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/workspace"
)

func (a *App) initJobRunner() {
	runner := jobs.NewRunner(a.store, a.broker, jobs.Options{
		WithStrictContext: WithStrictSlugLookup,
	})
	runner.Register(jobs.KindAudioRender, a.execAudioRenderJob)
	runner.Register(jobs.KindUIBake, a.execUIBakeJob)
	runner.Register(jobs.KindTrailerProbe, a.execTrailerProbeJob)
	runner.Register(jobs.KindTrailerContactSheet, a.execTrailerContactSheetJob)
	runner.Register(jobs.KindPluginExec, a.execPluginJob)
	a.registerToolAdapterJobs(runner)
	a.jobRunner = runner
}

// ListJobs returns recent async jobs optionally filtered by workspace slug and status.
func (a *App) ListJobs(ctx context.Context, workspaceSlug, status string, limit int) ([]jobs.Job, error) {
	if a.jobRunner == nil {
		return []jobs.Job{}, nil
	}
	return a.jobRunner.List(ctx, workspaceSlug, status, limit)
}

// GetJob retrieves one persistent async job by ID.
func (a *App) GetJob(ctx context.Context, id string) (jobs.Job, error) {
	if a.jobRunner == nil {
		return jobs.Job{}, domain.InvalidInputError("job runner is not initialized", nil)
	}
	return a.jobRunner.Get(ctx, id)
}

// SubmitJob validates the workspace and enqueues an async background job.
func (a *App) SubmitJob(ctx context.Context, slugOrPath string, req jobs.SubmitRequest) (jobs.Job, error) {
	if a.jobRunner == nil {
		return jobs.Job{}, domain.InvalidInputError("job runner is not initialized", nil)
	}
	ws, err := a.ResolveWorkspace(ctx, slugOrPath)
	if err != nil {
		return jobs.Job{}, err
	}
	req.WorkspaceSlug = ws.Slug
	if IsStrictSlugLookup(ctx) {
		req.StrictOrigin = true
	}
	return a.jobRunner.Submit(ctx, req)
}

// CancelJob cancels a queued or running async job.
func (a *App) CancelJob(ctx context.Context, id string) (jobs.Job, error) {
	if a.jobRunner == nil {
		return jobs.Job{}, domain.InvalidInputError("job runner is not initialized", nil)
	}
	return a.jobRunner.Cancel(ctx, id)
}

func (a *App) execAudioRenderJob(ctx context.Context, req jobs.SubmitRequest, h *jobs.Handle) (any, error) {
	packID := firstNonEmpty(req.TargetID, paramString(req.Params, "packId"), paramString(req.Params, "id"))
	if packID == "" {
		return nil, domain.InvalidInputError("audio_render job requires targetId or params.packId", nil)
	}
	ws, err := a.ResolveWorkspace(ctx, req.WorkspaceSlug)
	if err != nil {
		return nil, err
	}
	h.Log("loading audio pack " + packID)
	h.ReportProgress(10, "loading audio pack")
	spec, _, err := workspace.LoadAudioPack(ws.Path, packID)
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	h.ReportProgress(35, fmt.Sprintf("rendering %d audio cue(s)", len(spec.Cues)))
	outDir := paramString(req.Params, "outDir")
	sourcesDir := paramString(req.Params, "sourcesDir")
	if sourcesDir != "" {
		safeSrc, pErr := workspace.ResolveSafePath(ws.Path, sourcesDir)
		if pErr != nil {
			return nil, pErr
		}
		sourcesDir = safeSrc
	}
	if outDir != "" {
		if _, pErr := workspace.ResolveSafePath(ws.Path, outDir); pErr != nil {
			return nil, pErr
		}
	}
	if outDir != "" || paramBool(req.Params, "export") {
		res, expErr := a.ExportAudioPack(ctx, ws.Slug, packID, ExportAudioPackInput{
			OutDir:         outDir,
			SourcesDir:     sourcesDir,
			CreateDelivery: paramBool(req.Params, "createDelivery"),
		})
		if expErr != nil {
			return nil, expErr
		}
		h.Log(fmt.Sprintf("exported %d audio artifact(s) to %s", len(res.Artifacts), res.OutDir))
		h.ReportProgress(95, "completed export")
		return res, nil
	}

	loader := a.workspaceAudioLoader(ctx, ws.Path)
	if sourcesDir != "" {
		loader = NewSampleLoaderWithFFmpegFallback(ctx, sourcesDir)
	}
	variants, manifest, err := audio.RenderPack(spec, loader)
	if err != nil {
		return nil, err
	}
	for i, v := range variants {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		_, _ = a.PutWorkspaceBlob(ctx, ws.Slug, ws.Path, v.WAVBytes, v.Filename, "audio/wav")
		pct := 40 + ((i + 1) * 50 / max(1, len(variants)))
		h.ReportProgress(pct, fmt.Sprintf("rendered %s", v.Filename))
	}
	report := audio.AuditRenderedPack(spec, variants, nil)
	a.recordAudioAudit(ctx, ws.Slug, report)
	a.PublishTopics(ctx, realtime.TopicAudio)
	h.Log(fmt.Sprintf("rendered %d variant(s), audit passed=%v", len(variants), report.Passed))
	return map[string]any{
		"packId":       packID,
		"variantCount": len(variants),
		"manifest":     manifest,
		"audit":        report,
	}, nil
}

func (a *App) execUIBakeJob(ctx context.Context, req jobs.SubmitRequest, h *jobs.Handle) (any, error) {
	chromeID := firstNonEmpty(req.TargetID, paramString(req.Params, "chromeId"), paramString(req.Params, "id"))
	if chromeID == "" {
		return nil, domain.InvalidInputError("ui_bake job requires targetId or params.chromeId", nil)
	}
	ws, err := a.ResolveWorkspace(ctx, req.WorkspaceSlug)
	if err != nil {
		return nil, err
	}
	h.Log("loading ui chrome " + chromeID)
	h.ReportProgress(15, "loading ui chrome spec")
	spec, _, err := workspace.LoadUIChrome(ws.Path, chromeID)
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	ramp := resolveChromeRamp(ws.Path, spec)
	h.ReportProgress(35, fmt.Sprintf("baking %d plate(s) at 4x supersampling", len(spec.Plates)))
	baked, err := uichrome.BakeAllPlates(spec, ramp)
	if err != nil {
		return nil, err
	}
	previews := make([]BakedPlatePreview, 0, len(baked))
	for i, b := range baked {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		prevURL, meta := a.PutWorkspaceBlob(ctx, ws.Slug, ws.Path, b.PNGBytes, fmt.Sprintf("%s_%s.png", b.PlateID, b.State), "image/png")
		previews = append(previews, BakedPlatePreview{
			PlateID:    b.PlateID,
			State:      b.State,
			Width:      b.Width,
			Height:     b.Height,
			PreviewURL: prevURL,
			SHA256:     b.SHA256,
			ByteSize:   meta.ByteSize,
			MIMEType:   "image/png",
		})
		pct := 40 + ((i + 1) * 50 / max(1, len(baked)))
		h.ReportProgress(pct, fmt.Sprintf("baked %s/%s", b.PlateID, b.State))
	}
	audit := uichrome.AuditChromeSpec(spec, ramp)
	a.recordUIChromeAudit(ctx, ws.Slug, audit)
	a.PublishTopics(ctx, realtime.TopicUIChrome)
	h.Log(fmt.Sprintf("baked %d plate state(s), audit passed=%v", len(previews), audit.Passed))
	return map[string]any{
		"chromeId":    chromeID,
		"bakedPlates": previews,
		"audit":       audit,
	}, nil
}

func (a *App) execTrailerProbeJob(ctx context.Context, req jobs.SubmitRequest, h *jobs.Handle) (any, error) {
	trailerID := firstNonEmpty(req.TargetID, paramString(req.Params, "trailerId"), paramString(req.Params, "id"))
	if trailerID == "" {
		return nil, domain.InvalidInputError("trailer_probe job requires targetId or params.trailerId", nil)
	}
	h.Log("probing trailer manifest " + trailerID)
	h.ReportProgress(20, "probing trailer deliverables")
	in := AuditTrailerInput{
		RawDir: paramString(req.Params, "rawDir"),
	}
	if in.RawDir != "" {
		ws, wsErr := a.ResolveWorkspace(ctx, req.WorkspaceSlug)
		if wsErr != nil {
			return nil, wsErr
		}
		safeRaw, pErr := workspace.ResolveSafePath(ws.Path, in.RawDir)
		if pErr != nil {
			return nil, pErr
		}
		in.RawDir = safeRaw
	}
	if _, has := req.Params["checkVolume"]; has {
		v := paramBool(req.Params, "checkVolume")
		in.CheckVolume = &v
	}
	report, err := a.AuditTrailerManifest(ctx, req.WorkspaceSlug, trailerID, in)
	if err != nil {
		return nil, err
	}
	h.ReportProgress(95, fmt.Sprintf("probed %d deliverable(s)", report.DeliverablesChecked))
	h.Log(fmt.Sprintf("trailer probe complete: status=%s failures=%d", report.Status, report.FailureCount))
	return report, nil
}

func (a *App) execTrailerContactSheetJob(ctx context.Context, req jobs.SubmitRequest, h *jobs.Handle) (any, error) {
	videoPath := firstNonEmpty(paramString(req.Params, "videoPath"), req.TargetID)
	outPath := paramString(req.Params, "outPath")
	if videoPath == "" || outPath == "" {
		return nil, domain.InvalidInputError("trailer_contact_sheet job requires params.videoPath and params.outPath", nil)
	}
	ws, err := a.ResolveWorkspace(ctx, req.WorkspaceSlug)
	if err != nil {
		return nil, err
	}
	safeVideo, err := workspace.ResolveSafePath(ws.Path, videoPath)
	if err != nil {
		return nil, err
	}
	safeOut, err := workspace.ResolveSafePath(ws.Path, outPath)
	if err != nil {
		return nil, err
	}
	cols := paramInt(req.Params, "cols", 4)
	rows := paramInt(req.Params, "rows", 3)
	h.Log(fmt.Sprintf("generating %dx%d contact sheet for %s", cols, rows, videoPath))
	h.ReportProgress(25, "running ffmpeg contact sheet")
	if err := adapters.GenerateContactSheet(ctx, safeVideo, safeOut, cols, rows); err != nil {
		return nil, err
	}
	h.ReportProgress(95, "contact sheet generated")
	return map[string]any{
		"videoPath": videoPath,
		"outPath":   outPath,
		"cols":      cols,
		"rows":      rows,
	}, nil
}

func (a *App) execPluginJob(ctx context.Context, req jobs.SubmitRequest, h *jobs.Handle) (any, error) {
	pluginName := firstNonEmpty(paramString(req.Params, "plugin"), req.TargetID)
	if pluginName == "" {
		return nil, domain.InvalidInputError("plugin_exec job requires targetId or params.plugin", nil)
	}
	ws, err := a.ResolveWorkspace(ctx, req.WorkspaceSlug)
	if err != nil {
		return nil, err
	}
	plugins := a.ListPlugins(ctx, ws.Slug)
	var matched *plugin.Info
	for i := range plugins {
		if plugins[i].Name == pluginName {
			matched = &plugins[i]
			break
		}
	}
	if matched == nil {
		return nil, domain.NotFoundError("plugin not found: "+pluginName, nil)
	}
	if matched.Status == plugin.TrustStatusUntrusted {
		return nil, domain.InvalidInputError("plugin is untrusted: "+pluginName, nil)
	}
	args := paramStringSlice(req.Params, "args")
	var stdinBytes []byte
	if stdinVal, ok := req.Params["stdin"]; ok && stdinVal != nil {
		if s, isStr := stdinVal.(string); isStr {
			stdinBytes = []byte(s)
		} else if encoded, mErr := json.Marshal(stdinVal); mErr == nil {
			stdinBytes = encoded
		}
	}
	h.Log(fmt.Sprintf("executing plugin %s (%d args)", pluginName, len(args)))
	h.ReportProgress(25, "executing plugin "+pluginName)
	stdout, stderr, exitCode, err := plugin.Execute(ctx, *matched, args, ws.Path, stdinBytes)
	if stderr != "" {
		for _, line := range strings.Split(strings.TrimSpace(stderr), "\n") {
			h.Log("stderr: " + line)
		}
	}
	if err != nil {
		return nil, err
	}
	if exitCode != 0 {
		return nil, fmt.Errorf("plugin %s exited with status %d", pluginName, exitCode)
	}
	h.ReportProgress(95, "plugin finished")
	var parsedOut any
	if json.Unmarshal(stdout, &parsedOut) != nil {
		parsedOut = string(stdout)
	}
	return map[string]any{
		"plugin":   pluginName,
		"exitCode": exitCode,
		"output":   parsedOut,
	}, nil
}

func paramString(params map[string]any, key string) string {
	if params == nil {
		return ""
	}
	if v, ok := params[key].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func paramBool(params map[string]any, key string) bool {
	if params == nil {
		return false
	}
	v, _ := params[key].(bool)
	return v
}

func paramInt(params map[string]any, key string, fallback int) int {
	if params == nil {
		return fallback
	}
	switch v := params[key].(type) {
	case float64:
		if int(v) > 0 {
			return int(v)
		}
	case int:
		if v > 0 {
			return v
		}
	}
	return fallback
}

func paramStringSlice(params map[string]any, key string) []string {
	if params == nil {
		return nil
	}
	switch typed := params[key].(type) {
	case []string:
		return typed
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}
