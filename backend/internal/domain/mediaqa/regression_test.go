// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mediaqa

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestAuditVfxManifestLightBackdropDarkSubjectContrast(t *testing.T) {
	// Light backdrop (#ECECEC, luma ~0.925) with dark crisp subject (#101010, luma ~0.063).
	// Even though p85 < bgLuma, BgContrastDelta = max(|p85 - bgLuma|, |p10 - bgLuma|) must be high & pass VFX003!
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	bg := color.NRGBA{R: 236, G: 236, B: 236, A: 255}
	fg := color.NRGBA{R: 16, G: 16, B: 16, A: 255}
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			if x >= 16 && x < 48 && y >= 16 && y < 48 {
				img.SetNRGBA(x, y, fg)
			} else {
				img.SetNRGBA(x, y, bg)
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}

	manifest := VfxPreviewManifest{
		SchemaVersion: 1,
		ID:            "light-bg",
		Name:          "Light BG Contrast",
		BackgroundRGB: [3]uint8{236, 236, 236},
		Specimens: []VfxSpecimenSpec{
			{
				Key:      "dark-sigil",
				Name:     "Dark Sigil",
				Category: "vfx",
				Path:     "dark-sigil.png",
			},
		},
	}
	report, err := AuditVfxManifest(manifest, map[string][]byte{"dark-sigil": buf.Bytes()})
	if err != nil {
		t.Fatalf("AuditVfxManifest: %v", err)
	}
	if len(report.Specimens) != 1 {
		t.Fatalf("specimens len = %d, want 1", len(report.Specimens))
	}
	if report.Specimens[0].Metrics.BgContrastDelta < 0.7 {
		t.Fatalf("BgContrastDelta = %.4f, want >= 0.7 for dark subject on light backdrop", report.Specimens[0].Metrics.BgContrastDelta)
	}
	for _, f := range report.Findings {
		if f.Gate == GateVFX003 && !f.Passed {
			t.Fatalf("unexpected VFX003 failure on high-contrast dark-on-light specimen: %+v", f)
		}
	}
}
