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
	"github.com/GeWuYou/GForge/internal/domain/palette"
)

func (rt *Runtime) runPalette(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("palette requires a subcommand: list|show|extract|save|audit|export|sample|feedback-get|feedback-set")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list":
		return rt.runPaletteList(ctx, rest)
	case "show":
		return rt.runPaletteShow(ctx, rest)
	case "extract":
		return rt.runPaletteExtract(ctx, rest)
	case "save":
		return rt.runPaletteSave(ctx, rest)
	case "audit":
		return rt.runPaletteAudit(ctx, rest)
	case "export":
		return rt.runPaletteExport(ctx, rest)
	case "swap-lut":
		return rt.runPaletteSwapLUT(ctx, rest)
	case "sample":
		return rt.runPaletteSample(ctx, rest)
	case "delete":
		return rt.runLabDelete(ctx, "palette", rest)
	case "rename":
		return rt.runLabRename(ctx, "palette", rest)
	case "duplicate":
		return rt.runLabDuplicate(ctx, "palette", rest)
	case "tag":
		return rt.runLabTag(ctx, "palette", rest)
	case "feedback-get":
		return rt.runPaletteFeedbackGet(ctx, rest)
	case "feedback-set":
		return rt.runPaletteFeedbackSet(ctx, rest)
	default:
		return fmt.Errorf("unknown palette subcommand %q", sub)
	}
}

func (rt *Runtime) runPaletteList(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("palette list", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var items []app.PaletteSummary
	var err error
	if rt.Remote != nil {
		var resp struct {
			Palettes []app.PaletteSummary `json:"palettes"`
		}
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/%s/palettes", url.PathEscape(ws)), nil, &resp)
		items = resp.Palettes
	} else {
		items, err = rt.App.ListPalettes(ctx, ws)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"palettes": items})
	}
	for _, p := range items {
		_, _ = fmt.Fprintf(rt.Stdout, "  %-20s biomes=%d audit=%v  %s\n", p.ID, p.BiomeCount, p.AuditPassed, p.StudioURL)
	}
	return nil
}

func (rt *Runtime) runPaletteShow(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("palette show", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	pos, err := requirePositionals(fs, args, 1, "palette show requires <id>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var detail app.PaletteDetail
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/%s/palettes/%s", url.PathEscape(ws), url.PathEscape(pos[0])), nil, &detail)
	} else {
		detail, err = rt.App.GetPalette(ctx, ws, pos[0])
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Palette %s (%s) — %d biomes, audit passed=%v\nStudio: %s\n",
		detail.Spec.ID, detail.Spec.Name, len(detail.Spec.Biomes), detail.Audit.Passed, detail.StudioURL)
	return err
}

func (rt *Runtime) runPaletteExtract(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("palette extract", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	idFlag := fs.String("palette-id", "extracted-biomes", "palette ID for suggested spec")
	nameFlag := fs.String("palette-name", "Extracted Biome Themes", "palette display name")
	kFlag := fs.Int("clusters", 8, "OKLab cluster count (4..16)")
	saveFlag := fs.Bool("save", false, "immediately save suggested spec to workspace")
	pos, err := requirePositionals(fs, args, 1, "palette extract requires one or more image paths")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var res app.ExtractPaletteResult
	if rt.Remote != nil {
		remoteImages, buildErr := buildRemoteExtractImages(pos)
		if buildErr != nil {
			return buildErr
		}
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/palettes/extract", url.PathEscape(ws)), map[string]any{
			"paletteId":    *idFlag,
			"paletteName":  *nameFlag,
			"clusterCount": *kFlag,
			"images":       remoteImages,
		}, &res)
	} else {
		images := make([]app.ExtractImageInput, 0, len(pos))
		for _, p := range pos {
			images = append(images, app.ExtractImageInput{Path: p})
		}
		res, err = rt.App.ExtractPalette(ctx, ws, app.ExtractPaletteInput{
			PaletteID:    *idFlag,
			PaletteName:  *nameFlag,
			ClusterCount: *kFlag,
			Images:       images,
		})
	}
	if err != nil {
		return err
	}
	if *saveFlag {
		if rt.Remote != nil {
			if saveErr := rt.Remote.DecodeJSON(ctx, http.MethodPut,
				fmt.Sprintf("/api/v1/workspaces/%s/palettes/%s", url.PathEscape(ws), url.PathEscape(res.SuggestedSpec.ID)),
				res.SuggestedSpec, nil); saveErr != nil {
				return saveErr
			}
		} else if _, saveErr := rt.App.SavePalette(ctx, ws, res.SuggestedSpec.ID, res.SuggestedSpec); saveErr != nil {
			return saveErr
		}
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Extracted %d biome(s) into suggested palette %s (%s)\n",
		len(res.Results), res.SuggestedSpec.ID, res.SuggestedSpec.StyleProfile)
	return err
}

