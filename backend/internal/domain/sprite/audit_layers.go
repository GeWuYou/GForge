// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package sprite

import (
	"fmt"
	"image"
)

const (
	opaqueAlphaThreshold        uint8 = 24
	blackCoreRGBMax             uint8 = 3
	standaloneSemiAlphaMax      uint8 = 250
	standaloneNeighborBrightMin uint8 = 32
	referenceSourceBrightMin    uint8 = 24
)

// DefaultLayerAuditOptions returns the canonical S1/S2/S3/S5 RGBA layer integrity thresholds.
func DefaultLayerAuditOptions() LayerAuditOptions {
	return LayerAuditOptions{
		MaxBlackCore:       0,
		MaxOrphanPx:        40,
		OrphanMaxComponent: 24,
		MinStraightCut:     28,
		CheckDarkHalo:      false,
	}
}

// AuditLayerIntegrity executes S1 (black-core), S2 (orphan specks), S3 (interior straight cuts),
// and S5 (dark transparent halo) checks with exact parity to audit_layer_integrity.py.
func AuditLayerIntegrity(img image.Image, ref image.Image, opts LayerAuditOptions) (LayerAuditReport, error) {
	if img == nil {
		return LayerAuditReport{}, fmt.Errorf("cannot audit nil image")
	}
	if opts.OrphanMaxComponent <= 0 {
		opts.OrphanMaxComponent = 24
	}
	if opts.MinStraightCut <= 0 {
		opts.MinStraightCut = 28
	}

	rgba := ToNRGBA(img)
	w, h := rgba.Bounds().Dx(), rgba.Bounds().Dy()
	opaque, s4OpaquePx := buildOpaqueMask(rgba, w, h)

	s1Px, s1Mode, err := countS1BlackCore(rgba, ref, w, h)
	if err != nil {
		return LayerAuditReport{}, err
	}
	s2OrphanPx, s2OrphanComps, s2TotalComps := measureS2OrphanSpecks(opaque, w, h, opts.OrphanMaxComponent)
	s3Cuts := findS3StraightCuts(opaque, w, h, opts.MinStraightCut)
	s3MaxCut := 0
	for _, c := range s3Cuts {
		if c.Length > s3MaxCut {
			s3MaxCut = c.Length
		}
	}
	s5DarkHaloPx := countS5DarkHalo(rgba, opaque, w, h)

	failures, advisories := collectLayerAuditFindings(
		s1Px, s1Mode, s2OrphanPx, s2OrphanComps, len(s3Cuts), s3MaxCut, s4OpaquePx, s5DarkHaloPx, opts,
	)

	return LayerAuditReport{
		Size:               [2]int{w, h},
		S1BlackCorePx:      s1Px,
		S1Mode:             s1Mode,
		S2OrphanPx:         s2OrphanPx,
		S2OrphanComponents: s2OrphanComps,
		S2TotalComponents:  s2TotalComps,
		S3StraightCuts:     s3Cuts,
		S3StraightCutCount: len(s3Cuts),
		S3MaxStraightCutPx: s3MaxCut,
		S4OpaquePx:         s4OpaquePx,
		S5DarkHaloPx:       s5DarkHaloPx,
		S5Strict:           opts.CheckDarkHalo,
		Passed:             len(failures) == 0,
		Failures:           failures,
		Advisories:         advisories,
	}, nil
}

func collectLayerAuditFindings(
	s1Px int,
	s1Mode string,
	s2OrphanPx, s2OrphanComps, s3Count, s3MaxCut, s4OpaquePx, s5DarkHaloPx int,
	opts LayerAuditOptions,
) ([]string, []string) {
	failures := []string{}
	advisories := []string{}
	if s1Px > opts.MaxBlackCore {
		failures = append(failures, fmt.Sprintf("S1 black_core_px=%d > %d (mode=%s)", s1Px, opts.MaxBlackCore, s1Mode))
	}
	if s2OrphanPx > opts.MaxOrphanPx {
		failures = append(failures, fmt.Sprintf(
			"S2 orphan_px=%d > %d (orphan_components=%d, max_component=%d)",
			s2OrphanPx, opts.MaxOrphanPx, s2OrphanComps, opts.OrphanMaxComponent,
		))
	}
	if s3Count > 0 {
		failures = append(failures, fmt.Sprintf(
			"S3 straight_cuts=%d (max_len=%d >= %d)", s3Count, s3MaxCut, opts.MinStraightCut,
		))
	}
	if s4OpaquePx == 0 {
		failures = append(failures, "S4 opaque_px=0 (empty transparent sprite layer)")
	}
	if s5DarkHaloPx > 0 {
		msg := fmt.Sprintf("S5 dark_halo_px=%d (missing alpha bleed on transparent border)", s5DarkHaloPx)
		if opts.CheckDarkHalo {
			failures = append(failures, msg)
		} else {
			advisories = append(advisories, msg)
		}
	}
	return failures, advisories
}

