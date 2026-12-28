// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSampleAudioPackDeterministicAndPassesAudit(t *testing.T) {
	pack := SampleAudioPack("", "")
	if pack.SchemaVersion != 1 {
		t.Fatalf("expected schemaVersion 1, got %d", pack.SchemaVersion)
	}
	if len(pack.Cues) != 4 {
		t.Fatalf("expected 4 starter cues, got %d", len(pack.Cues))
	}

	first, manifestA, err := RenderPack(pack, nil)
	if err != nil {
		t.Fatalf("RenderPack first run failed: %v", err)
	}
	second, manifestB, err := RenderPack(pack, nil)
	if err != nil {
		t.Fatalf("RenderPack second run failed: %v", err)
	}
	if len(first) != 7 || len(second) != 7 {
		t.Fatalf("expected 7 rendered variants (2+2+2+1), got %d and %d", len(first), len(second))
	}
	if manifestA.SampleRate != DefaultSampleRate || len(manifestA.Cues) != 4 || len(manifestB.Cues) != 4 {
		t.Fatalf("unexpected manifest metadata: %+v", manifestA)
	}

	for i := range first {
		if first[i].SHA256 != second[i].SHA256 {
			t.Fatalf("non-deterministic SHA256 for %s: %s vs %s", first[i].Filename, first[i].SHA256, second[i].SHA256)
		}
		if !bytes.Equal(first[i].WAVBytes, second[i].WAVBytes) {
			t.Fatalf("non-deterministic WAV bytes for %s", first[i].Filename)
		}
		if len(first[i].Waveform) != DefaultWaveformBins {
			t.Fatalf("expected %d waveform bins for %s, got %d", DefaultWaveformBins, first[i].Filename, len(first[i].Waveform))
		}
		for _, p := range first[i].Waveform {
			if p < 0 || p > 1 {
				t.Fatalf("waveform peak out of [0,1] for %s: %f", first[i].Filename, p)
			}
		}
	}

	report := AuditRenderedPack(pack, first, nil)
	if !report.Passed || report.FailCount != 0 || report.PassCount != 7 {
		t.Fatalf("expected SampleAudioPack to pass 100%% of QA gates, got pass=%d fail=%d results=%+v", report.PassCount, report.FailCount, report.Results)
	}
	for _, res := range report.Results {
		if !res.Passed || len(res.Issues) != 0 {
			t.Fatalf("variant %s failed audit: issues=%v metrics=%+v", res.File, res.Issues, res)
		}
	}
}

func TestWAVEncodeDecodeRoundTripAndMultiChannel(t *testing.T) {
	const sr = 24000
	src := make([]float64, 480)
	for i := range src {
		src[i] = 0.6 * math.Sin(twoPi*440.0*float64(i)/float64(sr))
	}

	raw := EncodeWAV(src, sr)
	gotSR, gotCh, decoded, err := DecodeWAV(raw)
	if err != nil {
		t.Fatalf("DecodeWAV failed: %v", err)
	}
	if gotSR != sr || gotCh != 1 || len(decoded) != len(src) {
		t.Fatalf("unexpected decoded header: sr=%d ch=%d len=%d", gotSR, gotCh, len(decoded))
	}
	for i := range src {
		if diff := math.Abs(src[i] - decoded[i]); diff > 1e-4 {
			t.Fatalf("sample %d mismatch: got %.6f want %.6f (diff %.6f)", i, decoded[i], src[i], diff)
		}
	}

	// Build stereo WAV with an odd-sized JUNK chunk to verify chunk walking & stereo downmix.
	stereo := buildStereoWAVWithJunk(16000, [][2]int16{{16384, 0}, {-16384, 16384}, {32767, 32767}})
	gotSR, gotCh, mono, err := DecodeWAV(stereo)
	if err != nil {
		t.Fatalf("DecodeWAV stereo failed: %v", err)
	}
	if gotSR != 16000 || gotCh != 2 || len(mono) != 3 {
		t.Fatalf("unexpected stereo decode: sr=%d ch=%d len=%d", gotSR, gotCh, len(mono))
	}
	if math.Abs(mono[0]-0.25) > 1e-4 || math.Abs(mono[1]) > 1e-4 || math.Abs(mono[2]-1.0) > 1e-3 {
		t.Fatalf("unexpected stereo downmix values: %+v", mono)
	}

	if _, _, _, err := DecodeWAV([]byte("NOT_A_WAV")); err == nil {
		t.Fatal("expected DecodeWAV to fail on invalid header")
	}
}

