// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package typography

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/png"
	"math"
	"sort"
	"strings"
	"unicode"

	"github.com/GeWuYou/GForge/internal/domain"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

const (
	edtInfinity     = 1e20
	minRasterSpread = 2
	maxAtlasDim     = 4096
	sdfOversample   = 4
)

// KerningPair describes a non-zero horizontal kerning adjustment between two runes in pixels.
type KerningPair struct {
	First  rune `json:"first"`
	Second rune `json:"second"`
	Amount int  `json:"amount"`
}

// GlyphMetrics describes one rasterized glyph's atlas coordinates and typographic advance metrics.
type GlyphMetrics struct {
	Rune     rune `json:"rune"`
	X        int  `json:"x"`
	Y        int  `json:"y"`
	Width    int  `json:"width"`
	Height   int  `json:"height"`
	XOffset  int  `json:"xOffset"`
	YOffset  int  `json:"yOffset"`
	XAdvance int  `json:"xAdvance"`
}

// RasterizedAtlas holds a deterministically generated SDF glyph atlas PNG and exact glyph metrics.
type RasterizedAtlas struct {
	Width    int            `json:"width"`
	Height   int            `json:"height"`
	LineH    int            `json:"lineH"`
	Base     int            `json:"base"`
	SpreadPx int            `json:"spreadPx"`
	UsedFont bool           `json:"usedFont"`
	Glyphs   []GlyphMetrics `json:"glyphs"`
	Kernings []KerningPair  `json:"kernings,omitempty"`
	PNGBytes []byte         `json:"-"`
	SHA256   string         `json:"sha256"`
}

type rasterizedGlyph struct {
	r        rune
	w        int
	h        int
	xOffset  int
	yOffset  int
	xAdvance int
	sdf      []uint8
}

// RasterizeGlyphAtlas parses optional TTF/OTF fontBytes via x/image/font/opentype (or uses a
// deterministic pure-Go procedural fallback when fontBytes is empty), applies an exact 2D
// Felzenszwalb-Huttenlocher Euclidean Distance Transform (EDT) to build SDF bitmaps, and packs
// them into a power-of-two PNG atlas.
func RasterizeGlyphAtlas(spec TypographySpec, fontBytes []byte) (RasterizedAtlas, error) {
	if strings.TrimSpace(spec.ID) == "" {
		return RasterizedAtlas{}, domain.InvalidInputError("typography spec id is required", nil)
	}
	size := max(8, spec.BaseSizePx)
	spread := max(minRasterSpread, spec.SDFSpreadPx)
	if spec.SDFSpreadPx <= 0 {
		spread = 4
	}
	runes := sortedAvailableRunes(spec)

	parsed, face, hiFace, lineH, base, err := openTypographyFaces(fontBytes, size, spec.LineHeight)
	if err != nil {
		return RasterizedAtlas{}, err
	}
	if face != nil {
		defer func() { _ = face.Close() }()
	}
	if hiFace != nil {
		defer func() { _ = hiFace.Close() }()
	}
	usedFont := face != nil

	var idxBuf sfnt.Buffer
	glyphs := make([]rasterizedGlyph, 0, len(runes))
	for _, r := range runes {
		if parsed != nil && !unicode.IsSpace(r) {
			if gi, gErr := parsed.GlyphIndex(&idxBuf, r); gErr != nil || gi == 0 {
				continue
			}
		}
		glyphs = append(glyphs, rasterizeSingleGlyph(r, face, hiFace, size, base, spread))
	}
	kernings := extractFontKernings(face, glyphs)

	atlasW, atlasH, placements, err := shelfPackGlyphs(glyphs)
	if err != nil {
		return RasterizedAtlas{}, err
	}

	canvas := image.NewNRGBA(image.Rect(0, 0, atlasW, atlasH))
	metrics := make([]GlyphMetrics, len(glyphs))
	for i, g := range glyphs {
		pt := placements[i]
		blitSDFGlyph(canvas, pt.X, pt.Y, g.w, g.h, g.sdf)
		metrics[i] = GlyphMetrics{
			Rune:     g.r,
			X:        pt.X,
			Y:        pt.Y,
			Width:    g.w,
			Height:   g.h,
			XOffset:  g.xOffset,
			YOffset:  g.yOffset,
			XAdvance: g.xAdvance,
		}
	}
	sort.Slice(metrics, func(i, j int) bool { return metrics[i].Rune < metrics[j].Rune })

	var buf bytes.Buffer
	if err := png.Encode(&buf, canvas); err != nil {
		return RasterizedAtlas{}, fmt.Errorf("encode sdf glyph atlas png: %w", err)
	}
	pngBytes := buf.Bytes()
	sum := sha256.Sum256(pngBytes)

	return RasterizedAtlas{
		Width:    atlasW,
		Height:   atlasH,
		LineH:    lineH,
		Base:     base,
		SpreadPx: spread,
		UsedFont: usedFont,
		Glyphs:   metrics,
		Kernings: kernings,
		PNGBytes: pngBytes,
		SHA256:   hex.EncodeToString(sum[:]),
	}, nil
}

