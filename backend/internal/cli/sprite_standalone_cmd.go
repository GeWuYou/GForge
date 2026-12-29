// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // support JPEG standalone inputs
	_ "image/png"  // support PNG standalone inputs
	"os"
	"path/filepath"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain/sprite"
)

func (rt *Runtime) runSpriteStandaloneProcess(args []string) error {
	fs, jsonFlag := newFlagSet("sprite process", rt.JSONOut)
	heightFlag := fs.Int("target-height", 128, "target height in pixels")
	padFlag := fs.Int("pad", 4, "padding in pixels")
	keyColorFlag := fs.String("key-color", sprite.KeyColorGreen, "chroma key color: green|magenta")
	keyLowFlag := fs.Float64("key-low", 28.0, "chroma key low threshold")
	keyHighFlag := fs.Float64("key-high", 95.0, "chroma key high threshold")
	bleedFlag := fs.Int("bleed", 2, "alpha bleed iterations")
	pos, err := requirePositionals(fs, args, 2, "sprite process requires <input.png> <output.png>")
	if err != nil {
		return err
	}
	img, err := readStandaloneImage(pos[0])
	if err != nil {
		return err
	}
	out, err := sprite.ProcessSprite(img, sprite.ProcessSpriteOptions{
		TargetHeight:    *heightFlag,
		Pad:             *padFlag,
		KeyLow:          *keyLowFlag,
		KeyHigh:         *keyHighFlag,
		DespillStrength: 1.0,
		KeyColor:        *keyColorFlag,
		BleedPx:         *bleedFlag,
	})
	if err != nil {
		return err
	}
	if err := writeStandalonePNG(pos[1], out); err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{
			"output": pos[1],
			"size":   []int{out.Bounds().Dx(), out.Bounds().Dy()},
		})
	}
	_, err = fmt.Fprintf(rt.Stdout, "Processed sprite -> %s (%dx%d)\n", pos[1], out.Bounds().Dx(), out.Bounds().Dy())
	return err
}

func (rt *Runtime) runSpriteStandaloneSheet(args []string) error {
	fs, jsonFlag := newFlagSet("sprite spritesheet", rt.JSONOut)
	metaFlag := fs.String("meta", "", "output .sheet.json path (default <output>.sheet.json)")
	colsFlag := fs.Int("cols", 4, "grid columns")
	rowsFlag := fs.Int("rows", 4, "grid rows")
	heightFlag := fs.Int("target-height", 144, "target standing height in pixels")
	anchorFlag := fs.String("anchor-mode", sprite.AnchorModeFoot, "anchor mode: foot|center")
	keyColorFlag := fs.String("key-color", sprite.KeyColorGreen, "chroma key color: green|magenta")
	keyLowFlag := fs.Float64("key-low", 34.0, "chroma key low threshold")
	keyHighFlag := fs.Float64("key-high", 96.0, "chroma key high threshold")
	bleedFlag := fs.Int("bleed", 2, "alpha bleed iterations")
	pos, err := requirePositionals(fs, args, 2, "sprite spritesheet requires <input.png> <output.png>")
	if err != nil {
		return err
	}
	img, err := readStandaloneImage(pos[0])
	if err != nil {
		return err
	}
	opts := sprite.DefaultProcessSheetOptions()
	opts.Cols = *colsFlag
	opts.Rows = *rowsFlag
	opts.TargetStandingHeight = *heightFlag
	opts.AnchorMode = *anchorFlag
	opts.KeyColor = *keyColorFlag
	opts.KeyLow = *keyLowFlag
	opts.KeyHigh = *keyHighFlag
	opts.BleedPx = *bleedFlag

	sheet, meta, err := sprite.ProcessSpritesheet(img, opts)
	if err != nil {
		return err
	}
	metaPath := *metaFlag
	if metaPath == "" {
		metaPath = defaultSheetMetaPath(pos[1])
	}
	if err := writeStandalonePNG(pos[1], sheet); err != nil {
		return err
	}
	if err := writeStandaloneMeta(metaPath, meta); err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"output": pos[1], "metaPath": metaPath, "meta": meta})
	}
	_, err = fmt.Fprintf(rt.Stdout, "Processed spritesheet -> %s (%dx%d cells=%dx%d)\n",
		pos[1], meta.Cols, meta.Rows, meta.CellWidth, meta.CellHeight)
	return err
}

