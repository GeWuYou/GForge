// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/domain/sprite"
	"github.com/GeWuYou/GForge/internal/store"
)

func (rt *Runtime) runSpriteImportAseprite(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("sprite import-aseprite", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	idFlag := fs.String("id", "", "output sprite ID")
	inputFlag := fs.String("input", "", "input .aseprite or .ase file path")
	bleedFlag := fs.Int("bleed", 0, "optional alpha bleed iterations")
	anchorFlag := fs.String("anchor-mode", "", "optional anchor mode: foot|center")
	deliverFlag := fs.Bool("deliver", false, "create a clickable Studio delivery link")
	pos, err := splitFlagsAndPositionals(fs, args)
	if err != nil {
		return err
	}
	inPath := strings.TrimSpace(*inputFlag)
	if inPath == "" && len(pos) > 0 {
		inPath = strings.TrimSpace(pos[0])
	}
	if inPath == "" {
		return errors.New("sprite import-aseprite requires <file.aseprite> or --input <path>")
	}

	bleed := *bleedFlag
	ws := defaultWorkspaceArg(*wsFlag)
	if rt.Remote != nil {
		// #nosec G304 -- explicit CLI argument for aseprite file upload.
		raw, rErr := os.ReadFile(inPath)
		if rErr != nil {
			return rErr
		}
		body := map[string]any{
			"id":             *idFlag,
			"filename":       filepath.Base(inPath),
			"dataBase64":     base64.StdEncoding.EncodeToString(raw),
			"bleedPx":        bleed,
			"createDelivery": *deliverFlag,
		}
		if strings.TrimSpace(*anchorFlag) != "" {
			body["anchorMode"] = strings.TrimSpace(*anchorFlag)
		}
		ep := fmt.Sprintf("/api/v1/workspaces/%s/sprites/import-aseprite", url.PathEscape(ws))
		return rt.runRemoteSpriteDetail(ctx, http.MethodPost, ep, body, *jsonFlag, func(d remoteSpriteDetail) error {
			_, wErr := fmt.Fprintf(rt.Stdout, "Imported Aseprite sprite %s -> %s (%dx%d, layerAudit=%v)\nStudio: %s\n",
				d.ID, d.FilePath, d.Meta.Cols, d.Meta.Rows, d.LayerAudit.Passed, d.StudioURL)
			return wErr
		})
	}

	detail, err := rt.App.ImportAsepriteSprite(ctx, ws, app.ImportAsepriteInput{
		ID:             *idFlag,
		Path:           inPath,
		BleedPx:        &bleed,
		AnchorMode:     *anchorFlag,
		CreateDelivery: *deliverFlag,
	})
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Imported Aseprite sprite %s -> %s (%dx%d, layerAudit=%v)\nStudio: %s\n",
		detail.ID, detail.FilePath, detail.Meta.Cols, detail.Meta.Rows, detail.LayerAudit.Passed, detail.StudioURL)
	return err
}

func (rt *Runtime) runSpriteMeta(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("sprite meta", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	anchorXFlag := fs.Float64("anchor-x", -1, "normalized pivot X ratio [0..1]")
	bottomPadFlag := fs.Float64("bottom-pad", -1, "bottom pad ratio >= 0")
	anchorModeFlag := fs.String("anchor-mode", "", "anchor mode: foot|center")
	fpsFlag := fs.Float64("fps", -1, "default playback FPS")
	hitboxesFlag := fs.String("hitboxes", "", "JSON array of hitbox regions")
	hurtboxesFlag := fs.String("hurtboxes", "", "JSON array of hurtbox regions")
	collidersFlag := fs.String("colliders", "", "JSON array of collider regions")
	durationsFlag := fs.String("frame-durations", "", `JSON map of "row:col":ms frame durations`)
	eventsFlag := fs.String("frame-events", "", `JSON array of frame events`)
	pos, err := requirePositionals(fs, args, 1, "sprite meta requires <id>")
	if err != nil {
		return err
	}

	in, body, err := buildSpriteMetaPatch(*anchorXFlag, *bottomPadFlag, *anchorModeFlag, *fpsFlag,
		*hitboxesFlag, *hurtboxesFlag, *collidersFlag, *durationsFlag, *eventsFlag)
	if err != nil {
		return err
	}
	ws := defaultWorkspaceArg(*wsFlag)
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/sprites/%s", url.PathEscape(ws), url.PathEscape(pos[0]))
		return rt.runRemoteSpriteDetail(ctx, http.MethodPatch, ep, body, *jsonFlag, func(d remoteSpriteDetail) error {
			_, wErr := fmt.Fprintf(rt.Stdout, "Updated sprite metadata for %s (%dx%d)\n", d.ID, d.Meta.Cols, d.Meta.Rows)
			return wErr
		})
	}
	detail, err := rt.App.UpdateSpriteMeta(ctx, ws, pos[0], in)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, detail)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Updated sprite metadata for %s (%dx%d, fps=%.2f, events=%d)\n",
		detail.ID, detail.Meta.Cols, detail.Meta.Rows, detail.Meta.FPS, len(detail.Meta.FrameEvents))
	return err
}

