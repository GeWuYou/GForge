// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain/budgets"
	"github.com/GeWuYou/GForge/internal/enginekits"
)

func (rt *Runtime) runBuild(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("build", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	dryRunFlag := fs.Bool("dry-run", false, "resolve DAG and cache hits without executing build steps")
	noCacheFlag := fs.Bool("no-cache", false, "bypass content-addressed build cache and re-execute all steps")
	targetFlag := fs.String("target", "", "optional target step ID or domain to build (with transitive dependencies)")
	planFlag := fs.Bool("plan", false, "emit resolved topological build plan without running")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	if *planFlag {
		return rt.runBuildPlan(ctx, ws, *targetFlag, *jsonFlag)
	}

	var res app.BuildRunReport
	var err error
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/build", url.PathEscape(ws))
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, ep, map[string]any{
			"target":  *targetFlag,
			"dryRun":  *dryRunFlag,
			"noCache": *noCacheFlag,
		}, &res)
	} else {
		res, err = rt.App.RunWorkspaceBuild(ctx, ws, app.RunBuildInput{
			Target:  *targetFlag,
			DryRun:  *dryRunFlag,
			NoCache: *noCacheFlag,
		})
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Build %s: passed=%v steps=%d executed=%d cacheHits=%d skipped=%d (%dms, %d artifacts)\n",
		res.WorkspaceSlug, res.Passed, res.StepsTotal, res.Executed, res.CacheHits, res.Skipped, res.DurationMs, len(res.Artifacts))
	return err
}

func (rt *Runtime) runBuildPlan(ctx context.Context, ws, target string, jsonOut bool) error {
	var plan app.BuildPlanView
	var err error
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/build/plan", url.PathEscape(ws))
		if strings.TrimSpace(target) != "" {
			ep += "?target=" + url.QueryEscape(strings.TrimSpace(target))
		}
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, ep, nil, &plan)
	} else {
		plan, err = rt.App.PlanWorkspaceBuild(ctx, ws, target)
	}
	if err != nil {
		return err
	}
	if jsonOut {
		return writeJSON(rt.Stdout, plan)
	}
	_, _ = fmt.Fprintf(rt.Stdout, "Build Plan for %s (%d step(s)):\n", plan.WorkspaceSlug, len(plan.Steps))
	for _, s := range plan.Steps {
		state := "miss"
		if s.Cached {
			state = "cache-hit"
		}
		_, _ = fmt.Fprintf(rt.Stdout, "  %d. %-20s [%s:%s] %s (key=%s)\n",
			s.Order+1, s.Step.ID, s.Step.Domain, s.Step.Action, state, shortHash(s.CacheKey))
	}
	return nil
}

func (rt *Runtime) runSbom(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("sbom requires a subcommand: export")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "export":
		return rt.runSbomExport(ctx, rest)
	default:
		return fmt.Errorf("unknown sbom subcommand %q (expected: export)", sub)
	}
}

func (rt *Runtime) runSbomExport(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("sbom export", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	formatFlag := fs.String("format", app.SbomFormatCycloneDX, "SBOM format: cyclonedx|spdx|json")
	outFlag := fs.String("out", "", "optional output file path to write the SBOM document")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var rep app.WorkspaceSbomReport
	var err error
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/sbom?format=%s", url.PathEscape(ws), url.QueryEscape(strings.TrimSpace(*formatFlag)))
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, ep, nil, &rep)
	} else {
		rep, err = rt.App.ExportWorkspaceSbom(ctx, ws, *formatFlag)
	}
	if err != nil {
		return err
	}
	if outPath := strings.TrimSpace(*outFlag); outPath != "" {
		raw, mErr := json.MarshalIndent(rep.Document, "", "  ")
		if mErr != nil {
			return mErr
		}
		clean := filepath.Clean(outPath)
		if mkErr := os.MkdirAll(filepath.Dir(clean), 0o750); mkErr != nil {
			return mkErr
		}
		if wErr := os.WriteFile(clean, append(raw, '\n'), 0o600); wErr != nil {
			return wErr
		}
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, rep)
	}
	_, err = fmt.Fprintf(rt.Stdout, "SBOM (%s) for %s: assets=%d licensed=%d unlicensed=%d aiDisclosed=%d\n",
		rep.Format, rep.WorkspaceSlug, rep.AssetCount, rep.LicensedCount, rep.UnlicensedCount, rep.AIDisclosedCount)
	return err
}