func TestZipAndDirSampleLayerLoading(t *testing.T) {
	dir := t.TempDir()

	// Create 48kHz WAV with leading silence and +0.25 DC offset to exercise resampling, DC removal, and trimming.
	src48k := make([]float64, 4800) // 100ms @ 48kHz
	for i := range src48k {
		src48k[i] = 0.25
		if i >= 960 {
			src48k[i] += 0.5 * math.Sin(twoPi*520.0*float64(i-960)/48000.0)
		}
	}
	wavBytes := EncodeWAV(src48k, 48000)

	if err := os.WriteFile(filepath.Join(dir, "direct.wav"), wavBytes, 0o600); err != nil {
		t.Fatalf("write direct.wav: %v", err)
	}

	zipPath := filepath.Join(dir, "pack.zip")
	zf, err := os.Create(zipPath)
	if err != nil {
		t.Fatalf("create pack.zip: %v", err)
	}
	zw := zip.NewWriter(zf)
	entry, err := zw.Create("sfx/clang.wav")
	if err != nil {
		t.Fatalf("create zip entry: %v", err)
	}
	if _, err := entry.Write(wavBytes); err != nil {
		t.Fatalf("write zip entry: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip writer: %v", err)
	}
	if err := zf.Close(); err != nil {
		t.Fatalf("close zip file: %v", err)
	}

	loader := NewDirSampleLoader(dir)
	pack := AudioRecipePack{
		SchemaVersion: 1,
		ID:            "sample-pack",
		Name:          "Sample Layer Pack",
		SampleRate:    24000,
		Cues: []CueSpec{
			{
				ID:         "sample_hit",
				Category:   CategoryImpact,
				DurationMs: 120,
				Variants:   2,
				Seed:       Int64Ptr(77),
				Layers: []LayerSpec{
					{
						Type:           LayerSample,
						VariantSources: []string{"direct.wav", "pack.zip::sfx/clang.wav"},
						Gain:           Float64Ptr(0.8),
						AttackMs:       Float64Ptr(2.0),
					},
				},
			},
		},
	}

	variants, manifest, err := RenderPack(pack, loader)
	if err != nil {
		t.Fatalf("RenderPack with zip/dir sample loader failed: %v", err)
	}
	if len(variants) != 2 || len(manifest.Cues) != 1 {
		t.Fatalf("unexpected variant/manifest count: %d / %d", len(variants), len(manifest.Cues))
	}
	report := AuditRenderedPack(pack, variants, nil)
	if !report.Passed {
		t.Fatalf("expected sample-loaded cue to pass audit, got %+v", report.Results)
	}

	if _, err := loader("../escape.wav", 24000); err == nil {
		t.Fatal("expected directory traversal source spec to be rejected")
	}
	if _, err := loader("pack.zip::missing.wav", 24000); err == nil {
		t.Fatal("expected missing zip entry to return error")
	}
}

func TestAllSynthLayersAndPluckRender(t *testing.T) {
	pack := AudioRecipePack{
		SchemaVersion: 1,
		ID:            "synth-matrix",
		Name:          "All Synth Layers",
		SampleRate:    24000,
		Cues: []CueSpec{
			{
				ID:         "all_layers",
				Category:   CategoryExplosion,
				DurationMs: 220,
				Variants:   2,
				Seed:       Int64Ptr(999),
				Layers: []LayerSpec{
					{Type: LayerOsc, Waveform: WaveformSquare, FreqStart: Float64Ptr(220), FreqEnd: Float64Ptr(90), Curve: CurveLinear, Gain: Float64Ptr(0.3)},
					{Type: LayerOsc, Waveform: WaveformSaw, FreqStart: Float64Ptr(300), FreqEnd: Float64Ptr(120), Curve: CurveSqrt, Gain: Float64Ptr(0.3)},
					{Type: LayerNoise, Color: NoiseCrackle, FlutterMs: 25, Gain: Float64Ptr(0.4)},
					{Type: LayerPluck, Freq: Float64Ptr(180), Damping: Float64Ptr(0.985), Brightness: Float64Ptr(0.6), Gain: Float64Ptr(0.5)},
					{
						Type: LayerModal,
						Gain: Float64Ptr(0.4),
						Partials: []ModalPartial{
							{Freq: 420, Gain: Float64Ptr(0.6), DecayMs: Float64Ptr(60), DropHz: 35, DelayMs: 8},
						},
					},
				},
			},
		},
	}

	variants, _, err := RenderPack(pack, nil)
	if err != nil {
		t.Fatalf("RenderPack failed: %v", err)
	}
	if len(variants) != 2 {
		t.Fatalf("expected 2 variants, got %d", len(variants))
	}
	if variants[0].SHA256 == variants[1].SHA256 {
		t.Fatal("expected variant 0 and variant 1 to differ due to deterministic pitch/RNG variation")
	}
	report := AuditRenderedPack(pack, variants, nil)
	if !report.Passed {
		t.Fatalf("expected multi-layer cue to pass audit, got %+v", report.Results)
	}
}

