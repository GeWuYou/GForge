// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
)

type recipeRunner struct {
	baseDir     string
	outDir      string
	currentPNG  string
	currentMeta string
}

// RunRecipe executes a declarative schema-1 JSON post-processing recipe sequentially.
func RunRecipe(recipePath, inputOverride, outputDir string) (RecipeResult, error) {
	absRecipe, err := filepath.Abs(recipePath)
	if err != nil {
		return RecipeResult{}, fmt.Errorf("resolve recipe path: %w", err)
	}
	raw, err := readFileClean(absRecipe)
	if err != nil {
		return RecipeResult{}, fmt.Errorf("read recipe: %w", err)
	}
	var recipe Recipe
	if err := json.Unmarshal(raw, &recipe); err != nil {
		return RecipeResult{}, fmt.Errorf("parse recipe json: %w", err)
	}
	if len(recipe.Steps) == 0 {
		return RecipeResult{}, fmt.Errorf("recipe %s must declare a non-empty 'steps' array", recipePath)
	}

	baseDir := filepath.Dir(absRecipe)
	outDir := baseDir
	if outputDir != "" {
		outDir, err = filepath.Abs(outputDir)
		if err != nil {
			return RecipeResult{}, fmt.Errorf("resolve output dir: %w", err)
		}
	}
	if err := os.MkdirAll(outDir, 0o750); err != nil {
		return RecipeResult{}, fmt.Errorf("create output dir: %w", err)
	}

	runner := &recipeRunner{baseDir: baseDir, outDir: outDir}
	if inputOverride != "" {
		absIn, err := filepath.Abs(inputOverride)
		if err != nil {
			return RecipeResult{}, fmt.Errorf("resolve input override: %w", err)
		}
		runner.currentPNG = absIn
	}

	receipts := make([]RecipeReceipt, 0, len(recipe.Steps))
	for idx, step := range recipe.Steps {
		if step.Op == "" {
			return RecipeResult{}, fmt.Errorf("step %d in %s missing required 'op'", idx, recipePath)
		}
		rec, err := runner.runStep(idx, step)
		if err != nil {
			return RecipeResult{}, err
		}
		receipts = append(receipts, rec)
	}
	return RecipeResult{
		Recipe:    recipePath,
		Steps:     receipts,
		FinalPNG:  runner.currentPNG,
		FinalMeta: runner.currentMeta,
	}, nil
}

func (r *recipeRunner) runStep(idx int, step RecipeStep) (RecipeReceipt, error) {
	switch step.Op {
	case "chroma_key":
		return r.stepChromaKey(idx, step)
	case "double_bg_matte":
		return r.stepDoubleBgMatte(idx, step)
	case "spritesheet":
		return r.stepSpritesheet(idx, step)
	case "splice_row":
		return r.stepSpliceRow(idx, step)
	case "mirror_row":
		return r.stepMirrorRow(idx, step)
	case "audit_walk":
		return r.stepAuditWalk(idx, step)
	case "audit_layers":
		return r.stepAuditLayers(idx, step)
	default:
		return RecipeReceipt{}, fmt.Errorf("unsupported recipe step op: %q", step.Op)
	}
}

func (r *recipeRunner) stepChromaKey(idx int, step RecipeStep) (RecipeReceipt, error) {
	src, err := r.resolveIn(step.Input, r.currentPNG)
	if err != nil {
		return RecipeReceipt{}, err
	}
	dst := r.resolveOut(step.Output, fmt.Sprintf("step_%d_keyed.png", idx))
	img, err := readPNGFile(src)
	if err != nil {
		return RecipeReceipt{}, err
	}
	keyLow := derefFloat(step.KeyLow, 28.0)
	keyHigh := derefFloat(step.KeyHigh, 95.0)
	keyColor := defaultStr(step.KeyColor, KeyColorGreen)
	bleed := derefInt(step.BleedPx, 2)

	rgba := ChromaKeyAndDespill(img, keyLow, keyHigh, 1.0, keyColor)
	rgba = RemoveIsolatedCornerWatermark(rgba, 0.08)
	rgba = AlphaBleed(rgba, bleed)
	if err := writePNGFile(dst, rgba); err != nil {
		return RecipeReceipt{}, err
	}
	r.currentPNG = dst
	return RecipeReceipt{
		Step:   idx,
		Op:     step.Op,
		Output: dst,
		Size:   []int{rgba.Bounds().Dx(), rgba.Bounds().Dy()},
	}, nil
}