func (rt *Runtime) runBudgets(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("budgets", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	noFailFlag := fs.Bool("no-fail", false, "exit 0 even when BUD001-BUD004 gates fail")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var rep budgets.Report
	var err error
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/budgets", url.PathEscape(ws))
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, ep, nil, &rep)
	} else {
		rep, err = rt.App.EvaluateWorkspaceBudgets(ctx, ws)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		if err := writeJSON(rt.Stdout, rep); err != nil {
			return err
		}
	} else {
		_, err = fmt.Fprintf(rt.Stdout, "Budgets %s (%s): passed=%v VRAM=%.2f/%.2f MB (%.1f%%) Audio=%.2f/%.2f MB (%.1f%%)\n",
			rep.WorkspaceSlug, rep.VRAMFormat, rep.Passed,
			rep.TotalVramMB, rep.MaxTotalVramMB, rep.VramUtilizationPct,
			rep.TotalAudioMB, rep.MaxAudioBankMB, rep.AudioUtilizationPct)
		if err != nil {
			return err
		}
	}
	return auditExitError(rep.Passed, *noFailFlag, "budgets")
}

func (rt *Runtime) runEngineKit(_ context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("engine-kit requires a subcommand: list|export")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list":
		fs, jsonFlag := newFlagSet("engine-kit list", rt.JSONOut)
		if _, err := splitFlagsAndPositionals(fs, rest); err != nil {
			return err
		}
		kits := enginekits.ListKits()
		if *jsonFlag {
			return writeJSON(rt.Stdout, map[string]any{"kits": kits})
		}
		for _, k := range kits {
			_, _ = fmt.Fprintf(rt.Stdout, "  %-10s %s — %s (%d files)\n", k.Engine, k.Name, k.Description, len(k.Files))
		}
		return nil
	case "export":
		return rt.runEngineKitExport(rest)
	default:
		return fmt.Errorf("unknown engine-kit subcommand %q (expected: list|export)", sub)
	}
}

func (rt *Runtime) runEngineKitExport(args []string) error {
	fs, jsonFlag := newFlagSet("engine-kit export", rt.JSONOut)
	engineFlag := fs.String("engine", "", "target engine: godot|unity|unreal|all")
	outFlag := fs.String("out", "", "target output directory")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	if strings.TrimSpace(*engineFlag) == "" || strings.TrimSpace(*outFlag) == "" {
		return errors.New("engine-kit export requires --engine <godot|unity|unreal|all> --out <dir>")
	}
	if strings.EqualFold(strings.TrimSpace(*engineFlag), "all") {
		return rt.runEngineKitExportAll(*outFlag, *jsonFlag)
	}
	res, err := enginekits.ExportKit(*engineFlag, *outFlag)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Exported %s engine kit (%d file(s)) to %s\n", res.Engine, len(res.Files), res.OutDir)
	return err
}

func (rt *Runtime) runEngineKitExportAll(outDir string, jsonOut bool) error {
	engines := []string{enginekits.EngineGodot, enginekits.EngineUnity, enginekits.EngineUnreal}
	results := make([]enginekits.ExportResult, 0, len(engines))
	for _, eng := range engines {
		r, err := enginekits.ExportKit(eng, filepath.Join(outDir, eng))
		if err != nil {
			return err
		}
		results = append(results, r)
	}
	if jsonOut {
		return writeJSON(rt.Stdout, map[string]any{"engine": "all", "kits": results})
	}
	for _, r := range results {
		if _, err := fmt.Fprintf(rt.Stdout, "Exported %s engine kit (%d file(s)) to %s\n", r.Engine, len(r.Files), r.OutDir); err != nil {
			return err
		}
	}
	return nil
}