func openTypographyFaces(fontBytes []byte, size int, specLineHeight float64) (*opentype.Font, font.Face, font.Face, int, int, error) {
	lineH := int(math.Round(float64(size) * max(1.0, specLineHeight)))
	base := int(math.Round(float64(size) * 0.8))
	if len(fontBytes) == 0 {
		return nil, nil, nil, lineH, base, nil
	}
	parsed, err := opentype.Parse(fontBytes)
	if err != nil {
		return nil, nil, nil, 0, 0, domain.InvalidInputError(fmt.Sprintf("parse TTF/OTF font bytes: %v", err), nil)
	}
	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{
		Size:    float64(size),
		DPI:     72,
		Hinting: font.HintingNone,
	})
	if err != nil {
		return nil, nil, nil, 0, 0, domain.InvalidInputError(fmt.Sprintf("create opentype font face: %v", err), nil)
	}
	hiFace, err := opentype.NewFace(parsed, &opentype.FaceOptions{
		Size:    float64(size * sdfOversample),
		DPI:     72,
		Hinting: font.HintingNone,
	})
	if err != nil {
		_ = face.Close()
		return nil, nil, nil, 0, 0, domain.InvalidInputError(fmt.Sprintf("create 4x opentype font face: %v", err), nil)
	}
	fm := face.Metrics()
	return parsed, face, hiFace, max(lineH, fm.Height.Ceil()), max(1, fm.Ascent.Ceil()), nil
}

func rasterizeSingleGlyph(r rune, face, hiFace font.Face, size, base, spread int) rasterizedGlyph {
	if face == nil {
		return rasterizeProceduralGlyph(r, size, base, spread)
	}
	dr, _, _, adv, ok := face.Glyph(fixed.P(0, 0), r)
	xAdv := max(1, adv.Round())
	if unicode.IsSpace(r) {
		return rasterizedGlyph{r: r, w: 1, h: 1, xAdvance: xAdv, sdf: []uint8{0}}
	}
	if !ok || hiFace == nil {
		return rasterizeProceduralGlyph(r, size, base, spread)
	}
	g, ok := rasterizeOversampledGlyph(r, dr, xAdv, hiFace, base, spread)
	if !ok {
		return rasterizeProceduralGlyph(r, size, base, spread)
	}
	return g
}

