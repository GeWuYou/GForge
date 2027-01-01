// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package uichrome

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"math"

	"github.com/GeWuYou/GForge/internal/domain"
	"github.com/GeWuYou/GForge/internal/domain/palette"
)

const supersampleScale = 4

type plateRenderCtx struct {
	plate      PlateSpec
	state      string
	sw         int
	sh         int
	effChamfer float64
	bevelPx    float64
	grain      float64
	seed       uint64
	ramp       [7]palette.RGB
	recessed   bool
}

// BakePlateState procedurally renders one 9-slice UI plate/state at 4x supersampled
// resolution with exact horizontal mirror symmetry, chamfered corners, layered bevel
// lighting, and deterministic micro-grain, then downsamples via Lanczos-3.
func BakePlateState(spec ChromeSpec, plate PlateSpec, state string, ramp [7]string) (*image.NRGBA, error) {
	if err := validatePlateBakeArgs(plate, state); err != nil {
		return nil, err
	}
	baseRamp, err := parseRampHex(ramp)
	if err != nil {
		return nil, err
	}

	ctx := newPlateRenderCtx(spec, plate, state, adjustRampForState(baseRamp, state))
	hiRes := image.NewNRGBA(image.Rect(0, 0, ctx.sw, ctx.sh))
	for y := range ctx.sh {
		for x := range ctx.sw {
			hiRes.SetNRGBA(x, y, ctx.shadePixel(x, y))
		}
	}
	return ResizeLanczos(hiRes, plate.Width, plate.Height), nil
}

// BakeAllPlates bakes every plate and interactive state in spec as deterministic PNGs
// with SHA-256 checksums.
func BakeAllPlates(spec ChromeSpec, ramp [7]string) ([]BakedPlateImage, error) {
	if len(spec.Plates) == 0 {
		return nil, domain.InvalidInputError("chrome spec has no plates", nil)
	}
	out := make([]BakedPlateImage, 0, len(spec.Plates)*2)
	for _, plate := range spec.Plates {
		if len(plate.States) == 0 {
			return nil, domain.InvalidInputError(fmt.Sprintf("plate %q has no states", plate.ID), nil)
		}
		for _, state := range plate.States {
			img, err := BakePlateState(spec, plate, state, ramp)
			if err != nil {
				return nil, err
			}
			pngBytes, err := encodeDeterministicPNG(img)
			if err != nil {
				return nil, err
			}
			sum := sha256.Sum256(pngBytes)
			out = append(out, BakedPlateImage{
				PlateID:  plate.ID,
				State:    state,
				Width:    plate.Width,
				Height:   plate.Height,
				PNGBytes: pngBytes,
				SHA256:   hex.EncodeToString(sum[:]),
			})
		}
	}
	return out, nil
}

func validatePlateBakeArgs(plate PlateSpec, state string) error {
	if plate.Width < 16 || plate.Width > 512 || plate.Height < 16 || plate.Height > 512 {
		return domain.InvalidInputError(
			fmt.Sprintf("plate %q dimensions %dx%d out of range 16..512", plate.ID, plate.Width, plate.Height),
			nil,
		)
	}
	if !isValidPlateKind(plate.Kind) {
		return domain.InvalidInputError(fmt.Sprintf("unsupported plate kind %q", plate.Kind), nil)
	}
	if !isValidPlateState(state) {
		return domain.InvalidInputError(fmt.Sprintf("unsupported plate state %q", state), nil)
	}
	return nil
}

func isValidPlateKind(kind string) bool {
	switch kind {
	case KindPanelRecessed, KindPanelElevated, KindButton, KindTab, KindCard, KindSlot:
		return true
	default:
		return false
	}
}

func isValidPlateState(state string) bool {
	switch state {
	case StateNormal, StateHover, StatePressed, StateHoverPressed, StateDisabled, StateFocus:
		return true
	default:
		return false
	}
}

func parseRampHex(ramp [7]string) ([7]palette.RGB, error) {
	var parsed [7]palette.RGB
	for i, hexStr := range ramp {
		rgb, err := palette.ParseHex(hexStr)
		if err != nil {
			return parsed, fmt.Errorf("ramp stop %d: %w", i, err)
		}
		parsed[i] = rgb
	}
	return parsed, nil
}