func buildSpriteMetaPatch(
	anchorX, bottomPad float64,
	anchorMode string,
	fps float64,
	hitboxesJSON, hurtboxesJSON, collidersJSON, durationsJSON, eventsJSON string,
) (app.UpdateSpriteMetaInput, map[string]any, error) {
	var in app.UpdateSpriteMetaInput
	body := make(map[string]any)
	if anchorX >= 0 {
		v := anchorX
		in.AnchorXRatio = &v
		body["anchorXRatio"] = v
	}
	if bottomPad >= 0 {
		v := bottomPad
		in.BottomPadRatio = &v
		body["bottomPadRatio"] = v
	}
	if am := strings.TrimSpace(anchorMode); am != "" {
		in.AnchorMode = am
		body["anchorMode"] = am
	}
	if fps >= 0 {
		v := fps
		in.FPS = &v
		body["fps"] = v
	}
	if strings.TrimSpace(hitboxesJSON) != "" {
		var boxes []sprite.BoxRegion
		if err := json.Unmarshal([]byte(hitboxesJSON), &boxes); err != nil {
			return in, nil, fmt.Errorf("parse --hitboxes json: %w", err)
		}
		in.Hitboxes = &boxes
		body["hitboxes"] = boxes
	}
	if strings.TrimSpace(hurtboxesJSON) != "" {
		var boxes []sprite.BoxRegion
		if err := json.Unmarshal([]byte(hurtboxesJSON), &boxes); err != nil {
			return in, nil, fmt.Errorf("parse --hurtboxes json: %w", err)
		}
		in.Hurtboxes = &boxes
		body["hurtboxes"] = boxes
	}
	if strings.TrimSpace(collidersJSON) != "" {
		var boxes []sprite.BoxRegion
		if err := json.Unmarshal([]byte(collidersJSON), &boxes); err != nil {
			return in, nil, fmt.Errorf("parse --colliders json: %w", err)
		}
		in.Colliders = &boxes
		body["colliders"] = boxes
	}
	if strings.TrimSpace(durationsJSON) != "" {
		var durs map[string]int
		if err := json.Unmarshal([]byte(durationsJSON), &durs); err != nil {
			return in, nil, fmt.Errorf("parse --frame-durations json: %w", err)
		}
		in.FrameDurationsMs = durs
		body["frameDurationsMs"] = durs
	}
	if strings.TrimSpace(eventsJSON) != "" {
		var evs []sprite.FrameEvent
		if err := json.Unmarshal([]byte(eventsJSON), &evs); err != nil {
			return in, nil, fmt.Errorf("parse --frame-events json: %w", err)
		}
		in.FrameEvents = &evs
		body["frameEvents"] = evs
	}
	return in, body, nil
}

func (rt *Runtime) runTexture(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("texture requires a subcommand: export")
	}
	switch args[0] {
	case "export":
		return rt.runTextureExport(ctx, args[1:])
	default:
		return fmt.Errorf("unknown texture subcommand %q (expected: export)", args[0])
	}
}

