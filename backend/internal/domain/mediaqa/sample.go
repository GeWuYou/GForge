// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mediaqa

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"image/png"
	"math"
)

const sampleCanvasSize = 192

// SampleVfxManifest generates a deterministic starter VfxPreviewManifest and
// two 192x192 procedural specimen PNGs on #12161E (unit_vanguard and plasma_ring)
// that pass all VFX001-VFX005 craft gates and golden-frame SHA-256 verification.
func SampleVfxManifest(id, name string) (VfxPreviewManifest, map[string][]byte) {
	if id == "" {
		id = "starter-vfx-preview"
	}
	if name == "" {
		name = "Starter VFX Craft Preview"
	}
	bg := DefaultVfxBackgroundRGB

	unitPNG := encodeSamplePNG(renderSampleUnitVanguard(bg))
	ringPNG := encodeSamplePNG(renderSamplePlasmaRing(bg))

	unitSHA := sha256Hex(unitPNG)
	ringSHA := sha256Hex(ringPNG)

	manifest := VfxPreviewManifest{
		SchemaVersion: 1,
		ID:            id,
		Name:          name,
		BackgroundRGB: bg,
		Specimens: []VfxSpecimenSpec{
			{
				Key:          "unit_vanguard",
				Name:         "Vanguard Unit Chassis",
				Category:     CategoryUnit,
				Path:         "unit_vanguard.png",
				GoldenSHA256: unitSHA,
			},
			{
				Key:          "plasma_ring",
				Name:         "Plasma Shockwave Ring",
				Category:     CategoryVFX,
				Path:         "plasma_ring.png",
				GoldenSHA256: ringSHA,
			},
		},
	}

	images := map[string][]byte{
		"unit_vanguard": unitPNG,
		"plasma_ring":   ringPNG,
	}
	return manifest, images
}

// SampleTrailerManifest builds a starter TrailerManifest declaring a 16:9 60fps
// master deliverable and a 20 MB-capped 720p 30fps chat_share variant.
func SampleTrailerManifest(id, name string) TrailerManifest {
	if id == "" {
		id = "starter-trailer"
	}
	if name == "" {
		name = "Starter Game Trailer"
	}
	targetDur := 60.0
	masterW, masterH, masterFPS := 1920, 1080, 60.0
	chatW, chatH, chatFPS, chatMaxMB := 1280, 720, 30.0, DefaultChatVariantMaxMB

	return TrailerManifest{
		SchemaVersion:     1,
		ID:                id,
		Name:              name,
		TargetDurationSec: &targetDur,
		Deliverables: map[string]TrailerDeliverableSpec{
			"master_16x9": {
				Path:        "master_16x9.mp4",
				Width:       &masterW,
				Height:      &masterH,
				FPS:         &masterFPS,
				DurationSec: &targetDur,
			},
			"chat_share": {
				Path:        "chat_share.mp4",
				Width:       &chatW,
				Height:      &chatH,
				FPS:         &chatFPS,
				DurationSec: &targetDur,
				MaxMB:       &chatMaxMB,
			},
		},
	}
}

