// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func fillRect(img *image.NRGBA, x0, y0, x1, y1 int, c color.NRGBA) {
	b := img.Bounds()
	x0 = max(b.Min.X, x0)
	y0 = max(b.Min.Y, y0)
	x1 = min(b.Max.X-1, x1)
	y1 = min(b.Max.Y-1, y1)
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
}

func fillSolid(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	fillRect(img, 0, 0, w-1, h-1, c)
	return img
}

func fillTrapezoid(img *image.NRGBA, xTopL, xTopR, yTop, xBotL, xBotR, yBot int, c color.NRGBA) {
	if yBot <= yTop {
		return
	}
	span := float64(yBot - yTop)
	for y := yTop; y <= yBot; y++ {
		t := float64(y-yTop) / span
		xl := int(math.Round(float64(xTopL)*(1-t) + float64(xBotL)*t))
		xr := int(math.Round(float64(xTopR)*(1-t) + float64(xBotR)*t))
		if xl > xr {
			xl, xr = xr, xl
		}
		fillRect(img, xl, y, xr, y, c)
	}
}

func absDiffInt(a, b int) int {
	if a < b {
		return b - a
	}
	return a - b
}

func TestChromaKeyAndDespillGreenAndMagenta(t *testing.T) {
	green := fillSolid(60, 60, color.NRGBA{R: 0, G: 255, B: 0, A: 255})
	fillRect(green, 15, 15, 35, 35, color.NRGBA{R: 28, G: 36, B: 48, A: 255})
	fillRect(green, 20, 20, 30, 30, color.NRGBA{R: 0, G: 240, B: 255, A: 255})

	rgba := ChromaKeyAndDespill(green, 28.0, 95.0, 1.0, KeyColorGreen)
	if got := rgba.NRGBAAt(2, 2).A; got != 0 {
		t.Fatalf("expected green screen alpha=0, got %d", got)
	}
	if got := rgba.NRGBAAt(20, 20).A; got != 255 {
		t.Fatalf("expected cyan corner alpha=255, got %d", got)
	}
	cyanPx := rgba.NRGBAAt(25, 25)
	if cyanPx.A != 255 || cyanPx.B <= 230 {
		t.Fatalf("expected cyan glow preserved, got %+v", cyanPx)
	}

	magenta := fillSolid(50, 50, color.NRGBA{R: 255, G: 0, B: 255, A: 255})
	fillRect(magenta, 15, 15, 35, 35, color.NRGBA{R: 0, G: 224, B: 85, A: 255})
	mRGBA := ChromaKeyAndDespill(magenta, 28.0, 95.0, 1.0, KeyColorMagenta)
	if got := mRGBA.NRGBAAt(2, 2).A; got != 0 {
		t.Fatalf("expected magenta screen alpha=0, got %d", got)
	}
	wantGreen := color.NRGBA{R: 0, G: 224, B: 85, A: 255}
	if got := mRGBA.NRGBAAt(25, 25); got != wantGreen {
		t.Fatalf("expected green subject %+v preserved under magenta key, got %+v", wantGreen, got)
	}
}

func TestAlphaBleedEliminatesDarkHalo(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	img.SetNRGBA(5, 5, color.NRGBA{R: 200, G: 100, B: 50, A: 255})

	bled := AlphaBleed(img, 1)
	if got := bled.NRGBAAt(5, 5); got != (color.NRGBA{R: 200, G: 100, B: 50, A: 255}) {
		t.Fatalf("center pixel mutated: %+v", got)
	}
	if got := bled.NRGBAAt(4, 5); got != (color.NRGBA{R: 200, G: 100, B: 50, A: 0}) {
		t.Fatalf("expected bled neighbor (200,100,50,0), got %+v", got)
	}
	if got := bled.NRGBAAt(0, 0); got != (color.NRGBA{R: 0, G: 0, B: 0, A: 0}) {
		t.Fatalf("distant transparent pixel should remain zero, got %+v", got)
	}

	opts := DefaultLayerAuditOptions()
	opts.CheckDarkHalo = true
	rep, err := AuditLayerIntegrity(bled, nil, opts)
	if err != nil {
		t.Fatalf("audit error: %v", err)
	}
	if rep.S5DarkHaloPx != 0 {
		t.Fatalf("expected S5=0 after alpha bleed, got %d", rep.S5DarkHaloPx)
	}
}