func newPlateRenderCtx(spec ChromeSpec, plate PlateSpec, state string, ramp [7]palette.RGB) plateRenderCtx {
	sw := plate.Width * supersampleScale
	sh := plate.Height * supersampleScale

	maxChamfer := float64(min(plate.Width, plate.Height)) * 0.22
	effChamfer := math.Min(math.Max(0, float64(plate.CornerChamfer)), maxChamfer) * supersampleScale

	bevelWidth := plate.BevelWidth
	if bevelWidth < 1 {
		bevelWidth = 1
	} else if bevelWidth > 8 {
		bevelWidth = 8
	}
	bevelPx := float64(bevelWidth * supersampleScale)

	grain := math.Min(0.12, math.Max(0, plate.GrainStrength))
	if state == StateDisabled {
		grain *= 0.5
	}

	h := fnv.New64a()
	_, _ = h.Write([]byte(plate.ID))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(state))
	//nolint:gosec // Deterministic hash mix of user-provided integer seed.
	seed := uint64(spec.Seed) ^ h.Sum64()

	return plateRenderCtx{
		plate:      plate,
		state:      state,
		sw:         sw,
		sh:         sh,
		effChamfer: effChamfer,
		bevelPx:    bevelPx,
		grain:      grain,
		seed:       seed,
		ramp:       ramp,
		recessed:   plate.Kind == KindPanelRecessed || plate.Kind == KindSlot,
	}
}

func (c *plateRenderCtx) shadePixel(x, y int) color.NRGBA {
	// Exact horizontal mirror symmetry across 0..sw-1.
	symX := min(x, c.sw-1-x)
	distX := float64(symX)
	distTop := float64(y)
	distBot := float64(c.sh - 1 - y)
	distY := math.Min(distTop, distBot)

	alpha := 1.0
	edgeDist := math.Min(distX, distY)
	if c.effChamfer > 0 {
		chamferSDF := (distX + distY - c.effChamfer) / math.Sqrt2
		if chamferSDF <= -0.5 {
			return color.NRGBA{}
		}
		if chamferSDF < 0.5 {
			alpha = chamferSDF + 0.5
		}
		if chamferSDF < edgeDist {
			edgeDist = chamferSDF
		}
	}

	if c.state == StateFocus {
		return c.shadeFocusRing(edgeDist, alpha)
	}

	vNorm := float64(y) / float64(max(c.sh-1, 1))
	rgb := c.computeSurfaceRGB(distX, distTop, distBot, edgeDist, vNorm)
	if c.grain > 0 && edgeDist >= c.bevelPx {
		rgb = applySymmetricGrain(rgb, c.seed, symX, y, c.grain)
	}

	return color.NRGBA{
		R: clampByte(rgb.R),
		G: clampByte(rgb.G),
		B: clampByte(rgb.B),
		A: clampByte(alpha),
	}
}

func (c *plateRenderCtx) shadeFocusRing(edgeDist, outerAlpha float64) color.NRGBA {
	ringPx := math.Max(float64(2*supersampleScale), c.bevelPx)
	if edgeDist >= ringPx+0.5 {
		return color.NRGBA{}
	}
	innerAlpha := 1.0
	if edgeDist > ringPx-0.5 {
		innerAlpha = ringPx + 0.5 - edgeDist
	}
	alpha := clamp01(outerAlpha * innerAlpha)
	t := clamp01(edgeDist / ringPx)
	rgb := lerpRGB(c.ramp[6], c.ramp[5], t*0.55)
	return color.NRGBA{
		R: clampByte(rgb.R),
		G: clampByte(rgb.G),
		B: clampByte(rgb.B),
		A: clampByte(alpha),
	}
}

func (c *plateRenderCtx) computeSurfaceRGB(distX, distTop, distBot, edgeDist, vNorm float64) palette.RGB {
	if c.recessed {
		return c.shadeRecessed(distX, distTop, distBot, edgeDist, vNorm)
	}
	return c.shadeElevated(distX, distTop, distBot, edgeDist, vNorm)
}

func (c *plateRenderCtx) shadeRecessed(distX, distTop, distBot, edgeDist, vNorm float64) palette.RGB {
	if edgeDist < c.bevelPx {
		t := edgeDist / c.bevelPx
		if distBot <= distTop && distBot <= distX {
			return lerpRGB(c.ramp[4], c.ramp[3], t*0.55)
		}
		if distTop <= distX {
			return lerpRGB(c.ramp[3], c.ramp[2], t*0.50)
		}
		return lerpRGB(c.ramp[3], c.ramp[4], 0.35*(1.0-t))
	}
	innerLip := c.bevelPx + float64(supersampleScale)
	if edgeDist < innerLip {
		if distTop < distBot && distTop < distX {
			return c.ramp[0]
		}
		if distBot < distTop && distBot < distX {
			return lerpRGB(c.ramp[1], c.ramp[2], 0.65)
		}
		return lerpRGB(c.ramp[0], c.ramp[1], 0.55)
	}
	return lerpRGB(c.ramp[0], c.ramp[1], vNorm)
}

