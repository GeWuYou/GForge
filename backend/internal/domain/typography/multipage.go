// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package typography

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"path/filepath"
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
	minMaxAtlasDim   = 256
	defaultMultiDim  = 2048
	defaultSingleDim = 4096
)

// AtlasPage describes one encoded PNG page inside a single- or multi-page glyph atlas.
type AtlasPage struct {
	PageIndex  int    `json:"pageIndex"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	GlyphCount int    `json:"glyphCount"`
	PNGBytes   []byte `json:"-"`
	SHA256     string `json:"sha256"`
}

type openedFontFace struct {
	parsed *opentype.Font
	face   font.Face
	hiFace font.Face
	lineH  int
	base   int
}

func (o *openedFontFace) close() {
	if o.face != nil {
		_ = o.face.Close()
	}
	if o.hiFace != nil {
		_ = o.hiFace.Close()
	}
}

// ResolveMaxAtlasSize returns the clamped per-page maximum atlas texture dimension (256..4096),
// defaulting to 2048 when MultiPage is enabled and 4096 otherwise.
func ResolveMaxAtlasSize(spec TypographySpec) int {
	limit := spec.MaxAtlasSize
	if limit <= 0 {
		if spec.MultiPage {
			return defaultMultiDim
		}
		return defaultSingleDim
	}
	if limit < minMaxAtlasDim {
		return minMaxAtlasDim
	}
	if limit > defaultSingleDim {
		return defaultSingleDim
	}
	return limit
}

// RasterizeGlyphAtlasWithChain rasterizes glyphs from the first covering font in fontChain
// (or deterministic procedural glyphs when fontChain is empty) in sdf, msdf, or mtsdf mode,
// splitting across multiple power-of-two pages when spec.MultiPage is true.
func RasterizeGlyphAtlasWithChain(spec TypographySpec, fontChain [][]byte) (RasterizedAtlas, error) {
	if strings.TrimSpace(spec.ID) == "" {
		return RasterizedAtlas{}, domain.InvalidInputError("typography spec id is required", nil)
	}
	mode, err := NormalizeAtlasMode(spec.AtlasMode)
	if err != nil {
		return RasterizedAtlas{}, err
	}
	size := max(8, spec.BaseSizePx)
	spread := max(minRasterSpread, spec.SDFSpreadPx)
	if spec.SDFSpreadPx <= 0 {
		spread = 4
	}
	maxDim := ResolveMaxAtlasSize(spec)
	runes := sortedAvailableRunes(spec)

	chain, lineH, base, err := openFontChain(fontChain, size, spec.LineHeight)
	if err != nil {
		return RasterizedAtlas{}, err
	}
	defer closeFontChain(chain)

	usedFont := len(chain) > 0
	glyphs := rasterizeGlyphsFromChain(runes, chain, size, base, spread, mode)
	var primaryFace font.Face
	if len(chain) > 0 {
		primaryFace = chain[0].face
	}
	kernings := extractFontKernings(primaryFace, glyphs)

	pages, metrics, err := packAndRenderAtlasPages(glyphs, mode, spec.MultiPage, maxDim)
	if err != nil {
		return RasterizedAtlas{}, err
	}

	var fallbacks []string
	for _, p := range spec.FallbackFontPaths {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			fallbacks = append(fallbacks, filepath.ToSlash(trimmed))
		}
	}

	p0 := pages[0]
	return RasterizedAtlas{
		Width:         p0.Width,
		Height:        p0.Height,
		LineH:         lineH,
		Base:          base,
		SpreadPx:      spread,
		UsedFont:      usedFont,
		AtlasMode:     mode,
		Generator:     "pure-go-" + mode,
		Pages:         pages,
		FallbackFonts: fallbacks,
		Glyphs:        metrics,
		Kernings:      kernings,
		PNGBytes:      p0.PNGBytes,
		SHA256:        p0.SHA256,
	}, nil
}

func openFontChain(fontChain [][]byte, size int, specLineHeight float64) ([]openedFontFace, int, int, error) {
	lineH := int(math.Round(float64(size) * max(1.0, specLineHeight)))
	base := int(math.Round(float64(size) * 0.8))
	var opened []openedFontFace
	for _, raw := range fontChain {
		if len(raw) == 0 {
			continue
		}
		parsed, face, hiFace, lh, bs, err := openTypographyFaces(raw, size, specLineHeight)
		if err != nil {
			closeFontChain(opened)
			return nil, 0, 0, err
		}
		if len(opened) == 0 {
			lineH = lh
			base = bs
		}
		opened = append(opened, openedFontFace{
			parsed: parsed,
			face:   face,
			hiFace: hiFace,
			lineH:  lh,
			base:   bs,
		})
	}
	return opened, lineH, base, nil
}

func closeFontChain(chain []openedFontFace) {
	for i := range chain {
		chain[i].close()
	}
}

func rasterizeGlyphsFromChain(runes []rune, chain []openedFontFace, size, base, spread int, mode string) []rasterizedGlyph {
	var idxBuf sfnt.Buffer
	glyphs := make([]rasterizedGlyph, 0, len(runes))
	for _, r := range runes {
		if len(chain) == 0 {
			g := rasterizeProceduralGlyphMode(r, size, base, spread, mode)
			glyphs = append(glyphs, g)
			continue
		}
		fontIdx := -1
		for i, cf := range chain {
			if unicode.IsSpace(r) {
				fontIdx = i
				break
			}
			if gi, gErr := cf.parsed.GlyphIndex(&idxBuf, r); gErr == nil && gi != 0 {
				fontIdx = i
				break
			}
		}
		if fontIdx < 0 {
			continue
		}
		cf := chain[fontIdx]
		g := rasterizeSingleGlyphMode(r, cf.face, cf.hiFace, size, base, spread, mode)
		g.fontIndex = fontIdx
		glyphs = append(glyphs, g)
	}
	return glyphs
}

func rasterizeSingleGlyphMode(r rune, face, hiFace font.Face, size, base, spread int, mode string) rasterizedGlyph {
	if mode == AtlasModeSDF {
		return rasterizeSingleGlyph(r, face, hiFace, size, base, spread)
	}
	if face == nil {
		return rasterizeProceduralGlyphMode(r, size, base, spread, mode)
	}
	dr, _, _, adv, ok := face.Glyph(fixed.P(0, 0), r)
	xAdv := max(1, adv.Round())
	if unicode.IsSpace(r) {
		return blankSpaceGlyph(r, xAdv, mode)
	}
	if !ok || hiFace == nil {
		return rasterizeProceduralGlyphMode(r, size, base, spread, mode)
	}
	g, ok := rasterizeOversampledGlyphMSDF(r, dr, xAdv, hiFace, base, spread, mode == AtlasModeMTSDF)
	if !ok {
		return rasterizeProceduralGlyphMode(r, size, base, spread, mode)
	}
	return g
}

func rasterizeOversampledGlyphMSDF(
	r rune,
	dr image.Rectangle,
	xAdv int,
	hiFace font.Face,
	base, spread int,
	includeTrueAlpha bool,
) (rasterizedGlyph, bool) {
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
	hiRGBA := binaryMaskToMSDF(inside, hiW, hiH, hiSpread, includeTrueAlpha)
	return rasterizedGlyph{
		r:        r,
		w:        pw,
		h:        ph,
		xOffset:  dr.Min.X - spread,
		yOffset:  base + dr.Min.Y - spread,
		xAdvance: xAdv,
		rgba:     downsampleRGBA(hiRGBA, pw, ph, sdfOversample),
	}, true
}

func rasterizeProceduralGlyphMode(r rune, size, base, spread int, mode string) rasterizedGlyph {
	if mode == AtlasModeSDF {
		return rasterizeProceduralGlyph(r, size, base, spread)
	}
	adv := glyphAdvancePx(r, size)
	if unicode.IsSpace(r) {
		return blankSpaceGlyph(r, adv, mode)
	}
	gw := max(4, adv-max(1, size/10))
	gh := max(6, int(math.Round(float64(size)*0.75)))
	pw, ph := gw+2*spread, gh+2*spread
	hiW, hiH := pw*sdfOversample, ph*sdfOversample
	hiSpread := spread * sdfOversample
	inside := make([]bool, hiW*hiH)
	grid := proceduralGlyphBits(r)
	for y := range gh * sdfOversample {
		gy := min(6, y*7/(gh*sdfOversample))
		rowBits := grid[gy]
		for x := range gw * sdfOversample {
			gx := min(4, x*5/(gw*sdfOversample))
			if (rowBits>>(4-gx))&1 != 0 {
				inside[(y+hiSpread)*hiW+(x+hiSpread)] = true
			}
		}
	}
	hiRGBA := binaryMaskToMSDF(inside, hiW, hiH, hiSpread, mode == AtlasModeMTSDF)
	return rasterizedGlyph{
		r:        r,
		w:        pw,
		h:        ph,
		xOffset:  -spread,
		yOffset:  max(0, base-gh) - spread,
		xAdvance: adv,
		rgba:     downsampleRGBA(hiRGBA, pw, ph, sdfOversample),
	}
}

func blankSpaceGlyph(r rune, xAdv int, mode string) rasterizedGlyph {
	if mode == AtlasModeSDF {
		return rasterizedGlyph{r: r, w: 1, h: 1, xAdvance: xAdv, sdf: []uint8{0}}
	}
	a := uint8(255)
	if mode == AtlasModeMTSDF {
		a = 0
	}
	return rasterizedGlyph{r: r, w: 1, h: 1, xAdvance: xAdv, rgba: []uint8{0, 0, 0, a}}
}

type packedPlacement struct {
	page int
	pt   image.Point
}

type pageSpec struct {
	width  int
	height int
	count  int
}

func packAndRenderAtlasPages(glyphs []rasterizedGlyph, mode string, multiPage bool, maxDim int) ([]AtlasPage, []GlyphMetrics, error) {
	if len(glyphs) == 0 {
		canvas := image.NewNRGBA(image.Rect(0, 0, 64, 64))
		page, err := encodeAtlasPage(0, 64, 64, 0, canvas)
		if err != nil {
			return nil, nil, err
		}
		return []AtlasPage{page}, []GlyphMetrics{}, nil
	}

	var (
		pageSpecs  []pageSpec
		placements []packedPlacement
		err        error
	)
	if multiPage {
		pageSpecs, placements, err = shelfPackMultiPage(glyphs, maxDim)
	} else {
		var w, h int
		var pts []image.Point
		w, h, pts, err = shelfPackGlyphsBounded(glyphs, maxDim)
		if err == nil {
			pageSpecs = []pageSpec{{width: w, height: h, count: len(glyphs)}}
			placements = make([]packedPlacement, len(pts))
			for i, pt := range pts {
				placements[i] = packedPlacement{page: 0, pt: pt}
			}
		}
	}
	if err != nil {
		return nil, nil, err
	}

	canvases := make([]*image.NRGBA, len(pageSpecs))
	for i, ps := range pageSpecs {
		canvases[i] = image.NewNRGBA(image.Rect(0, 0, ps.width, ps.height))
		if mode == AtlasModeMSDF {
			fillAlphaOpaque(canvases[i])
		}
	}

	metrics := make([]GlyphMetrics, len(glyphs))
	for i, g := range glyphs {
		pl := placements[i]
		blitGlyph(canvases[pl.page], pl.pt.X, pl.pt.Y, g)
		metrics[i] = GlyphMetrics{
			Rune:      g.r,
			X:         pl.pt.X,
			Y:         pl.pt.Y,
			Width:     g.w,
			Height:    g.h,
			XOffset:   g.xOffset,
			YOffset:   g.yOffset,
			XAdvance:  g.xAdvance,
			Page:      pl.page,
			FontIndex: g.fontIndex,
		}
	}
	sort.Slice(metrics, func(i, j int) bool { return metrics[i].Rune < metrics[j].Rune })

	pages := make([]AtlasPage, len(pageSpecs))
	for i, ps := range pageSpecs {
		page, encErr := encodeAtlasPage(i, ps.width, ps.height, ps.count, canvases[i])
		if encErr != nil {
			return nil, nil, encErr
		}
		pages[i] = page
	}
	return pages, metrics, nil
}

func fillAlphaOpaque(img *image.NRGBA) {
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
}

func encodeAtlasPage(pageIdx, w, h, glyphCount int, canvas *image.NRGBA) (AtlasPage, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, canvas); err != nil {
		return AtlasPage{}, fmt.Errorf("encode glyph atlas page %d png: %w", pageIdx, err)
	}
	pngBytes := buf.Bytes()
	sum := sha256.Sum256(pngBytes)
	return AtlasPage{
		PageIndex:  pageIdx,
		Width:      w,
		Height:     h,
		GlyphCount: glyphCount,
		PNGBytes:   pngBytes,
		SHA256:     hex.EncodeToString(sum[:]),
	}, nil
}

func blitGlyph(dst *image.NRGBA, dstX, dstY int, g rasterizedGlyph) {
	if len(g.rgba) == g.w*g.h*4 {
		for y := range g.h {
			for x := range g.w {
				off := (y*g.w + x) * 4
				dst.SetNRGBA(dstX+x, dstY+y, color.NRGBA{
					R: g.rgba[off],
					G: g.rgba[off+1],
					B: g.rgba[off+2],
					A: g.rgba[off+3],
				})
			}
		}
		return
	}
	blitSDFGlyph(dst, dstX, dstY, g.w, g.h, g.sdf)
}
