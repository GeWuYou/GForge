// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mediaqa

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSampleVfxManifestDeterministicAndPassesAllGates(t *testing.T) {
	manifestA, imagesA := SampleVfxManifest("", "")
	manifestB, imagesB := SampleVfxManifest("", "")

	if manifestA.SchemaVersion != 1 || len(manifestA.Specimens) != 2 || len(manifestB.Specimens) != 2 {
		t.Fatalf("unexpected sample manifest: %+v", manifestA)
	}
	for i, spec := range manifestA.Specimens {
		if spec.GoldenSHA256 == "" || spec.GoldenSHA256 != manifestB.Specimens[i].GoldenSHA256 {
			t.Fatalf("non-deterministic golden SHA-256 for %s: %q vs %q", spec.Key, spec.GoldenSHA256, manifestB.Specimens[i].GoldenSHA256)
		}
		if !bytes.Equal(imagesA[spec.Key], imagesB[spec.Key]) {
			t.Fatalf("non-deterministic sample PNG bytes for %s", spec.Key)
		}
	}

	report, err := AuditVfxManifest(manifestA, imagesA)
	if err != nil {
		t.Fatalf("AuditVfxManifest failed: %v", err)
	}
	if !report.Passed || report.FailCount != 0 {
		t.Fatalf("expected SampleVfxManifest to pass all VFX001-VFX005 gates, got fail=%d findings=%+v",
			report.FailCount, report.Findings)
	}
	if report.AdvisoryCount != 0 {
		t.Fatalf("expected 0 advisories on starter specimens, got %d (%+v)", report.AdvisoryCount, report.Findings)
	}
	for _, sr := range report.Specimens {
		if !sr.Passed {
			t.Fatalf("specimen %s failed: %+v", sr.Key, sr.Failures)
		}
		if sr.GoldenMatch == nil || !*sr.GoldenMatch {
			t.Fatalf("specimen %s expected golden SHA-256 match, got %v", sr.Key, sr.GoldenMatch)
		}
		if sr.Key == "unit_vanguard" && sr.Metrics.EdgeMarginPx < 20 {
			t.Fatalf("expected unit_vanguard edge margin >= 20px, got %d", sr.Metrics.EdgeMarginPx)
		}
	}
}