func buildOpaqueMask(rgba *image.NRGBA, w, h int) ([]bool, int) {
	opaque := make([]bool, w*h)
	count := 0
	for y := 0; y < h; y++ {
		pRow := y * rgba.Stride
		oRow := y * w
		for x := 0; x < w; x++ {
			isOp := rgba.Pix[pRow+x*4+3] >= opaqueAlphaThreshold
			opaque[oRow+x] = isOp
			if isOp {
				count++
			}
		}
	}
	return opaque, count
}

func countS1BlackCore(rgba *image.NRGBA, ref image.Image, w, h int) (int, string, error) {
	if ref != nil {
		refRGBA := ToNRGBA(ref)
		if refRGBA.Bounds().Dx() != w || refRGBA.Bounds().Dy() != h {
			return 0, "", fmt.Errorf(
				"reference dimensions (%d, %d) do not match target dimensions (%d, %d)",
				refRGBA.Bounds().Dx(), refRGBA.Bounds().Dy(), w, h,
			)
		}
		return countS1Reference(rgba, refRGBA, w, h), "reference", nil
	}
	return countS1Standalone(rgba, w, h), "standalone", nil
}

func countS1Reference(rgba, ref *image.NRGBA, w, h int) int {
	count := 0
	for y := 0; y < h; y++ {
		pRow := y * rgba.Stride
		rRow := y * ref.Stride
		for x := 0; x < w; x++ {
			off := pRow + x*4
			if rgba.Pix[off+3] < opaqueAlphaThreshold {
				continue
			}
			if rgba.Pix[off] > blackCoreRGBMax || rgba.Pix[off+1] > blackCoreRGBMax || rgba.Pix[off+2] > blackCoreRGBMax {
				continue
			}
			rOff := rRow + x*4
			if ref.Pix[rOff+3] >= opaqueAlphaThreshold &&
				max(ref.Pix[rOff], max(ref.Pix[rOff+1], ref.Pix[rOff+2])) >= referenceSourceBrightMin {
				count++
			}
		}
	}
	return count
}

func countS1Standalone(rgba *image.NRGBA, w, h int) int {
	count := 0
	for y := 0; y < h; y++ {
		pRow := y * rgba.Stride
		for x := 0; x < w; x++ {
			off := pRow + x*4
			a := rgba.Pix[off+3]
			if a < opaqueAlphaThreshold || a > standaloneSemiAlphaMax {
				continue
			}
			if rgba.Pix[off] > blackCoreRGBMax || rgba.Pix[off+1] > blackCoreRGBMax || rgba.Pix[off+2] > blackCoreRGBMax {
				continue
			}
			if hasBrightOpaqueNeighbor(rgba, x, y, w, h) {
				count++
			}
		}
	}
	return count
}

func hasBrightOpaqueNeighbor(rgba *image.NRGBA, x, y, w, h int) bool {
	for dy := -1; dy <= 1; dy++ {
		ny := y + dy
		if ny < 0 || ny >= h {
			continue
		}
		row := ny * rgba.Stride
		for dx := -1; dx <= 1; dx++ {
			if dx == 0 && dy == 0 {
				continue
			}
			nx := x + dx
			if nx < 0 || nx >= w {
				continue
			}
			off := row + nx*4
			if rgba.Pix[off+3] >= opaqueAlphaThreshold &&
				max(rgba.Pix[off], max(rgba.Pix[off+1], rgba.Pix[off+2])) >= standaloneNeighborBrightMin {
				return true
			}
		}
	}
	return false
}

func measureS2OrphanSpecks(opaque []bool, w, h, orphanMaxComponent int) (int, int, int) {
	visited := make([]bool, w*h)
	var sizes []int
	for y := 0; y < h; y++ {
		oRow := y * w
		for x := 0; x < w; x++ {
			if !opaque[oRow+x] || visited[oRow+x] {
				continue
			}
			sizes = append(sizes, floodComponentSize(opaque, visited, x, y, w, h))
		}
	}
	if len(sizes) <= 1 {
		return 0, 0, len(sizes)
	}
	largestIdx := 0
	for i := 1; i < len(sizes); i++ {
		if sizes[i] > sizes[largestIdx] {
			largestIdx = i
		}
	}
	orphanPx, orphanComps := 0, 0
	for i, sz := range sizes {
		if i != largestIdx && sz < orphanMaxComponent {
			orphanPx += sz
			orphanComps++
		}
	}
	return orphanPx, orphanComps, len(sizes)
}

