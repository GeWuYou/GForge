// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package tileset

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Neighbor bit constants for 8-way autotile bitmasking (clockwise starting North):
// N=1, NE=2, E=4, SE=8, S=16, SW=32, W=64, NW=128.
const (
	BitN  = 1
	BitNE = 2
	BitE  = 4
	BitSE = 8
	BitS  = 16
	BitSW = 32
	BitW  = 64
	BitNW = 128
)

// Neighbor bit constants for 4-way Wang16 autotile bitmasking (clockwise starting North):
// N=1, E=2, S=4, W=8 (spanning bitmasks 0..15).
const (
	WangBitN = 1
	WangBitE = 2
	WangBitS = 4
	WangBitW = 8
)

// Blob47Bitmasks returns the canonical sorted list of 47 valid 8-neighbor blob autotile bitmasks,
// where diagonal corners are only active when both adjacent cardinal edges are active.
func Blob47Bitmasks() []int {
	seen := make(map[int]struct{}, 47)
	for mask := 0; mask < 256; mask++ {
		canonical := mask & (BitN | BitE | BitS | BitW)
		if (mask&BitN != 0) && (mask&BitE != 0) && (mask&BitNE != 0) {
			canonical |= BitNE
		}
		if (mask&BitE != 0) && (mask&BitS != 0) && (mask&BitSE != 0) {
			canonical |= BitSE
		}
		if (mask&BitS != 0) && (mask&BitW != 0) && (mask&BitSW != 0) {
			canonical |= BitSW
		}
		if (mask&BitW != 0) && (mask&BitN != 0) && (mask&BitNW != 0) {
			canonical |= BitNW
		}
		seen[canonical] = struct{}{}
	}
	out := make([]int, 0, len(seen))
	for m := range seen {
		out = append(out, m)
	}
	sort.Ints(out)
	return out
}

// Wang16Bitmasks returns the canonical sorted list of 16 4-bit Wang edge/corner bitmasks (0..15).
func Wang16Bitmasks() []int {
	out := make([]int, 16)
	for i := range 16 {
		out[i] = i
	}
	return out
}

// RequiredBitmasks returns the canonical required bitmask slice for mode ("blob47" or "wang16").
func RequiredBitmasks(mode string) []int {
	if strings.EqualFold(strings.TrimSpace(mode), ModeWang16) {
		return Wang16Bitmasks()
	}
	return Blob47Bitmasks()
}

// AuditTileset runs TIL001-TIL004 deterministic QA checks on spec.
func AuditTileset(spec TilesetSpec) AuditReport {
	mode := normalizeMode(spec.AutotileMode)
	required := RequiredBitmasks(mode)
	stats := scanTilesetSlots(spec, required)
	findings, atlasPOT := evaluateTilesetGates(spec, mode, required, stats)

	passCount, failCount := 0, 0
	for _, f := range findings {
		if f.Passed {
			passCount++
		} else {
			failCount++
		}
	}
	return AuditReport{
		TilesetID:       spec.ID,
		AutotileMode:    mode,
		Passed:          failCount == 0,
		ExpectedSlots:   len(required),
		PresentSlots:    stats.presentRequired,
		CoveragePct:     stats.coverage,
		MissingBitmasks: stats.missing,
		AtlasIsPOT:      atlasPOT,
		MaxEdgeBleedPx:  stats.maxBleed,
		MaxSeamDeltaE:   stats.maxSeam,
		PassCount:       passCount,
		FailCount:       failCount,
		Findings:        findings,
	}
}

type tilesetScanStats struct {
	presentRequired int
	missing         []int
	coverage        float64
	maxBleed        float64
	maxSeam         float64
	dupMasks        int
	coordCollisions int
	outOfBounds     int
}

func scanTilesetSlots(spec TilesetSpec, required []int) tilesetScanStats {
	slots := spec.Tiles
	presentMap := make(map[int]int, len(slots))
	coordMap := make(map[string]int, len(slots))
	stepX := spec.TileWidth + spec.SpacingPx
	stepY := spec.TileHeight + spec.SpacingPx
	var st tilesetScanStats
	for _, slot := range slots {
		if !slot.Present {
			continue
		}
		st.maxBleed = math.Max(st.maxBleed, slot.EdgeBleedPx)
		st.maxSeam = math.Max(st.maxSeam, slot.SeamDeltaE)
		presentMap[slot.Bitmask]++
		if presentMap[slot.Bitmask] > 1 {
			st.dupMasks++
		}
		key := fmt.Sprintf("%d,%d", slot.Col, slot.Row)
		coordMap[key]++
		if coordMap[key] > 1 {
			st.coordCollisions++
		}
		x := spec.MarginPx + slot.Col*stepX
		y := spec.MarginPx + slot.Row*stepY
		if slot.Col < 0 || slot.Row < 0 || x < 0 || y < 0 ||
			x+spec.TileWidth > spec.AtlasWidth || y+spec.TileHeight > spec.AtlasHeight {
			st.outOfBounds++
		}
	}
	st.missing = make([]int, 0)
	for _, m := range required {
		if presentMap[m] > 0 {
			st.presentRequired++
		} else {
			st.missing = append(st.missing, m)
		}
	}
	if len(required) > 0 {
		st.coverage = math.Round(float64(st.presentRequired)*10000.0/float64(len(required))) / 100.0
	}
	return st
}

