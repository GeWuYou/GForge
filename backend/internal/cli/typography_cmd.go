// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain/typography"
)

func (rt *Runtime) runTypography(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("typography requires a subcommand: list|get|show|sample|save|audit|export|import-l10n|subset|delete|rename|duplicate|tag")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list":
		return rt.runTypographyList(ctx, rest)
	case "get", "show":
		return rt.runTypographyGet(ctx, rest)
	case "sample":
		return rt.runTypographySample(ctx, rest)
	case "save":
		return rt.runTypographySave(ctx, rest)
	case "audit":
		return rt.runTypographyAudit(ctx, rest)
	case "export":
		return rt.runTypographyExport(ctx, rest)
	case "import-l10n":
		return rt.runTypographyImportL10n(ctx, rest)
	case "subset":
		return rt.runTypographySubset(ctx, rest)
	case "delete":
		return rt.runTypographyDelete(ctx, rest)
	case "rename":
		return rt.runLabRename(ctx, "typography", rest)
	case "duplicate":
		return rt.runLabDuplicate(ctx, "typography", rest)
	case "tag":
		return rt.runLabTag(ctx, "typography", rest)
	default:
		return fmt.Errorf("unknown typography subcommand %q", sub)
	}
}

func (rt *Runtime) runTypographyList(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("typography list", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var items []app.TypographySummary
	var err error
	if rt.Remote != nil {
		var resp struct {
			Typography []app.TypographySummary `json:"typography"`
		}
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/%s/typography", url.PathEscape(ws)), nil, &resp)
		items = resp.Typography
	} else {
		items, err = rt.App.ListTypography(ctx, ws)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"typography": items})
	}
	for _, it := range items {
		_, _ = fmt.Fprintf(rt.Stdout, "  %-24s locales=%d cov=%.1f%% overflows=%d audit=%v  %s\n",
			it.ID, it.LocaleCount, it.GlyphCoveragePct, it.OverflowCount, it.AuditPassed, it.StudioURL)
	}
	return nil
}

func (rt *Runtime) runTypographyGet(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("typography get", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	pos, err := requirePositionals(fs, args, 1, "typography get requires <id>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var detail app.TypographyDetail
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/%s/typography/%s", url.PathEscape(ws), url.PathEscape(pos[0])), nil, &detail)
	} else {
		detail, err = rt.App.GetTypography(ctx, ws, pos[0])
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Typography %s (%s) — glyphs=%.1f%% overflows=%d audit=%v\nStudio: %s\n",
		detail.Spec.ID, detail.Spec.Name, detail.Audit.GlyphCoveragePct, detail.Audit.OverflowCount, detail.Audit.Passed, detail.StudioURL)
	return err
}

func (rt *Runtime) runTypographySample(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("typography sample", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	idFlag := fs.String("id", "starter-hud-font", "typography ID")
	nameFlag := fs.String("name", "Starter HUD & Localization Spec", "typography display name")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var detail app.TypographyDetail
	var err error
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/typography/sample", url.PathEscape(ws)), map[string]any{
			"id":   *idFlag,
			"name": *nameFlag,
		}, &detail)
	} else {
		detail, err = rt.App.CreateSampleTypography(ctx, ws, *idFlag, *nameFlag)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Created sample typography %s -> %s (audit=%v)\nStudio: %s\n",
		detail.Spec.ID, detail.FilePath, detail.Audit.Passed, detail.StudioURL)
	return err
}

func (rt *Runtime) runTypographySave(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("typography save", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	idFlag := fs.String("id", "", "optional typography ID override")
	pos, err := requirePositionals(fs, args, 1, "typography save requires <typography.json>")
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(pos[0]) //nolint:gosec // G304: explicit CLI file argument
	if err != nil {
		return err
	}
	var spec typography.TypographySpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return fmt.Errorf("parse typography spec: %w", err)
	}
	id := firstNonEmptyCLI(*idFlag, spec.ID)
	ws := defaultWorkspaceArg(*wsFlag)
	var detail app.TypographyDetail
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPut, fmt.Sprintf("/api/v1/workspaces/%s/typography/%s", url.PathEscape(ws), url.PathEscape(id)), spec, &detail)
	} else {
		detail, err = rt.App.SaveTypography(ctx, ws, id, spec)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Saved typography %s -> %s (audit=%v)\n", detail.Spec.ID, detail.FilePath, detail.Audit.Passed)
	return err
}