func floodComponentSize(opaque, visited []bool, startX, startY, w, h int) int {
	stack := [][2]int{{startX, startY}}
	visited[startY*w+startX] = true
	size := 0
	for len(stack) > 0 {
		pt := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		cx, cy := pt[0], pt[1]
		size++
		if cx > 0 && opaque[cy*w+cx-1] && !visited[cy*w+cx-1] {
			visited[cy*w+cx-1] = true
			stack = append(stack, [2]int{cx - 1, cy})
		}
		if cx+1 < w && opaque[cy*w+cx+1] && !visited[cy*w+cx+1] {
			visited[cy*w+cx+1] = true
			stack = append(stack, [2]int{cx + 1, cy})
		}
		if cy > 0 && opaque[(cy-1)*w+cx] && !visited[(cy-1)*w+cx] {
			visited[(cy-1)*w+cx] = true
			stack = append(stack, [2]int{cx, cy - 1})
		}
		if cy+1 < h && opaque[(cy+1)*w+cx] && !visited[(cy+1)*w+cx] {
			visited[(cy+1)*w+cx] = true
			stack = append(stack, [2]int{cx, cy + 1})
		}
	}
	return size
}

func findS3StraightCuts(opaque []bool, w, h, minStraightCut int) []StraightCut {
	cuts := []StraightCut{}
	if w < 4 || h < 3 {
		return cuts
	}
	cuts = append(cuts, findS3VerticalCuts(opaque, w, h, minStraightCut)...)
	cuts = append(cuts, findS3HorizontalCuts(opaque, w, h, minStraightCut)...)
	return cuts
}

func findS3VerticalCuts(opaque []bool, w, h, minCut int) []StraightCut {
	var cuts []StraightCut
	for x := 1; x < w-2; x++ {
		runOT, startOT := 0, 1
		runTO, startTO := 0, 1
		for y := 1; y < h-1; y++ {
			leftOp := opaque[y*w+x]
			rightOp := opaque[y*w+x+1]
			cuts, runOT, startOT = stepCutRun(cuts, "vertical", x, "opaque_to_transparent", y, leftOp && !rightOp, runOT, startOT, minCut)
			cuts, runTO, startTO = stepCutRun(cuts, "vertical", x, "transparent_to_opaque", y, !leftOp && rightOp, runTO, startTO, minCut)
		}
		cuts = flushCutRun(cuts, "vertical", x, "opaque_to_transparent", startOT, runOT, minCut)
		cuts = flushCutRun(cuts, "vertical", x, "transparent_to_opaque", startTO, runTO, minCut)
	}
	return cuts
}

func findS3HorizontalCuts(opaque []bool, w, h, minCut int) []StraightCut {
	var cuts []StraightCut
	for y := 1; y < h-2; y++ {
		runOT, startOT := 0, 1
		runTO, startTO := 0, 1
		topRow := y * w
		botRow := (y + 1) * w
		for x := 1; x < w-1; x++ {
			topOp := opaque[topRow+x]
			botOp := opaque[botRow+x]
			cuts, runOT, startOT = stepCutRun(cuts, "horizontal", y, "opaque_to_transparent", x, topOp && !botOp, runOT, startOT, minCut)
			cuts, runTO, startTO = stepCutRun(cuts, "horizontal", y, "transparent_to_opaque", x, !topOp && botOp, runTO, startTO, minCut)
		}
		cuts = flushCutRun(cuts, "horizontal", y, "opaque_to_transparent", startOT, runOT, minCut)
		cuts = flushCutRun(cuts, "horizontal", y, "transparent_to_opaque", startTO, runTO, minCut)
	}
	return cuts
}

func stepCutRun(
	cuts []StraightCut,
	orientation string,
	axis int,
	direction string,
	pos int,
	active bool,
	runLen, runStart, minCut int,
) ([]StraightCut, int, int) {
	if active {
		if runLen == 0 {
			runStart = pos
		}
		return cuts, runLen + 1, runStart
	}
	cuts = flushCutRun(cuts, orientation, axis, direction, runStart, runLen, minCut)
	return cuts, 0, runStart
}

func flushCutRun(
	cuts []StraightCut,
	orientation string,
	axis int,
	direction string,
	runStart, runLen, minCut int,
) []StraightCut {
	if runLen >= minCut {
		cuts = append(cuts, StraightCut{
			Orientation: orientation,
			Axis:        axis,
			Direction:   direction,
			Start:       runStart,
			Length:      runLen,
		})
	}
	return cuts
}

func countS5DarkHalo(rgba *image.NRGBA, opaque []bool, w, h int) int {
	count := 0
	for y := 0; y < h; y++ {
		pRow := y * rgba.Stride
		for x := 0; x < w; x++ {
			off := pRow + x*4
			if rgba.Pix[off+3] != 0 || rgba.Pix[off] != 0 || rgba.Pix[off+1] != 0 || rgba.Pix[off+2] != 0 {
				continue
			}
			if hasOpaque8Neighbor(opaque, x, y, w, h) {
				count++
			}
		}
	}
	return count
}

func hasOpaque8Neighbor(opaque []bool, x, y, w, h int) bool {
	for dy := -1; dy <= 1; dy++ {
		ny := y + dy
		if ny < 0 || ny >= h {
			continue
		}
		oRow := ny * w
		for dx := -1; dx <= 1; dx++ {
			if dx == 0 && dy == 0 {
				continue
			}
			nx := x + dx
			if nx >= 0 && nx < w && opaque[oRow+nx] {
				return true
			}
		}
	}
	return false
}
