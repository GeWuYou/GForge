// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package texture

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"golang.org/x/image/webp"
)

func TestEncodeLosslessWebPRoundTripPixelExact(t *testing.T) {
	cases := []struct {
		name string
		img  *image.NRGBA
	}{
		{
			name: "multi-color-alpha",
			img: func() *image.NRGBA {
				im := image.NewNRGBA(image.Rect(0, 0, 17, 13))
				for y := range 13 {
					for x := range 17 {
						im.SetNRGBA(x, y, color.NRGBA{
							R: uint8((x * 15) % 256),
							G: uint8((y * 19) % 256),
							B: uint8(((x + y) * 11) % 256),
							A: uint8((x*7 + y*13) % 256),
						})
					}
				}
				return im
			}(),
		},
		{
			name: "solid-opaque-constant-channels",
			img: func() *image.NRGBA {
				im := image.NewNRGBA(image.Rect(0, 0, 8, 8))
				for y := range 8 {
					for x := range 8 {
						im.SetNRGBA(x, y, color.NRGBA{R: 128, G: 128, B: 255, A: 255})
					}
				}
				return im
			}(),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := EncodeLosslessWebP(tc.img)
			if err != nil {
				t.Fatalf("EncodeLosslessWebP: %v", err)
			}
			if !bytes.HasPrefix(raw, []byte("RIFF")) || !bytes.Equal(raw[8:12], []byte("WEBP")) || !bytes.Equal(raw[12:16], []byte("VP8L")) {
				t.Fatalf("unexpected WebP header: %x", raw[:min(len(raw), 16)])
			}
			decoded, err := webp.Decode(bytes.NewReader(raw))
			if err != nil {
				t.Fatalf("golang.org/x/image/webp.Decode failed: %v", err)
			}
			if decoded.Bounds() != tc.img.Bounds() {
				t.Fatalf("decoded bounds %v != want %v", decoded.Bounds(), tc.img.Bounds())
			}
			b := tc.img.Bounds()
			for y := range b.Dy() {
				for x := range b.Dx() {
					want := tc.img.NRGBAAt(x, y)
					got := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA)
					if got != want {
						t.Fatalf("pixel (%d,%d) = %+v, want %+v", x, y, got, want)
					}
				}
			}
		})
	}
}

func TestEstimateCompressionSavings(t *testing.T) {
	etc1s := EstimateCompression(512, 512, 120000, 0, FormatKTX2, KTX2ModeETC1S, true)
	if !etc1s.EstimatedOutput || etc1s.Format != FormatKTX2 || etc1s.KTX2Mode != KTX2ModeETC1S {
		t.Fatalf("unexpected etc1s estimate: %+v", etc1s)
	}
	if etc1s.VRAMSavingsPct < 80.0 {
		t.Fatalf("expected >=80%% VRAM savings for ETC1S vs RGBA8, got %.2f%%", etc1s.VRAMSavingsPct)
	}

	uastc := EstimateCompression(512, 512, 120000, 0, FormatKTX2, KTX2ModeUASTC, true)
	if uastc.VRAMSavingsPct < 70.0 {
		t.Fatalf("expected >=70%% VRAM savings for UASTC vs RGBA8, got %.2f%%", uastc.VRAMSavingsPct)
	}

	webpEst := EstimateCompression(64, 64, 4000, 2200, FormatWebP, "", false)
	if webpEst.EstimatedOutput || webpEst.DiskSavingsPct <= 40.0 {
		t.Fatalf("unexpected webp exact savings: %+v", webpEst)
	}
}
