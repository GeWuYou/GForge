// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"fmt"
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
	safeIn, err := workspace.ResolveSafePath(ws.Path, inRel)
	if err != nil {
		return nil, err
	}
	safeSheet, err := workspace.ResolveSafePath(ws.Path, sheetRel)
	if err != nil {
		return nil, err
	}
	safeData := ""
	if dataRel := paramString(req.Params, "dataOut"); dataRel != "" {
		safeData, err = workspace.ResolveSafePath(ws.Path, dataRel)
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
	safeSVG, err := workspace.ResolveSafePath(ws.Path, svgRel)
	if err != nil {
		return nil, err
	}
	safePNG, err := workspace.ResolveSafePath(ws.Path, pngRel)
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
		projPath, err = workspace.ResolveSafePath(ws.Path, rel)
		if err != nil {
			return nil, err
		}
	}
	mode := firstNonEmpty(paramString(req.Params, "mode"), "import")
	movieOut := ""
	if rawMovie := paramString(req.Params, "movieOut"); rawMovie != "" {
		movieOut, err = workspace.ResolveSafePath(ws.Path, rawMovie)
		if err != nil {
			return nil, err
		}
	}
	h.ReportProgress(15, "launching godot headless ("+mode+")")
	h.Log(fmt.Sprintf("godot --headless mode=%s project=%s", mode, projPath))
	res, err := adapters.RunGodotHeadless(ctx, adapters.GodotHeadlessOptions{
		ProjectPath: projPath,
		Mode:        mode,
		ScriptPath:  paramString(req.Params, "scriptPath"),
		ScenePath:   paramString(req.Params, "scenePath"),
		MovieOut:    movieOut,
		FixedFPS:    paramInt(req.Params, "fixedFps", 0),
		QuitAfter:   paramInt(req.Params, "quitAfter", 0),
		ExtraArgs:   paramStringSlice(req.Params, "extraArgs"),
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
	blendFile := ""
	if rel := firstNonEmpty(paramString(req.Params, "blendFile"), req.TargetID); rel != "" {
		blendFile, err = workspace.ResolveSafePath(ws.Path, rel)
		if err != nil {
			return nil, err
		}
	}
	pyScript := ""
	if rel := paramString(req.Params, "pythonScript"); rel != "" {
		pyScript, err = workspace.ResolveSafePath(ws.Path, rel)
		if err != nil {
			return nil, err
		}
	}
	renderOut := ""
	if rel := paramString(req.Params, "renderOutput"); rel != "" {
		renderOut, err = workspace.ResolveSafePath(ws.Path, rel)
		if err != nil {
			return nil, err
		}
	}
	h.ReportProgress(15, "launching blender background")
	h.Log("blender --background run started")
	res, err := adapters.RunBlenderBackground(ctx, adapters.BlenderOptions{
		BlendFile:    blendFile,
		PythonScript: pyScript,
		RenderOutput: renderOut,
		RenderFrame:  paramInt(req.Params, "renderFrame", 0),
		WorkDir:      ws.Path,
		ExtraArgs:    paramStringSlice(req.Params, "extraArgs"),
	}, h.Log)
	if err != nil {
		return res, err
	}
	h.ReportProgress(95, "blender render complete")
	return res, nil
}