func TestAuditSpecimenPNGDetectsAllVfxGateFailuresAndExemptions(t *testing.T) {
	bg := DefaultVfxBackgroundRGB

	t.Run("empty background image fails VFX001/VFX002/VFX003/VFX004", func(t *testing.T) {
		img := newSolidNRGBA(64, 64, bg)
		res := AuditSpecimenPNG(img, VfxSpecimenSpec{Key: "empty", Category: CategoryUnit}, bg, nil)
		if res.Passed {
			t.Fatal("expected empty specimen to fail")
		}
		for _, gate := range []string{GateVFX001, GateVFX002, GateVFX003, GateVFX004} {
			if !hasVfxFailure(res.Failures, gate) {
				t.Fatalf("expected %s failure on empty image, got %+v", gate, res.Failures)
			}
		}
	})

	t.Run("full-canvas flood fails VFX001", func(t *testing.T) {
		img := newSolidNRGBA(64, 64, [3]uint8{180, 190, 210})
		res := AuditSpecimenPNG(img, VfxSpecimenSpec{Key: "flood", Category: CategoryUnit}, bg, nil)
		if !hasVfxFailure(res.Failures, GateVFX001) {
			t.Fatalf("expected VFX001 flood failure, got %+v", res.Failures)
		}
	})

	t.Run("clipped border fails VFX002 on unit but is exempt on vfx", func(t *testing.T) {
		img := newSolidNRGBA(64, 64, bg)
		for y := 0; y < 32; y++ {
			for x := 0; x < 32; x++ {
				if x < 16 {
					img.SetNRGBA(x, y, color.NRGBA{R: 60, G: 72, B: 96, A: 255})
				} else {
					img.SetNRGBA(x, y, color.NRGBA{R: 150, G: 170, B: 200, A: 255})
				}
			}
		}
		unitRes := AuditSpecimenPNG(img, VfxSpecimenSpec{Key: "clipped_unit", Category: CategoryUnit}, bg, nil)
		if !hasVfxFailure(unitRes.Failures, GateVFX002) {
			t.Fatalf("expected VFX002 failure on clipped unit, got %+v", unitRes.Failures)
		}
		vfxRes := AuditSpecimenPNG(img, VfxSpecimenSpec{Key: "beam_vfx", Category: CategoryVFX}, bg, nil)
		if hasVfxFailure(vfxRes.Failures, GateVFX002) {
			t.Fatalf("expected VFX specimen to be exempt from VFX002, got %+v", vfxRes.Failures)
		}
	})

	t.Run("narrow margin emits VFX002 advisory warning", func(t *testing.T) {
		img := newSolidNRGBA(64, 64, bg)
		for y := 2; y < 62; y++ {
			for x := 2; x < 62; x++ {
				if x < 32 {
					img.SetNRGBA(x, y, color.NRGBA{R: 54, G: 66, B: 90, A: 255})
				} else {
					img.SetNRGBA(x, y, color.NRGBA{R: 148, G: 168, B: 196, A: 255})
				}
			}
		}
		res := AuditSpecimenPNG(img, VfxSpecimenSpec{Key: "tight", Category: CategoryStructure}, bg, nil)
		if !res.Passed {
			t.Fatalf("expected narrow margin to pass with advisory, got failures=%+v", res.Failures)
		}
		if len(res.Advisories) != 1 || res.Advisories[0].Gate != GateVFX002 {
			t.Fatalf("expected VFX002 advisory, got %+v", res.Advisories)
		}
	})

	t.Run("low contrast fails VFX003 and flat color fails VFX004", func(t *testing.T) {
		img := newSolidNRGBA(64, 64, bg)
		// RGB distance from (18,22,30) is ~20 > 14, but luma delta is small (~0.025 < 0.08) and spread is 0.
		flatDarkBlue := color.NRGBA{R: 18, G: 22, B: 54, A: 255}
		for y := 16; y < 48; y++ {
			for x := 16; x < 48; x++ {
				img.SetNRGBA(x, y, flatDarkBlue)
			}
		}
		res := AuditSpecimenPNG(img, VfxSpecimenSpec{Key: "flat_dark", Category: CategoryUnit}, bg, nil)
		if !hasVfxFailure(res.Failures, GateVFX003) || !hasVfxFailure(res.Failures, GateVFX004) {
			t.Fatalf("expected VFX003 and VFX004 failures, got %+v", res.Failures)
		}
	})

	t.Run("over-bright unit fails VFX005 while vfx is exempt", func(t *testing.T) {
		img := newSolidNRGBA(64, 64, bg)
		for y := 12; y < 52; y++ {
			for x := 12; x < 52; x++ {
				if y < 16 {
					img.SetNRGBA(x, y, color.NRGBA{R: 60, G: 70, B: 90, A: 255})
				} else {
					img.SetNRGBA(x, y, color.NRGBA{R: 245, G: 248, B: 255, A: 255})
				}
			}
		}
		unitRes := AuditSpecimenPNG(img, VfxSpecimenSpec{Key: "neon_unit", Category: CategoryUnit}, bg, nil)
		if !hasVfxFailure(unitRes.Failures, GateVFX005) {
			t.Fatalf("expected VFX005 failure on over-bright unit, got %+v", unitRes.Failures)
		}
		vfxRes := AuditSpecimenPNG(img, VfxSpecimenSpec{Key: "neon_vfx", Category: CategoryVFX}, bg, nil)
		if hasVfxFailure(vfxRes.Failures, GateVFX005) {
			t.Fatalf("expected VFX specimen exempt from VFX005, got %+v", vfxRes.Failures)
		}
	})

	t.Run("transparent PNG uses alpha foreground detection and flags golden mismatch", func(t *testing.T) {
		img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
		for y := 12; y < 52; y++ {
			for x := 12; x < 52; x++ {
				if x < 32 {
					img.SetNRGBA(x, y, color.NRGBA{R: 64, G: 80, B: 110, A: 255})
				} else {
					img.SetNRGBA(x, y, color.NRGBA{R: 158, G: 180, B: 210, A: 255})
				}
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatalf("encode png: %v", err)
		}
		spec := VfxSpecimenSpec{
			Key:          "alpha_icon",
			Category:     CategoryIcon,
			GoldenSHA256: strings.Repeat("0", 64),
		}
		res := AuditSpecimenPNG(img, spec, bg, buf.Bytes())
		if res.Metrics.EdgeMarginPx != 12 {
			t.Fatalf("expected edge margin 12 on transparent icon, got %d", res.Metrics.EdgeMarginPx)
		}
		if res.GoldenMatch == nil || *res.GoldenMatch {
			t.Fatalf("expected golden hash mismatch, got %v", res.GoldenMatch)
		}
		if !hasVfxFailure(res.Failures, GateVFXGolden) {
			t.Fatalf("expected VFX_GOLDEN failure, got %+v", res.Failures)
		}
	})
}

func TestParseFrameRateAndChatVariant(t *testing.T) {
	rateCases := []struct {
		raw  string
		want float64
	}{
		{"60/1", 60.0},
		{"30000/1001", 29.97},
		{"24", 24.0},
		{"0/1", 0.0},
		{"60/0", 0.0},
		{"not-a-number", 0.0},
		{"", 0.0},
	}
	for _, tc := range rateCases {
		if got := ParseFrameRate(tc.raw); got != tc.want {
			t.Errorf("ParseFrameRate(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}

	if !IsChatVariant("wechat_zh") || !IsChatVariant("chat_share") || !IsChatVariant("Mobile_EN") {
		t.Fatal("expected chat/wechat/mobile prefixes to be recognized")
	}
	if IsChatVariant("master_16x9") || IsChatVariant("landscape_zh") {
		t.Fatal("expected non-chat variant names to return false")
	}
}

func TestEvaluateDeliverablePassAndTRL001ThroughTRL004Failures(t *testing.T) {
	meanOK, peakOK := -19.0, -0.4
	validMaster := ProbedMedia{
		Path:        "master.mp4",
		SizeBytes:   52 * 1024 * 1024,
		SizeMB:      52.0,
		DurationSec: 72.0,
		Video:       &VideoStreamInfo{Codec: "h264", PixFmt: "yuv420p", Width: 1920, Height: 1080, FPS: 60.0},
		Audio:       &AudioStreamInfo{Codec: "aac", SampleRate: 48000, Channels: 2, MeanVolumeDB: &meanOK, MaxVolumeDB: &peakOK},
	}

	w1080, h1080, fps60, dur72 := 1920, 1080, 60.0, 72.0
	opts := DefaultDeliverableEvalOptions()
	opts.ExpectedWidth = &w1080
	opts.ExpectedHeight = &h1080
	opts.ExpectedFPS = &fps60
	opts.ExpectedDuration = &dur72

	if findings := EvaluateDeliverable("landscape_zh", validMaster, opts); len(findings) != 0 {
		t.Fatalf("expected valid master to pass TRL001-TRL004, got %+v", findings)
	}

	meanLow, peakClip := -42.0, 0.0
	badChat := ProbedMedia{
		Path:        "bad.mp4",
		SizeBytes:   25 * 1024 * 1024,
		SizeMB:      25.0,
		DurationSec: 68.7,
		Video:       &VideoStreamInfo{Codec: "vp9", PixFmt: "yuv444p", Width: 1440, Height: 810, FPS: 25.0},
		Audio:       &AudioStreamInfo{Codec: "mp3", SampleRate: 44100, Channels: 1, MeanVolumeDB: &meanLow, MaxVolumeDB: &peakClip},
	}
	fps30 := 30.0
	chatOpts := DefaultDeliverableEvalOptions()
	chatOpts.ExpectedWidth = &w1080
	chatOpts.ExpectedHeight = &h1080
	chatOpts.ExpectedFPS = &fps30
	chatOpts.ExpectedDuration = &dur72
	// Leave MaxMB nil to verify automatic 20 MB cap on wechat_zh.
	findings := EvaluateDeliverable("wechat_zh", badChat, chatOpts)

	gates := make(map[string]bool)
	for _, f := range findings {
		gates[f.Gate] = true
		if f.Status != StatusFail || f.Target != "wechat_zh" {
			t.Fatalf("unexpected finding metadata: %+v", f)
		}
	}
	for _, want := range []string{GateTRL001, GateTRL002, GateTRL003, GateTRL004} {
		if !gates[want] {
			t.Fatalf("expected %s failure, got findings=%+v", want, findings)
		}
	}
}

func TestAuditRawShotMetaAndEvaluateTrailerManifest(t *testing.T) {
	if emptyFindings := AuditRawShotMeta(nil, 0.005); len(emptyFindings) != 1 || emptyFindings[0].Gate != GateTRL005 {
		t.Fatalf("expected TRL005 finding for empty raw shots, got %+v", emptyFindings)
	}

	shots := []RawShotMeta{
		{
			ShotID: "01_intro", Locale: "zh_CN",
			TargetFrames: 480, CapturedPNGCount: 485,
			WavSampleRate: 48000, WavPeak: 0.24,
		},
		{
			ShotID: "02_muted", Locale: "zh_CN",
			TargetFrames: 720, CapturedPNGCount: 600,
			WavSampleRate: 44100, WavPeak: 0.0,
		},
		{
			ShotID: "03_silent_title", Locale: "en_US",
			TargetFrames: 120, CapturedPNGCount: 120,
			WavSampleRate: 0, WavPeak: 0.0, AllowSilent: true,
		},
	}
	rawFindings := AuditRawShotMeta(shots, DefaultMinWavPeak)
	if len(rawFindings) != 3 {
		t.Fatalf("expected 3 TRL005 findings for 02_muted, got %d: %+v", len(rawFindings), rawFindings)
	}
	for _, f := range rawFindings {
		if f.Gate != GateTRL005 || f.Target != "zh_CN/02_muted" {
			t.Fatalf("unexpected TRL005 finding: %+v", f)
		}
	}

	manifest := SampleTrailerManifest("starter-trailer", "Starter Game Trailer")
	meanOK, peakOK := -18.5, -0.5
	probed := map[string]ProbedMedia{
		"master_16x9": {
			Path: "master_16x9.mp4", SizeBytes: 42 * 1024 * 1024, SizeMB: 42.0, DurationSec: 60.0,
			Video: &VideoStreamInfo{Codec: "h264", PixFmt: "yuv420p", Width: 1920, Height: 1080, FPS: 60.0},
			Audio: &AudioStreamInfo{Codec: "aac", SampleRate: 48000, Channels: 2, MeanVolumeDB: &meanOK, MaxVolumeDB: &peakOK},
		},
		"chat_share": {
			Path: "chat_share.mp4", SizeBytes: 18 * 1024 * 1024, SizeMB: 18.0, DurationSec: 60.0,
			Video: &VideoStreamInfo{Codec: "h264", PixFmt: "yuv420p", Width: 1280, Height: 720, FPS: 30.0},
			Audio: &AudioStreamInfo{Codec: "aac", SampleRate: 48000, Channels: 2, MeanVolumeDB: &meanOK, MaxVolumeDB: &peakOK},
		},
	}
	report := EvaluateTrailerManifest(manifest, probed, nil, DefaultDeliverableEvalOptions(), DefaultMinWavPeak)
	if !report.Passed || report.Status != StatusPass || report.DeliverablesChecked != 2 {
		t.Fatalf("expected sample trailer manifest audit to pass, got %+v", report)
	}
}

func TestSchemaParityAndJSONRoundTrip(t *testing.T) {
	vfxManifest, _ := SampleVfxManifest("starter-vfx", "Starter VFX")
	rawVfx, err := json.Marshal(vfxManifest)
	if err != nil {
		t.Fatalf("marshal VfxPreviewManifest: %v", err)
	}
	var decodedVfx VfxPreviewManifest
	if err := json.Unmarshal(rawVfx, &decodedVfx); err != nil {
		t.Fatalf("unmarshal VfxPreviewManifest: %v", err)
	}
	if decodedVfx.ID != vfxManifest.ID || len(decodedVfx.Specimens) != len(vfxManifest.Specimens) {
		t.Fatalf("VfxPreviewManifest round-trip mismatch: %+v vs %+v", decodedVfx, vfxManifest)
	}

	trlManifest := SampleTrailerManifest("starter-trailer", "Starter Trailer")
	rawTrl, err := json.Marshal(trlManifest)
	if err != nil {
		t.Fatalf("marshal TrailerManifest: %v", err)
	}
	var decodedTrl TrailerManifest
	if err := json.Unmarshal(rawTrl, &decodedTrl); err != nil {
		t.Fatalf("unmarshal TrailerManifest: %v", err)
	}
	if decodedTrl.ID != trlManifest.ID || len(decodedTrl.Deliverables) != len(trlManifest.Deliverables) {
		t.Fatalf("TrailerManifest round-trip mismatch: %+v vs %+v", decodedTrl, trlManifest)
	}

	for _, name := range []string{"vfx-preview.v1.schema.json", "trailer-manifest.v1.schema.json"} {
		rootBytes, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "schemas", name))
		if err != nil {
			t.Fatalf("read root schema %s: %v", name, err)
		}
		embedBytes, err := os.ReadFile(filepath.Join("..", "..", "schemas", "files", name))
		if err != nil {
			t.Fatalf("read embedded schema %s: %v", name, err)
		}
		if !bytes.Equal(rootBytes, embedBytes) {
			t.Fatalf("root and embedded %s differ", name)
		}
		var parsed map[string]any
		if err := json.Unmarshal(rootBytes, &parsed); err != nil {
			t.Fatalf("schema %s is invalid JSON: %v", name, err)
		}
	}
}

func hasVfxFailure(failures []VfxGateFinding, gate string) bool {
	for _, f := range failures {
		if f.Gate == gate {
			return true
		}
	}
	return false
}