func (rt *Runtime) runPaletteSave(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("palette save", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	idFlag := fs.String("id", "", "optional palette ID override")
	pos, err := requirePositionals(fs, args, 1, "palette save requires <spec.json>")
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(pos[0]) //nolint:gosec // G304: explicit CLI file path argument
	if err != nil {
		return err
	}
	var spec palette.BiomeThemeSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return fmt.Errorf("parse palette spec: %w", err)
	}
	id := *idFlag
	if id == "" {
		id = spec.ID
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var detail app.PaletteDetail
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPut, fmt.Sprintf("/api/v1/workspaces/%s/palettes/%s", url.PathEscape(ws), url.PathEscape(id)), spec, &detail)
	} else {
		detail, err = rt.App.SavePalette(ctx, ws, id, spec)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Saved %s -> %s (audit passed=%v)\nStudio: %s\n",
		detail.Spec.ID, detail.FilePath, detail.Audit.Passed, detail.StudioURL)
	return err
}

func (rt *Runtime) runPaletteAudit(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("palette audit", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	noFailFlag := fs.Bool("no-fail", false, "exit 0 even when audit gates fail")
	pos, err := requirePositionals(fs, args, 1, "palette audit requires <id>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var report palette.AuditReport
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/palettes/%s/audit", url.PathEscape(ws), url.PathEscape(pos[0])), nil, &report)
	} else {
		report, err = rt.App.AuditPalette(ctx, ws, pos[0])
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		if err := writeJSON(rt.Stdout, report); err != nil {
			return err
		}
	} else {
		if _, err := fmt.Fprintf(rt.Stdout, "Audit %s: passed=%v (pass=%d, fail=%d)\n",
			report.PaletteID, report.Passed, report.PassCount, report.FailCount); err != nil {
			return err
		}
	}
	return auditExitError(report.Passed, *noFailFlag, "palette")
}

func (rt *Runtime) runPaletteExport(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("palette export", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	targetsFlag := fs.String("targets", "lut,ramp,godot,aseprite,gframework", "comma-separated export targets (lut|ramp|godot|aseprite|gframework|unity|unreal|css)")
	targetFlag := fs.String("target", "", "alias for --targets")
	outDirFlag := fs.String("out", "", "optional relative export output directory")
	deliverFlag := fs.Bool("deliver", false, "create a clickable Studio delivery link after export")
	pos, err := requirePositionals(fs, args, 1, "palette export requires <id>")
	if err != nil {
		return err
	}
	rawTargets := *targetsFlag
	if strings.TrimSpace(*targetFlag) != "" {
		rawTargets = *targetFlag
	}
	targets := splitCSVTargets(rawTargets, "godot")
	ws := defaultWorkspaceArg(*wsFlag)
	var res app.ExportPaletteResult
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/palettes/%s/export", url.PathEscape(ws), url.PathEscape(pos[0])), map[string]any{
			"targets":        targets,
			"outDir":         *outDirFlag,
			"createDelivery": *deliverFlag,
		}, &res)
	} else {
		res, err = rt.App.ExportPalette(ctx, ws, pos[0], app.ExportPaletteInput{
			Targets:        targets,
			OutDir:         *outDirFlag,
			CreateDelivery: *deliverFlag,
		})
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Exported %d artifact(s) to %s\n", len(res.Artifacts), res.OutDir)
	return err
}

func (rt *Runtime) runPaletteSample(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("palette sample", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	idFlag := fs.String("id", "world-biomes", "palette ID")
	nameFlag := fs.String("name", "Bright Stylized Biomes", "palette display name")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	spec := app.DefaultSamplePalette(*idFlag, *nameFlag)
	ws := defaultWorkspaceArg(*wsFlag)
	var detail app.PaletteDetail
	var err error
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPut, fmt.Sprintf("/api/v1/workspaces/%s/palettes/%s", url.PathEscape(ws), url.PathEscape(spec.ID)), spec, &detail)
	} else {
		detail, err = rt.App.SavePalette(ctx, ws, spec.ID, spec)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Created sample palette %s -> %s\nStudio: %s\n", detail.Spec.ID, detail.FilePath, detail.StudioURL)
	return err
}

