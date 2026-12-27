// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package palette

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

// RGB holds gamma-encoded sRGB components in [0, 1].
type RGB struct {
	R float64
	G float64
	B float64
}

// LinearRGB holds linear-light sRGB components in [0, 1].
type LinearRGB struct {
	R float64
	G float64
	B float64
}

// OKLab holds perceptual lightness L in [0, 1] and opponent axes A, B.
type OKLab struct {
	L float64
	A float64
	B float64
}

// OKLCH holds cylindrical OKLab coordinates with Hue H in [0, 360).
type OKLCH struct {
	L float64
	C float64
	H float64
}

// SRGBToLinear converts a single sRGB channel in [0, 1] to linear light.
func SRGBToLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

// LinearToSRGB converts a single linear-light channel in [0, 1] to sRGB.
func LinearToSRGB(v float64) float64 {
	if v <= 0.0031308 {
		return 12.92 * v
	}
	return 1.055*math.Pow(v, 1.0/2.4) - 0.055
}

// LinearSRGBToOKLab converts linear sRGB to OKLab using Björn Ottosson's exact matrices.
func LinearSRGBToOKLab(c LinearRGB) OKLab {
	l := 0.4122214708*c.R + 0.5363325363*c.G + 0.0514459929*c.B
	m := 0.2119034982*c.R + 0.6806995451*c.G + 0.1073969566*c.B
	s := 0.0883024619*c.R + 0.2817188376*c.G + 0.6299787005*c.B

	lRoot := math.Cbrt(l)
	mRoot := math.Cbrt(m)
	sRoot := math.Cbrt(s)

	return OKLab{
		L: 0.2104542553*lRoot + 0.7936177850*mRoot - 0.0040720468*sRoot,
		A: 1.9779984951*lRoot - 2.4285922050*mRoot + 0.4505937099*sRoot,
		B: 0.0259040371*lRoot + 0.7827717662*mRoot - 0.8086757660*sRoot,
	}
}

// OKLabToLinearSRGB converts OKLab to linear sRGB using Björn Ottosson's exact inverse matrices.
func OKLabToLinearSRGB(c OKLab) LinearRGB {
	lRoot := c.L + 0.3963377774*c.A + 0.2158037573*c.B
	mRoot := c.L - 0.1055613458*c.A - 0.0638541728*c.B
	sRoot := c.L - 0.0894841775*c.A - 1.2914855480*c.B

	l := lRoot * lRoot * lRoot
	m := mRoot * mRoot * mRoot
	s := sRoot * sRoot * sRoot

	return LinearRGB{
		R: +4.0767416621*l - 3.3077115913*m + 0.2309699292*s,
		G: -1.2684380046*l + 2.6097574011*m - 0.3413193965*s,
		B: -0.0041960863*l - 0.7034186147*m + 1.7076147010*s,
	}
}

// OKLabToOKLCH converts Cartesian OKLab coordinates to cylindrical OKLCH.
func OKLabToOKLCH(c OKLab) OKLCH {
	chroma := math.Hypot(c.A, c.B)
	hue := 0.0
	if chroma > 1e-7 {
		hue = math.Atan2(c.B, c.A) * 180.0 / math.Pi
		hue = normalizeHue(hue)
	}
	return OKLCH{L: c.L, C: chroma, H: hue}
}

// OKLCHToOKLab converts cylindrical OKLCH coordinates to Cartesian OKLab.
func OKLCHToOKLab(c OKLCH) OKLab {
	rad := c.H * math.Pi / 180.0
	return OKLab{
		L: c.L,
		A: c.C * math.Cos(rad),
		B: c.C * math.Sin(rad),
	}
}

// RGBToOKLCH converts sRGB [0, 1] to cylindrical OKLCH.
func RGBToOKLCH(rgb RGB) OKLCH {
	lin := LinearRGB{
		R: SRGBToLinear(clamp01(rgb.R)),
		G: SRGBToLinear(clamp01(rgb.G)),
		B: SRGBToLinear(clamp01(rgb.B)),
	}
	return OKLabToOKLCH(LinearSRGBToOKLab(lin))
}

// OKLCHToSRGB converts OKLCH to gamut-mapped sRGB strictly within [0, 1],
// preserving L and H via binary search on chroma when out of sRGB gamut.
func OKLCHToSRGB(c OKLCH) RGB {
	l := clamp01(c.L)
	if l <= 0 {
		return RGB{R: 0, G: 0, B: 0}
	}
	if l >= 1 {
		return RGB{R: 1, G: 1, B: 1}
	}
	chroma := math.Max(0, c.C)
	hue := normalizeHue(c.H)

	direct := OKLabToLinearSRGB(OKLCHToOKLab(OKLCH{L: l, C: chroma, H: hue}))
	if isLinearInGamut(direct) {
		return linearToClampedSRGB(direct)
	}

	lo := 0.0
	hi := chroma
	for range 24 {
		mid := 0.5 * (lo + hi)
		cand := OKLabToLinearSRGB(OKLCHToOKLab(OKLCH{L: l, C: mid, H: hue}))
		if isLinearInGamut(cand) {
			lo = mid
		} else {
			hi = mid
		}
	}
	best := OKLabToLinearSRGB(OKLCHToOKLab(OKLCH{L: l, C: lo, H: hue}))
	return linearToClampedSRGB(best)
}