func (rt *Runtime) runTypographyAudit(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("typography audit", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	noFailFlag := fs.Bool("no-fail", false, "exit 0 even when audit gates fail")
	pos, err := requirePositionals(fs, args, 1, "typography audit requires <id>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var rep typography.AuditReport
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/typography/%s/audit", url.PathEscape(ws), url.PathEscape(pos[0])), nil, &rep)
	} else {
		rep, err = rt.App.AuditTypography(ctx, ws, pos[0])
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		if err := writeJSON(rt.Stdout, rep); err != nil {
			return err
		}
	} else {
		_, _ = fmt.Fprintf(rt.Stdout, "Typography Audit %s: passed=%v (glyphs=%.1f%% overflows=%d pass=%d fail=%d)\n",
			rep.TypographyID, rep.Passed, rep.GlyphCoveragePct, rep.OverflowCount, rep.PassCount, rep.FailCount)
	}
	return auditExitError(rep.Passed, *noFailFlag, "typography")
}

func (rt *Runtime) runTypographyExport(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("typography export", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	targetFlag := fs.String("target", "bmfont,godot", "comma-separated export targets: bmfont|godot|unity|css|all")
	outFlag := fs.String("out", "", "optional relative export output dir")
	deliverFlag := fs.Bool("deliver", false, "create a Studio delivery link")
	pos, err := requirePositionals(fs, args, 1, "typography export requires <id>")
	if err != nil {
		return err
	}
	targets := splitCSVTargets(*targetFlag, "bmfont")
	ws := defaultWorkspaceArg(*wsFlag)
	var res app.ExportTypographyResult
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/typography/%s/export", url.PathEscape(ws), url.PathEscape(pos[0])), map[string]any{
			"targets":        targets,
			"outDir":         *outFlag,
			"createDelivery": *deliverFlag,
		}, &res)
	} else {
		res, err = rt.App.ExportTypography(ctx, ws, pos[0], app.ExportTypographyInput{
			Targets:        targets,
			OutDir:         *outFlag,
			CreateDelivery: *deliverFlag,
		})
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Exported %d typography artifact(s) for %s\n", len(res.Artifacts), res.TypographyID)
	return err
}

func (rt *Runtime) runTypographyDelete(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("typography delete", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	pos, err := requirePositionals(fs, args, 1, "typography delete requires <id>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	if rt.Remote != nil {
		_, err = rt.Remote.DoJSON(ctx, http.MethodDelete, fmt.Sprintf("/api/v1/workspaces/%s/typography/%s", url.PathEscape(ws), url.PathEscape(pos[0])), nil)
	} else {
		err = rt.App.DeleteTypography(ctx, ws, pos[0])
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"deleted": true, "id": pos[0]})
	}
	_, err = fmt.Fprintf(rt.Stdout, "Deleted typography %s\n", pos[0])
	return err
}

func (rt *Runtime) runTypographyImportL10n(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("typography import-l10n", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	fileFlag := fs.String("file", "", "CSV or JSON localization table file path")
	replaceFlag := fs.Bool("replace", false, "replace existing locales instead of merging")
	pos, err := requirePositionals(fs, args, 1, "typography import-l10n requires <id> [file]")
	if err != nil {
		return err
	}
	filePath := strings.TrimSpace(*fileFlag)
	if filePath == "" && len(pos) > 1 {
		filePath = strings.TrimSpace(pos[1])
	}
	if filePath == "" {
		return errors.New("typography import-l10n requires --file <path> or a second positional file path")
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var res app.ImportTypographyL10nResult
	if rt.Remote != nil {
		raw, rErr := os.ReadFile(filePath) //nolint:gosec // G304: explicit CLI localization table argument
		if rErr != nil {
			return rErr
		}
		ep := fmt.Sprintf("/api/v1/workspaces/%s/typography/%s/import-l10n", url.PathEscape(ws), url.PathEscape(pos[0]))
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, ep, map[string]any{
			"filename":      filepath.Base(filePath),
			"contentBase64": base64.StdEncoding.EncodeToString(raw),
			"replace":       *replaceFlag,
		}, &res)
	} else {
		res, err = rt.App.ImportTypographyL10n(ctx, ws, pos[0], app.ImportTypographyL10nInput{
			Path:     filePath,
			Filename: filepath.Base(filePath),
			Replace:  *replaceFlag,
		})
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Imported %d locale(s) / %d key(s) into typography %s (audit=%v)\n",
		res.ImportedLocales, res.ImportedKeys, res.Detail.Spec.ID, res.Detail.Audit.Passed)
	return err
}

func (rt *Runtime) runTypographySubset(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("typography subset", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	applyFlag := fs.Bool("apply", false, "apply computed subset and atlas options to the typography spec")
	atlasModeFlag := fs.String("atlas-mode", "", "optional atlas mode to apply: sdf|msdf|mtsdf")
	multiPageFlag := fs.Bool("multi-page", false, "enable multi-page atlas splitting when --apply is set")
	maxAtlasFlag := fs.Int("max-atlas-size", 0, "optional max atlas page dimension (256..4096)")
	pos, err := requirePositionals(fs, args, 1, "typography subset requires <id>")
	if err != nil {
		return err
	}
	in := app.SubsetTypographyInput{
		Apply:     *applyFlag,
		AtlasMode: strings.TrimSpace(*atlasModeFlag),
	}
	body := map[string]any{"apply": in.Apply}
	if in.AtlasMode != "" {
		body["atlasMode"] = in.AtlasMode
	}
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "multi-page":
			v := *multiPageFlag
			in.MultiPage = &v
			body["multiPage"] = v
		case "max-atlas-size":
			v := *maxAtlasFlag
			in.MaxAtlasSize = &v
			body["maxAtlasSize"] = v
		}
	})
	ws := defaultWorkspaceArg(*wsFlag)
	var res app.SubsetTypographyResult
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/typography/%s/subset", url.PathEscape(ws), url.PathEscape(pos[0]))
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, ep, body, &res)
	} else {
		res, err = rt.App.ComputeTypographySubset(ctx, ws, pos[0], in)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Typography subset %s: %d/%d glyphs (reduction=%.1f%%, missing=%d, applied=%v)\n",
		res.Plan.TypographyID, res.Plan.SubsetGlyphCount, res.Plan.TotalFontGlyphs, res.Plan.ReductionPct,
		len(res.Plan.MissingRunes), res.Detail != nil)
	return err
}
