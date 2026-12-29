// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mediaqa

import (
	"image"
	"image/color"
	"math"
	"testing"
)

func makeSpecimenPattern(w, h int, shift uint8) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	bg := DefaultVfxBackgroundRGB
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{R: bg[0], G: bg[1], B: bg[2], A: 255})
		}
	}
	for y := 12; y < h-12; y++ {
		for x := 12; x < w-12; x++ {
			r := uint8(min(255, 60+((x*3)%120)+int(shift)))
			g := uint8(min(255, 80+((y*3)%110)+int(shift)))
			b := uint8(min(255, 110+(((x+y)*2)%100)))
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return img
}

func TestCompareImagesPerceptualExactSubtleSevereAndMismatch(t *testing.T) {
	base := makeSpecimenPattern(64, 64, 0)

	// 1. Exact identical images -> SSIM=1.0, DeltaE=0, ExactMatch=true, Passed=true.
	exact, err := CompareImagesPerceptual(base, base, DefaultPerceptualOptions())
	if err != nil {
		t.Fatalf("CompareImagesPerceptual exact: %v", err)
	}
	if !exact.Passed || !exact.ExactMatch || !exact.DimensionMatch || exact.SSIM != 1.0 || exact.MeanDeltaE != 0 || exact.MaxDeltaE != 0 {
		t.Fatalf("unexpected exact match report: %+v", exact)
	}

	// 2. Subtle 1-unit RGB drift -> high SSIM (>0.99), low DeltaE (<2.0), Passed=true.
	subtle := makeSpecimenPattern(64, 64, 1)
	subtleRep, err := CompareImagesPerceptual(base, subtle, DefaultPerceptualOptions())
	if err != nil {
		t.Fatalf("CompareImagesPerceptual subtle: %v", err)
	}
	if !subtleRep.Passed || subtleRep.ExactMatch || subtleRep.SSIM < 0.99 || subtleRep.MeanDeltaE > 2.0 {
		t.Fatalf("expected subtle drift to pass perceptual thresholds, got %+v", subtleRep)
	}

	// 3. Large color shift -> low SSIM / high DeltaE -> fails.
	shifted := makeSpecimenPattern(64, 64, 90)
	failRep, err := CompareImagesPerceptual(base, shifted, DefaultPerceptualOptions())
	if err != nil {
		t.Fatalf("CompareImagesPerceptual shifted: %v", err)
	}
	if failRep.Passed || failRep.MeanDeltaE <= 5.0 || failRep.Reason == "" {
		t.Fatalf("expected severe shift to fail perceptual diff, got %+v", failRep)
	}

	// 4. Dimension mismatch fails cleanly without error.
	otherSize := makeSpecimenPattern(32, 32, 0)
	dimRep, err := CompareImagesPerceptual(base, otherSize, DefaultPerceptualOptions())
	if err != nil {
		t.Fatalf("CompareImagesPerceptual dim mismatch: %v", err)
	}
	if dimRep.Passed || dimRep.DimensionMatch {
		t.Fatalf("expected dimension mismatch failure, got %+v", dimRep)
	}
}

func TestAuditSpecimenPNGWithGolden(t *testing.T) {
	golden := makeSpecimenPattern(64, 64, 0)
	subtle := makeSpecimenPattern(64, 64, 1)
	broken := makeSpecimenPattern(64, 64, 100)

	minSSIM := 0.985
	maxDE := 2.5
	spec := VfxSpecimenSpec{
		Key:       "hero_slash",
		Name:      "Hero Slash",
		Category:  CategoryUnit,
		Path:      "hero_slash.png",
		MinSSIM:   &minSSIM,
		MaxDeltaE: &maxDE,
	}

	passRep := AuditSpecimenPNGWithGolden(subtle, golden, spec, DefaultVfxBackgroundRGB, nil)
	if !passRep.Passed || passRep.PerceptualDiff == nil || !passRep.PerceptualDiff.Passed {
		t.Fatalf("expected subtle drift specimen with perceptual golden to pass, got %+v", passRep)
	}

	failRep := AuditSpecimenPNGWithGolden(broken, golden, spec, DefaultVfxBackgroundRGB, nil)
	if failRep.Passed || failRep.PerceptualDiff == nil || failRep.PerceptualDiff.Passed {
		t.Fatalf("expected severely broken specimen to fail VFX_PERCEPTUAL, got %+v", failRep)
	}
	if !hasVfxFailure(failRep.Failures, GateVFXPerceptual) {
		t.Fatalf("expected VFX_PERCEPTUAL failure in Failures, got %+v", failRep.Failures)
	}

	// Verify exact SHA-256 golden check is preserved alongside perceptual evaluation.
	specWithSHA := spec
	specWithSHA.GoldenSHA256 = "0000000000000000000000000000000000000000000000000000000000000000"
	shaRep := AuditSpecimenPNGWithGolden(subtle, golden, specWithSHA, DefaultVfxBackgroundRGB, nil)
	if shaRep.GoldenMatch == nil || *shaRep.GoldenMatch {
		t.Fatalf("expected GoldenMatch=false preserved, got %v", shaRep.GoldenMatch)
	}
	if !hasVfxFailure(shaRep.Failures, GateVFXGolden) {
		t.Fatalf("expected VFX_GOLDEN failure preserved alongside VFX_PERCEPTUAL, got %+v", shaRep.Failures)
	}
	if shaRep.PerceptualDiff == nil || math.IsNaN(shaRep.PerceptualDiff.SSIM) {
		t.Fatalf("expected PerceptualDiff attached alongside VFX_GOLDEN")
	}
}
