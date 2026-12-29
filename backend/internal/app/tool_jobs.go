// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/GeWuYou/GForge/internal/adapters"
	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/jobs"
	"github.com/GeWuYou/GForge/internal/workspace"
)

// DoctorFix plans (dry-run by default) or applies safe workspace repairs and reports
// OS-specific installation commands for missing optional external tools.
func (a *App) DoctorFix(ctx context.Context, workspaceSlugOrPath string, apply bool) adapters.DoctorFixPlan {
	probes := adapters.ProbeTools(ctx)
	wsRoot := ""
	if trimmed := strings.TrimSpace(workspaceSlugOrPath); trimmed != "" {
		if ws, err := a.ResolveWorkspace(ctx, trimmed); err == nil {
			wsRoot = ws.Path
		} else if !isStrictSlugLookup(ctx) {
			wsRoot = trimmed
		}
	}
	plan := adapters.PlanDoctorFixes(probes, wsRoot, runtime.GOOS, runtime.GOARCH)
	if apply {
		plan = adapters.ApplyDoctorFixes(plan)
	}
	return plan
}

func (a *App) registerToolAdapterJobs(runner *jobs.Runner) {
	runner.Register(jobs.KindAsepriteExport, a.execAsepriteExportJob)
	runner.Register(jobs.KindResvgRasterize, a.execResvgRasterizeJob)
	runner.Register(jobs.KindGodotHeadless, a.execGodotHeadlessJob)
	runner.Register(jobs.KindBlenderRender, a.execBlenderRenderJob)
}

func (a *App) execAsepriteExportJob(ctx context.Context, req jobs.SubmitRequest, h *jobs.Handle) (any, error) {
	ws, err := a.ResolveWorkspace(ctx, req.WorkspaceSlug)
	if err != nil {
		return nil, err
	}
	inRel := firstNonEmpty(paramString(req.Params, "inputPath"), req.TargetID)
	sheetRel := paramString(req.Params, "sheetOut")
	if inRel == "" || sheetRel == "" {
		return nil, domain.InvalidInputError("aseprite_export job requires params.inputPath and params.sheetOut", nil)
	}
	safeIn, err := resolveToolJobPath(ws.Path, "inputPath", inRel, false)
	if err != nil {
		return nil, err
	}
	safeSheet, err := resolveToolJobPath(ws.Path, "sheetOut", sheetRel, false)
	if err != nil {
		return nil, err
	}
	safeData := ""
	if dataRel := paramString(req.Params, "dataOut"); dataRel != "" {
		safeData, err = resolveToolJobPath(ws.Path, "dataOut", dataRel, false)
		if err != nil {
			return nil, err
		}
	}
	h.ReportProgress(15, "launching aseprite export")
	h.Log(fmt.Sprintf("aseprite export: %s -> %s", inRel, sheetRel))
	res, err := adapters.RunAsepriteExport(ctx, adapters.AsepriteExportOptions{
		InputPath:  safeIn,
		SheetOut:   safeSheet,
		DataOut:    safeData,
		Format:     paramString(req.Params, "format"),
		ListTags:   paramBool(req.Params, "listTags"),
		ListLayers: paramBool(req.Params, "listLayers"),
		Scale:      paramInt(req.Params, "scale", 1),
		WorkDir:    ws.Path,
	}, h.Log)
	if err != nil {
		return res, err
	}
	h.ReportProgress(95, "aseprite export complete")
	return res, nil
}

func (a *App) execResvgRasterizeJob(ctx context.Context, req jobs.SubmitRequest, h *jobs.Handle) (any, error) {
	ws, err := a.ResolveWorkspace(ctx, req.WorkspaceSlug)
	if err != nil {
		return nil, err
	}
	svgRel := firstNonEmpty(paramString(req.Params, "inputSvg"), req.TargetID)
	pngRel := paramString(req.Params, "outputPng")
	if svgRel == "" || pngRel == "" {
		return nil, domain.InvalidInputError("resvg_rasterize job requires params.inputSvg and params.outputPng", nil)
	}
	safeSVG, err := resolveToolJobPath(ws.Path, "inputSvg", svgRel, false)
	if err != nil {
		return nil, err
	}
	safePNG, err := resolveToolJobPath(ws.Path, "outputPng", pngRel, false)
	if err != nil {
		return nil, err
	}
	h.ReportProgress(15, "launching resvg rasterize")
	h.Log(fmt.Sprintf("resvg rasterize: %s -> %s", svgRel, pngRel))
	res, err := adapters.RunResvgRasterize(ctx, adapters.ResvgOptions{
		InputSVG:  safeSVG,
		OutputPNG: safePNG,
		Width:     paramInt(req.Params, "width", 0),
		Height:    paramInt(req.Params, "height", 0),
		WorkDir:   ws.Path,
	}, h.Log)
	if err != nil {
		return res, err
	}
	h.ReportProgress(95, "resvg rasterize complete")
	return res, nil
}

