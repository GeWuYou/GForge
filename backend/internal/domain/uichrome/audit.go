// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package uichrome

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain/palette"
)

// DefaultAuditOptions returns the canonical UIB001/UIB003/UIB005 thresholds
// matching gewuyou-game-ui-craft/scripts/audit_ui_chrome.py.
func DefaultAuditOptions() AuditOptions {
	return AuditOptions{
		BgRGB:                     [3]uint8{21, 23, 28},
		SymmetryTol:               8.0,
		MinEdgeDelta:              8.0,
		MinVerticalOpaqueCoverage: 0.90,
		OpaqueAlphaThreshold:      200,
		EdgeStripPx:               2,
	}
}

// AuditPNG runs pixel-level UIB001 (4-edge visibility & horizontal symmetry),
// UIB003 (top/bottom vertical opaque coverage), and optional UIB005 (9-slice margin bounds)
// checks with exact mathematical parity to audit_ui_chrome.py.
func AuditPNG(img image.Image, path string, opts AuditOptions) PNGAuditResult {
	stripPx := opts.EdgeStripPx
	if stripPx <= 0 {
		stripPx = 2
	}
	if img == nil {
		return smallImageFailure(path, 0, 0, stripPx)
	}
	bounds := img.Bounds()
	w := bounds.Dx()
	h := bounds.Dy()
	if w < stripPx*2 || h < stripPx*2 {
		return smallImageFailure(path, w, h, stripPx)
	}

	xStart, xEnd := midBand(w)
	yStart, yEnd := midBand(h)

	deltas, coverage := measureEdgeMetrics(img, bounds, w, h, stripPx, xStart, xEnd, yStart, yEnd, opts)
	symDiff := measureHorizontalSymmetry(img, bounds, w, stripPx, yStart, yEnd, opts.BgRGB)

	failures := collectEdgeFailures(deltas, coverage, symDiff, opts)
	marginCheck, marginFailures := evaluateMarginBounds(opts.Margins, w, h)
	failures = append(failures, marginFailures...)

	return PNGAuditResult{
		Path:   path,
		Width:  w,
		Height: h,
		Passed: len(failures) == 0,
		Metrics: PNGMetrics{
			EdgeDeltas:             deltas,
			EdgeOpaqueCoverage:     coverage,
			HorizontalSymmetryDiff: symDiff,
			MarginBounds:           marginCheck,
		},
		Failures: failures,
	}
}

// AuditChromeSpec evaluates UIB001, UIB002, UIB003, and UIB005 gates across all plates
// and states of spec using ramp and spec.BackdropHex.
func AuditChromeSpec(spec ChromeSpec, ramp [7]string) ChromeAuditReport {
	opts := DefaultAuditOptions()
	var findings []GateFinding

	if bgRGB, err := parseBackdropRGB(spec.BackdropHex); err == nil {
		opts.BgRGB = bgRGB
	} else {
		findings = append(findings, GateFinding{
			Gate:    GateUIB001,
			Passed:  false,
			Message: fmt.Sprintf("Invalid backdropHex %q: %v", spec.BackdropHex, err),
		})
	}

	plateResults := make([]PNGAuditResult, 0, len(spec.Plates)*2)
	for _, plate := range spec.Plates {
		findings = append(findings, auditPlateUIB002(plate))
		findings = append(findings, auditPlateUIB004(plate))
		for _, state := range plate.States {
			res, stateFindings := auditBakedPlateState(spec, plate, state, ramp, opts)
			plateResults = append(plateResults, res)
			findings = append(findings, stateFindings...)
		}
	}

	passCount := 0
	failCount := 0
	for _, f := range findings {
		if f.Passed {
			passCount++
		} else {
			failCount++
		}
	}

	return ChromeAuditReport{
		ChromeID:     spec.ID,
		Passed:       failCount == 0,
		PassCount:    passCount,
		FailCount:    failCount,
		Findings:     findings,
		PlateResults: plateResults,
	}
}

