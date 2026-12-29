// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSafeJoinUnderRejectsSymlinkEscape(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires elevated privileges on Windows")
	}
	root := t.TempDir()
	outside := t.TempDir()
	secretFile := filepath.Join(outside, "escape.wav")
	if err := os.WriteFile(secretFile, []byte("RIFF"), 0o600); err != nil {
		t.Fatalf("write outside file: %v", err)
	}
	linkPath := filepath.Join(root, "escape.wav")
	if err := os.Symlink(secretFile, linkPath); err != nil {
		t.Fatalf("create symlink: %v", err)
	}

	if _, err := safeJoinUnder(root, "escape.wav"); err == nil {
		t.Fatalf("expected safeJoinUnder to reject symlink pointing outside root")
	}
	loader := NewDirSampleLoader(root)
	if _, err := loader("escape.wav", 44100); err == nil {
		t.Fatalf("expected NewDirSampleLoader to reject symlink escape")
	}
}

func TestFMSynthModulatorScalesPitchOnce(t *testing.T) {
	// Render an FM layer at pitchScale=2.0 and verify it produces identical waveform
	// to doubling CarrierHz directly at pitchScale=1.0 (proving pitchScale is not squared on mHz).
	c220 := 220.0
	c440 := 440.0
	baseLayer := LayerSpec{
		Type:         "fm",
		CarrierHz:    &c220,
		CarrierEndHz: &c220,
	}
	doubledLayer := LayerSpec{
		Type:         "fm",
		CarrierHz:    &c440,
		CarrierEndHz: &c440,
	}

	n := 4410
	bufScaled := renderFMLayer(baseLayer, 44100, n, 100, 0.1, 0.8, 2.0)
	bufDouble := renderFMLayer(doubledLayer, 44100, n, 100, 0.1, 0.8, 1.0)

	var maxDiff float64
	for i := 0; i < n; i++ {
		d := math.Abs(bufScaled[i] - bufDouble[i])
		if d > maxDiff {
			maxDiff = d
		}
	}
	if maxDiff > 1e-9 {
		t.Fatalf("FM modulator double-scaled pitchScale: maxDiff=%g", maxDiff)
	}
}
