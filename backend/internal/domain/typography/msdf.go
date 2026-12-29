// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package typography

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/GeWuYou/GForge/internal/domain"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
)

// NormalizeAtlasMode normalizes and validates spec.AtlasMode (defaults to "sdf").
func NormalizeAtlasMode(mode string) (string, error) {
	trimmed := strings.ToLower(strings.TrimSpace(mode))
	switch trimmed {
	case "", AtlasModeSDF:
		return AtlasModeSDF, nil
	case AtlasModeMSDF:
		return AtlasModeMSDF, nil
	case AtlasModeMTSDF:
		return AtlasModeMTSDF, nil
	default:
		return "", domain.InvalidInputError(fmt.Sprintf("unsupported atlasMode %q (expected: sdf|msdf|mtsdf)", mode), nil)
	}
}

// AuditTypographyWithFontChain executes TYP001-TYP004 checks on spec, verifying glyph presence
// across the primary + fallback font chain when any font bytes are provided.
func AuditTypographyWithFontChain(spec TypographySpec, fontChain [][]byte) AuditReport {
	glyphAudit := auditGlyphCoverageChain(spec, fontChain)
	locAudit := auditLocaleStrings(spec)
	findings := buildTypographyFindings(
		glyphAudit.coveragePct, glyphAudit.requiredCount, glyphAudit.coveredCount,
		locAudit.overflowCount, locAudit.missingKeys, locAudit.mismatches,
	)

	passCount, failCount := 0, 0
	for _, f := range findings {
		if f.Passed {
			passCount++
		} else {
			failCount++
		}
	}

	return AuditReport{
		TypographyID:          spec.ID,
		Passed:                failCount == 0,
		GlyphCoveragePct:      glyphAudit.coveragePct,
		RequiredGlyphCount:    glyphAudit.requiredCount,
		CoveredGlyphCount:     glyphAudit.coveredCount,
		MissingGlyphs:         glyphAudit.missingAll,
		CharsetBreakdown:      glyphAudit.breakdown,
		MissingKeys:           locAudit.missingKeys,
		PlaceholderMismatches: locAudit.mismatches,
		Overflows:             locAudit.overflows,
		OverflowCount:         locAudit.overflowCount,
		PassCount:             passCount,
		FailCount:             failCount,
		Findings:              findings,
	}
}

func auditGlyphCoverageChain(spec TypographySpec, fontChain [][]byte) glyphCoverageResult {
	hasRune := buildFontChainMatcher(spec, fontChain)
	charsets := spec.TargetCharsets
	if len(charsets) == 0 {
		charsets = []string{CharsetASCII}
	}

	reqTotalMap := make(map[rune]bool)
	breakdown := make([]CharsetCoverage, 0, len(charsets))
	for _, cs := range charsets {
		runes := CharsetRunes(cs, spec.CustomGlyphs)
		covered, missing := countRuneCoverage(runes, hasRune, reqTotalMap, 32)
		pct := 100.0
		if len(runes) > 0 {
			pct = round2(float64(covered) * 100.0 / float64(len(runes)))
		}
		breakdown = append(breakdown, CharsetCoverage{
			Charset:      cs,
			Required:     len(runes),
			Covered:      covered,
			CoveragePct:  pct,
			MissingRunes: missing,
		})
	}
	collectLocaleRunes(spec.Locales, reqTotalMap)

	allReq := make([]rune, 0, len(reqTotalMap))
	for r := range reqTotalMap {
		allReq = append(allReq, r)
	}
	slices.Sort(allReq)
	coveredTotal, missingAll := countRuneCoverage(allReq, hasRune, nil, 64)
	covPct := 100.0
	if len(allReq) > 0 {
		covPct = round2(float64(coveredTotal) * 100.0 / float64(len(allReq)))
	}
	return glyphCoverageResult{
		coveragePct:   covPct,
		requiredCount: len(allReq),
		coveredCount:  coveredTotal,
		missingAll:    missingAll,
		breakdown:     breakdown,
	}
}

func buildFontChainMatcher(spec TypographySpec, fontChain [][]byte) func(rune) bool {
	var parsed []*opentype.Font
	for _, raw := range fontChain {
		if len(raw) == 0 {
			continue
		}
		if f, err := opentype.Parse(raw); err == nil {
			parsed = append(parsed, f)
		}
	}
	if len(parsed) == 0 {
		availSet := make(map[rune]bool, len(spec.AvailableGlyphs))
		for _, r := range spec.AvailableGlyphs {
			availSet[r] = true
		}
		return func(r rune) bool { return availSet[r] }
	}
	var idxBuf sfnt.Buffer
	return func(r rune) bool {
		if unicode.IsSpace(r) {
			return true
		}
		for _, f := range parsed {
			if gi, err := f.GlyphIndex(&idxBuf, r); err == nil && gi != 0 {
				return true
			}
		}
		return false
	}
}

