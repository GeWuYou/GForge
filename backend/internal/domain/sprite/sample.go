// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"image"
	"image/color"
	"math"
)

var (
	sampleArmorDark   = color.NRGBA{R: 46, G: 58, B: 78, A: 255}
	sampleArmorMid    = color.NRGBA{R: 88, G: 112, B: 146, A: 255}
	sampleArmorBright = color.NRGBA{R: 168, G: 198, B: 228, A: 255}
	sampleVisorCyan   = color.NRGBA{R: 56, G: 226, B: 244, A: 255}
	sampleAccentAmber = color.NRGBA{R: 242, G: 166, B: 74, A: 255}
)

// SampleSpriteSheet generates a stylized 4-row (idle, walk, attack, death) x 4-col
// (96x112 cells) procedural character sprite sheet with alpha bleed that passes
// both strict AuditLayerIntegrity (S1=0, S2=0, S3=0, S5=0) and AuditWalkGait.
func SampleSpriteSheet() (*image.NRGBA, SheetMeta) {
	const (
		cols  = 4
		rows  = 4
		cellW = 96
		cellH = 112
	)
	sheet := image.NewNRGBA(image.Rect(0, 0, cols*cellW, rows*cellH))

	for c := 0; c < cols; c++ {
		drawSampleIdleFrame(sheet, c*cellW, 0, c)
		drawSampleWalkFrame(sheet, c*cellW, cellH, c)
		drawSampleAttackFrame(sheet, c*cellW, 2*cellH, c)
		drawSampleDeathFrame(sheet, c*cellW, 3*cellH, c)
	}

	sheet = AlphaBleed(sheet, 2)
	meta := SheetMeta{
		Cols:                cols,
		Rows:                rows,
		CellWidth:           cellW,
		CellHeight:          cellH,
		StandingHeightRatio: roundTo(88.0/float64(cellH), 6),
		BottomPadRatio:      roundTo(8.0/float64(cellH), 6),
		AnchorXRatio:        0.5,
		AnchorMode:          AnchorModeFoot,
		Animations: map[string]int{
			"idle":   0,
			"walk":   1,
			"attack": 2,
			"death":  3,
		},
		FPS: 8.0,
	}
	return sheet, meta
}

func drawSampleIdleFrame(img *image.NRGBA, ox, oy, frame int) {
	cx := float64(ox + 48)
	bob := [4]float64{0, 1.5, 2.5, 1.5}[frame]
	// Grounded curved legs.
	drawCapsule(img, cx-7, float64(oy)+68+bob, cx-9, float64(oy)+100, 5.2, sampleArmorDark)
	drawCapsule(img, cx+7, float64(oy)+68+bob, cx+9, float64(oy)+100, 5.2, sampleArmorBright)
	fillEllipse(img, cx-9, float64(oy)+101, 6.5, 3.8, sampleArmorDark)
	fillEllipse(img, cx+9, float64(oy)+101, 6.5, 3.8, sampleArmorBright)
	// Torso, pauldrons, arms, and helmet.
	drawSampleUpperBody(img, cx, float64(oy)+bob, 0, 0)
}

func drawSampleWalkFrame(img *image.NRGBA, ox, oy, frame int) {
	cx := float64(ox + 48)
	bob := [4]float64{2.0, 0.0, 2.0, 0.0}[frame]
	hipY := float64(oy) + 66.0 + bob
	footY := float64(oy) + 100.0

	switch frame {
	case 0: // Wide stride: right leg bright forward, left leg dark trailing.
		drawCapsule(img, cx-4, hipY, cx-21, footY, 5.0, sampleArmorDark)
		fillEllipse(img, cx-22, footY+1, 6.0, 3.5, sampleArmorDark)
		drawCapsule(img, cx+4, hipY, cx+21, footY, 5.2, sampleArmorBright)
		fillEllipse(img, cx+22, footY+1, 6.2, 3.5, sampleArmorBright)
	case 1: // Narrow passing step with bent-knee silhouette (avoids vertical straight edges).
		drawCapsule(img, cx-3, hipY, cx+3, hipY+17, 4.6, sampleArmorDark)
		drawCapsule(img, cx+3, hipY+17, cx-2, footY, 4.5, sampleArmorDark)
		drawCapsule(img, cx+2, hipY, cx+5, hipY+15, 4.8, sampleArmorMid)
		drawCapsule(img, cx+5, hipY+15, cx+1, footY, 4.6, sampleArmorMid)
		fillEllipse(img, cx+1, footY+1, 6.2, 3.6, sampleArmorMid)
	case 2: // Wide stride opposite: left leg bright, right leg dark.
		drawCapsule(img, cx+4, hipY, cx+21, footY, 5.0, sampleArmorDark)
		fillEllipse(img, cx+22, footY+1, 6.0, 3.5, sampleArmorDark)
		drawCapsule(img, cx-4, hipY, cx-21, footY, 5.2, sampleArmorBright)
		fillEllipse(img, cx-22, footY+1, 6.2, 3.5, sampleArmorBright)
	default: // Narrow passing step opposite with bent-knee silhouette.
		drawCapsule(img, cx+3, hipY, cx-3, hipY+17, 4.6, sampleArmorDark)
		drawCapsule(img, cx-3, hipY+17, cx+2, footY, 4.5, sampleArmorDark)
		drawCapsule(img, cx-2, hipY, cx-5, hipY+15, 4.8, sampleArmorMid)
		drawCapsule(img, cx-5, hipY+15, cx-1, footY, 4.6, sampleArmorMid)
		fillEllipse(img, cx-1, footY+1, 6.2, 3.6, sampleArmorMid)
	}

	armSwing := [4]float64{9.0, 2.0, -9.0, -2.0}[frame]
	drawSampleUpperBody(img, cx, float64(oy)+bob, armSwing, 0)
}

