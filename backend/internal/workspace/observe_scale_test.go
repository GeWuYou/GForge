// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package workspace_test

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/GeWuYou/GForge/internal/workspace"
)

func TestObserve10kAssetsBoundedLRUAndStreamingHash(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()

	// Create 1 tiny PNG template and a multi-megabyte loose .mp4 stub to verify streaming hashing.
	var pngBuf bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	img.SetNRGBA(0, 0, color.NRGBA{R: 40, G: 180, B: 220, A: 255})
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	pngBytes := pngBuf.Bytes()

	// Create 10,000 synthetic observed assets across 20 shard dirs.
	const totalAssets = 10000
	for i := 0; i < totalAssets; i++ {
		shard := filepath.Join(root, "assets", fmt.Sprintf("b%02d", i%20))
		if i < 20 {
			if err := os.MkdirAll(shard, 0o750); err != nil {
				t.Fatalf("mkdir shard: %v", err)
			}
		}
		p := filepath.Join(shard, fmt.Sprintf("tile_%05d.png", i))
		if err := os.WriteFile(p, pngBytes, 0o600); err != nil {
			t.Fatalf("write png %d: %v", i, err)
		}
	}

	// Add a loose 10 MiB .mp4 trailer to verify streaming SHA-256 (zero 8 MiB cutoff, zero whole-file read).
	mediaDir := filepath.Join(root, "docs", "media")
	if err := os.MkdirAll(mediaDir, 0o750); err != nil {
		t.Fatalf("mkdir media: %v", err)
	}
	mp4Path := filepath.Join(mediaDir, "teaser.mp4")
	mp4File, err := os.Create(mp4Path) //nolint:gosec // G304: test temp path
	if err != nil {
		t.Fatalf("create mp4: %v", err)
	}
	chunk := bytes.Repeat([]byte("GFORGE-MP4-FRAME"), 64*1024/16) // 64 KiB
	for i := 0; i < 160; i++ {                                    // 10 MiB
		if _, err := mp4File.Write(chunk); err != nil {
			_ = mp4File.Close()
			t.Fatalf("write mp4 chunk: %v", err)
		}
	}
	if err := mp4File.Close(); err != nil {
		t.Fatalf("close mp4: %v", err)
	}

	cfg := workspace.Config{
		SchemaVersion: 2,
		Project: workspace.ProjectConfig{
			ID:     "scale-10k",
			Name:   "Scale 10k",
			Engine: "generic",
		},
		Sources: []workspace.SourceConfig{
			{
				ID:     "sprites",
				Domain: "sprite",
				Mode:   "observe",
				Kind:   "images",
				Paths:  []string{"assets"},
				Globs:  []string{"**/*.png"},
			},
			{
				ID:     "media",
				Domain: "mediaqa",
				Mode:   "observe",
				Kind:   "media",
				Paths:  []string{"docs/media"},
				Globs:  []string{"**/*.mp4"},
			},
		},
	}
	if err := workspace.SaveConfig(root, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	workspace.ResetObserveStatCache()
	startCold := time.Now()
	cat1, err := workspace.ObserveWorkspace(ctx, root, "")
	if err != nil {
		t.Fatalf("cold observe: %v", err)
	}
	coldDur := time.Since(startCold)
	if len(cat1.Assets) != totalAssets+1 {
		t.Fatalf("expected %d assets, got %d", totalAssets+1, len(cat1.Assets))
	}

	// Verify loose 10 MiB .mp4 got a full 64-char streaming SHA-256.
	foundMP4 := false
	for _, a := range cat1.Assets {
		if strings.HasSuffix(a.RelPath, "teaser.mp4") {
			foundMP4 = true
			if len(a.SHA256) != 64 {
				t.Fatalf("expected 64-char streaming sha256 for 10 MiB mp4, got %q", a.SHA256)
			}
			if a.ByteSize != 10*1024*1024 {
				t.Fatalf("expected 10 MiB byteSize, got %d", a.ByteSize)
			}
		}
	}
	if !foundMP4 {
		t.Fatal("expected loose teaser.mp4 to be observed")
	}

	if cacheLen := workspace.ObserveStatCacheLen(); cacheLen != totalAssets+1 || cacheLen > workspace.MaxObserveStatCacheEntries {
		t.Fatalf("unexpected bounded LRU cache len=%d (max=%d)", cacheLen, workspace.MaxObserveStatCacheEntries)
	}
	hits1, misses1 := workspace.ObserveStatCacheStats()
	if hits1 != 0 || misses1 != totalAssets+1 {
		t.Fatalf("cold stats hits=%d misses=%d, want 0/%d", hits1, misses1, totalAssets+1)
	}

	// Warm observe must achieve 100% cache hits with zero misses.
	startWarm := time.Now()
	cat2, err := workspace.ObserveWorkspace(ctx, root, "")
	if err != nil {
		t.Fatalf("warm observe: %v", err)
	}
	warmDur := time.Since(startWarm)
	if len(cat2.Assets) != totalAssets+1 {
		t.Fatalf("warm observe count = %d, want %d", len(cat2.Assets), totalAssets+1)
	}
	hits2, misses2 := workspace.ObserveStatCacheStats()
	if hits2 != totalAssets+1 || misses2 != totalAssets+1 {
		t.Fatalf("warm stats hits=%d misses=%d, want %d/%d", hits2, misses2, totalAssets+1, totalAssets+1)
	}
	t.Logf("10,001 assets observed: cold=%s warm=%s cacheLen=%d", coldDur, warmDur, workspace.ObserveStatCacheLen())
}

func TestObserveGlobMemoizedMultiDoubleStar(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	deep := filepath.Join(root, "a", "b", "c", "d", "e", "f", "g", "h", "i", "j")
	if err := os.MkdirAll(deep, 0o750); err != nil {
		t.Fatal(err)
	}
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, image.NewNRGBA(image.Rect(0, 0, 4, 4)))
	if err := os.WriteFile(filepath.Join(deep, "sprite.png"), pngBuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := workspace.Config{
		SchemaVersion: 2,
		Project:       workspace.ProjectConfig{ID: "glob-memo", Name: "Glob Memo", Engine: "generic"},
		Sources: []workspace.SourceConfig{
			{
				ID:     "deep",
				Domain: "sprite",
				Mode:   "observe",
				Kind:   "images",
				Paths:  []string{"a"},
				// Pathological multi-** pattern that would blow up exponentially without memoization.
				Globs:   []string{"**/**/**/**/**/sprite.png"},
				Exclude: []string{"**/**/**/**/**/never_match_*.png"},
			},
		},
	}
	if err := workspace.SaveConfig(root, cfg); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	cat, err := workspace.ObserveWorkspace(ctx, root, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Assets) != 1 {
		t.Fatalf("expected 1 deep asset, got %d", len(cat.Assets))
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("memoized glob took too long: %s", elapsed)
	}
}
