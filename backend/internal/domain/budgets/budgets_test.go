// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package budgets

import (
	"math"
	"testing"
)

func TestVRAMFormatNormalizationAndEstimation(t *testing.T) {
	if got := NormalizeVRAMFormat(" BC7 "); got != FormatBC7 {
		t.Fatalf("NormalizeVRAMFormat(BC7) = %q", got)
	}
	if got := NormalizeVRAMFormat("ASTC_4x4"); got != FormatASTC4x4 {
		t.Fatalf("NormalizeVRAMFormat(ASTC_4x4) = %q", got)
	}
	if got := NormalizeVRAMFormat("ETC2"); got != FormatETC2 {
		t.Fatalf("NormalizeVRAMFormat(ETC2) = %q", got)
	}
	if got := NormalizeVRAMFormat("unknown"); got != FormatRGBA8 {
		t.Fatalf("NormalizeVRAMFormat(unknown) = %q", got)
	}

	// 1024x1024 RGBA8 = 4 MiB; with mipmaps = ceil(4 MiB * 4/3).
	rgbaNoMip := EstimateTextureVRAMBytes(1024, 1024, FormatRGBA8, false)
	if rgbaNoMip != 4*1024*1024 {
		t.Fatalf("1024x1024 rgba8 = %d, want %d", rgbaNoMip, 4*1024*1024)
	}
	rgbaMip := EstimateTextureVRAMBytes(1024, 1024, FormatRGBA8, true)
	wantMip := int64(math.Ceil(float64(rgbaNoMip) * MipmapFactor))
	if rgbaMip != wantMip {
		t.Fatalf("1024x1024 rgba8 mip = %d, want %d", rgbaMip, wantMip)
	}

	// BC7 & ASTC4x4 = 8 bpp (1 MiB for 1024x1024); ETC2 = 4 bpp (512 KiB).
	if got := EstimateTextureVRAMBytes(1024, 1024, FormatBC7, false); got != 1024*1024 {
		t.Fatalf("1024x1024 bc7 = %d, want 1048576", got)
	}
	if got := EstimateTextureVRAMBytes(1024, 1024, FormatASTC4x4, false); got != 1024*1024 {
		t.Fatalf("1024x1024 astc4x4 = %d, want 1048576", got)
	}
	if got := EstimateTextureVRAMBytes(1024, 1024, FormatETC2, false); got != 512*1024 {
		t.Fatalf("1024x1024 etc2 = %d, want 524288", got)
	}
}

func TestEvaluateBudgetGatesBUD001ThroughBUD004(t *testing.T) {
	cfg := Config{
		MaxTextureWidth:   1024,
		MaxTextureHeight:  1024,
		MaxTotalVramMB:    5.0,
		VRAMFormat:        FormatRGBA8,
		MaxAudioBankMB:    2.0,
		RequirePowerOfTwo: true,
	}

	// 1. Passing workspace within all 4 gates.
	okRep := Evaluate("demo-ws", cfg,
		[]TextureAssetInput{
			{Domain: "sprite", ID: "hero", Path: "hero.png", Width: 512, Height: 512, HasMipmaps: false},
			{Domain: "tileset", ID: "meadow", Path: "meadow.png", Width: 512, Height: 512, HasMipmaps: true},
		},
		[]AudioAssetInput{
			{Domain: "audio", ID: "sfx", Path: "hit.wav", Bytes: 512 * 1024},
			{Domain: "audio", ID: "amb", Path: "wind.wav", SampleRate: 24000, Channels: 1, DurationMs: 2000},
		},
	)
	if !okRep.Passed || okRep.FailCount != 0 || okRep.PassCount != 4 {
		t.Fatalf("expected clean budget pass across BUD001-BUD004, got %+v", okRep)
	}
	if okRep.TextureCount != 2 || okRep.AudioCount != 2 || len(okRep.Assets) != 4 {
		t.Fatalf("unexpected asset counts: %+v", okRep)
	}

	// 2. Violate all 4 gates simultaneously.
	badRep := Evaluate("demo-ws", cfg,
		[]TextureAssetInput{
			{Domain: "sprite", ID: "boss", Path: "boss.png", Width: 2048, Height: 1500, HasMipmaps: false},
		},
		[]AudioAssetInput{
			{Domain: "audio", ID: "bgm", Path: "theme.wav", Bytes: 3 * 1024 * 1024},
		},
	)
	if badRep.Passed || badRep.FailCount != 4 {
		t.Fatalf("expected all 4 BUD001-BUD004 failures, got passed=%v failCount=%d findings=%+v", badRep.Passed, badRep.FailCount, badRep.Findings)
	}
	failedGates := make(map[string]bool)
	for _, f := range badRep.Findings {
		if !f.Passed {
			failedGates[f.Gate] = true
		}
	}
	for _, gate := range []string{GateBUD001, GateBUD002, GateBUD003, GateBUD004} {
		if !failedGates[gate] {
			t.Fatalf("expected %s failure in %+v", gate, badRep.Findings)
		}
	}
}
