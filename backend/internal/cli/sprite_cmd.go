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
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
)

func (rt *Runtime) runSprite(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("sprite requires a subcommand: list|show|sample|import|adjust|mirror-row|audit|process|spritesheet|double-bg-matte|splice-row|audit-layers|audit-walk|run-recipe")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list":
		return rt.runSpriteList(ctx, rest)
	case "show":
		return rt.runSpriteShow(ctx, rest)
	case "sample":
		return rt.runSpriteSample(ctx, rest)
	case "import":
		return rt.runSpriteImport(ctx, rest)
	case "import-aseprite":
		return rt.runSpriteImportAseprite(ctx, rest)
	case "meta":
		return rt.runSpriteMeta(ctx, rest)
	case "adjust":
		return rt.runSpriteAdjust(ctx, rest)
	case "mirror-row":
		return rt.runSpriteMirrorRow(ctx, rest)
	case "audit":
		return rt.runSpriteAudit(ctx, rest)
	case "export":
		return rt.runSpriteExport(ctx, rest)
	case "pack":
		return rt.runSpritePack(ctx, rest)
	case "delete":
		return rt.runLabDelete(ctx, "sprite", rest)
	case "rename":
		return rt.runLabRename(ctx, "sprite", rest)
	case "duplicate":
		return rt.runLabDuplicate(ctx, "sprite", rest)
	case "tag":
		return rt.runLabTag(ctx, "sprite", rest)
	case "process":
		return rt.runSpriteStandaloneProcess(rest)
	case "spritesheet":
		return rt.runSpriteStandaloneSheet(rest)
	case "double-bg-matte":
		return rt.runSpriteStandaloneDoubleBg(rest)
	case "splice-row":
		return rt.runSpriteStandaloneSpliceRow(rest)
	case "audit-layers":
		return rt.runSpriteStandaloneAuditLayers(rest)
	case "audit-walk":
		return rt.runSpriteStandaloneAuditWalk(rest)
	case "run-recipe":
		return rt.runSpriteStandaloneRecipe(rest)
	default:
		return fmt.Errorf("unknown sprite subcommand %q", sub)
	}
}

func (rt *Runtime) runSpriteList(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("sprite list", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var items []app.SpriteSummary
	var err error
	if rt.Remote != nil {
		var resp struct {
			Sprites []app.SpriteSummary `json:"sprites"`
		}
		err = rt.Remote.DecodeJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/%s/sprites", url.PathEscape(ws)), nil, &resp)
		items = resp.Sprites
	} else {
		items, err = rt.App.ListSprites(ctx, ws)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"sprites": items})
	}
	for _, sp := range items {
		_, _ = fmt.Fprintf(rt.Stdout, "  %-20s %dx%d (%dx%d) layerAudit=%v  %s\n",
			sp.ID, sp.Cols, sp.Rows, sp.CellWidth, sp.CellHeight, sp.LayerAuditPassed, sp.StudioURL)
	}
	return nil
}

func (rt *Runtime) runSpriteShow(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("sprite show", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	pos, err := requirePositionals(fs, args, 1, "sprite show requires <id>")
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	if rt.Remote != nil {
		return rt.runRemoteSpriteDetail(ctx, http.MethodGet, fmt.Sprintf("/api/v1/workspaces/%s/sprites/%s", url.PathEscape(ws), url.PathEscape(pos[0])), nil, *jsonFlag, func(d remoteSpriteDetail) error {
			_, wErr := fmt.Fprintf(rt.Stdout, "Sprite %s (%dx%d, cell=%dx%d) — layerAudit=%v\nStudio: %s\n",
				d.ID, d.Meta.Cols, d.Meta.Rows, d.Meta.CellWidth, d.Meta.CellHeight, d.LayerAudit.Passed, d.StudioURL)
			return wErr
		})
	}
	detail, err := rt.App.GetSprite(ctx, ws, pos[0])
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Sprite %s (%dx%d, cell=%dx%d) — layerAudit=%v\nStudio: %s\n",
		detail.ID, detail.Meta.Cols, detail.Meta.Rows, detail.Meta.CellWidth, detail.Meta.CellHeight,
		detail.LayerAudit.Passed, detail.StudioURL)
	return err
}