func (rt *Runtime) runSpriteStandaloneDoubleBg(args []string) error {
	fs, jsonFlag := newFlagSet("sprite double-bg-matte", rt.JSONOut)
	blackFlag := fs.String("black", "", "black-background render path")
	whiteFlag := fs.String("white", "", "white-background render path")
	outFlag := fs.String("output", "", "output transparent PNG path")
	tolFlag := fs.Float64("tolerance", 50.0, "background tolerance")
	contrastFlag := fs.Float64("edge-contrast", 50.0, "edge contrast")
	erodeFlag := fs.Int("erode-passes", 0, "frontier erode passes")
	bleedFlag := fs.Int("bleed", 2, "alpha bleed iterations")
	cropFlag := fs.Bool("crop-tight", false, "tightly crop transparent border")
	padFlag := fs.Int("pad", 0, "padding after tight crop")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	if *blackFlag == "" || *whiteFlag == "" || *outFlag == "" {
		return errors.New("sprite double-bg-matte requires --black, --white, and --output")
	}
	bImg, err := readStandaloneImage(*blackFlag)
	if err != nil {
		return err
	}
	wImg, err := readStandaloneImage(*whiteFlag)
	if err != nil {
		return err
	}
	out, err := sprite.DoubleBackgroundMatte(bImg, wImg, sprite.DoubleBgMatteOptions{
		Tolerance:           *tolFlag,
		EdgeContrast:        *contrastFlag,
		FrontierErodePasses: *erodeFlag,
		BleedPx:             *bleedFlag,
		CropTight:           *cropFlag,
		Pad:                 *padFlag,
	})
	if err != nil {
		return err
	}
	if err := writeStandalonePNG(*outFlag, out); err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"output": *outFlag, "size": []int{out.Bounds().Dx(), out.Bounds().Dy()}})
	}
	_, err = fmt.Fprintf(rt.Stdout, "Matted sprite -> %s (%dx%d)\n", *outFlag, out.Bounds().Dx(), out.Bounds().Dy())
	return err
}

func (rt *Runtime) runSpriteStandaloneSpliceRow(args []string) error {
	fs, jsonFlag := newFlagSet("sprite splice-row", rt.JSONOut)
	baseFlag := fs.String("base", "", "base spritesheet PNG path")
	baseMetaFlag := fs.String("base-meta", "", "base .sheet.json path")
	stripFlag := fs.String("strip", "", "replacement row strip PNG path")
	outFlag := fs.String("output", "", "output spliced PNG path")
	outMetaFlag := fs.String("out-meta", "", "output .sheet.json path")
	rowIdxFlag := fs.Int("row-index", 1, "row index to replace")
	stripColsFlag := fs.Int("strip-cols", 4, "strip grid columns")
	stripRowsFlag := fs.Int("strip-rows", 2, "strip grid rows")
	scaleRefFlag := fs.String("scale-ref", sprite.ScaleRefAuto, "scale reference: auto|bbox|body")
	keyColorFlag := fs.String("key-color", sprite.KeyColorGreen, "chroma key color: green|magenta")
	bleedFlag := fs.Int("bleed", 2, "alpha bleed iterations")
	if _, err := splitFlagsAndPositionals(fs, args); err != nil {
		return err
	}
	if *baseFlag == "" || *stripFlag == "" || *outFlag == "" {
		return errors.New("sprite splice-row requires --base, --strip, and --output")
	}
	baseImg, err := readStandaloneImage(*baseFlag)
	if err != nil {
		return err
	}
	bmPath := *baseMetaFlag
	if bmPath == "" {
		bmPath = defaultSheetMetaPath(*baseFlag)
	}
	baseMeta, err := readStandaloneMeta(bmPath)
	if err != nil {
		return err
	}
	stripImg, err := readStandaloneImage(*stripFlag)
	if err != nil {
		return err
	}
	opts := sprite.DefaultSpliceRowOptions()
	opts.RowIndex = *rowIdxFlag
	opts.StripCols = *stripColsFlag
	opts.StripRows = *stripRowsFlag
	opts.StripScaleRef = *scaleRefFlag
	opts.KeyColor = *keyColorFlag
	opts.BleedPx = *bleedFlag

	sheet, meta, err := sprite.SpliceSpritesheetRow(baseImg, baseMeta, stripImg, opts)
	if err != nil {
		return err
	}
	omPath := *outMetaFlag
	if omPath == "" {
		omPath = defaultSheetMetaPath(*outFlag)
	}
	if err := writeStandalonePNG(*outFlag, sheet); err != nil {
		return err
	}
	if err := writeStandaloneMeta(omPath, meta); err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, map[string]any{"output": *outFlag, "metaPath": omPath, "meta": meta})
	}
	_, err = fmt.Fprintf(rt.Stdout, "Spliced row %d -> %s (%dx%d)\n", *rowIdxFlag, *outFlag, meta.Cols, meta.Rows)
	return err
}