func TestDoubleBackgroundMatteRecoversAlphaAndRGB(t *testing.T) {
	black := fillSolid(40, 40, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
	white := fillSolid(40, 40, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	opaque := color.NRGBA{R: 200, G: 120, B: 40, A: 255}
	fillRect(black, 8, 8, 18, 18, opaque)
	fillRect(white, 8, 8, 18, 18, opaque)

	a := 128.0 / 255.0
	overB := color.NRGBA{
		R: uint8(math.Round(0 * a)),
		G: uint8(math.Round(220 * a)),
		B: uint8(math.Round(240 * a)),
		A: 255,
	}
	overW := color.NRGBA{
		R: uint8(math.Round(0*a + 255*(1-a))),
		G: uint8(math.Round(220*a + 255*(1-a))),
		B: uint8(math.Round(240*a + 255*(1-a))),
		A: 255,
	}
	fillRect(black, 20, 8, 30, 18, overB)
	fillRect(white, 20, 8, 30, 18, overW)

	matted, err := DoubleBackgroundMatte(black, white, DoubleBgMatteOptions{
		Tolerance:    50,
		EdgeContrast: 50,
		BleedPx:      0,
	})
	if err != nil {
		t.Fatalf("double background matte failed: %v", err)
	}
	if got := matted.NRGBAAt(2, 2).A; got != 0 {
		t.Fatalf("expected bg alpha=0, got %d", got)
	}
	if got := matted.NRGBAAt(12, 12); got != opaque {
		t.Fatalf("expected opaque body %+v, got %+v", opaque, got)
	}
	glow := matted.NRGBAAt(25, 12)
	if absDiffInt(int(glow.A), 128) > 2 || absDiffInt(int(glow.R), 0) > 3 ||
		absDiffInt(int(glow.G), 220) > 3 || absDiffInt(int(glow.B), 240) > 3 {
		t.Fatalf("unexpected translucent recovery: %+v", glow)
	}

	eroded, err := DoubleBackgroundMatte(black, white, DoubleBgMatteOptions{
		Tolerance:           50,
		EdgeContrast:        50,
		FrontierErodePasses: 2,
		BleedPx:             2,
	})
	if err != nil {
		t.Fatalf("eroded matte failed: %v", err)
	}
	if eroded.NRGBAAt(8, 12).A == 255 {
		t.Fatalf("expected eroded frontier alpha < 255, got %d", eroded.NRGBAAt(8, 12).A)
	}
	if eroded.NRGBAAt(13, 13).A != 255 {
		t.Fatalf("expected interior alpha=255, got %d", eroded.NRGBAAt(13, 13).A)
	}
}

func TestProcessSpriteAndRecolorFaction(t *testing.T) {
	raw := fillSolid(100, 100, color.NRGBA{R: 0, G: 255, B: 0, A: 255})
	fillRect(raw, 25, 20, 75, 80, color.NRGBA{R: 40, G: 52, B: 68, A: 255})
	fillRect(raw, 40, 30, 60, 45, color.NRGBA{R: 0, G: 235, B: 250, A: 255})

	opts := DefaultProcessSpriteOptions()
	opts.TargetHeight = 64
	opts.Pad = 4
	out, err := ProcessSprite(raw, opts)
	if err != nil {
		t.Fatalf("ProcessSprite failed: %v", err)
	}
	if out.Bounds().Dy() != 72 {
		t.Fatalf("expected height 64+2*4=72, got %d", out.Bounds().Dy())
	}

	recolored := RecolorFaction(out, [3]uint8{255, 64, 96})
	cx, cy := out.Bounds().Dx()/2, out.Bounds().Dy()/3
	px := recolored.NRGBAAt(cx, cy)
	if px.A != 255 || px.R <= px.G {
		t.Fatalf("expected cyan visor remapped toward red/pink team color, got %+v", px)
	}
}

func TestProcessSpritesheetFootCenterAndTorsoAlignment(t *testing.T) {
	raw := fillSolid(400, 400, color.NRGBA{R: 0, G: 255, B: 0, A: 255})
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			cx, cy := 50+c*100, 50+r*100
			if r < 3 {
				fillRect(raw, cx-8, cy-26, cx+8, cy+6, color.NRGBA{R: 32, G: 42, B: 54, A: 255})
				fillRect(raw, cx+2, cy-22, cx+8, cy-16, color.NRGBA{R: 0, G: 240, B: 255, A: 255})
				if r == 1 && c == 0 {
					fillRect(raw, cx-24, cy+6, cx+6, cy+28, color.NRGBA{R: 32, G: 42, B: 54, A: 255})
				} else if r == 1 && c == 2 {
					fillRect(raw, cx-4, cy+6, cx+26, cy+28, color.NRGBA{R: 32, G: 42, B: 54, A: 255})
				} else {
					fillRect(raw, cx-6, cy+6, cx+6, cy+28, color.NRGBA{R: 32, G: 42, B: 54, A: 255})
				}
			} else {
				fillRect(raw, cx-24, cy+10, cx+24, cy+28, color.NRGBA{R: 32, G: 42, B: 54, A: 255})
			}
		}
	}

	footOpts := DefaultProcessSheetOptions()
	footOpts.TargetStandingHeight = 100
	sheetFoot, metaFoot, err := ProcessSpritesheet(raw, footOpts)
	if err != nil {
		t.Fatalf("ProcessSpritesheet foot failed: %v", err)
	}
	if metaFoot.Cols != 4 || metaFoot.Rows != 4 || metaFoot.BottomPadRatio <= 0 {
		t.Fatalf("unexpected foot meta: %+v", metaFoot)
	}
	if sheetFoot.Bounds().Dx() != metaFoot.CellWidth*4 || sheetFoot.Bounds().Dy() != metaFoot.CellHeight*4 {
		t.Fatalf("sheet size mismatch: %v vs meta %+v", sheetFoot.Bounds(), metaFoot)
	}
	if jitter := MeasureRowTorsoJitter(sheetFoot, metaFoot, 1); jitter > 1.5 {
		t.Fatalf("expected torso jitter <= 1.5, got %.2f", jitter)
	}

	centerOpts := footOpts
	centerOpts.AnchorMode = AnchorModeCenter
	_, metaCenter, err := ProcessSpritesheet(raw, centerOpts)
	if err != nil {
		t.Fatalf("ProcessSpritesheet center failed: %v", err)
	}
	if metaCenter.BottomPadRatio != 0 || metaCenter.AnchorMode != AnchorModeCenter {
		t.Fatalf("unexpected center meta: %+v", metaCenter)
	}
}