func TestAuditWAVBytesDetectsFailureModes(t *testing.T) {
	const sr = 24000
	n := 2400 // 100ms

	t.Run("DC offset too high", func(t *testing.T) {
		buf := make([]float64, n)
		for i := range buf {
			buf[i] = 0.08 + 0.05*math.Sin(twoPi*440*float64(i)/float64(sr))
		}
		m := AuditWAVBytes(EncodeWAV(buf, sr), "dc.wav", "dc", CategoryImpact, false, nil, 0)
		if m.Passed || !hasIssue(m.Issues, "DC offset too high") {
			t.Fatalf("expected DC offset failure, got %+v", m)
		}
	})

	t.Run("peak exceeds ceiling", func(t *testing.T) {
		buf := make([]float64, n)
		for i := range buf {
			env := math.Sin(math.Pi * float64(i) / float64(n-1))
			buf[i] = 0.99 * env * math.Sin(twoPi*440*float64(i)/float64(sr))
		}
		m := AuditWAVBytes(EncodeWAV(buf, sr), "clip.wav", "clip", CategoryExplosion, false, nil, DefaultAuditPeakCeilingDB)
		if m.Passed || !hasIssue(m.Issues, "peak exceeds ceiling") {
			t.Fatalf("expected peak ceiling failure, got %+v", m)
		}
	})

	t.Run("nearly silent", func(t *testing.T) {
		buf := make([]float64, n)
		for i := range buf {
			buf[i] = 0.0005 * math.Sin(twoPi*440*float64(i)/float64(sr))
		}
		m := AuditWAVBytes(EncodeWAV(buf, sr), "quiet.wav", "quiet", CategoryImpact, false, nil, 0)
		if m.Passed || !hasIssue(m.Issues, "nearly silent") {
			t.Fatalf("expected nearly silent failure, got %+v", m)
		}
	})

	t.Run("loop seam discontinuity", func(t *testing.T) {
		buf := make([]float64, n)
		for i := range buf {
			buf[i] = 0.05 * math.Sin(twoPi*220*float64(i)/float64(sr))
		}
		buf[0] = -0.35
		buf[n-1] = 0.35
		m := AuditWAVBytes(EncodeWAV(buf, sr), "seam.wav", "seam", CategoryLoop, true, nil, 0)
		if m.Passed || m.LoopSeamDelta == nil || !hasIssue(m.Issues, "loop seam discontinuity") {
			t.Fatalf("expected loop seam discontinuity failure, got %+v", m)
		}
	})

	t.Run("one-shot start and end click edges", func(t *testing.T) {
		buf := make([]float64, n)
		for i := range buf {
			buf[i] = 0.08 * math.Sin(twoPi*330*float64(i)/float64(sr))
		}
		buf[0] = 0.3
		buf[n-1] = -0.3
		m := AuditWAVBytes(EncodeWAV(buf, sr), "click.wav", "click", CategoryImpact, false, nil, 0)
		if m.Passed || !hasIssue(m.Issues, "start click edge") || !hasIssue(m.Issues, "end click/cut edge") {
			t.Fatalf("expected start & end click failures, got %+v", m)
		}
	})

	t.Run("vfx beat misalignment detected", func(t *testing.T) {
		buf := make([]float64, n)
		// Place peak near 80ms while beat expects 10ms (>25ms miss).
		for i := 1800; i < 2000; i++ {
			env := math.Sin(math.Pi * float64(i-1800) / 200.0)
			buf[i] = 0.25 * env * math.Sin(twoPi*500*float64(i)/float64(sr))
		}
		m := AuditWAVBytes(EncodeWAV(buf, sr), "beat.wav", "beat_cue", CategoryImpact, false, map[string]float64{"beat_cue": 10.0}, 0)
		if m.Passed || m.BeatDeltaMs == nil || !hasIssue(m.Issues, "misses beat") {
			t.Fatalf("expected vfx beat failure, got %+v", m)
		}
	})

	t.Run("invalid WAV bytes reported cleanly", func(t *testing.T) {
		m := AuditWAVBytes([]byte("broken"), "bad.wav", "bad", CategoryUI, false, nil, 0)
		if m.Passed || !hasIssue(m.Issues, "invalid WAV") {
			t.Fatalf("expected invalid WAV failure, got %+v", m)
		}
	})
}

