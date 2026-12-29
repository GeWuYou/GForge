// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/GeWuYou/GForge/internal/domain"
	"golang.org/x/image/webp"
)

func makeSamplePNGBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 16), G: uint8(y * 16), B: 180, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestEncodePNGToWebPPureGoFallback(t *testing.T) {
	t.Setenv("PATH", "")
	pngBytes := makeSamplePNGBytes(t)
	webpBytes, tool, err := EncodePNGToWebP(context.Background(), pngBytes, 85, true)
	if err != nil {
		t.Fatalf("EncodePNGToWebP fallback: %v", err)
	}
	if tool != "pure-go-vp8l" {
		t.Fatalf("tool = %q, want pure-go-vp8l", tool)
	}
	if _, err := webp.Decode(bytes.NewReader(webpBytes)); err != nil {
		t.Fatalf("pure-Go WebP output failed webp.Decode: %v", err)
	}
}

func TestEncodePNGToKTX2MissingToolErrorAndFakeToktx(t *testing.T) {
	pngBytes := makeSamplePNGBytes(t)
	t.Setenv("PATH", "")
	_, _, err := EncodePNGToKTX2(context.Background(), pngBytes, KTX2EncodeOptions{Mode: "etc1s", Mipmaps: true})
	var appErr *domain.AppError
	if !errors.As(err, &appErr) || appErr.Code != "tool_missing" {
		t.Fatalf("expected tool_missing AppError when toktx/basisu absent, got %v", err)
	}

	if runtime.GOOS == "windows" {
		return
	}
	tmpDir := t.TempDir()
	fakeToktx := filepath.Join(tmpDir, "toktx")
	// Fake toktx writes a KTX2 magic header to the second-to-last arg (outPath).
	script := "#!/bin/sh\nprev=\"\"\nfor a in \"$@\"; do out=\"$prev\"; prev=\"$a\"; done\nprintf '\\253KTX 20\\273\\r\\n\\032\\nFAKEKTX2' > \"$out\"\n"
	if wErr := os.WriteFile(fakeToktx, []byte(script), 0o755); wErr != nil {
		t.Fatal(wErr)
	}
	t.Setenv("PATH", tmpDir)
	ktxBytes, tool, encErr := EncodePNGToKTX2(context.Background(), pngBytes, KTX2EncodeOptions{Mode: "uastc", Mipmaps: true})
	if encErr != nil {
		t.Fatalf("EncodePNGToKTX2 with fake toktx: %v", encErr)
	}
	if tool != "toktx" || !bytes.Contains(ktxBytes, []byte("KTX 20")) {
		t.Fatalf("unexpected fake toktx result: tool=%q bytes=%q", tool, string(ktxBytes))
	}
}