func TestSpliceSpritesheetRowWalkAndAttackBodyRef(t *testing.T) {
	baseRaw := fillSolid(400, 400, color.NRGBA{R: 0, G: 255, B: 0, A: 255})
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			cx, cy := 50+c*100, 50+r*100
			col := color.NRGBA{R: 32, G: 42, B: 54, A: 255}
			if r == 0 {
				col = color.NRGBA{R: 220, G: 40, B: 40, A: 255}
			}
			fillRect(baseRaw, cx-10, cy-28, cx+10, cy+28, col)
		}
	}
	sheetOpts := DefaultProcessSheetOptions()
	sheetOpts.TargetStandingHeight = 100
	baseSheet, baseMeta, err := ProcessSpritesheet(baseRaw, sheetOpts)
	if err != nil {
		t.Fatalf("base ProcessSpritesheet failed: %v", err)
	}

	// 4x2 (8-frame) alternating walk strip.
	strip := fillSolid(400, 200, color.NRGBA{R: 0, G: 255, B: 0, A: 255})
	for idx := 0; idx < 8; idx++ {
		sr, sc := idx/4, idx%4
		cx, cy := 50+sc*100, 50+sr*100
		fillRect(strip, cx-8, cy-28, cx+8, cy+6, color.NRGBA{R: 32, G: 42, B: 54, A: 255})
		switch idx {
		case 0, 4:
			fillTrapezoid(strip, cx-4, cx+2, cy+6, cx-22, cx-12, cy+28, color.NRGBA{R: 32, G: 42, B: 54, A: 255})
			fillTrapezoid(strip, cx-2, cx+2, cy+6, cx+12, cx+22, cy+28, color.NRGBA{R: 45, G: 58, B: 72, A: 255})
		case 1, 5:
			fillTrapezoid(strip, cx-4, cx+2, cy+6, cx-14, cx-6, cy+28, color.NRGBA{R: 32, G: 42, B: 54, A: 255})
			fillTrapezoid(strip, cx-2, cx+2, cy+6, cx+6, cx+14, cy+26, color.NRGBA{R: 45, G: 58, B: 72, A: 255})
		case 2, 6:
			fillRect(strip, cx-5, cy+6, cx+5, cy+28, color.NRGBA{R: 32, G: 42, B: 54, A: 255})
		default:
			fillTrapezoid(strip, cx-4, cx+2, cy+6, cx-15, cx-7, cy+28, color.NRGBA{R: 32, G: 42, B: 54, A: 255})
			fillTrapezoid(strip, cx-2, cx+2, cy+6, cx+7, cx+15, cy+28, color.NRGBA{R: 45, G: 58, B: 72, A: 255})
		}
	}

	spliced, meta, err := SpliceSpritesheetRow(baseSheet, baseMeta, strip, DefaultSpliceRowOptions())
	if err != nil {
		t.Fatalf("SpliceSpritesheetRow walk failed: %v", err)
	}
	if meta.Cols != 8 || meta.Rows != 4 || len(meta.RowFrames) != 4 || meta.RowFrames[1] != 8 || meta.RowFrames[0] != 4 {
		t.Fatalf("unexpected spliced meta: %+v", meta)
	}
	gait := AuditWalkGait(spliced, meta, DefaultWalkGaitOptions())
	if !gait.Passed {
		t.Fatalf("expected spliced walk row to pass AuditWalkGait, failures=%v", gait.Failures)
	}

	// 3x2 attack strip with thin overhead weapon spike should preserve core body height.
	atk := fillSolid(300, 200, color.NRGBA{R: 0, G: 255, B: 0, A: 255})
	for idx := 0; idx < 6; idx++ {
		sr, sc := idx/3, idx%3
		cx, cy := 50+sc*100, 60+sr*100
		fillRect(atk, cx-10, cy-28, cx+10, cy+28, color.NRGBA{R: 32, G: 42, B: 54, A: 255})
		fillRect(atk, cx+4, cy-48, cx+7, cy-20, color.NRGBA{R: 0, G: 240, B: 255, A: 255})
	}
	atkOpts := DefaultSpliceRowOptions()
	atkOpts.RowIndex = 2
	atkOpts.StripCols = 3
	atkOpts.StripRows = 2
	atkSheet, atkMeta, err := SpliceSpritesheetRow(baseSheet, baseMeta, atk, atkOpts)
	if err != nil {
		t.Fatalf("SpliceSpritesheetRow attack failed: %v", err)
	}
	atkCell := cropNRGBA(atkSheet, image.Rect(0, 2*atkMeta.CellHeight, atkMeta.CellWidth, 3*atkMeta.CellHeight))
	if coreH := EstimateCoreBodyHeight(atkCell); coreH < 85 {
		t.Fatalf("expected core body height >= 85 despite overhead weapon, got %d", coreH)
	}
}