func TestSchemaFilesIdenticalAndSpecJSONRoundTrip(t *testing.T) {
	pack := SampleAudioPack("starter-sfx", "Starter SFX Pack")
	raw, err := json.Marshal(pack)
	if err != nil {
		t.Fatalf("marshal SampleAudioPack: %v", err)
	}
	var decoded AudioRecipePack
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal SampleAudioPack: %v", err)
	}
	if decoded.ID != pack.ID || decoded.SchemaVersion != 1 || len(decoded.Cues) != len(pack.Cues) {
		t.Fatalf("JSON round-trip mismatch: %+v vs %+v", decoded, pack)
	}

	rootSchema, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "schemas", "audio-recipes.v1.schema.json"))
	if err != nil {
		t.Fatalf("read root schema: %v", err)
	}
	embedSchema, err := os.ReadFile(filepath.Join("..", "..", "schemas", "files", "audio-recipes.v1.schema.json"))
	if err != nil {
		t.Fatalf("read embedded schema: %v", err)
	}
	if !bytes.Equal(rootSchema, embedSchema) {
		t.Fatal("root and embedded audio-recipes.v1.schema.json files differ")
	}

	var parsed map[string]any
	if err := json.Unmarshal(rootSchema, &parsed); err != nil {
		t.Fatalf("schema is not valid JSON: %v", err)
	}
	if parsed["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
		t.Fatalf("unexpected $schema value: %v", parsed["$schema"])
	}
}

func buildStereoWAVWithJunk(sampleRate int, frames [][2]int16) []byte {
	junk := []byte("abc") // Odd 3-byte chunk requiring 1 pad byte.
	dataSize := len(frames) * 4
	total := 12 + (8 + len(junk) + 1) + (8 + 16) + (8 + dataSize)
	buf := make([]byte, total)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(total-8))
	copy(buf[8:12], "WAVE")

	pos := 12
	copy(buf[pos:pos+4], "JUNK")
	binary.LittleEndian.PutUint32(buf[pos+4:pos+8], uint32(len(junk)))
	copy(buf[pos+8:pos+8+len(junk)], junk)
	pos += 8 + len(junk) + 1 // pad byte

	copy(buf[pos:pos+4], "fmt ")
	binary.LittleEndian.PutUint32(buf[pos+4:pos+8], 16)
	binary.LittleEndian.PutUint16(buf[pos+8:pos+10], 1)
	binary.LittleEndian.PutUint16(buf[pos+10:pos+12], 2)
	binary.LittleEndian.PutUint32(buf[pos+12:pos+16], uint32(sampleRate))
	binary.LittleEndian.PutUint32(buf[pos+16:pos+20], uint32(sampleRate*4))
	binary.LittleEndian.PutUint16(buf[pos+20:pos+22], 4)
	binary.LittleEndian.PutUint16(buf[pos+22:pos+24], 16)
	pos += 24

	copy(buf[pos:pos+4], "data")
	binary.LittleEndian.PutUint32(buf[pos+4:pos+8], uint32(dataSize))
	pos += 8
	for _, fr := range frames {
		binary.LittleEndian.PutUint16(buf[pos:pos+2], uint16(fr[0]))
		binary.LittleEndian.PutUint16(buf[pos+2:pos+4], uint16(fr[1]))
		pos += 4
	}
	return buf
}

func hasIssue(issues []string, substr string) bool {
	for _, iss := range issues {
		if strings.Contains(iss, substr) {
			return true
		}
	}
	return false
}