func auditBakedPlateState(
	spec ChromeSpec,
	plate PlateSpec,
	state string,
	ramp [7]string,
	baseOpts AuditOptions,
) (PNGAuditResult, []GateFinding) {
	fileName := fmt.Sprintf("%s_%s.png", plate.ID, state)
	img, err := BakePlateState(spec, plate, state, ramp)
	if err != nil {
		fail := GateFinding{
			Gate:    GateUIB001,
			PlateID: plate.ID,
			State:   state,
			Passed:  false,
			Message: fmt.Sprintf("Failed to bake %s/%s: %v", plate.ID, state, err),
		}
		return PNGAuditResult{
			Path:     fileName,
			PlateID:  plate.ID,
			State:    state,
			Width:    plate.Width,
			Height:   plate.Height,
			Passed:   false,
			Failures: []GateFinding{fail},
		}, []GateFinding{fail}
	}

	opts := baseOpts
	marginsCopy := plate.Margins
	opts.Margins = &marginsCopy
	res := AuditPNG(img, fileName, opts)
	res.PlateID = plate.ID
	res.State = state
	for i := range res.Failures {
		res.Failures[i].PlateID = plate.ID
		res.Failures[i].State = state
	}

	findings := summarizePNGFindings(res, opts)
	if state == StateFocus {
		focusFinding := auditFocusHollowUIB006(img, plate.ID, state)
		findings = append(findings, focusFinding)
		if !focusFinding.Passed {
			res.Passed = false
			res.Failures = append(res.Failures, focusFinding)
		}
	}

	return res, findings
}

func summarizePNGFindings(res PNGAuditResult, opts AuditOptions) []GateFinding {
	if !res.Passed {
		out := make([]GateFinding, len(res.Failures))
		copy(out, res.Failures)
		return out
	}

	minDelta := minEdgeDelta(res.Metrics.EdgeDeltas)
	minVertCov := math.Min(res.Metrics.EdgeOpaqueCoverage["top"], res.Metrics.EdgeOpaqueCoverage["bottom"])
	maxMarginRatio := 0.0
	if res.Metrics.MarginBounds != nil && res.Width > 0 && res.Height > 0 {
		hRatio := float64(res.Metrics.MarginBounds.HorizontalSum) / float64(res.Width)
		vRatio := float64(res.Metrics.MarginBounds.VerticalSum) / float64(res.Height)
		maxMarginRatio = roundTo(math.Max(hRatio, vRatio), 4)
	}

	return []GateFinding{
		{Gate: GateUIB001, PlateID: res.PlateID, State: res.State, Passed: true, Message: fmt.Sprintf("4-edge visibility passed (min delta=%.2f >= %.2f)", minDelta, opts.MinEdgeDelta), Metric: minDelta, Threshold: opts.MinEdgeDelta},
		{Gate: GateUIB001, PlateID: res.PlateID, State: res.State, Passed: true, Message: fmt.Sprintf("Horizontal symmetry passed (diff=%.2f <= %.2f)", res.Metrics.HorizontalSymmetryDiff, opts.SymmetryTol), Metric: res.Metrics.HorizontalSymmetryDiff, Threshold: opts.SymmetryTol},
		{Gate: GateUIB003, PlateID: res.PlateID, State: res.State, Passed: true, Message: fmt.Sprintf("Vertical edge closure passed (min coverage=%.1f%% >= %.0f%%)", minVertCov*100, opts.MinVerticalOpaqueCoverage*100), Metric: minVertCov, Threshold: opts.MinVerticalOpaqueCoverage},
		{Gate: GateUIB005, PlateID: res.PlateID, State: res.State, Passed: true, Message: fmt.Sprintf("9-slice margin bounds passed for %dx%d plate", res.Width, res.Height), Metric: maxMarginRatio, Threshold: 1.0},
	}
}