func TestMirrorSpritesheetRowPreservesAsymmetricAnchor(t *testing.T) {
	cw, ch := 60, 40
	meta := SheetMeta{
		Cols:           3,
		Rows:           2,
		CellWidth:      cw,
		CellHeight:     ch,
		RowFrames:      []int{2, 3},
		AnchorXRatio:   0.4,
		BottomPadRatio: 0.1,
		AnchorMode:     AnchorModeFoot,
		Animations:     map[string]int{"idle": 0, "walk_right": 1},
	}
	sheet := image.NewNRGBA(image.Rect(0, 0, cw*3, ch*2))
	for c := 0; c < 2; c++ {
		fillRect(sheet, c*cw+20, 10, c*cw+28, 34, color.NRGBA{R: 90, G: 100, B: 110, A: 255})
	}
	for c := 0; c < 3; c++ {
		fillRect(sheet, c*cw+22, ch+10, c*cw+26, ch+34, color.NRGBA{R: 120, G: 140, B: 160, A: 255})
		fillRect(sheet, c*cw+34, ch+16, c*cw+40, ch+20, color.NRGBA{R: 240, G: 60, B: 60, A: 255})
	}

	mirrored, outMeta, err := MirrorSpritesheetRow(sheet, meta, MirrorRowOptions{
		SourceRow:  1,
		TargetName: "walk_left",
		FlipMode:   FlipModeHorizontal,
		BleedPx:    0,
	})
	if err != nil {
		t.Fatalf("MirrorSpritesheetRow failed: %v", err)
	}
	if outMeta.Rows != 3 || outMeta.Animations["walk_left"] != 2 || len(outMeta.RowFrames) != 3 || outMeta.RowFrames[2] != 3 {
		t.Fatalf("unexpected mirrored meta: %+v", outMeta)
	}
	cell := cropNRGBA(mirrored, image.Rect(0, 2*ch, cw, 3*ch))
	if cell.NRGBAAt(24, 20).A != 255 {
		t.Fatalf("expected torso pivot at x=24 preserved, got %+v", cell.NRGBAAt(24, 20))
	}
	if cell.NRGBAAt(11, 18).R <= 200 {
		t.Fatalf("expected red weapon mirrored to left side x=11, got %+v", cell.NRGBAAt(11, 18))
	}
	if cell.NRGBAAt(37, 18).A != 0 {
		t.Fatalf("expected original right weapon position x=37 empty, got %+v", cell.NRGBAAt(37, 18))
	}
}