func rasterizeOversampledGlyph(r rune, dr image.Rectangle, xAdv int, hiFace font.Face, base, spread int) (rasterizedGlyph, bool) {
	hiDR, hiMask, hiMaskP, _, hiOK := hiFace.Glyph(fixed.P(0, 0), r)
	if !hiOK || hiDR.Empty() || hiMask == nil {
		return rasterizedGlyph{}, false
	}
	gw := max(1, (hiDR.Dx()+sdfOversample-1)/sdfOversample)
	gh := max(1, (hiDR.Dy()+sdfOversample-1)/sdfOversample)
	pw, ph := gw+2*spread, gh+2*spread
	hiSpread := spread * sdfOversample
	hiW, hiH := pw*sdfOversample, ph*sdfOversample
	inside := make([]bool, hiW*hiH)
	for y := range hiDR.Dy() {
		for x := range hiDR.Dx() {
			_, _, _, a := hiMask.At(hiMaskP.X+x, hiMaskP.Y+y).RGBA()
			if a >= 0x8000 {
				inside[(y+hiSpread)*hiW+(x+hiSpread)] = true
			}
		}
	}
	hiSDF := binaryMaskToSDF(inside, hiW, hiH, hiSpread)
	return rasterizedGlyph{
		r:        r,
		w:        pw,
		h:        ph,
		xOffset:  dr.Min.X - spread,
		yOffset:  base + dr.Min.Y - spread,
		xAdvance: xAdv,
		sdf:      downsampleSDF(hiSDF, pw, ph, sdfOversample),
	}, true
}

func downsampleSDF(hiSDF []uint8, outW, outH, factor int) []uint8 {
	out := make([]uint8, outW*outH)
	hiW := outW * factor
	area := factor * factor
	for y := range outH {
		for x := range outW {
			sum := 0
			for dy := range factor {
				row := (y*factor+dy)*hiW + x*factor
				for dx := range factor {
					sum += int(hiSDF[row+dx])
				}
			}
			avg := min(255, max(0, (sum+area/2)/area))
			out[y*outW+x] = uint8(avg) //nolint:gosec // G115: avg is strictly clamped to [0, 255]
		}
	}
	return out
}

func extractFontKernings(face font.Face, glyphs []rasterizedGlyph) []KerningPair {
	if face == nil || len(glyphs) < 2 {
		return nil
	}
	// Limit pair enumeration to non-CJK/Latin/punctuation glyphs (or <=256 glyphs) to keep export O(1) fast.
	var candidates []rune
	for _, g := range glyphs {
		if len(glyphs) <= 256 || !unicode.Is(unicode.Han, g.r) {
			candidates = append(candidates, g.r)
		}
	}
	if len(candidates) > 256 {
		candidates = candidates[:256]
	}
	var pairs []KerningPair
	for _, r1 := range candidates {
		for _, r2 := range candidates {
			if amt := face.Kern(r1, r2).Round(); amt != 0 {
				pairs = append(pairs, KerningPair{First: r1, Second: r2, Amount: amt})
			}
		}
	}
	return pairs
}

func rasterizeProceduralGlyph(r rune, size, base, spread int) rasterizedGlyph {
	adv := glyphAdvancePx(r, size)
	if unicode.IsSpace(r) {
		return rasterizedGlyph{r: r, w: 1, h: 1, xAdvance: adv, sdf: []uint8{0}}
	}
	gw := max(4, adv-max(1, size/10))
	gh := max(6, int(math.Round(float64(size)*0.75)))
	pw, ph := gw+2*spread, gh+2*spread
	inside := make([]bool, pw*ph)

	// Deterministic 5x7 bit-grid procedural glyph pattern derived from rune codepoint.
	grid := proceduralGlyphBits(r)
	for y := range gh {
		gy := min(6, y*7/gh)
		rowBits := grid[gy]
		for x := range gw {
			gx := min(4, x*5/gw)
			if (rowBits>>(4-gx))&1 != 0 {
				inside[(y+spread)*pw+(x+spread)] = true
			}
		}
	}
	return rasterizedGlyph{
		r:        r,
		w:        pw,
		h:        ph,
		xOffset:  -spread,
		yOffset:  max(0, base-gh) - spread,
		xAdvance: adv,
		sdf:      binaryMaskToSDF(inside, pw, ph, spread),
	}
}

