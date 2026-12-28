// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/GeWuYou/GForge/internal/workspace"
)

func TestObserveStatCacheHitMissInvalidationAndWAVCloneIsolation(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()

	writePNG := func(rel string, w, h int, c color.NRGBA) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		img.SetNRGBA(0, 0, c)
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeWAV := func(rel string, sampleVal int16) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		dataLen := uint32(1600)
		b.WriteString("RIFF")
		_ = binary.Write(&b, binary.LittleEndian, 36+dataLen)
		b.WriteString("WAVEfmt ")
		_ = binary.Write(&b, binary.LittleEndian, uint32(16))
		_ = binary.Write(&b, binary.LittleEndian, uint16(1))
		_ = binary.Write(&b, binary.LittleEndian, uint16(1))
		_ = binary.Write(&b, binary.LittleEndian, uint32(16000))
		_ = binary.Write(&b, binary.LittleEndian, uint32(32000))
		_ = binary.Write(&b, binary.LittleEndian, uint16(2))
		_ = binary.Write(&b, binary.LittleEndian, uint16(16))
		b.WriteString("data")
		_ = binary.Write(&b, binary.LittleEndian, dataLen)
		for i := 0; i < int(dataLen/2); i++ {
			_ = binary.Write(&b, binary.LittleEndian, sampleVal)
		}
		if err := os.WriteFile(full, b.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	writePNG("assets/sprites/hero.png", 32, 32, color.NRGBA{R: 10, G: 200, B: 220, A: 255})
	writeWAV("assets/audio/hit.wav", 4000)
	writePNG("artifacts/screens/title.png", 64, 36, color.NRGBA{R: 220, G: 80, B: 40, A: 255})

	cfg := workspace.Config{
		SchemaVersion: 2,
		Project: workspace.ProjectConfig{
			ID:     "stat-cache-test",
			Name:   "Stat Cache Test",
			Engine: "generic",
		},
		Sources: []workspace.SourceConfig{
			{ID: "sprites", Domain: "sprite", Mode: "observe", Kind: "images", Paths: []string{"assets/sprites"}, Globs: []string{"**/*.png"}},
			{ID: "audio", Domain: "audio", Mode: "observe", Kind: "audio", Paths: []string{"assets/audio"}, Globs: []string{"**/*.wav"}},
			{ID: "media", Domain: "mediaqa", Mode: "observe", Kind: "media", Paths: []string{"artifacts/screens"}, Globs: []string{"**/*.png"}},
		},
	}
	if err := workspace.SaveConfig(root, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	workspace.ResetObserveStatCache()
	cat1, err := workspace.ObserveWorkspace(ctx, root, "")
	if err != nil {
		t.Fatalf("first observe: %v", err)
	}
	if len(cat1.Assets) != 3 {
		t.Fatalf("expected 3 assets, got %d", len(cat1.Assets))
	}
	hits1, misses1 := workspace.ObserveStatCacheStats()
	if hits1 != 0 || misses1 != 3 {
		t.Fatalf("after first observe: hits=%d misses=%d, want hits=0 misses=3", hits1, misses1)
	}

	// Mutate returned WAV metadata map and waveform slice to verify deep-clone isolation.
	var origSampleRate int
	var origWave0 float64
	var origHeroSHA string
	for _, a := range cat1.Assets {
		switch a.Domain {
		case "audio":
			origSampleRate = a.Metadata["sampleRate"].(int)
			wf := a.Metadata["waveform"].([]float64)
			origWave0 = wf[0]
			wf[0] = -999.5
			a.Metadata["sampleRate"] = 123
		case "sprite":
			origHeroSHA = a.SHA256
		}
	}

	// Second observe must hit the stat cache for all 3 files and return unmutated WAV metrics.
	cat2, err := workspace.ObserveWorkspace(ctx, root, "")
	if err != nil {
		t.Fatalf("second observe: %v", err)
	}
	hits2, misses2 := workspace.ObserveStatCacheStats()
	if hits2 != 3 || misses2 != 3 {
		t.Fatalf("after second observe: hits=%d misses=%d, want hits=3 misses=3", hits2, misses2)
	}
	for _, a := range cat2.Assets {
		if a.Domain == "audio" {
			if got := a.Metadata["sampleRate"].(int); got != origSampleRate {
				t.Fatalf("cached WAV sampleRate was mutated: got %d want %d", got, origSampleRate)
			}
			if got := a.Metadata["waveform"].([]float64)[0]; got != origWave0 {
				t.Fatalf("cached WAV waveform was mutated: got %v want %v", got, origWave0)
			}
		}
	}

	// Modify sprite size/content and bump WAV mtime -> expect 2 misses and 1 hit on third observe.
	writePNG("assets/sprites/hero.png", 64, 48, color.NRGBA{R: 250, G: 40, B: 90, A: 255})
	wavFull := filepath.Join(root, "assets", "audio", "hit.wav")
	future := time.Now().Add(5 * time.Second)
	if err := os.Chtimes(wavFull, future, future); err != nil {
		t.Fatalf("chtimes wav: %v", err)
	}

	cat3, err := workspace.ObserveWorkspace(ctx, root, "")
	if err != nil {
		t.Fatalf("third observe: %v", err)
	}
	hits3, misses3 := workspace.ObserveStatCacheStats()
	if hits3 != 4 || misses3 != 5 {
		t.Fatalf("after third observe: hits=%d misses=%d, want hits=4 misses=5", hits3, misses3)
	}
	for _, a := range cat3.Assets {
		if a.Domain == "sprite" {
			if a.SHA256 == origHeroSHA {
				t.Fatalf("expected updated SHA-256 after sprite modification")
			}
			if a.Metadata["width"] != 64 || a.Metadata["height"] != 48 {
				t.Fatalf("expected updated sprite dimensions 64x48, got %v x %v", a.Metadata["width"], a.Metadata["height"])
			}
		}
	}
}