func auditPlateUIB002(plate PlateSpec) GateFinding {
	if len(plate.States) == 0 {
		return GateFinding{Gate: GateUIB002, PlateID: plate.ID, Passed: false, Message: "Plate defines no interactive states", Metric: 0, Threshold: 1}
	}
	seen := make(map[string]bool, len(plate.States))
	for _, st := range plate.States {
		if seen[st] {
			return GateFinding{Gate: GateUIB002, PlateID: plate.ID, Passed: false, Message: fmt.Sprintf("Duplicate state %q breaks interactive state consistency", st), Metric: 0, Threshold: 1}
		}
		seen[st] = true
	}
	if marginsNegative(plate.Margins) || marginsNegative(plate.ContentMargins) {
		return GateFinding{Gate: GateUIB002, PlateID: plate.ID, Passed: false, Message: "Plate margins and contentMargins must be non-negative across states", Metric: 0, Threshold: 1}
	}
	idLower := strings.ToLower(plate.ID)
	if (strings.Contains(idLower, "button") || strings.Contains(idLower, "btn")) && plate.Kind == KindPanelRecessed {
		return GateFinding{Gate: GateUIB002, PlateID: plate.ID, Passed: false, Message: "Button plate must not use recessed panel_recessed surface kind", Metric: 0, Threshold: 1}
	}
	return GateFinding{
		Gate:      GateUIB002,
		PlateID:   plate.ID,
		Passed:    true,
		Message:   fmt.Sprintf("Consistent margins and semantic kind (%s) across %d state(s)", plate.Kind, len(plate.States)),
		Metric:    float64(len(plate.States)),
		Threshold: 1,
	}
}

func auditPlateUIB004(plate PlateSpec) GateFinding {
	cm := plate.ContentMargins
	hSum := cm.Left + cm.Right
	vSum := cm.Top + cm.Bottom
	minClear := min(min(cm.Left, cm.Right), min(cm.Top, cm.Bottom))
	minReq := max(0, plate.BevelWidth)
	if marginsNegative(cm) || hSum >= plate.Width || vSum >= plate.Height {
		return GateFinding{
			Gate:      GateUIB004,
			PlateID:   plate.ID,
			Passed:    false,
			Message:   fmt.Sprintf("Content margins (L=%d,T=%d,R=%d,B=%d) collapse inner content/focus-ring area for %dx%d plate", cm.Left, cm.Top, cm.Right, cm.Bottom, plate.Width, plate.Height),
			Metric:    float64(min(plate.Width-hSum, plate.Height-vSum)),
			Threshold: 1,
		}
	}
	if minClear < minReq {
		return GateFinding{
			Gate:      GateUIB004,
			PlateID:   plate.ID,
			Passed:    false,
			Message:   fmt.Sprintf("Content margin clearance %dpx < bevelWidth %dpx (inner content/focus ring overlaps border)", minClear, minReq),
			Metric:    float64(minClear),
			Threshold: float64(minReq),
		}
	}
	return GateFinding{
		Gate:      GateUIB004,
		PlateID:   plate.ID,
		Passed:    true,
		Message:   fmt.Sprintf("Inner content/focus-ring safe margin clearance passed (min=%dpx >= bevel %dpx)", minClear, minReq),
		Metric:    float64(minClear),
		Threshold: float64(minReq),
	}
}

func smallImageFailure(path string, w, h, stripPx int) PNGAuditResult {
	minDim := stripPx * 2
	return PNGAuditResult{
		Path:   path,
		Width:  w,
		Height: h,
		Passed: false,
		Failures: []GateFinding{
			{
				Gate:      GateUIB001,
				Passed:    false,
				Message:   fmt.Sprintf("Image too small (%dx%d); requires at least %dx%d", w, h, minDim, minDim),
				Metric:    float64(min(w, h)),
				Threshold: float64(minDim),
			},
		},
	}
}

func midBand(length int) (int, int) {
	start := int(float64(length) * 0.25)
	end := max(start+1, int(float64(length)*0.75))
	end = min(end, length)
	return start, end
}