func proceduralGlyphBits(r rune) [7]uint8 {
	// Distinct deterministic 5x7 stroke silhouettes preserving readable proportions per rune.
	code := r
	if code < 0 {
		code = 0
	}
	h := uint32(code)*2654435761 ^ 0x9e3779b9 //nolint:gosec // G115: code is non-negative Unicode scalar value <= 0x10FFFF
	var rows [7]uint8
	rows[0] = 0b11111
	rows[6] = 0b11111
	for y := 1; y < 6; y++ {
		bits := uint8(0b10001)
		if (h>>(y*3))&1 != 0 {
			bits |= 0b01000
		}
		if (h>>(y*3+1))&1 != 0 {
			bits |= 0b00100
		}
		if (h>>(y*3+2))&1 != 0 {
			bits |= 0b00010
		}
		rows[y] = bits
	}
	if unicode.IsPunct(r) || unicode.IsSymbol(r) {
		rows[0] = 0b00100
		rows[1] = 0b01110
		rows[2] = 0b00100
		rows[6] = 0b00100
	}
	return rows
}

// binaryMaskToSDF transforms a binary glyph mask into a normalized [0, 255] signed distance
// field using the exact O(W*H) Felzenszwalb-Huttenlocher 2D Euclidean Distance Transform.
func binaryMaskToSDF(inside []bool, w, h, spread int) []uint8 {
	n := w * h
	fOut := make([]float64, n)
	fIn := make([]float64, n)
	for i, in := range inside {
		if in {
			fOut[i] = 0
			fIn[i] = edtInfinity
		} else {
			fOut[i] = edtInfinity
			fIn[i] = 0
		}
	}
	distOutSq := edt2D(fOut, w, h)
	distInSq := edt2D(fIn, w, h)

	out := make([]uint8, n)
	invTwoSpread := 0.5 / float64(max(1, spread))
	for i, in := range inside {
		var sd float64
		if in {
			sd = math.Sqrt(distInSq[i]) - 0.5
		} else {
			sd = -(math.Sqrt(distOutSq[i]) - 0.5)
		}
		norm := 0.5 + sd*invTwoSpread
		if norm < 0 {
			norm = 0
		} else if norm > 1 {
			norm = 1
		}
		out[i] = uint8(math.Round(norm * 255.0))
	}
	return out
}

func edt2D(grid []float64, w, h int) []float64 {
	tmp := make([]float64, w*h)
	colIn := make([]float64, h)
	for x := range w {
		for y := range h {
			colIn[y] = grid[y*w+x]
		}
		colOut := edt1D(colIn)
		for y := range h {
			tmp[y*w+x] = colOut[y]
		}
	}
	out := make([]float64, w*h)
	for y := range h {
		rowOut := edt1D(tmp[y*w : (y+1)*w])
		copy(out[y*w:(y+1)*w], rowOut)
	}
	return out
}

// edt1D computes the exact 1D squared Euclidean distance transform in O(N) time
// via the lower envelope of parabolas (Felzenszwalb & Huttenlocher).
func edt1D(f []float64) []float64 {
	n := len(f)
	if n == 0 {
		return nil
	}
	v := make([]int, n)
	z := make([]float64, n+1)
	k := -1

	for q := range n {
		if f[q] >= edtInfinity {
			continue
		}
		if k < 0 {
			k = 0
			v[0] = q
			z[0] = math.Inf(-1)
			z[1] = math.Inf(1)
			continue
		}
		s := parabolaIntersect(f, q, v[k])
		for k > 0 && s <= z[k] {
			k--
			s = parabolaIntersect(f, q, v[k])
		}
		k++
		v[k] = q
		z[k] = s
		z[k+1] = math.Inf(1)
	}

	d := make([]float64, n)
	if k < 0 {
		for i := range d {
			d[i] = edtInfinity
		}
		return d
	}
	k = 0
	for q := range n {
		for z[k+1] < float64(q) {
			k++
		}
		diff := float64(q - v[k])
		d[q] = diff*diff + f[v[k]]
	}
	return d
}

func parabolaIntersect(f []float64, q, vk int) float64 {
	fq := f[q] + float64(q*q)
	fv := f[vk] + float64(vk*vk)
	return (fq - fv) / float64(2*(q-vk))
}