func (rt *Runtime) runSpriteStandaloneAuditLayers(args []string) error {
	fs, jsonFlag := newFlagSet("sprite audit-layers", rt.JSONOut)
	refFlag := fs.String("reference", "", "optional reference PNG path for S1 reference mode")
	maxBlackFlag := fs.Int("max-black-core", 0, "max S1 black core pixels")
	maxOrphanFlag := fs.Int("max-orphan-px", 40, "max S2 orphan speck pixels")
	minCutFlag := fs.Int("min-straight-cut", 28, "min S3 interior straight cut run length")
	haloFlag := fs.Bool("check-dark-halo", false, "fail on S5 dark transparent halo pixels")
	noFailFlag := fs.Bool("no-fail", false, "exit 0 even when audit gates fail")
	pos, err := requirePositionals(fs, args, 1, "sprite audit-layers requires <input.png>")
	if err != nil {
		return err
	}
	img, err := readStandaloneImage(pos[0])
	if err != nil {
		return err
	}
	var refImg image.Image
	if *refFlag != "" {
		refImg, err = readStandaloneImage(*refFlag)
		if err != nil {
			return err
		}
	}
	opts := sprite.DefaultLayerAuditOptions()
	opts.MaxBlackCore = *maxBlackFlag
	opts.MaxOrphanPx = *maxOrphanFlag
	opts.MinStraightCut = *minCutFlag
	opts.CheckDarkHalo = *haloFlag
	report, err := sprite.AuditLayerIntegrity(img, refImg, opts)
	if err != nil {
		return err
	}
	if *jsonFlag {
		if err := writeJSON(rt.Stdout, report); err != nil {
			return err
		}
	} else {
		if _, err := fmt.Fprintf(rt.Stdout, "Layer Audit %s: passed=%v (S1=%d, S2=%d, S3=%d, S5=%d)\n",
			pos[0], report.Passed, report.S1BlackCorePx, report.S2OrphanPx, report.S3StraightCutCount, report.S5DarkHaloPx); err != nil {
			return err
		}
	}
	return auditExitError(report.Passed, *noFailFlag, "sprite layer")
}

func (rt *Runtime) runSpriteStandaloneAuditWalk(args []string) error {
	fs, jsonFlag := newFlagSet("sprite audit-walk", rt.JSONOut)
	metaFlag := fs.String("meta", "", "companion .sheet.json path")
	rowIdxFlag := fs.Int("row-index", 1, "walk row index")
	noFailFlag := fs.Bool("no-fail", false, "exit 0 even when audit gates fail")
	pos, err := requirePositionals(fs, args, 1, "sprite audit-walk requires <sheet.png>")
	if err != nil {
		return err
	}
	img, err := readStandaloneImage(pos[0])
	if err != nil {
		return err
	}
	mPath := *metaFlag
	if mPath == "" {
		mPath = defaultSheetMetaPath(pos[0])
	}
	meta, err := readStandaloneMeta(mPath)
	if err != nil {
		return err
	}
	opts := sprite.DefaultWalkGaitOptions()
	opts.RowIndex = *rowIdxFlag
	report := sprite.AuditWalkGait(img, meta, opts)
	if *jsonFlag {
		if err := writeJSON(rt.Stdout, report); err != nil {
			return err
		}
	} else {
		if _, err := fmt.Fprintf(rt.Stdout, "Walk Audit %s (row=%d): passed=%v jitter=%.2fpx spanRange=%dpx\n",
			pos[0], report.RowIndex, report.Passed, report.TorsoJitterPx, report.LegSpanRangePx); err != nil {
			return err
		}
	}
	return auditExitError(report.Passed, *noFailFlag, "sprite walk")
}

func (rt *Runtime) runSpriteStandaloneRecipe(args []string) error {
	fs, jsonFlag := newFlagSet("sprite run-recipe", rt.JSONOut)
	inputFlag := fs.String("input", "", "optional input image path override")
	outDirFlag := fs.String("output-dir", "", "optional output directory override")
	pos, err := requirePositionals(fs, args, 1, "sprite run-recipe requires <recipe.json>")
	if err != nil {
		return err
	}
	res, err := sprite.RunRecipe(pos[0], *inputFlag, *outDirFlag)
	if err != nil {
		return err
	}
	if *jsonFlag {
		return writeJSON(rt.Stdout, res)
	}
	_, err = fmt.Fprintf(rt.Stdout, "Executed recipe %s (%d step(s)) -> %s\n", res.Recipe, len(res.Steps), res.FinalPNG)
	return err
}

func readStandaloneImage(path string) (image.Image, error) {
	raw, err := os.ReadFile(filepath.Clean(path)) //nolint:gosec // G304: explicit standalone CLI input path
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	return img, nil
}

func writeStandalonePNG(path string, img image.Image) error {
	data, err := sprite.EncodePNG(img)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func readStandaloneMeta(path string) (sprite.SheetMeta, error) {
	raw, err := os.ReadFile(filepath.Clean(path)) //nolint:gosec // G304: explicit standalone CLI meta path
	if err != nil {
		return sprite.SheetMeta{}, err
	}
	var meta sprite.SheetMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return sprite.SheetMeta{}, fmt.Errorf("parse %s: %w", path, err)
	}
	return meta, nil
}

func writeStandaloneMeta(path string, meta sprite.SheetMeta) error {
	raw, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o600)
}

func defaultSheetMetaPath(pngPath string) string {
	ext := filepath.Ext(pngPath)
	return strings.TrimSuffix(pngPath, ext) + ".sheet.json"
}