func (r *recipeRunner) stepDoubleBgMatte(idx int, step RecipeStep) (RecipeReceipt, error) {
	blackP, err := r.resolveIn(step.Black, "")
	if err != nil {
		return RecipeReceipt{}, err
	}
	whiteP, err := r.resolveIn(step.White, "")
	if err != nil {
		return RecipeReceipt{}, err
	}
	dst := r.resolveOut(step.Output, fmt.Sprintf("step_%d_matted.png", idx))
	blackImg, err := readPNGFile(blackP)
	if err != nil {
		return RecipeReceipt{}, err
	}
	whiteImg, err := readPNGFile(whiteP)
	if err != nil {
		return RecipeReceipt{}, err
	}
	opts := DoubleBgMatteOptions{
		Tolerance:           derefFloat(step.Tolerance, 50.0),
		EdgeContrast:        derefFloat(step.EdgeContrast, 50.0),
		FrontierErodePasses: step.ErodePasses,
		BleedPx:             derefInt(step.BleedPx, 2),
		CropTight:           step.CropTight,
		Pad:                 step.Pad,
	}
	out, err := DoubleBackgroundMatte(blackImg, whiteImg, opts)
	if err != nil {
		return RecipeReceipt{}, err
	}
	if err := writePNGFile(dst, out); err != nil {
		return RecipeReceipt{}, err
	}
	r.currentPNG = dst
	return RecipeReceipt{
		Step:   idx,
		Op:     step.Op,
		Output: dst,
		Size:   []int{out.Bounds().Dx(), out.Bounds().Dy()},
	}, nil
}

func (r *recipeRunner) stepSpritesheet(idx int, step RecipeStep) (RecipeReceipt, error) {
	src, err := r.resolveIn(step.Input, r.currentPNG)
	if err != nil {
		return RecipeReceipt{}, err
	}
	dst := r.resolveOut(step.Output, fmt.Sprintf("step_%d_sheet.png", idx))
	dstMeta := r.resolveOut(step.Meta, withSheetSuffix(dst))
	img, err := readPNGFile(src)
	if err != nil {
		return RecipeReceipt{}, err
	}
	opts := DefaultProcessSheetOptions()
	if step.TargetHeight > 0 {
		opts.TargetStandingHeight = step.TargetHeight
	}
	if step.Cols > 0 {
		opts.Cols = step.Cols
	}
	if step.Rows > 0 {
		opts.Rows = step.Rows
	}
	if step.AnchorMode != "" {
		opts.AnchorMode = step.AnchorMode
	}
	opts.KeyLow = derefFloat(step.KeyLow, 34.0)
	opts.KeyHigh = derefFloat(step.KeyHigh, 96.0)
	opts.KeyColor = defaultStr(step.KeyColor, KeyColorGreen)
	opts.BleedPx = derefInt(step.BleedPx, 2)

	sheet, meta, err := ProcessSpritesheet(img, opts)
	if err != nil {
		return RecipeReceipt{}, err
	}
	if err := r.saveSheetState(dst, dstMeta, sheet, meta); err != nil {
		return RecipeReceipt{}, err
	}
	return RecipeReceipt{
		Step:   idx,
		Op:     step.Op,
		Output: dst,
		Meta:   dstMeta,
		Size:   []int{sheet.Bounds().Dx(), sheet.Bounds().Dy()},
	}, nil
}