func evaluateTilesetGates(spec TilesetSpec, mode string, required []int, st tilesetScanStats) ([]GateFinding, bool) {
	til001Pass := len(st.missing) == 0
	til001Msg := fmt.Sprintf("%s bitmask set complete (%d/%d tiles)", mode, st.presentRequired, len(required))
	if !til001Pass {
		til001Msg = fmt.Sprintf("%s missing %d of %d required bitmask slots", mode, len(st.missing), len(required))
	}

	atlasPOT := isPowerOfTwo(spec.AtlasWidth) && isPowerOfTwo(spec.AtlasHeight)
	validTileDims := spec.TileWidth >= 8 && spec.TileHeight >= 8
	colsFit := spec.TileWidth > 0 && (spec.AtlasWidth-2*spec.MarginPx+spec.SpacingPx)/(spec.TileWidth+spec.SpacingPx) > 0
	rowsFit := spec.TileHeight > 0 && (spec.AtlasHeight-2*spec.MarginPx+spec.SpacingPx)/(spec.TileHeight+spec.SpacingPx) > 0
	extrudeLayoutOK := spec.ExtrudePx <= 0 || (spec.SpacingPx >= 2*spec.ExtrudePx && spec.MarginPx >= spec.ExtrudePx)
	til002Pass := validTileDims && atlasPOT && colsFit && rowsFit && st.outOfBounds == 0 && extrudeLayoutOK
	til002Msg := fmt.Sprintf("atlas %dx%d (POT=%v), tile %dx%d", spec.AtlasWidth, spec.AtlasHeight, atlasPOT, spec.TileWidth, spec.TileHeight)
	if !til002Pass {
		til002Msg = fmt.Sprintf("atlas %dx%d bounds/layout invalid (POT=%v, tile=%dx%d, outOfBounds=%d, extrudeLayoutOK=%v)",
			spec.AtlasWidth, spec.AtlasHeight, atlasPOT, spec.TileWidth, spec.TileHeight, st.outOfBounds, extrudeLayoutOK)
	}

	const maxAllowedBleed = 0.5
	const maxAllowedSeamDeltaE = 6.0
	hasExtrudeGuard := (spec.ExtrudePx >= 1 && extrudeLayoutOK) || spec.SpacingPx >= 2
	til003Pass := hasExtrudeGuard && st.maxBleed <= maxAllowedBleed && st.maxSeam <= maxAllowedSeamDeltaE
	til003Msg := fmt.Sprintf("extrude=%dpx spacing=%dpx margin=%dpx maxBleed=%.2fpx maxSeamDeltaE=%.2f",
		spec.ExtrudePx, spec.SpacingPx, spec.MarginPx, st.maxBleed, st.maxSeam)
	if !til003Pass {
		til003Msg = fmt.Sprintf("edge-bleed/seam risk: extrude=%dpx spacing=%dpx margin=%dpx (need spacing>=2*extrude & margin>=extrude), maxBleed=%.2fpx (<=%.1f), maxSeamDeltaE=%.2f (<=%.1f)",
			spec.ExtrudePx, spec.SpacingPx, spec.MarginPx, st.maxBleed, maxAllowedBleed, st.maxSeam, maxAllowedSeamDeltaE)
	}

	collisions := st.dupMasks + st.coordCollisions
	til004Pass := collisions == 0
	til004Msg := "no duplicate bitmasks or atlas cell coordinate collisions"
	if !til004Pass {
		til004Msg = fmt.Sprintf("detected %d duplicate bitmask(s) and %d atlas cell collision(s)", st.dupMasks, st.coordCollisions)
	}

	return []GateFinding{
		{Gate: GateTIL001, Passed: til001Pass, Severity: "error", Metric: float64(st.presentRequired), Threshold: float64(len(required)), Message: til001Msg},
		{Gate: GateTIL002, Passed: til002Pass, Severity: "error", Metric: float64(spec.AtlasWidth), Threshold: 16, Message: til002Msg},
		{Gate: GateTIL003, Passed: til003Pass, Severity: "error", Metric: st.maxSeam, Threshold: maxAllowedSeamDeltaE, Message: til003Msg},
		{Gate: GateTIL004, Passed: til004Pass, Severity: "error", Metric: float64(collisions), Threshold: 0, Message: til004Msg},
	}, atlasPOT
}

func normalizeMode(mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), ModeWang16) {
		return ModeWang16
	}
	return ModeBlob47
}

func isPowerOfTwo(v int) bool {
	return v > 0 && (v&(v-1)) == 0
}