func (rt *Runtime) runTextureExport(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("texture export", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	spriteFlag := fs.String("sprite", "", "workspace sprite ID to transcode")
	inputFlag := fs.String("input", "", "workspace-relative PNG path to transcode")
	formatFlag := fs.String("format", "webp", "output format: png|webp|ktx2")
	qualityFlag := fs.Int("quality", 85, "encoder quality (1-100 for webp, 1-255 for ktx2)")
	losslessFlag := fs.Bool("lossless", false, "use lossless encoding for webp")
	ktx2ModeFlag := fs.String("ktx2-mode", "etc1s", "KTX2 encoding mode: etc1s|uastc")
	mipmapsFlag := fs.Bool("mipmaps", true, "generate/estimate mipmap chain")
	normalFlag := fs.Bool("normal-map", false, "enable normal-map encoding optimization")
	estimateFlag := fs.Bool("estimate-only", false, "report compression and VRAM savings without writing output")
	outFlag := fs.String("out", "", "optional relative export output directory")
	deliverFlag := fs.Bool("deliver", false, "create a clickable Studio delivery link")
	pos, err := splitFlagsAndPositionals(fs, args)
	if err != nil {
		return err
	}
	inPath := strings.TrimSpace(*inputFlag)
	spriteID := strings.TrimSpace(*spriteFlag)
	if spriteID == "" && inPath == "" && len(pos) > 0 {
		if strings.ContainsAny(pos[0], "/\\.") {
			inPath = pos[0]
		} else {
			spriteID = pos[0]
		}
	}
	mipmaps := *mipmapsFlag
	ws := defaultWorkspaceArg(*wsFlag)

	var res app.ExportTextureResult
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/textures/export", url.PathEscape(ws))
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, ep, map[string]any{
			"spriteId":       spriteID,
			"inputPath":      inPath,
			"format":         *formatFlag,
			"quality":        *qualityFlag,
			"lossless":       *losslessFlag,
			"ktx2Mode":       *ktx2ModeFlag,
			"mipmaps":        mipmaps,
			"normalMap":      *normalFlag,
			"estimateOnly":   *estimateFlag,
			"outDir":         *outFlag,
			"createDelivery": *deliverFlag,
		}, &res)
	} else {
		res, err = rt.App.ExportTexture(ctx, ws, app.ExportTextureInput{
			SpriteID:       spriteID,
			InputPath:      inPath,
			Format:         *formatFlag,
			Quality:        *qualityFlag,
			Lossless:       *losslessFlag,
			KTX2Mode:       *ktx2ModeFlag,
			Mipmaps:        &mipmaps,
			NormalMap:      *normalFlag,
			EstimateOnly:   *estimateFlag,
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
	_, err = fmt.Fprintf(rt.Stdout, "Texture %s (%s via %s): %dx%d diskSavings=%.1f%% vramSavings=%.1f%%\n",
		res.AssetID, res.Format, res.ToolUsed, res.Estimate.Width, res.Estimate.Height,
		res.Estimate.DiskSavingsPct, res.Estimate.VRAMSavingsPct)
	return err
}

func (rt *Runtime) runTagBatch(ctx context.Context, args []string) error {
	fs, jsonFlag := newFlagSet("tag batch", rt.JSONOut)
	wsFlag := fs.String("workspace", "", "workspace slug or path")
	fileFlag := fs.String("file", "", "optional JSON file with {mode, tags, collection, items}")
	targetsFlag := fs.String("targets", "", "comma-separated domain:id pairs (e.g. sprite:hero,audio:sfx)")
	tagsFlag := fs.String("tags", "", "comma-separated tags to apply")
	modeFlag := fs.String("mode", app.BatchTagModeReplace, "tag update mode: replace|add|remove")
	colFlag := fs.String("collection", "", "optional collection name")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}

	in, err := parseTagBatchInput(*fileFlag, *targetsFlag, *tagsFlag, *modeFlag, *colFlag)
	if err != nil {
		return err
	}
	if len(in.Items) == 0 {
		return errors.New("tag batch requires --file <path> or --targets <domain:id,...>")
	}

	ws := defaultWorkspaceArg(*wsFlag)
	var saved []store.AssetTagsRecord
	if rt.Remote != nil {
		ep := fmt.Sprintf("/api/v1/workspaces/%s/reviews/batch-tags", url.PathEscape(ws))
		var resp struct {
			Items []store.AssetTagsRecord `json:"items"`
		}
		err = rt.Remote.DecodeJSON(ctx, http.MethodPost, ep, map[string]any{
			"mode":       in.Mode,
			"tags":       in.Tags,
			"collection": in.Collection,
			"items":      in.Items,
		}, &resp)
		saved = resp.Items
	} else {
		saved, err = rt.App.BatchSetAssetTags(ctx, ws, in)
	}
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"items": saved})
	}
	_, err = fmt.Fprintf(rt.Stdout, "Updated tags for %d asset(s).\n", len(saved))
	return err
}

func parseTagBatchInput(filePath, targetsCSV, tagsCSV, mode, collection string) (app.BatchSetAssetTagsInput, error) {
	if p := strings.TrimSpace(filePath); p != "" {
		// #nosec G304 -- explicit CLI --file argument.
		raw, err := os.ReadFile(p)
		if err != nil {
			return app.BatchSetAssetTagsInput{}, err
		}
		var in app.BatchSetAssetTagsInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return app.BatchSetAssetTagsInput{}, fmt.Errorf("parse batch tag file: %w", err)
		}
		return in, nil
	}
	in := app.BatchSetAssetTagsInput{
		Mode: mode,
		Tags: splitCSV(tagsCSV),
	}
	if c := strings.TrimSpace(collection); c != "" {
		in.Collection = &c
	}
	for _, tok := range splitCSV(targetsCSV) {
		dom, tid, ok := strings.Cut(tok, ":")
		if !ok || strings.TrimSpace(dom) == "" || strings.TrimSpace(tid) == "" {
			return app.BatchSetAssetTagsInput{}, fmt.Errorf("invalid --targets entry %q (expected domain:id)", tok)
		}
		in.Items = append(in.Items, app.BatchTagItem{Domain: strings.TrimSpace(dom), TargetID: strings.TrimSpace(tid)})
	}
	return in, nil
}