func renderSampleUnitVanguard(bg [3]uint8) *image.NRGBA {
	img := newSolidNRGBA(sampleCanvasSize, sampleCanvasSize, bg)
	cx, cy := 96.0, 96.0

	chassisDark := color.NRGBA{R: 45, G: 58, B: 82, A: 255}
	armorMid := color.NRGBA{R: 78, G: 102, B: 138, A: 255}
	armorLight := color.NRGBA{R: 122, G: 150, B: 186, A: 255}
	rimBright := color.NRGBA{R: 220, G: 234, B: 248, A: 255}
	visorCyan := color.NRGBA{R: 72, G: 222, B: 246, A: 255}

	// Main armored silhouette kept inside [26..166] for >= 26 px safe edge margin.
	drawFilledEllipse(img, cx, cy+6, 56, 50, chassisDark)
	drawFilledEllipse(img, cx-44, cy+4, 22, 32, chassisDark)
	drawFilledEllipse(img, cx+44, cy+4, 22, 32, chassisDark)
	drawFilledEllipse(img, cx, cy-26, 34, 28, chassisDark)

	// Mid-tone beveled hull plates for rich structural shading spread.
	drawFilledEllipse(img, cx, cy+4, 44, 38, armorMid)
	drawFilledEllipse(img, cx-42, cy+2, 14, 22, armorMid)
	drawFilledEllipse(img, cx+42, cy+2, 14, 22, armorMid)
	drawFilledEllipse(img, cx, cy-26, 26, 20, armorLight)

	// Specular shoulder/crest rims and focal visor accent (~15% bright share).
	drawFilledEllipse(img, cx, cy-31, 18, 8, rimBright)
	drawFilledEllipse(img, cx, cy-22, 14, 5, visorCyan)
	drawFilledEllipse(img, cx, cy+10, 10, 10, visorCyan)
	drawFilledEllipse(img, cx-38, cy-6, 6, 8, rimBright)
	drawFilledEllipse(img, cx+38, cy-6, 6, 8, rimBright)
	return img
}

func renderSamplePlasmaRing(bg [3]uint8) *image.NRGBA {
	img := newSolidNRGBA(sampleCanvasSize, sampleCanvasSize, bg)
	cx, cy := 96.0, 96.0

	for y := 0; y < sampleCanvasSize; y++ {
		dy := float64(y) - cy
		for x := 0; x < sampleCanvasSize; x++ {
			dx := float64(x) - cx
			r := math.Hypot(dx, dy)
			angle := math.Atan2(dy, dx)

			ringDist := math.Abs(r - 54.0)
			ringGlow := math.Exp(-(ringDist * ringDist) / (2.0 * 11.0 * 11.0))
			coreGlow := math.Exp(-(r * r) / (2.0 * 16.0 * 16.0))
			arcMod := 0.85 + 0.15*math.Cos(angle*4.0)

			intensity := math.Max(ringGlow*arcMod, coreGlow*0.92)
			if intensity < 0.08 {
				continue
			}
			img.SetNRGBA(x, y, blendPlasmaColor(bg, clamp01(intensity)))
		}
	}
	return img
}

func blendPlasmaColor(bg [3]uint8, t float64) color.NRGBA {
	// Cool deep-indigo outer glow -> bright cyan mid ring -> white-cyan core crest.
	var r, g, b float64
	if t < 0.55 {
		u := t / 0.55
		r = float64(bg[0])*(1-u) + 42.0*u
		g = float64(bg[1])*(1-u) + 168.0*u
		b = float64(bg[2])*(1-u) + 226.0*u
	} else {
		u := (t - 0.55) / 0.45
		r = 42.0*(1-u) + 236.0*u
		g = 168.0*(1-u) + 250.0*u
		b = 226.0*(1-u) + 255.0*u
	}
	return color.NRGBA{
		R: clampByte(r),
		G: clampByte(g),
		B: clampByte(b),
		A: 255,
	}
}

func newSolidNRGBA(w, h int, bg [3]uint8) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	c := color.NRGBA{R: bg[0], G: bg[1], B: bg[2], A: 255}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func drawFilledEllipse(img *image.NRGBA, cx, cy, rx, ry float64, c color.NRGBA) {
	b := img.Bounds()
	minX := max(b.Min.X, int(math.Floor(cx-rx-1)))
	maxX := min(b.Max.X-1, int(math.Ceil(cx+rx+1)))
	minY := max(b.Min.Y, int(math.Floor(cy-ry-1)))
	maxY := min(b.Max.Y-1, int(math.Ceil(cy+ry+1)))
	invRX2 := 1.0 / (rx * rx)
	invRY2 := 1.0 / (ry * ry)

	for y := minY; y <= maxY; y++ {
		dy := float64(y) - cy
		dy2 := dy * dy * invRY2
		for x := minX; x <= maxX; x++ {
			dx := float64(x) - cx
			if dx*dx*invRX2+dy2 <= 1.0 {
				img.SetNRGBA(x, y, c)
			}
		}
	}
}

func encodeSamplePNG(img image.Image) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}
