// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

func makeCleanOrganicSprite(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	cx := float64(size) * 0.5
	cy := float64(size) * 0.5
	fillEllipse(img, cx, cy, float64(size)*0.26, float64(size)*0.32, color.NRGBA{R: 72, G: 118, B: 168, A: 255})
	fillEllipse(img, cx, cy-float64(size)*0.06, float64(size)*0.16, float64(size)*0.16, color.NRGBA{R: 180, G: 210, B: 235, A: 255})
	return img
}

func containsSubstring(list []string, sub string) bool {
	for _, s := range list {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func TestAuditLayerIntegrityCleanAndS5AdvisoryVsStrict(t *testing.T) {
	raw := makeCleanOrganicSprite(100)

	// Without bleed: advisory only by default.
	adv, err := AuditLayerIntegrity(raw, nil, DefaultLayerAuditOptions())
	if err != nil {
		t.Fatalf("advisory audit error: %v", err)
	}
	if !adv.Passed || adv.S5DarkHaloPx == 0 || len(adv.Advisories) != 1 {
		t.Fatalf("expected advisory pass with S5>0, got %+v", adv)
	}

	// With CheckDarkHalo strict: fails.
	strictOpts := DefaultLayerAuditOptions()
	strictOpts.CheckDarkHalo = true
	strict, err := AuditLayerIntegrity(raw, nil, strictOpts)
	if err != nil {
		t.Fatalf("strict audit error: %v", err)
	}
	if strict.Passed || !containsSubstring(strict.Failures, "S5") {
		t.Fatalf("expected strict S5 failure, got %+v", strict)
	}

	// After AlphaBleed: passes all gates with S1=S2=S3=S5=0.
	bled := AlphaBleed(raw, 2)
	clean, err := AuditLayerIntegrity(bled, nil, strictOpts)
	if err != nil {
		t.Fatalf("clean audit error: %v", err)
	}
	if !clean.Passed || clean.S1BlackCorePx != 0 || clean.S2OrphanPx != 0 ||
		clean.S3StraightCutCount != 0 || clean.S5DarkHaloPx != 0 {
		t.Fatalf("expected clean strict pass, got %+v", clean)
	}
}

func TestAuditLayerIntegrityS1StandaloneAndReference(t *testing.T) {
	master := makeCleanOrganicSprite(100)
	corrupted := ToNRGBA(master)
	for y := 40; y < 50; y++ {
		corrupted.SetNRGBA(50, y, color.NRGBA{R: 0, G: 0, B: 0, A: 120})
	}
	corrupted = AlphaBleed(corrupted, 2)

	standalone, err := AuditLayerIntegrity(corrupted, nil, DefaultLayerAuditOptions())
	if err != nil {
		t.Fatalf("standalone audit error: %v", err)
	}
	if standalone.Passed || standalone.S1Mode != "standalone" || standalone.S1BlackCorePx != 10 {
		t.Fatalf("expected standalone S1=10 failure, got %+v", standalone)
	}

	withRef, err := AuditLayerIntegrity(corrupted, master, DefaultLayerAuditOptions())
	if err != nil {
		t.Fatalf("reference audit error: %v", err)
	}
	if withRef.Passed || withRef.S1Mode != "reference" || withRef.S1BlackCorePx != 10 {
		t.Fatalf("expected reference S1=10 failure, got %+v", withRef)
	}

	// Intentional opaque black outline (alpha=255) must not false-positive in standalone mode.
	outlined := ToNRGBA(master)
	for y := 40; y < 50; y++ {
		outlined.SetNRGBA(50, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
	}
	outlined = AlphaBleed(outlined, 2)
	okRep, err := AuditLayerIntegrity(outlined, nil, DefaultLayerAuditOptions())
	if err != nil {
		t.Fatalf("outlined audit error: %v", err)
	}
	if !okRep.Passed || okRep.S1BlackCorePx != 0 {
		t.Fatalf("opaque outline should pass standalone S1, got %+v", okRep)
	}

	// Dimension mismatch with reference must return an error.
	if _, err := AuditLayerIntegrity(master, makeCleanOrganicSprite(50), DefaultLayerAuditOptions()); err == nil {
		t.Fatalf("expected dimension mismatch error")
	}
}

func TestAuditLayerIntegrityS2OrphanSpecks(t *testing.T) {
	img := AlphaBleed(makeCleanOrganicSprite(120), 2)
	for i := 0; i < 15; i++ {
		sx := 4 + (i%5)*6
		sy := 4 + (i/5)*6
		fillRect(img, sx, sy, sx+1, sy+1, color.NRGBA{R: 150, G: 180, B: 210, A: 255})
	}
	rep, err := AuditLayerIntegrity(img, nil, DefaultLayerAuditOptions())
	if err != nil {
		t.Fatalf("S2 audit error: %v", err)
	}
	if rep.Passed || rep.S2OrphanComponents != 15 || rep.S2OrphanPx != 60 || !containsSubstring(rep.Failures, "S2") {
		t.Fatalf("expected S2 orphan failure (15 comps, 60px), got %+v", rep)
	}
}

func TestAuditLayerIntegrityS3StraightCutVsCanvasBorder(t *testing.T) {
	cutImg := makeCleanOrganicSprite(100)
	for y := 24; y < 56; y++ {
		for x := 51; x < 100; x++ {
			cutImg.SetNRGBA(x, y, color.NRGBA{})
		}
	}
	cutImg = AlphaBleed(cutImg, 2)
	cutRep, err := AuditLayerIntegrity(cutImg, nil, DefaultLayerAuditOptions())
	if err != nil {
		t.Fatalf("S3 cut audit error: %v", err)
	}
	if cutRep.Passed || cutRep.S3StraightCutCount < 1 || cutRep.S3MaxStraightCutPx < 32 || !containsSubstring(cutRep.Failures, "S3") {
		t.Fatalf("expected S3 straight cut failure >= 32px, got %+v", cutRep)
	}

	// Intentional canvas-border crop extending flush to bottom border should pass with S3 == 0.
	borderImg := image.NewNRGBA(image.Rect(0, 0, 100, 100))
	fillEllipse(borderImg, 50, 88, 38, 40, color.NRGBA{R: 90, G: 140, B: 185, A: 255})
	borderImg = AlphaBleed(borderImg, 2)
	borderRep, err := AuditLayerIntegrity(borderImg, nil, DefaultLayerAuditOptions())
	if err != nil {
		t.Fatalf("S3 border audit error: %v", err)
	}
	if !borderRep.Passed || borderRep.S3StraightCutCount != 0 {
		t.Fatalf("canvas border crop should not trigger S3, got %+v", borderRep)
	}
}

func TestSampleSpriteSheetPassesStrictLayerAndWalkGaitAudits(t *testing.T) {
	sheet, meta := SampleSpriteSheet()
	if meta.Cols != 4 || meta.Rows != 4 || meta.CellWidth != 96 || meta.CellHeight != 112 {
		t.Fatalf("unexpected SampleSpriteSheet meta: %+v", meta)
	}
	if sheet.Bounds().Dx() != 4*96 || sheet.Bounds().Dy() != 4*112 {
		t.Fatalf("unexpected SampleSpriteSheet size: %v", sheet.Bounds())
	}

	strictOpts := DefaultLayerAuditOptions()
	strictOpts.CheckDarkHalo = true
	layerRep, err := AuditLayerIntegrity(sheet, nil, strictOpts)
	if err != nil {
		t.Fatalf("SampleSpriteSheet layer audit error: %v", err)
	}
	if !layerRep.Passed || layerRep.S1BlackCorePx != 0 || layerRep.S2OrphanPx != 0 ||
		layerRep.S3StraightCutCount != 0 || layerRep.S5DarkHaloPx != 0 {
		t.Fatalf("SampleSpriteSheet failed strict AuditLayerIntegrity: %+v", layerRep)
	}

	gaitRep := AuditWalkGait(sheet, meta, DefaultWalkGaitOptions())
	if !gaitRep.Passed {
		t.Fatalf("SampleSpriteSheet failed AuditWalkGait: %+v", gaitRep)
	}
	if gaitRep.TorsoJitterPx > 3.0 || gaitRep.HeadBobRangePx > 10 ||
		gaitRep.LegSpanRangePx < 25 || gaitRep.MeanAdjLegDiff < 0.40 ||
		gaitRep.LegLumSignFlips > 2 || !gaitRep.HasStrideAlternation {
		t.Fatalf("SampleSpriteSheet walk gait metrics out of bounds: %+v", gaitRep)
	}
}

func TestAuditWalkGaitRejectsSlidingAndLegStrobing(t *testing.T) {
	// 1) Frozen-leg sliding sheet must fail.
	slideRaw := fillSolid(400, 400, color.NRGBA{R: 0, G: 255, B: 0, A: 255})
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			cx, cy := 50+c*100, 50+r*100
			fillRect(slideRaw, cx-12, cy-28, cx+12, cy+28, color.NRGBA{R: 32, G: 42, B: 54, A: 255})
			fillRect(slideRaw, cx-18, cy+8, cx+18, cy+28, color.NRGBA{R: 32, G: 42, B: 54, A: 255})
		}
	}
	opts := DefaultProcessSheetOptions()
	opts.TargetStandingHeight = 100
	slideSheet, slideMeta, err := ProcessSpritesheet(slideRaw, opts)
	if err != nil {
		t.Fatalf("ProcessSpritesheet slide failed: %v", err)
	}
	slideRep := AuditWalkGait(slideSheet, slideMeta, DefaultWalkGaitOptions())
	if slideRep.Passed || len(slideRep.Failures) == 0 {
		t.Fatalf("expected frozen-leg walk to fail AuditWalkGait, got %+v", slideRep)
	}

	// 2) Head bob + frame-by-frame leg luminance strobing.
	cw, ch := 120, 120
	meta8 := SheetMeta{Cols: 8, Rows: 4, CellWidth: cw, CellHeight: ch, RowFrames: []int{4, 8, 4, 4}}
	buildWalk8 := func(headOffsets []int, frontBright []bool) *image.NRGBA {
		sheet := image.NewNRGBA(image.Rect(0, 0, cw*8, ch*4))
		for c := 0; c < 8; c++ {
			cx := c*cw + cw/2
			topY := 14 + headOffsets[c]
			yBot := ch + 112
			fillRect(sheet, cx-8, ch+topY, cx+8, ch+72, color.NRGBA{R: 50, G: 62, B: 76, A: 255})
			if c == 2 || c == 6 {
				fillRect(sheet, cx-5, ch+72, cx+5, yBot, color.NRGBA{R: 60, G: 72, B: 86, A: 255})
				continue
			}
			reach := 18
			if c == 0 || c == 4 {
				reach = 30
			}
			fCol := color.NRGBA{R: 30, G: 38, B: 48, A: 255}
			bCol := color.NRGBA{R: 150, G: 175, B: 195, A: 255}
			if frontBright[c] {
				fCol, bCol = bCol, fCol
			}
			fillTrapezoid(sheet, cx-3, cx+2, ch+72, cx-reach, cx-reach+9, yBot, bCol)
			fillTrapezoid(sheet, cx-2, cx+3, ch+72, cx+reach-9, cx+reach, yBot, fCol)
		}
		return sheet
	}

	cleanSheet := buildWalk8([]int{2, 4, 0, 2, 2, 4, 0, 2}, []bool{true, true, true, true, false, false, false, false})
	cleanRep := AuditWalkGait(cleanSheet, meta8, DefaultWalkGaitOptions())
	if !cleanRep.Passed || cleanRep.LegLumSignFlips != 2 || cleanRep.HeadBobRangePx > 4 {
		t.Fatalf("expected clean 8-frame walk to pass, got %+v", cleanRep)
	}

	badSheet := buildWalk8([]int{0, 18, 0, 14, 2, 16, 0, 12}, []bool{true, false, true, true, false, true, false, true})
	badRep := AuditWalkGait(badSheet, meta8, DefaultWalkGaitOptions())
	if badRep.Passed || !containsSubstring(badRep.Failures, "head_bob_range_px") || !containsSubstring(badRep.Failures, "leg_lum_sign_flips") {
		t.Fatalf("expected head bob & strobing failures, got %+v", badRep)
	}
}