// binaryMaskToMSDF transforms an oversampled binary glyph mask into an edge-preserving
// 4-channel RGBA MSDF/MTSDF buffer (4 bytes per pixel: R, G, B edge-colored pseudo-SDF,
// and A = 255 for "msdf" or isotropic EDT SDF for "mtsdf").
func binaryMaskToMSDF(inside []bool, w, h, spread int, includeTrueAlpha bool) []uint8 {
	n := w * h
	isoSD := computeIsotropicSD(inside, w, h)
	nx, ny, edgeColor := classifyBoundaryEdges(inside, w, h)

	var chDist [3][]float64
	for ch := range 3 {
		chDist[ch] = computeChannelPseudoSD(isoSD, nx, ny, edgeColor, w, h, spread, uint8(1<<ch))
	}

	out := make([]uint8, n*4)
	invTwoSpread := 0.5 / float64(max(1, spread))
	for i := range n {
		rSD, gSD, bSD := chDist[0][i], chDist[1][i], chDist[2][i]
		med := median3(rSD, gSD, bSD)
		// Enforce sign consistency so thin strokes never invert their interior/exterior contour.
		if (med > 0) != inside[i] {
			rSD, gSD, bSD = isoSD[i], isoSD[i], isoSD[i]
		}
		out[i*4] = encodeSDByte(rSD, invTwoSpread)
		out[i*4+1] = encodeSDByte(gSD, invTwoSpread)
		out[i*4+2] = encodeSDByte(bSD, invTwoSpread)
		if includeTrueAlpha {
			out[i*4+3] = encodeSDByte(isoSD[i], invTwoSpread)
		} else {
			out[i*4+3] = 255
		}
	}
	return out
}

func computeIsotropicSD(inside []bool, w, h int) []float64 {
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
	sd := make([]float64, n)
	for i, in := range inside {
		if in {
			sd[i] = math.Sqrt(distInSq[i]) - 0.5
		} else {
			sd[i] = -(math.Sqrt(distOutSq[i]) - 0.5)
		}
	}
	return sd
}

// classifyBoundaryEdges locates inside pixels adjacent to the exterior, computes their unit
// outward normal via a 3x3 Sobel kernel, and assigns a Chlumsky 2-channel edge color bitmask
// (Yellow=R|G=3, Cyan=G|B=6, Magenta=R|B=5) by 60-degree orientation sector so sharp corners
// separate onto distinct channel pairs while smooth edges agree across two channels.
func classifyBoundaryEdges(inside []bool, w, h int) ([]float64, []float64, []uint8) {
	n := w * h
	nx := make([]float64, n)
	ny := make([]float64, n)
	edgeColor := make([]uint8, n)

	for y := range h {
		for x := range w {
			idx := y*w + x
			if !inside[idx] || !hasExterior4Neighbor(inside, x, y, w, h) {
				continue
			}
			gx, gy := sobelOutwardNormal(inside, x, y, w, h)
			mag := math.Hypot(gx, gy)
			if mag < 1e-6 {
				edgeColor[idx] = 0b111
				continue
			}
			nx[idx] = gx / mag
			ny[idx] = gy / mag
			angle := math.Atan2(ny[idx], nx[idx])
			if angle < 0 {
				angle += math.Pi
			}
			if angle >= math.Pi {
				angle -= math.Pi
			}
			sector := int(angle / (math.Pi / 3.0))
			switch sector {
			case 0:
				edgeColor[idx] = 0b011 // Yellow (R + G)
			case 1:
				edgeColor[idx] = 0b110 // Cyan (G + B)
			default:
				edgeColor[idx] = 0b101 // Magenta (R + B)
			}
		}
	}
	return nx, ny, edgeColor
}

func hasExterior4Neighbor(inside []bool, x, y, w, h int) bool {
	if x == 0 || x == w-1 || y == 0 || y == h-1 {
		return true
	}
	return !inside[y*w+x-1] || !inside[y*w+x+1] || !inside[(y-1)*w+x] || !inside[(y+1)*w+x]
}

func sobelOutwardNormal(inside []bool, x, y, w, h int) (float64, float64) {
	sample := func(sx, sy int) float64 {
		if sx < 0 || sx >= w || sy < 0 || sy >= h || !inside[sy*w+sx] {
			return 0.0
		}
		return 1.0
	}
	tl, tc, tr := sample(x-1, y-1), sample(x, y-1), sample(x+1, y-1)
	ml, mr := sample(x-1, y), sample(x+1, y)
	bl, bc, br := sample(x-1, y+1), sample(x, y+1), sample(x+1, y+1)
	// Gradient points from inside (1) toward outside (0), so negate standard Sobel.
	gx := -((tr + 2*mr + br) - (tl + 2*ml + bl))
	gy := -((bl + 2*bc + br) - (tl + 2*tc + tr))
	return gx, gy
}