func (rt *Runtime) runSpriteSample(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("sprite sample", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	idFlag := fs.String("id", "hero-sample", "sprite ID")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	if rt.Remote != nil {
		return rt.runRemoteSpriteDetail(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/sprites/import", url.PathEscape(ws)), map[string]any{
			"id":   *idFlag,
			"mode": "sample",
		}, *jsonFlag, func(d remoteSpriteDetail) error {
			_, wErr := fmt.Fprintf(rt.Stdout, "Created sample sprite %s -> %s (layerAudit=%v)\nStudio: %s\n",
				d.ID, d.FilePath, d.LayerAudit.Passed, d.StudioURL)
			return wErr
		})
	}
	detail, err := rt.App.CreateSampleSprite(ctx, ws, *idFlag)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Created sample sprite %s -> %s (layerAudit=%v)\nStudio: %s\n",
		detail.ID, detail.FilePath, detail.LayerAudit.Passed, detail.StudioURL)
	return err
}

func (rt *Runtime) runSpriteImport(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("sprite import", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	idFlag := fs.String("id", "", "sprite ID")
	modeFlag := fs.String("mode", "", "import mode: sample|raw|sprite|spritesheet|double_bg_matte")
	inputFlag := fs.String("input", "", "input PNG/JPEG path")
	blackFlag := fs.String("black", "", "black-background render path (double_bg_matte)")
	whiteFlag := fs.String("white", "", "white-background render path (double_bg_matte)")
	colsFlag := fs.Int("cols", 0, "spritesheet columns")
	rowsFlag := fs.Int("rows", 0, "spritesheet rows")
	heightFlag := fs.Int("target-height", 0, "target standing/sprite height in pixels")
	padFlag := fs.Int("pad", 0, "padding pixels")
	anchorFlag := fs.String("anchor-mode", "", "anchor mode: foot|center")
	keyColorFlag := fs.String("key-color", "", "chroma key color: green|magenta|none")
	keyLowFlag := fs.Float64("key-low", 0, "chroma key low threshold")
	keyHighFlag := fs.Float64("key-high", 0, "chroma key high threshold")
	bleedFlag := fs.Int("bleed", 2, "alpha bleed iterations")
	deliverFlag := fs.Bool("deliver", false, "create a clickable Studio delivery link")

	pos, err := splitFlagsAndPositionals(fs, args)
	if err != nil {
		return err
	}
	inPath := *inputFlag
	if inPath == "" && len(pos) > 0 {
		inPath = pos[0]
	}
	bleed := *bleedFlag
	in := app.ImportSpriteInput{
		ID:             *idFlag,
		Mode:           *modeFlag,
		Path:           inPath,
		BlackPath:      *blackFlag,
		WhitePath:      *whiteFlag,
		Cols:           *colsFlag,
		Rows:           *rowsFlag,
		TargetHeight:   *heightFlag,
		Pad:            *padFlag,
		AnchorMode:     *anchorFlag,
		KeyColor:       *keyColorFlag,
		KeyLow:         *keyLowFlag,
		KeyHigh:        *keyHighFlag,
		BleedPx:        &bleed,
		CreateDelivery: *deliverFlag,
	}
	ws := defaultWorkspaceArg(*wsFlag)
	if rt.Remote != nil {
		body, buildErr := buildRemoteImportSpriteBody(in)
		if buildErr != nil {
			return buildErr
		}
		return rt.runRemoteSpriteDetail(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/sprites/import", url.PathEscape(ws)), body, *jsonFlag, func(d remoteSpriteDetail) error {
			_, wErr := fmt.Fprintf(rt.Stdout, "Imported sprite %s -> %s (%dx%d, layerAudit=%v)\nStudio: %s\n",
				d.ID, d.FilePath, d.Meta.Cols, d.Meta.Rows, d.LayerAudit.Passed, d.StudioURL)
			return wErr
		})
	}
	detail, err := rt.App.ImportSprite(ctx, ws, in)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Imported sprite %s -> %s (%dx%d, layerAudit=%v)\nStudio: %s\n",
		detail.ID, detail.FilePath, detail.Meta.Cols, detail.Meta.Rows, detail.LayerAudit.Passed, detail.StudioURL)
	return err
}