func (rt *Runtime) runPaletteFeedbackGet(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("palette feedback-get", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	pos, err := requirePositionals(fs, args, 1, "palette feedback-get requires <id>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var fb palette.Feedback
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/%s/palettes/%s/feedback", url.PathEscape(ws), url.PathEscape(pos[0])), nil, &fb)
	} else {
		fb, err = rt.App.GetPaletteFeedback(ctx, ws, pos[0])
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, fb)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Feedback %s: status=%s notes=%s\n", fb.PaletteID, fb.Status, fb.Notes)
	return err
}

func (rt *Runtime) runPaletteFeedbackSet(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("palette feedback-set", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	statusFlag := fs.String("status", palette.FeedbackApproved, "status: pending|approved|revise|dropped")
	notesFlag := fs.String("notes", "", "review notes")
	pos, err := requirePositionals(fs, args, 1, "palette feedback-set requires <id>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var saved palette.Feedback
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPut, fmt.Sprintf("/api/v1/workspaces/%s/palettes/%s/feedback", url.PathEscape(ws), url.PathEscape(pos[0])), map[string]any{
			"status": *statusFlag,
			"notes":  *notesFlag,
		}, &saved)
	} else {
		saved, err = rt.App.SavePaletteFeedback(ctx, ws, pos[0], palette.Feedback{
			Status: *statusFlag,
			Notes:  *notesFlag,
		})
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, saved)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Saved feedback for %s: status=%s\n", saved.PaletteID, saved.Status)
	return err
}

func buildRemoteExtractImages(paths []string) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(paths))
	for _, p := range paths {
		b64, relPath, err := resolveRemoteImageArg(p)
		if err != nil {
			return nil, err
		}
		item := map[string]any{
			"filename": filepath.Base(p),
		}
		if b64 != "" {
			item["dataBase64"] = b64
		} else if relPath != "" {
			item["path"] = relPath
		}
		out = append(out, item)
	}
	return out, nil
}

func (rt *Runtime) runPaletteSwapLUT(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("palette swap-lut", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	spriteFlag := fs.String("sprite", "", "workspace sprite ID to index")
	inputFlag := fs.String("input", "", "workspace-relative PNG path to index")
	assetIDFlag := fs.String("asset-id", "", "output swap asset ID")
	maxColorsFlag := fs.Int("max-colors", 64, "maximum indexed base palette colors (2..256)")
	skinsJSONFlag := fs.String("skins", "", "optional JSON array of SwapSkinSpec definitions")
	shadersFlag := fs.Bool("shaders", true, "include Godot 4 and Unity URP swap shaders")
	previewsFlag := fs.Bool("bake-previews", true, "bake skin preview PNGs")
	outFlag := fs.String("out", "", "optional workspace-relative export output directory")
	deliverFlag := fs.Bool("deliver", false, "create a clickable Studio delivery link")
	pos, err := requirePositionals(fs, args, 1, "palette swap-lut requires <paletteId>")
	if err != nil {
		return err
	}
	var skins []palette.SwapSkinSpec
	if raw := strings.TrimSpace(*skinsJSONFlag); raw != "" {
		if uErr := json.Unmarshal([]byte(raw), &skins); uErr != nil {
			return fmt.Errorf("parse --skins json: %w", uErr)
		}
	}
	includeShaders := *shadersFlag
	bakePreviews := *previewsFlag
	in := app.GeneratePaletteSwapLUTInput{
		SpriteID:       strings.TrimSpace(*spriteFlag),
		InputPath:      strings.TrimSpace(*inputFlag),
		AssetID:        strings.TrimSpace(*assetIDFlag),
		MaxColors:      *maxColorsFlag,
		Skins:          skins,
		IncludeShaders: &includeShaders,
		BakePreviews:   &bakePreviews,
		OutDir:         strings.TrimSpace(*outFlag),
		CreateDelivery: *deliverFlag,
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var res app.GeneratePaletteSwapLUTResult
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/palettes/%s/swap-lut", url.PathEscape(ws), url.PathEscape(pos[0]))
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, ep, in, &res)
	} else {
		res, err = rt.App.GeneratePaletteSwapLUT(ctx, ws, pos[0], in)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Generated palette swap LUT for %s/%s: %d colors x %d rows (%d artifacts)\n",
		res.PaletteID, res.AssetID, res.Manifest.ColorCount, res.Manifest.LUTHeight, len(res.Artifacts))
	return err
}