func drawSampleAttackFrame(img *image.NRGBA, ox, oy, frame int) {
	cx := float64(ox + 48)
	// Braced stance legs.
	drawCapsule(img, cx-6, float64(oy)+68, cx-16, float64(oy)+100, 5.0, sampleArmorDark)
	drawCapsule(img, cx+6, float64(oy)+68, cx+15, float64(oy)+100, 5.2, sampleArmorBright)
	fillEllipse(img, cx-17, float64(oy)+101, 6.2, 3.5, sampleArmorDark)
	fillEllipse(img, cx+16, float64(oy)+101, 6.2, 3.5, sampleArmorBright)

	// Upper body + weapon arc connected directly to hand so S2 stays 0.
	drawSampleUpperBody(img, cx, float64(oy)+1.0, 6.0, float64(frame))
	handX := cx + 14 + float64(frame)*4.5
	handY := float64(oy) + 48 - float64(frame)*3.0
	tipX := handX + [4]float64{-6, 8, 22, 16}[frame]
	tipY := handY + [4]float64{-18, -20, -6, 12}[frame]
	drawCapsule(img, handX, handY, tipX, tipY, 3.6, sampleVisorCyan)
	fillEllipse(img, tipX, tipY, 5.0, 5.0, sampleAccentAmber)
}

func drawSampleDeathFrame(img *image.NRGBA, ox, oy, frame int) {
	cx := float64(ox + 48)
	drop := float64(frame) * 14.0
	tilt := float64(frame) * 7.5
	baseY := float64(oy) + 98.0

	// Collapsing curved armor silhouette remaining 1 connected component and rounded (no S3 cuts).
	drawCapsule(img, cx-10, baseY-24+drop*0.45, cx-16-tilt*0.4, baseY, 5.2, sampleArmorDark)
	drawCapsule(img, cx+4, baseY-22+drop*0.45, cx+12+tilt*0.3, baseY, 5.2, sampleArmorMid)
	fillEllipse(img, cx-tilt*0.5, float64(oy)+52+drop*0.72, 15.0+float64(frame)*2.2, 18.0-float64(frame)*2.2, sampleArmorMid)
	fillEllipse(img, cx-tilt*0.9, float64(oy)+30+drop*1.05, 11.5, 11.0, sampleArmorBright)
	fillEllipse(img, cx-tilt*0.9+4, float64(oy)+30+drop*1.05, 5.0, 2.8, sampleVisorCyan)
}

func drawSampleUpperBody(img *image.NRGBA, cx, oy, armSwing, lean float64) {
	// Back arm.
	drawCapsule(img, cx-12, oy+42, cx-16-armSwing*0.5, oy+62, 4.4, sampleArmorDark)
	// Torso (strictly centered on cx so walk torso jitter ~ 0).
	fillEllipse(img, cx, oy+53, 14.5, 18.5, sampleArmorMid)
	fillEllipse(img, cx, oy+49, 10.5, 12.0, sampleArmorBright)
	fillEllipse(img, cx, oy+51, 4.0, 4.5, sampleAccentAmber)
	// Rounded shoulders.
	fillEllipse(img, cx-13, oy+41, 6.2, 5.8, sampleArmorDark)
	fillEllipse(img, cx+13, oy+41, 6.2, 5.8, sampleArmorBright)
	// Front arm.
	drawCapsule(img, cx+12, oy+42, cx+16+armSwing*0.5+lean, oy+62-lean*1.5, 4.6, sampleArmorBright)
	// Neck & rounded helmet.
	fillEllipse(img, cx, oy+34, 6.0, 5.0, sampleArmorDark)
	fillEllipse(img, cx, oy+24, 11.5, 11.2, sampleArmorBright)
	fillEllipse(img, cx+4.5, oy+24, 5.5, 3.2, sampleVisorCyan)
}

func fillEllipse(img *image.NRGBA, cx, cy, rx, ry float64, c color.NRGBA) {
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
		row := img.PixOffset(0, y)
		for x := minX; x <= maxX; x++ {
			dx := float64(x) - cx
			if dx*dx*invRX2+dy2 <= 1.0 {
				off := row + x*4
				img.Pix[off] = c.R
				img.Pix[off+1] = c.G
				img.Pix[off+2] = c.B
				img.Pix[off+3] = c.A
			}
		}
	}
}

func drawCapsule(img *image.NRGBA, x0, y0, x1, y1, radius float64, c color.NRGBA) {
	b := img.Bounds()
	minX := max(b.Min.X, int(math.Floor(math.Min(x0, x1)-radius-1)))
	maxX := min(b.Max.X-1, int(math.Ceil(math.Max(x0, x1)+radius+1)))
	minY := max(b.Min.Y, int(math.Floor(math.Min(y0, y1)-radius-1)))
	maxY := min(b.Max.Y-1, int(math.Ceil(math.Max(y0, y1)+radius+1)))

	abx, aby := x1-x0, y1-y0
	abLen2 := abx*abx + aby*aby
	r2 := radius * radius

	for y := minY; y <= maxY; y++ {
		py := float64(y) - y0
		row := img.PixOffset(0, y)
		for x := minX; x <= maxX; x++ {
			px := float64(x) - x0
			t := 0.0
			if abLen2 > 1e-6 {
				t = math.Max(0.0, math.Min(1.0, (px*abx+py*aby)/abLen2))
			}
			dx := px - t*abx
			dy := py - t*aby
			if dx*dx+dy*dy <= r2 {
				off := row + x*4
				img.Pix[off] = c.R
				img.Pix[off+1] = c.G
				img.Pix[off+2] = c.B
				img.Pix[off+3] = c.A
			}
		}
	}
}