func measureEdgeMetrics(
	img image.Image,
	bounds image.Rectangle,
	w, h, stripPx, xStart, xEnd, yStart, yEnd int,
	opts AuditOptions,
) (map[string]float64, map[string]float64) {
	deltas := make(map[string]float64, 4)
	coverage := make(map[string]float64, 4)

	deltas["top"], coverage["top"] = measureRectEdge(img, bounds, xStart, xEnd, 0, stripPx, opts)
	deltas["bottom"], coverage["bottom"] = measureRectEdge(img, bounds, xStart, xEnd, h-stripPx, h, opts)
	deltas["left"], coverage["left"] = measureRectEdge(img, bounds, 0, stripPx, yStart, yEnd, opts)
	deltas["right"], coverage["right"] = measureRectEdge(img, bounds, w-stripPx, w, yStart, yEnd, opts)
	return deltas, coverage
}

func measureRectEdge(
	img image.Image,
	bounds image.Rectangle,
	x0, x1, y0, y1 int,
	opts AuditOptions,
) (float64, float64) {
	bgF := [3]float64{float64(opts.BgRGB[0]), float64(opts.BgRGB[1]), float64(opts.BgRGB[2])}
	totalDist := 0.0
	opaqueCount := 0
	count := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			px := nrgbaAt(img, bounds, x, y)
			if px.A >= opts.OpaqueAlphaThreshold {
				opaqueCount++
			}
			comp := compositeRGB(px, opts.BgRGB)
			totalDist += rgbDistance(comp, bgF)
			count++
		}
	}
	if count == 0 {
		return 0, 0
	}
	return roundTo(totalDist/float64(count), 3), roundTo(float64(opaqueCount)/float64(count), 4)
}

func measureHorizontalSymmetry(
	img image.Image,
	bounds image.Rectangle,
	w, stripPx, yStart, yEnd int,
	bgRGB [3]uint8,
) float64 {
	symDiffTotal := 0.0
	symPairs := 0
	for y := yStart; y < yEnd; y++ {
		for offset := range stripPx {
			left := compositeRGB(nrgbaAt(img, bounds, offset, y), bgRGB)
			right := compositeRGB(nrgbaAt(img, bounds, w-1-offset, y), bgRGB)
			channelDiff := (math.Abs(left[0]-right[0]) +
				math.Abs(left[1]-right[1]) +
				math.Abs(left[2]-right[2])) / 3.0
			symDiffTotal += channelDiff
			symPairs++
		}
	}
	if symPairs == 0 {
		return 0
	}
	return roundTo(symDiffTotal/float64(symPairs), 3)
}

func collectEdgeFailures(
	deltas, coverage map[string]float64,
	symDiff float64,
	opts AuditOptions,
) []GateFinding {
	var failures []GateFinding
	for _, edge := range []string{"top", "bottom", "left", "right"} {
		delta := deltas[edge]
		if delta < opts.MinEdgeDelta {
			failures = append(failures, GateFinding{
				Gate:      GateUIB001,
				Passed:    false,
				Message:   fmt.Sprintf("%s edge mean RGB delta %.2f < min_edge_delta %.2f against bg (%d,%d,%d)", edge, delta, opts.MinEdgeDelta, opts.BgRGB[0], opts.BgRGB[1], opts.BgRGB[2]),
				Metric:    delta,
				Threshold: opts.MinEdgeDelta,
			})
		}
	}
	if symDiff > opts.SymmetryTol {
		failures = append(failures, GateFinding{
			Gate:      GateUIB001,
			Passed:    false,
			Message:   fmt.Sprintf("Horizontal edge symmetry diff %.2f > symmetry_tol %.2f", symDiff, opts.SymmetryTol),
			Metric:    symDiff,
			Threshold: opts.SymmetryTol,
		})
	}
	for _, edge := range []string{"top", "bottom"} {
		cov := coverage[edge]
		if cov < opts.MinVerticalOpaqueCoverage {
			failures = append(failures, GateFinding{
				Gate:      GateUIB003,
				Passed:    false,
				Message:   fmt.Sprintf("%s edge opaque coverage %.1f%% < %.0f%% (open or clipped border)", edge, cov*100, opts.MinVerticalOpaqueCoverage*100),
				Metric:    cov,
				Threshold: opts.MinVerticalOpaqueCoverage,
			})
		}
	}
	return failures
}