func TestPackFramesAndApplyFrameAdjustments(t *testing.T) {
	frames := make([]image.Image, 3)
	for i := 0; i < 3; i++ {
		im := fillSolid(64, 64, color.NRGBA{R: 0, G: 255, B: 0, A: 255})
		fillRect(im, 20+i, 12, 42+i, 54, color.NRGBA{R: 40 + uint8(i*50), G: 60, B: 90, A: 255})
		frames[i] = im
	}

	opts := DefaultPackFramesOptions()
	opts.TargetStandingHeight = 64
	opts.ChromaKey = KeyColorGreen
	opts.RowName = "slash"
	sheet, meta, err := PackFrames(frames, opts)
	if err != nil {
		t.Fatalf("PackFrames failed: %v", err)
	}
	if meta.Cols != 3 || meta.Rows != 1 || meta.Animations["slash"] != 0 {
		t.Fatalf("unexpected packed meta: %+v", meta)
	}
	if sheet.Bounds().Dx() != meta.CellWidth*3 || sheet.Bounds().Dy() != meta.CellHeight || sheet.NRGBAAt(0, 0).A != 0 {
		t.Fatalf("unexpected packed sheet bounds/bg: %v corner=%+v", sheet.Bounds(), sheet.NRGBAAt(0, 0))
	}

	// Build 2-row sheet and test ApplyFrameAdjustments (nudge + exclude + bleed).
	twoRow := image.NewNRGBA(image.Rect(0, 0, 120, 80))
	for r := 0; r < 2; r++ {
		for c := 0; c < 3; c++ {
			fillRect(twoRow, c*40+15, r*40+15, c*40+25, r*40+25, color.NRGBA{R: 80 + uint8(c*40), G: 130, B: 190, A: 255})
		}
	}
	baseMeta := SheetMeta{Cols: 3, Rows: 2, CellWidth: 40, CellHeight: 40}
	adj, adjMeta, err := ApplyFrameAdjustments(
		twoRow,
		baseMeta,
		map[string][2]int{"0:0": {5, -3}},
		[]string{"0:1"},
		2,
	)
	if err != nil {
		t.Fatalf("ApplyFrameAdjustments failed: %v", err)
	}
	if adjMeta.Cols != 3 || len(adjMeta.RowFrames) != 2 || adjMeta.RowFrames[0] != 2 || adjMeta.RowFrames[1] != 3 {
		t.Fatalf("unexpected adjusted meta: %+v", adjMeta)
	}
	// Frame 0:0 nudged by (+5, -3): old rect [15..25, 15..25] -> [20..30, 12..22].
	if adj.NRGBAAt(28, 13).A != 255 || adj.NRGBAAt(16, 24).A != 0 {
		t.Fatalf("nudge offset not applied cleanly: (28,13)=%+v (16,24)=%+v", adj.NRGBAAt(28, 13), adj.NRGBAAt(16, 24))
	}
	// Row 0 col 1 should now contain original col 2 (R=160).
	if got := adj.NRGBAAt(40+20, 20).R; got != 160 {
		t.Fatalf("expected excluded frame 0:1 compacted so col 1 has R=160, got %d", got)
	}
	// Re-applied alpha bleed should keep S5 == 0.
	strict := DefaultLayerAuditOptions()
	strict.CheckDarkHalo = true
	rep, err := AuditLayerIntegrity(adj, nil, strict)
	if err != nil {
		t.Fatalf("audit failed: %v", err)
	}
	if rep.S5DarkHaloPx != 0 {
		t.Fatalf("expected S5=0 after ApplyFrameAdjustments bleed, got %d", rep.S5DarkHaloPx)
	}
}