// ParseHex parses a #RRGGBB hex string into an sRGB color.
func ParseHex(hex string) (RGB, error) {
	trimmed := strings.TrimSpace(hex)
	if len(trimmed) != 7 || trimmed[0] != '#' {
		return RGB{}, domain.InvalidInputError(fmt.Sprintf("invalid hex color %q", hex), nil)
	}
	val, err := strconv.ParseUint(trimmed[1:], 16, 32)
	if err != nil {
		return RGB{}, domain.InvalidInputError(fmt.Sprintf("invalid hex color %q", hex), nil)
	}
	return RGB{
		R: float64((val>>16)&0xFF) / 255.0,
		G: float64((val>>8)&0xFF) / 255.0,
		B: float64(val&0xFF) / 255.0,
	}, nil
}

// FormatHex formats an sRGB color in [0, 1] as uppercase #RRGGBB.
func FormatHex(rgb RGB) string {
	r := clampByte(rgb.R)
	g := clampByte(rgb.G)
	b := clampByte(rgb.B)
	return fmt.Sprintf("#%02X%02X%02X", r, g, b)
}

// OKLabDistance returns Euclidean distance (ΔE_OK) between two OKLab colors.
func OKLabDistance(a, b OKLab) float64 {
	dl := a.L - b.L
	da := a.A - b.A
	db := a.B - b.B
	return math.Sqrt(dl*dl + da*da + db*db)
}

// WCAGContrast computes the WCAG 2.1 contrast ratio in [1, 21] between fg and bg.
func WCAGContrast(fg, bg RGB) float64 {
	l1 := relativeLuminance(fg)
	l2 := relativeLuminance(bg)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

// APCALc computes the APCA-W3 (0.0.98G-4g) signed perceptual lightness contrast Lc.
// Positive Lc indicates dark text on light background; negative Lc indicates light text on dark.
func APCALc(text, bg RGB) float64 {
	yTxt := apcaLuminance(text)
	yBg := apcaLuminance(bg)
	if math.Abs(yBg-yTxt) < 0.0005 {
		return 0
	}
	if yBg > yTxt {
		sapc := (math.Pow(yBg, 0.56) - math.Pow(yTxt, 0.57)) * 1.14
		if sapc < 0.1 {
			return 0
		}
		return (sapc - 0.027) * 100.0
	}
	sapc := (math.Pow(yBg, 0.65) - math.Pow(yTxt, 0.62)) * 1.14
	if sapc > -0.1 {
		return 0
	}
	return (sapc + 0.027) * 100.0
}

func apcaLuminance(c RGB) float64 {
	y := 0.2126729*math.Pow(clamp01(c.R), 2.4) +
		0.7151522*math.Pow(clamp01(c.G), 2.4) +
		0.0721750*math.Pow(clamp01(c.B), 2.4)
	if y < 0.022 {
		y += math.Pow(0.022-y, 1.414)
	}
	return y
}

func relativeLuminance(c RGB) float64 {
	return 0.2126*SRGBToLinear(clamp01(c.R)) +
		0.7152*SRGBToLinear(clamp01(c.G)) +
		0.0722*SRGBToLinear(clamp01(c.B))
}

func isLinearInGamut(c LinearRGB) bool {
	const eps = 1e-6
	return c.R >= -eps && c.R <= 1+eps &&
		c.G >= -eps && c.G <= 1+eps &&
		c.B >= -eps && c.B <= 1+eps
}

func linearToClampedSRGB(c LinearRGB) RGB {
	return RGB{
		R: clamp01(LinearToSRGB(clamp01(c.R))),
		G: clamp01(LinearToSRGB(clamp01(c.G))),
		B: clamp01(LinearToSRGB(clamp01(c.B))),
	}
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
	n := int(math.Round(clamp01(v) * 255.0))
	if n < 0 {
		return 0
	}
	if n > 255 {
		return 255
	}
	return uint8(n)
}

func normalizeHue(h float64) float64 {
	h = math.Mod(h, 360.0)
	if h < 0 {
		h += 360.0
	}
	return h
}

func roundTo(v float64, decimals int) float64 {
	pow := math.Pow(10, float64(decimals))
	return math.Round(v*pow) / pow
}