func (rt *Runtime) runSpriteAdjust(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("sprite adjust", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	offsetsFlag := fs.String("offsets", "", `JSON map of "row:col":[dx,dy] frame nudges`)
	excludeFlag := fs.String("exclude", "", `comma-separated "row:col" frames to exclude`)
	bleedFlag := fs.Int("bleed", 2, "alpha bleed iterations")
	pos, err := requirePositionals(fs, args, 1, "sprite adjust requires <id>")
	if err != nil {
		return err
	}

	var offsets map[string][2]int
	if strings.TrimSpace(*offsetsFlag) != "" {
		if err := json.Unmarshal([]byte(*offsetsFlag), &offsets); err != nil {
			return fmt.Errorf("parse --offsets json: %w", err)
		}
	}
	var excluded []string
	if strings.TrimSpace(*excludeFlag) != "" {
		for _, tok := range strings.Split(*excludeFlag, ",") {
			if trimmed := strings.TrimSpace(tok); trimmed != "" {
				excluded = append(excluded, trimmed)
			}
		}
	}
	bleed := *bleedFlag
	ws := defaultWorkspaceArg(*wsFlag)
	if rt.Remote != nil {
		body := buildRemoteAdjustSpriteBody(offsets, excluded, bleed)
		return rt.runRemoteSpriteDetail(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/sprites/%s/adjust", url.PathEscape(ws), url.PathEscape(pos[0])), body, *jsonFlag, func(d remoteSpriteDetail) error {
			_, wErr := fmt.Fprintf(rt.Stdout, "Adjusted sprite %s (%dx%d, layerAudit=%v)\n",
				d.ID, d.Meta.Cols, d.Meta.Rows, d.LayerAudit.Passed)
			return wErr
		})
	}
	detail, err := rt.App.AdjustSprite(ctx, ws, pos[0], app.AdjustSpriteInput{
		Offsets:  offsets,
		Excluded: excluded,
		BleedPx:  &bleed,
	})
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Adjusted sprite %s (%dx%d, layerAudit=%v)\n",
		detail.ID, detail.Meta.Cols, detail.Meta.Rows, detail.LayerAudit.Passed)
	return err
}

func (rt *Runtime) runSpriteMirrorRow(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("sprite mirror-row", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	srcRowFlag := fs.Int("source-row", 0, "source row index (0-based)")
	targetRowFlag := fs.Int("target-row", -1, "optional target row index (default appends new row)")
	targetNameFlag := fs.String("target-name", "", "optional animation name for mirrored row")
	flipFlag := fs.String("flip", "horizontal", "flip mode: horizontal|vertical")
	bleedFlag := fs.Int("bleed", 2, "alpha bleed iterations")
	pos, err := requirePositionals(fs, args, 1, "sprite mirror-row requires <id>")
	if err != nil {
		return err
	}
	var targetRow *int
	if *targetRowFlag >= 0 {
		v := *targetRowFlag
		targetRow = &v
	}
	bleed := *bleedFlag
	ws := defaultWorkspaceArg(*wsFlag)
	if rt.Remote != nil {
		body := buildRemoteMirrorSpriteBody(*srcRowFlag, targetRow, *targetNameFlag, *flipFlag, bleed)
		return rt.runRemoteSpriteDetail(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/sprites/%s/mirror-row", url.PathEscape(ws), url.PathEscape(pos[0])), body, *jsonFlag, func(d remoteSpriteDetail) error {
			_, wErr := fmt.Fprintf(rt.Stdout, "Mirrored row %d on sprite %s (rows=%d)\n", *srcRowFlag, d.ID, d.Meta.Rows)
			return wErr
		})
	}
	detail, err := rt.App.MirrorSpriteRow(ctx, ws, pos[0], app.MirrorSpriteRowInput{
		SourceRow:  *srcRowFlag,
		TargetRow:  targetRow,
		TargetName: *targetNameFlag,
		FlipMode:   *flipFlag,
		BleedPx:    &bleed,
	})
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Mirrored row %d on sprite %s (rows=%d)\n", *srcRowFlag, detail.ID, detail.Meta.Rows)
	return err
}