func (r *recipeRunner) stepSpliceRow(idx int, step RecipeStep) (RecipeReceipt, error) {
	baseImg, baseMeta, err := r.loadSheetAndMeta(step.BaseSheet, step.BaseMeta)
	if err != nil {
		return RecipeReceipt{}, err
	}
	stripP, err := r.resolveIn(step.Strip, "")
	if err != nil {
		return RecipeReceipt{}, err
	}
	stripImg, err := readPNGFile(stripP)
	if err != nil {
		return RecipeReceipt{}, err
	}
	dst := r.resolveOut(step.Output, fmt.Sprintf("step_%d_spliced.png", idx))
	dstMeta := r.resolveOut(step.Meta, withSheetSuffix(dst))

	opts := DefaultSpliceRowOptions()
	opts.RowIndex = derefInt(step.RowIndex, 1)
	if step.StripCols > 0 {
		opts.StripCols = step.StripCols
	}
	if step.StripRows > 0 {
		opts.StripRows = step.StripRows
	}
	opts.StripScaleRef = defaultStr(step.StripScaleRef, ScaleRefAuto)
	opts.KeyColor = defaultStr(step.KeyColor, KeyColorGreen)
	opts.BleedPx = derefInt(step.BleedPx, 2)

	sheet, meta, err := SpliceSpritesheetRow(baseImg, baseMeta, stripImg, opts)
	if err != nil {
		return RecipeReceipt{}, err
	}
	if err := r.saveSheetState(dst, dstMeta, sheet, meta); err != nil {
		return RecipeReceipt{}, err
	}
	return RecipeReceipt{
		Step:   idx,
		Op:     step.Op,
		Output: dst,
		Meta:   dstMeta,
		Size:   []int{sheet.Bounds().Dx(), sheet.Bounds().Dy()},
	}, nil
}

func (r *recipeRunner) stepMirrorRow(idx int, step RecipeStep) (RecipeReceipt, error) {
	if step.SourceRow == nil {
		return RecipeReceipt{}, fmt.Errorf("mirror_row step %d requires 'source_row'", idx)
	}
	sheetImg, meta, err := r.loadSheetAndMeta(step.Sheet, step.Meta)
	if err != nil {
		return RecipeReceipt{}, err
	}
	dst := r.resolveOut(step.Output, fmt.Sprintf("step_%d_mirrored.png", idx))
	dstMeta := r.resolveOut(step.OutMeta, withSheetSuffix(dst))

	opts := MirrorRowOptions{
		SourceRow:  *step.SourceRow,
		TargetRow:  step.TargetRow,
		TargetName: step.TargetName,
		FlipMode:   defaultStr(step.FlipMode, FlipModeHorizontal),
		BleedPx:    derefInt(step.BleedPx, 2),
	}
	sheet, outMeta, err := MirrorSpritesheetRow(sheetImg, meta, opts)
	if err != nil {
		return RecipeReceipt{}, err
	}
	if err := r.saveSheetState(dst, dstMeta, sheet, outMeta); err != nil {
		return RecipeReceipt{}, err
	}
	return RecipeReceipt{
		Step:   idx,
		Op:     step.Op,
		Output: dst,
		Meta:   dstMeta,
		Rows:   outMeta.Rows,
	}, nil
}

func (r *recipeRunner) stepAuditWalk(idx int, step RecipeStep) (RecipeReceipt, error) {
	sheetImg, meta, err := r.loadSheetAndMeta(step.Sheet, step.Meta)
	if err != nil {
		return RecipeReceipt{}, err
	}
	opts := DefaultWalkGaitOptions()
	opts.RowIndex = derefInt(step.RowIndex, 1)
	res := AuditWalkGait(sheetImg, meta, opts)
	passed := res.Passed
	rec := RecipeReceipt{Step: idx, Op: step.Op, Passed: &passed, Failures: res.Failures}
	if step.Strict && !res.Passed {
		return rec, fmt.Errorf("recipe audit_walk failed: %v", res.Failures)
	}
	return rec, nil
}

func (r *recipeRunner) loadSheetAndMeta(sheetSpec, metaSpec string) (*image.NRGBA, SheetMeta, error) {
	src, err := r.resolveIn(sheetSpec, r.currentPNG)
	if err != nil {
		return nil, SheetMeta{}, err
	}
	srcM, err := r.resolveIn(metaSpec, defaultStr(r.currentMeta, withSheetSuffix(src)))
	if err != nil {
		return nil, SheetMeta{}, err
	}
	sheetImg, err := readPNGFile(src)
	if err != nil {
		return nil, SheetMeta{}, err
	}
	meta, err := readMetaFile(srcM)
	if err != nil {
		return nil, SheetMeta{}, err
	}
	return sheetImg, meta, nil
}