func computeChannelPseudoSD(
	isoSD, nx, ny []float64,
	edgeColor []uint8,
	w, h, spread int,
	chBit uint8,
) []float64 {
	n := w * h
	sites := make([]bool, n)
	siteCount := 0
	for i := range n {
		if edgeColor[i]&chBit != 0 {
			sites[i] = true
			siteCount++
		}
	}
	if siteCount == 0 {
		out := make([]float64, n)
		copy(out, isoSD)
		return out
	}

	nearX, nearY := edt2DNearest(sites, w, h)
	out := make([]float64, n)
	maxClamp := float64(max(2, spread*2))
	for y := range h {
		for x := range w {
			idx := y*w + x
			sx, sy := nearX[idx], nearY[idx]
			if sx < 0 || sy < 0 {
				out[idx] = isoSD[idx]
				continue
			}
			sIdx := sy*w + sx
			unx, uny := nx[sIdx], ny[sIdx]
			if unx == 0 && uny == 0 {
				out[idx] = isoSD[idx]
				continue
			}
			// Signed perpendicular (pseudo) distance to the nearest channel edge plane.
			// Shift by +0.5 so pixel center of boundary site straddles the 0-contour.
			dx := float64(x - sx)
			dy := float64(y - sy)
			pseudo := -(dx*unx + dy*uny) + 0.5
			if pseudo < -maxClamp {
				pseudo = -maxClamp
			} else if pseudo > maxClamp {
				pseudo = maxClamp
			}
			// Beyond the corner halo, smoothly anchor to true signed distance magnitude.
			if math.Abs(isoSD[idx]) > float64(spread) {
				out[idx] = isoSD[idx]
			} else {
				out[idx] = pseudo
			}
		}
	}
	return out
}

// edt2DNearest computes the exact 2D Voronoi nearest site (sx, sy) for every pixel in O(W*H).
func edt2DNearest(sites []bool, w, h int) ([]int, []int) {
	n := w * h
	colDistSq := make([]float64, n)
	colSrcY := make([]int, n)

	colIn := make([]float64, h)
	for x := range w {
		for y := range h {
			if sites[y*w+x] {
				colIn[y] = 0
			} else {
				colIn[y] = edtInfinity
			}
		}
		d, src := edt1DWithArgmin(colIn)
		for y := range h {
			colDistSq[y*w+x] = d[y]
			colSrcY[y*w+x] = src[y]
		}
	}

	nearX := make([]int, n)
	nearY := make([]int, n)
	for y := range h {
		rowD := colDistSq[y*w : (y+1)*w]
		_, srcX := edt1DWithArgmin(rowD)
		for x := range w {
			sx := srcX[x]
			if sx < 0 {
				nearX[y*w+x] = -1
				nearY[y*w+x] = -1
				continue
			}
			nearX[y*w+x] = sx
			nearY[y*w+x] = colSrcY[y*w+sx]
		}
	}
	return nearX, nearY
}

func edt1DWithArgmin(f []float64) ([]float64, []int) {
	n := len(f)
	if n == 0 {
		return nil, nil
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
	arg := make([]int, n)
	if k < 0 {
		for i := range d {
			d[i] = edtInfinity
			arg[i] = -1
		}
		return d, arg
	}
	k = 0
	for q := range n {
		for z[k+1] < float64(q) {
			k++
		}
		diff := float64(q - v[k])
		d[q] = diff*diff + f[v[k]]
		arg[q] = v[k]
	}
	return d, arg
}

func downsampleRGBA(hi []uint8, outW, outH, factor int) []uint8 {
	out := make([]uint8, outW*outH*4)
	hiW := outW * factor
	area := factor * factor
	for y := range outH {
		for x := range outW {
			var sr, sg, sb, sa int
			for dy := range factor {
				row := (y*factor+dy)*hiW + x*factor
				for dx := range factor {
					off := (row + dx) * 4
					sr += int(hi[off])
					sg += int(hi[off+1])
					sb += int(hi[off+2])
					sa += int(hi[off+3])
				}
			}
			dst := (y*outW + x) * 4
			out[dst] = clampAvgByte(sr, area)
			out[dst+1] = clampAvgByte(sg, area)
			out[dst+2] = clampAvgByte(sb, area)
			out[dst+3] = clampAvgByte(sa, area)
		}
	}
	return out
}

func clampAvgByte(sum, area int) uint8 {
	v := min(255, max(0, (sum+area/2)/area))
	return uint8(v) //nolint:gosec // G115: strictly clamped to [0, 255]
}

func encodeSDByte(sd, invTwoSpread float64) uint8 {
	norm := 0.5 + sd*invTwoSpread
	if norm < 0 {
		norm = 0
	} else if norm > 1 {
		norm = 1
	}
	return uint8(math.Round(norm * 255.0))
}

func median3(a, b, c float64) float64 {
	return math.Max(math.Min(a, b), math.Min(math.Max(a, b), c))
}