func TestRunRecipeChainedPipeline(t *testing.T) {
	tmp := t.TempDir()
	raw := fillSolid(200, 200, color.NRGBA{R: 0, G: 255, B: 0, A: 255})
	for r := 0; r < 2; r++ {
		for c := 0; c < 2; c++ {
			cx, cy := 50+c*100, 50+r*100
			fillEllipse(raw, float64(cx), float64(cy), 14, 24, color.NRGBA{R: 40, G: 55, B: 70, A: 255})
			fillEllipse(raw, float64(cx+8), float64(cy-8), 6, 4, color.NRGBA{R: 0, G: 240, B: 255, A: 255})
		}
	}
	rawPath := filepath.Join(tmp, "raw.png")
	if err := writePNGFile(rawPath, raw); err != nil {
		t.Fatalf("write raw png: %v", err)
	}

	srcRow := 1
	recipe := Recipe{
		Schema: 1,
		Steps: []RecipeStep{
			{
				Op:           "spritesheet",
				TargetHeight: 64,
				Cols:         2,
				Rows:         2,
				AnchorMode:   AnchorModeFoot,
				KeyColor:     KeyColorGreen,
				Output:       "base.png",
			},
			{
				Op:         "mirror_row",
				SourceRow:  &srcRow,
				TargetName: "walk_left",
				Output:     "final.png",
			},
			{
				Op:            "audit_layers",
				CheckDarkHalo: true,
				Strict:        true,
			},
		},
	}
	recipeBytes, err := json.MarshalIndent(recipe, "", "  ")
	if err != nil {
		t.Fatalf("marshal recipe: %v", err)
	}
	recipePath := filepath.Join(tmp, "recipe.json")
	if err := os.WriteFile(recipePath, recipeBytes, 0o600); err != nil {
		t.Fatalf("write recipe: %v", err)
	}

	outDir := filepath.Join(tmp, "out")
	res, err := RunRecipe(recipePath, rawPath, outDir)
	if err != nil {
		t.Fatalf("RunRecipe failed: %v", err)
	}
	if len(res.Steps) != 3 {
		t.Fatalf("expected 3 step receipts, got %d", len(res.Steps))
	}
	finalMeta, err := readMetaFile(filepath.Join(outDir, "final.sheet.json"))
	if err != nil {
		t.Fatalf("read final meta: %v", err)
	}
	if finalMeta.Rows != 3 || finalMeta.Animations["walk_left"] != 2 {
		t.Fatalf("unexpected final meta: %+v", finalMeta)
	}
}

func TestSpriteSheetSchemaFilesIdenticalAndValidJSON(t *testing.T) {
	rootSchema, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "schemas", "sprite-sheet.v1.schema.json"))
	if err != nil {
		t.Fatalf("read root schema: %v", err)
	}
	embedSchema, err := os.ReadFile(filepath.Join("..", "..", "schemas", "files", "sprite-sheet.v1.schema.json"))
	if err != nil {
		t.Fatalf("read embedded schema: %v", err)
	}
	if !bytes.Equal(rootSchema, embedSchema) {
		t.Fatalf("root and embedded sprite-sheet.v1.schema.json differ")
	}
	var parsed map[string]any
	if err := json.Unmarshal(rootSchema, &parsed); err != nil {
		t.Fatalf("invalid schema JSON: %v", err)
	}
}