func (r *recipeRunner) saveSheetState(dst, dstMeta string, sheet image.Image, meta SheetMeta) error {
	if err := writePNGFile(dst, sheet); err != nil {
		return err
	}
	if err := writeMetaFile(dstMeta, meta); err != nil {
		return err
	}
	r.currentPNG, r.currentMeta = dst, dstMeta
	return nil
}

func (r *recipeRunner) stepAuditLayers(idx int, step RecipeStep) (RecipeReceipt, error) {
	inSpec := step.Sheet
	if inSpec == "" {
		inSpec = step.Input
	}
	src, err := r.resolveIn(inSpec, r.currentPNG)
	if err != nil {
		return RecipeReceipt{}, err
	}
	img, err := readPNGFile(src)
	if err != nil {
		return RecipeReceipt{}, err
	}
	var refImg image.Image
	if step.Reference != "" {
		refPath, err := r.resolveIn(step.Reference, "")
		if err != nil {
			return RecipeReceipt{}, err
		}
		refImg, err = readPNGFile(refPath)
		if err != nil {
			return RecipeReceipt{}, err
		}
	}
	opts := DefaultLayerAuditOptions()
	opts.CheckDarkHalo = step.CheckDarkHalo
	res, err := AuditLayerIntegrity(img, refImg, opts)
	if err != nil {
		return RecipeReceipt{}, err
	}
	passed := res.Passed
	rec := RecipeReceipt{Step: idx, Op: step.Op, Passed: &passed, Failures: res.Failures}
	if step.Strict && !res.Passed {
		return rec, fmt.Errorf("recipe audit_layers failed: %v", res.Failures)
	}
	return rec, nil
}

func (r *recipeRunner) resolveIn(rawP, fallback string) (string, error) {
	if rawP != "" {
		if filepath.IsAbs(rawP) {
			return filepath.Clean(rawP), nil
		}
		candOut := filepath.Join(r.outDir, rawP)
		if _, err := os.Stat(candOut); err == nil {
			return candOut, nil
		}
		return filepath.Join(r.baseDir, rawP), nil
	}
	if fallback != "" {
		return fallback, nil
	}
	return "", fmt.Errorf("missing input path for recipe step")
}

func (r *recipeRunner) resolveOut(rawP, defaultName string) string {
	target := rawP
	if target == "" {
		target = defaultName
	}
	if filepath.IsAbs(target) {
		return filepath.Clean(target)
	}
	return filepath.Join(r.outDir, target)
}

func withSheetSuffix(p string) string {
	ext := filepath.Ext(p)
	return strings.TrimSuffix(p, ext) + ".sheet.json"
}

func readFileClean(path string) ([]byte, error) {
	return os.ReadFile(filepath.Clean(path)) //nolint:gosec // Recipe runner reads user-specified local asset paths.
}

func readPNGFile(path string) (*image.NRGBA, error) {
	raw, err := readFileClean(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return DecodePNG(raw)
}

func writeFileSafe(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("mkdir %s: %w", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

func writePNGFile(path string, img image.Image) error {
	data, err := EncodePNG(img)
	if err != nil {
		return err
	}
	return writeFileSafe(path, data)
}

func readMetaFile(path string) (SheetMeta, error) {
	raw, err := readFileClean(path)
	if err != nil {
		return SheetMeta{}, fmt.Errorf("read meta %s: %w", path, err)
	}
	var meta SheetMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return SheetMeta{}, fmt.Errorf("parse meta %s: %w", path, err)
	}
	return meta, nil
}

func writeMetaFile(path string, meta SheetMeta) error {
	raw, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal meta: %w", err)
	}
	return writeFileSafe(path, append(raw, '\n'))
}

func derefFloat(p *float64, fallback float64) float64 {
	if p != nil {
		return *p
	}
	return fallback
}

func derefInt(p *int, fallback int) int {
	if p != nil {
		return *p
	}
	return fallback
}

func defaultStr(s, fallback string) string {
	if s != "" {
		return s
	}
	return fallback
}
