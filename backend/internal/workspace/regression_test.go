// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func buildTestWAV(audioFmt, channels, bitsPerSample uint16, sampleRate uint32, data []byte) []byte {
	var buf bytes.Buffer
	blockAlign := channels * (bitsPerSample / 8)
	byteRate := sampleRate * uint32(blockAlign)
	riffSize := uint32(36 + len(data))

	buf.WriteString("RIFF")
	_ = binary.Write(&buf, binary.LittleEndian, riffSize)
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(&buf, binary.LittleEndian, audioFmt)
	_ = binary.Write(&buf, binary.LittleEndian, channels)
	_ = binary.Write(&buf, binary.LittleEndian, sampleRate)
	_ = binary.Write(&buf, binary.LittleEndian, byteRate)
	_ = binary.Write(&buf, binary.LittleEndian, blockAlign)
	_ = binary.Write(&buf, binary.LittleEndian, bitsPerSample)
	buf.WriteString("data")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(len(data)))
	buf.Write(data)
	return buf.Bytes()
}

func TestAnalyzeWAVMetricsMultiChannelAndFormats(t *testing.T) {
	// 24-bit stereo PCM with signal ONLY in the right channel (left channel silent).
	var pcm24 bytes.Buffer
	const frames = 256
	for i := 0; i < frames; i++ {
		// Left channel = 0
		pcm24.Write([]byte{0x00, 0x00, 0x00})
		// Right channel = +0.5 full scale (0x400000 in 24-bit signed little-endian)
		pcm24.Write([]byte{0x00, 0x00, 0x40})
	}
	wav24 := buildTestWAV(1, 2, 24, 48000, pcm24.Bytes())
	meta24, ok := analyzeWAVMetrics(wav24)
	if !ok {
		t.Fatalf("expected 24-bit stereo PCM WAV to analyze cleanly")
	}
	peakDB, _ := meta24["peakDb"].(float64)
	if math.Abs(peakDB-(-6.02)) > 0.2 {
		t.Fatalf("24-bit right-channel peakDb = %.2f, want ~ -6.02 dBFS", peakDB)
	}

	// 32-bit IEEE float stereo WAV with signal in right channel at 0.25 amplitude.
	var flt32 bytes.Buffer
	for i := 0; i < frames; i++ {
		_ = binary.Write(&flt32, binary.LittleEndian, float32(0.0))
		_ = binary.Write(&flt32, binary.LittleEndian, float32(0.25))
	}
	wav32 := buildTestWAV(3, 2, 32, 44100, flt32.Bytes())
	meta32, ok := analyzeWAVMetrics(wav32)
	if !ok {
		t.Fatalf("expected 32-bit float stereo WAV to analyze cleanly")
	}
	peak32, _ := meta32["peakDb"].(float64)
	if math.Abs(peak32-(-12.04)) > 0.2 {
		t.Fatalf("32-bit float right-channel peakDb = %.2f, want ~ -12.04 dBFS", peak32)
	}

	// Unsupported audio format (e.g. ADPCM = 2) must be rejected.
	badFmt := buildTestWAV(2, 1, 16, 44100, make([]byte, 64))
	if _, ok := analyzeWAVMetrics(badFmt); ok {
		t.Fatalf("expected unsupported audioFormat=2 to return ok=false")
	}
}

func TestUpdateProvenanceCustomPathAndPerPackMarkers(t *testing.T) {
	wsDir := t.TempDir()
	cfg, err := InitWorkspace(wsDir, "prov-test", "Prov Test", "godot4")
	if err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	cfg.SchemaVersion = 2
	cfg.Project.Provenance = "docs/PROVENANCE.md"
	if err := SaveConfig(wsDir, cfg); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	if _, err := UpdateProvenanceEntries(wsDir, "audio-exports:pack-a", "Cue", []ProvenanceEntry{
		{Target: "wav", Scope: "pack-a", RelPath: "audio/a.wav", SHA256: "abc123", Bytes: 42},
	}); err != nil {
		t.Fatalf("UpdateProvenanceEntries pack-a: %v", err)
	}
	if _, err := UpdateProvenanceEntries(wsDir, "audio-exports:pack-b", "Cue", []ProvenanceEntry{
		{Target: "wav", Scope: "pack-b", RelPath: "audio/b.wav", SHA256: "def456", Bytes: 84},
	}); err != nil {
		t.Fatalf("UpdateProvenanceEntries pack-b: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(wsDir, "docs", "PROVENANCE.md"))
	if err != nil {
		t.Fatalf("read custom provenance path: %v", err)
	}
	body := string(raw)
	if !strings.Contains(body, "audio/a.wav") || !strings.Contains(body, "audio/b.wav") {
		t.Fatalf("expected both packs preserved in custom provenance file, got:\n%s", body)
	}
}

func TestGitStatusMapHandlesSpacesAndNonASCII(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	wsDir := t.TempDir()
	runGit := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = wsDir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}
	runGit("init")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test")

	spaced := filepath.Join(wsDir, "assets", "hero idle.png")
	nonASCII := filepath.Join(wsDir, "assets", "角色_stand.png")
	_ = os.MkdirAll(filepath.Dir(spaced), 0o755)
	_ = os.WriteFile(spaced, []byte("v1"), 0o600)
	_ = os.WriteFile(nonASCII, []byte("v1"), 0o600)

	statusMap := GitStatusMap(context.Background(), wsDir)
	if statusMap["assets/hero idle.png"] != "untracked" {
		t.Fatalf("spaced file status = %q, want untracked (map=%v)", statusMap["assets/hero idle.png"], statusMap)
	}
	if statusMap["assets/角色_stand.png"] != "untracked" {
		t.Fatalf("non-ASCII file status = %q, want untracked (map=%v)", statusMap["assets/角色_stand.png"], statusMap)
	}
}