func (rt *Runtime) runSpriteAudit(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("sprite audit", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	haloFlag := fs.Bool("check-dark-halo", false, "enforce strict S5 dark transparent halo check")
	walkRowFlag := fs.Int("walk-row", -1, "optional walk row index override")
	noWalkFlag := fs.Bool("no-walk", false, "skip walk-gait audit")
	noFailFlag := fs.Bool("no-fail", false, "exit 0 even when audit gates fail")
	pos, err := requirePositionals(fs, args, 1, "sprite audit requires <id>")
	if err != nil {
		return err
	}
	includeWalk := !*noWalkFlag
	var walkRow *int
	if *walkRowFlag >= 0 {
		v := *walkRowFlag
		walkRow = &v
	}
	ws := defaultWorkspaceArg(*wsFlag)
	var res app.SpriteAuditResult
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/sprites/%s/audit", url.PathEscape(ws), url.PathEscape(pos[0])), map[string]any{
			"checkDarkHalo": *haloFlag,
			"includeWalk":   includeWalk,
			"walkRow":       walkRow,
		}, &res)
	} else {
		res, err = rt.App.AuditSprite(ctx, ws, pos[0], app.AuditSpriteInput{
			CheckDarkHalo: *haloFlag,
			IncludeWalk:   &includeWalk,
			WalkRow:       walkRow,
		})
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		if err := writeJSON(rt.Stdout, res); err != nil {
			return err
		}
	} else {
		if _, err := fmt.Fprintf(rt.Stdout, "Sprite Audit %s: passed=%v (layerPassed=%v)\n",
			res.ID, res.Passed, res.LayerAudit.Passed); err != nil {
			return err
		}
	}
	return auditExitError(res.Passed, *noFailFlag, "sprite")
}

func (rt *Runtime) runSpriteExport(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("sprite export", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	targetFlag := fs.String("target", "godot", "comma-separated targets: godot|unity|texturepacker|all")
	outFlag := fs.String("out", "", "optional relative export directory")
	resPrefixFlag := fs.String("godot-res-prefix", "", "optional Godot res:// prefix")
	texFmtFlag := fs.String("texture-format", "png", "optional GPU texture format: png|webp|ktx2")
	texQualFlag := fs.Int("texture-quality", 85, "optional encoder quality for webp/ktx2")
	texLosslessFlag := fs.Bool("texture-lossless", false, "use lossless encoding for webp")
	ktx2ModeFlag := fs.String("ktx2-mode", "etc1s", "KTX2 mode: etc1s|uastc")
	deliverFlag := fs.Bool("deliver", false, "create a clickable Studio delivery link")
	pos, err := requirePositionals(fs, args, 1, "sprite export requires <id>")
	if err != nil {
		return err
	}
	targets := splitCSVTargets(*targetFlag, "godot")
	ws := defaultWorkspaceArg(*wsFlag)
	var res app.ExportSpriteResult
	if rt.Remote != nil {
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/workspaces/%s/sprites/%s/export", url.PathEscape(ws), url.PathEscape(pos[0])), map[string]any{
			"targets":         targets,
			"outDir":          *outFlag,
			"godotResPrefix":  *resPrefixFlag,
			"textureFormat":   *texFmtFlag,
			"textureQuality":  *texQualFlag,
			"textureLossless": *texLosslessFlag,
			"ktx2Mode":        *ktx2ModeFlag,
			"createDelivery":  *deliverFlag,
		}, &res)
	} else {
		res, err = rt.App.ExportSprite(ctx, ws, pos[0], app.ExportSpriteInput{
			Targets:         targets,
			OutDir:          *outFlag,
			GodotResPrefix:  *resPrefixFlag,
			TextureFormat:   *texFmtFlag,
			TextureQuality:  *texQualFlag,
			TextureLossless: *texLosslessFlag,
			KTX2Mode:        *ktx2ModeFlag,
			CreateDelivery:  *deliverFlag,
		})
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Exported %d sprite artifact(s) for %s\n", len(res.Artifacts), res.SpriteID)
	return err
}