func (c *plateRenderCtx) shadeElevated(distX, distTop, distBot, edgeDist, vNorm float64) palette.RGB {
	if edgeDist < c.bevelPx {
		return c.shadeElevatedBevel(distX, distTop, distBot, edgeDist, vNorm)
	}
	creaseEnd := c.bevelPx + 2.0
	if edgeDist < creaseEnd {
		if distTop < distBot {
			return lerpRGB(c.ramp[2], c.ramp[3], 0.35)
		}
		return lerpRGB(c.ramp[1], c.ramp[2], 0.40)
	}
	topBody := c.ramp[2]
	botBody := c.ramp[1]
	if c.plate.Kind == KindButton || c.plate.Kind == KindTab {
		topBody = lerpRGB(c.ramp[2], c.ramp[3], 0.28)
		botBody = lerpRGB(c.ramp[1], c.ramp[2], 0.30)
	}
	if c.state == StatePressed || c.state == StateHoverPressed {
		return lerpRGB(botBody, topBody, vNorm)
	}
	return lerpRGB(topBody, botBody, vNorm)
}

func (c *plateRenderCtx) shadeElevatedBevel(distX, distTop, distBot, edgeDist, vNorm float64) palette.RGB {
	t := edgeDist / c.bevelPx
	topOuter, topInner := c.ramp[6], c.ramp[5]
	botOuter, botInner := c.ramp[3], c.ramp[2]
	if c.state == StatePressed || c.state == StateHoverPressed {
		topOuter, topInner = c.ramp[3], c.ramp[2]
		botOuter, botInner = c.ramp[5], c.ramp[4]
	}

	if distTop <= distX && distTop <= distBot {
		return lerpRGB(topOuter, topInner, t)
	}
	if distBot < distTop && distBot <= distX {
		return lerpRGB(botOuter, botInner, t*0.55)
	}
	sideBase := lerpRGB(c.ramp[4], c.ramp[3], vNorm*0.45)
	return lerpRGB(sideBase, c.ramp[3], t*0.25)
}

func adjustRampForState(base [7]palette.RGB, state string) [7]palette.RGB {
	var out [7]palette.RGB
	switch state {
	case StateHover:
		for i, c := range base {
			lift := 0.10
			if i >= 5 {
				lift = 0.16
			}
			out[i] = lerpRGB(c, palette.RGB{R: 1, G: 1, B: 1}, lift)
		}
	case StatePressed:
		for i, c := range base {
			scale := 0.90
			if i <= 2 {
				scale = 0.86
			}
			out[i] = scaleRGB(c, scale)
		}
	case StateHoverPressed:
		for i, c := range base {
			if i >= 5 {
				out[i] = lerpRGB(c, palette.RGB{R: 1, G: 1, B: 1}, 0.10)
			} else {
				out[i] = scaleRGB(c, 0.95)
			}
		}
	case StateFocus:
		for i, c := range base {
			if i >= 5 {
				out[i] = lerpRGB(c, palette.RGB{R: 1, G: 1, B: 1}, 0.18)
			} else {
				out[i] = c
			}
		}
	case StateDisabled:
		for i, c := range base {
			lum := 0.2126*c.R + 0.7152*c.G + 0.0722*c.B
			gray := palette.RGB{R: lum, G: lum, B: lum}
			muted := lerpRGB(c, gray, 0.65)
			out[i] = lerpRGB(muted, base[3], 0.15)
		}
	default:
		return base
	}
	return out
}

func applySymmetricGrain(rgb palette.RGB, seed uint64, symX, y int, strength float64) palette.RGB {
	//nolint:gosec // Non-negative pixel coordinates mixed into deterministic hash.
	h := splitMix64(seed ^ (uint64(symX) * 0x9E3779B97F4A7C15) ^ (uint64(y) * 0xBF58476D1CE4E5B9))
	noise := (float64(h&0xFFFF)/32767.5 - 1.0) * strength
	return palette.RGB{
		R: clamp01(rgb.R + noise),
		G: clamp01(rgb.G + noise),
		B: clamp01(rgb.B + noise),
	}
}

func splitMix64(x uint64) uint64 {
	x += 0x9E3779B97F4A7C15
	x = (x ^ (x >> 30)) * 0xBF58476D1CE4E5B9
	x = (x ^ (x >> 27)) * 0x94D049BB133111EB
	return x ^ (x >> 31)
}

func lerpRGB(a, b palette.RGB, t float64) palette.RGB {
	t = clamp01(t)
	return palette.RGB{
		R: a.R + (b.R-a.R)*t,
		G: a.G + (b.G-a.G)*t,
		B: a.B + (b.B-a.B)*t,
	}
}

func scaleRGB(c palette.RGB, factor float64) palette.RGB {
	return palette.RGB{
		R: clamp01(c.R * factor),
		G: clamp01(c.G * factor),
		B: clamp01(c.B * factor),
	}
}

func encodeDeterministicPNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("encode png: %w", err)
	}
	return buf.Bytes(), nil
}