func (a *App) execGodotHeadlessJob(ctx context.Context, req jobs.SubmitRequest, h *jobs.Handle) (any, error) {
	ws, err := a.ResolveWorkspace(ctx, req.WorkspaceSlug)
	if err != nil {
		return nil, err
	}
	projPath := ws.Path
	if rel := paramString(req.Params, "projectPath"); rel != "" {
		projPath, err = resolveToolJobPath(ws.Path, "projectPath", rel, false)
		if err != nil {
			return nil, err
		}
	}
	mode := strings.ToLower(firstNonEmpty(paramString(req.Params, "mode"), "import"))
	rawScript := paramString(req.Params, "scriptPath")
	if (mode == "script" || rawScript != "") && !a.allowToolScripts(ctx) {
		return nil, domain.InvalidInputError("godot headless script execution is disabled; set GFORGE_ALLOW_TOOL_SCRIPTS=true to opt in", nil)
	}
	safeScript, err := resolveToolJobPath(ws.Path, "scriptPath", rawScript, true)
	if err != nil {
		return nil, err
	}
	safeScene, err := resolveToolJobPath(ws.Path, "scenePath", paramString(req.Params, "scenePath"), true)
	if err != nil {
		return nil, err
	}
	movieOut, err := resolveToolJobPath(ws.Path, "movieOut", paramString(req.Params, "movieOut"), false)
	if err != nil {
		return nil, err
	}
	safeExtra, err := adapters.ValidateGodotExtraArgs(paramStringSlice(req.Params, "extraArgs"))
	if err != nil {
		return nil, err
	}
	h.ReportProgress(15, "launching godot headless ("+mode+")")
	h.Log(fmt.Sprintf("godot --headless mode=%s project=%s", mode, projPath))
	res, err := adapters.RunGodotHeadless(ctx, adapters.GodotHeadlessOptions{
		ProjectPath: projPath,
		Mode:        mode,
		ScriptPath:  safeScript,
		ScenePath:   safeScene,
		MovieOut:    movieOut,
		FixedFPS:    paramInt(req.Params, "fixedFps", 0),
		QuitAfter:   paramInt(req.Params, "quitAfter", 0),
		ExtraArgs:   safeExtra,
	}, h.Log)
	if err != nil {
		return res, err
	}
	h.ReportProgress(95, "godot headless complete")
	return res, nil
}

func (a *App) execBlenderRenderJob(ctx context.Context, req jobs.SubmitRequest, h *jobs.Handle) (any, error) {
	ws, err := a.ResolveWorkspace(ctx, req.WorkspaceSlug)
	if err != nil {
		return nil, err
	}
	blendFile, err := resolveToolJobPath(ws.Path, "blendFile", firstNonEmpty(paramString(req.Params, "blendFile"), req.TargetID), false)
	if err != nil {
		return nil, err
	}
	rawPyScript := paramString(req.Params, "pythonScript")
	if rawPyScript != "" && !a.allowToolScripts(ctx) {
		return nil, domain.InvalidInputError("blender pythonScript execution is disabled; set GFORGE_ALLOW_TOOL_SCRIPTS=true to opt in", nil)
	}
	pyScript, err := resolveToolJobPath(ws.Path, "pythonScript", rawPyScript, false)
	if err != nil {
		return nil, err
	}
	renderOut, err := resolveToolJobPath(ws.Path, "renderOutput", paramString(req.Params, "renderOutput"), false)
	if err != nil {
		return nil, err
	}
	safeExtra, err := adapters.ValidateBlenderExtraArgs(paramStringSlice(req.Params, "extraArgs"))
	if err != nil {
		return nil, err
	}
	h.ReportProgress(15, "launching blender background")
	h.Log("blender --background run started")
	res, err := adapters.RunBlenderBackground(ctx, adapters.BlenderOptions{
		BlendFile:    blendFile,
		PythonScript: pyScript,
		RenderOutput: renderOut,
		RenderFrame:  paramInt(req.Params, "renderFrame", 0),
		WorkDir:      ws.Path,
		ExtraArgs:    safeExtra,
	}, h.Log)
	if err != nil {
		return res, err
	}
	h.ReportProgress(95, "blender render complete")
	return res, nil
}

func (a *App) allowToolScripts(ctx context.Context) bool {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("GFORGE_ALLOW_TOOL_SCRIPTS")), "true") {
		return true
	}
	if !IsStrictSlugLookup(ctx) && (a.trustWorkspacePlugins || isTrustWorkspacePlugins(ctx)) {
		return true
	}
	return false
}

func resolveToolJobPath(wsRoot, field, raw string, allowResPrefix bool) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if strings.HasPrefix(trimmed, "-") {
		return "", domain.InvalidInputError(fmt.Sprintf("%s must not start with '-': %q", field, trimmed), nil)
	}
	if strings.ContainsRune(trimmed, '\x00') {
		return "", domain.PathEscapeError(trimmed)
	}
	rel := trimmed
	hadRes := false
	if allowResPrefix && strings.HasPrefix(rel, "res://") {
		hadRes = true
		rel = strings.TrimPrefix(rel, "res://")
		if strings.TrimSpace(rel) == "" || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, "-") {
			return "", domain.PathEscapeError(trimmed)
		}
	}
	safe, err := workspace.ResolveSafePath(wsRoot, rel)
	if err != nil {
		return "", err
	}
	if hadRes {
		rootReal, rErr := workspace.ResolveSafePath(wsRoot, ".")
		if rErr != nil {
			return "", rErr
		}
		if relClean, relErr := filepath.Rel(rootReal, safe); relErr == nil && !strings.HasPrefix(relClean, "..") {
			return "res://" + filepath.ToSlash(relClean), nil
		}
	}
	return safe, nil
}