func (rt *Runtime) runSpritePack(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("sprite pack", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	atlasIDFlag := fs.String("atlas-id", "", "output atlas ID")
	spritesFlag := fs.String("sprites", "", "comma-separated workspace sprite IDs to pack")
	inputsFlag := fs.String("inputs", "", "comma-separated workspace-relative PNG paths to pack")
	maxWFlag := fs.Int("max-width", 2048, "maximum atlas width in pixels")
	maxHFlag := fs.Int("max-height", 2048, "maximum atlas height in pixels")
	maxPagesFlag := fs.Int("max-pages", 1, "maximum atlas pages for multi-page overflow")
	padFlag := fs.Int("padding", 2, "padding pixels between frames")
	extrudeFlag := fs.Int("extrude", 1, "edge extrusion pixels around each frame")
	trimFlag := fs.Bool("trim", true, "trim transparent borders around frames")
	potFlag := fs.Bool("pot", true, "round atlas dimensions up to power-of-two")
	channelsFlag := fs.String("channels", "", "comma-separated synced companion channels: normal|emission|specular|mask|auto")
	targetFlag := fs.String("target", "json,godot", "comma-separated targets: json|godot|unity|all")
	texFmtFlag := fs.String("texture-format", "png", "optional GPU texture format: png|webp|ktx2")
	texQualFlag := fs.Int("texture-quality", 85, "optional encoder quality for webp/ktx2")
	texLosslessFlag := fs.Bool("texture-lossless", false, "use lossless encoding for webp")
	ktx2ModeFlag := fs.String("ktx2-mode", "etc1s", "KTX2 mode: etc1s|uastc")
	mipmapsFlag := fs.Bool("mipmaps", true, "generate mipmaps for KTX2 exports")
	outFlag := fs.String("out", "", "optional relative export output directory")
	resPrefixFlag := fs.String("godot-res-prefix", "", "optional Godot res:// prefix")
	deliverFlag := fs.Bool("deliver", false, "create a clickable Studio delivery link")
	pos, err := splitFlagsAndPositionals(fs, args)
	if err != nil {
		return err
	}
	atlasID := strings.TrimSpace(*atlasIDFlag)
	if atlasID == "" && len(pos) > 0 {
		atlasID = strings.TrimSpace(pos[0])
	}
	if atlasID == "" {
		return errors.New("sprite pack requires --atlas-id <id>")
	}
	spriteIDs := splitNonEmptyCSV(*spritesFlag)
	inputPaths := splitNonEmptyCSV(*inputsFlag)
	channels := splitNonEmptyCSV(*channelsFlag)
	targets := splitCSVTargets(*targetFlag, "json")
	pad, ext := *padFlag, *extrudeFlag
	mipmaps := *mipmapsFlag
	ws := defaultWorkspaceArg(*wsFlag)

	var res app.PackSpriteAtlasResult
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/sprites/pack", url.PathEscape(ws))
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, ep, map[string]any{
			"atlasId":         atlasID,
			"spriteIds":       spriteIDs,
			"inputPaths":      inputPaths,
			"maxWidth":        *maxWFlag,
			"maxHeight":       *maxHFlag,
			"maxPages":        *maxPagesFlag,
			"paddingPx":       pad,
			"extrudePx":       ext,
			"trimAlpha":       *trimFlag,
			"powerOfTwo":      *potFlag,
			"channels":        channels,
			"targets":         targets,
			"textureFormat":   *texFmtFlag,
			"textureQuality":  *texQualFlag,
			"textureLossless": *texLosslessFlag,
			"ktx2Mode":        *ktx2ModeFlag,
			"mipmaps":         mipmaps,
			"outDir":          *outFlag,
			"godotResPrefix":  *resPrefixFlag,
			"createDelivery":  *deliverFlag,
		}, &res)
	} else {
		res, err = rt.App.PackSpriteAtlas(ctx, ws, app.PackSpriteAtlasInput{
			AtlasID:         atlasID,
			SpriteIDs:       spriteIDs,
			InputPaths:      inputPaths,
			MaxWidth:        *maxWFlag,
			MaxHeight:       *maxHFlag,
			MaxPages:        *maxPagesFlag,
			PaddingPx:       &pad,
			ExtrudePx:       &ext,
			TrimAlpha:       trimFlag,
			PowerOfTwo:      potFlag,
			Channels:        channels,
			Targets:         targets,
			TextureFormat:   *texFmtFlag,
			TextureQuality:  *texQualFlag,
			TextureLossless: *texLosslessFlag,
			KTX2Mode:        *ktx2ModeFlag,
			Mipmaps:         &mipmaps,
			OutDir:          *outFlag,
			GodotResPrefix:  *resPrefixFlag,
			CreateDelivery:  *deliverFlag,
		})
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Packed atlas %s (%dx%d, %d frames, efficiency=%.1f%%, %d artifacts)\n",
		res.AtlasID, res.Width, res.Height, len(res.Frames), res.Efficiency*100.0, len(res.Artifacts))
	return err
}

func splitNonEmptyCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func shortHash(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}