func evaluateMarginBounds(m *Margins, w, h int) (*MarginBoundsCheck, []GateFinding) {
	if m == nil {
		return nil, nil
	}
	var failures []GateFinding
	nonNeg := !marginsNegative(*m)
	hSum := m.Left + m.Right
	vSum := m.Top + m.Bottom
	horizOK := nonNeg && hSum < w
	vertOK := nonNeg && vSum < h

	if !nonNeg {
		failures = append(failures, GateFinding{
			Gate:      GateUIB005,
			Passed:    false,
			Message:   fmt.Sprintf("Margins must be non-negative (got L=%d,T=%d,R=%d,B=%d)", m.Left, m.Top, m.Right, m.Bottom),
			Metric:    -1,
			Threshold: 0,
		})
	}
	if hSum >= w {
		failures = append(failures, GateFinding{
			Gate:      GateUIB005,
			Passed:    false,
			Message:   fmt.Sprintf("Horizontal margins L+R (%d+%d=%d) >= texture width (%d)", m.Left, m.Right, hSum, w),
			Metric:    float64(hSum),
			Threshold: float64(w),
		})
	}
	if vSum >= h {
		failures = append(failures, GateFinding{
			Gate:      GateUIB005,
			Passed:    false,
			Message:   fmt.Sprintf("Vertical margins T+B (%d+%d=%d) >= texture height (%d)", m.Top, m.Bottom, vSum, h),
			Metric:    float64(vSum),
			Threshold: float64(h),
		})
	}

	check := &MarginBoundsCheck{
		Margins:       *m,
		HorizontalSum: hSum,
		VerticalSum:   vSum,
		Passed:        horizOK && vertOK,
	}
	return check, failures
}

func nrgbaAt(img image.Image, bounds image.Rectangle, x, y int) color.NRGBA {
	ax := bounds.Min.X + x
	ay := bounds.Min.Y + y
	if nrgba, ok := img.(*image.NRGBA); ok {
		return nrgba.NRGBAAt(ax, ay)
	}
	converted, _ := color.NRGBAModel.Convert(img.At(ax, ay)).(color.NRGBA)
	return converted
}

func compositeRGB(px color.NRGBA, bg [3]uint8) [3]float64 {
	alpha := float64(px.A) / 255.0
	inv := 1.0 - alpha
	return [3]float64{
		float64(px.R)*alpha + float64(bg[0])*inv,
		float64(px.G)*alpha + float64(bg[1])*inv,
		float64(px.B)*alpha + float64(bg[2])*inv,
	}
}

func rgbDistance(a, b [3]float64) float64 {
	dr := a[0] - b[0]
	dg := a[1] - b[1]
	db := a[2] - b[2]
	return math.Sqrt(dr*dr + dg*dg + db*db)
}

func parseBackdropRGB(hexStr string) ([3]uint8, error) {
	rgb, err := palette.ParseHex(hexStr)
	if err != nil {
		return [3]uint8{}, err
	}
	return [3]uint8{clampByte(rgb.R), clampByte(rgb.G), clampByte(rgb.B)}, nil
}

func marginsNegative(m Margins) bool {
	return m.Left < 0 || m.Top < 0 || m.Right < 0 || m.Bottom < 0
}

func minEdgeDelta(deltas map[string]float64) float64 {
	best := math.MaxFloat64
	for _, edge := range []string{"top", "bottom", "left", "right"} {
		if v, ok := deltas[edge]; ok && v < best {
			best = v
		}
	}
	if best == math.MaxFloat64 {
		return 0
	}
	return best
}

func roundTo(v float64, decimals int) float64 {
	pow := math.Pow(10, float64(decimals))
	return math.Round(v*pow) / pow
}
