// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mediaqa

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"slices"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

const (
	vfxFgDistThreshold  = 14.0
	vfxFgAlphaThreshold = 16
	vfxMinCoverage      = 0.015
	vfxMaxCoverage      = 0.94
	vfxAdvisoryMarginPx = 4
	vfxMinBgContrast    = 0.08
	vfxMinLumaSpread    = 0.06
	vfxBrightLumaCut    = 0.72
	vfxMaxBrightAccent  = 0.65
	vfxLumaR            = 0.2126
	vfxLumaG            = 0.7152
	vfxLumaB            = 0.0722
)

// AuditSpecimenPNG evaluates VFX001-VFX005 craft gates and optional golden-frame
// SHA-256 parity on a single rendered specimen PNG.
func AuditSpecimenPNG(img image.Image, spec VfxSpecimenSpec, bgRGB [3]uint8, pngBytes []byte) VfxSpecimenReport {
	report := VfxSpecimenReport{
		Key:      spec.Key,
		Name:     spec.Name,
		Category: spec.Category,
		Path:     spec.Path,
	}

	if img == nil || img.Bounds().Empty() {
		f := VfxGateFinding{
			Gate:        GateVFX001,
			SpecimenKey: spec.Key,
			Severity:    StatusFail,
			Passed:      false,
			Message:     "Specimen image is nil or empty.",
			Threshold:   vfxMinCoverage,
		}
		report.Findings = []VfxGateFinding{f}
		report.Failures = []VfxGateFinding{f}
		report.Passed = false
		return report
	}

	metrics := measureSpecimenMetrics(img, bgRGB)
	actualSHA := computePNGSHA256(img, pngBytes)
	metrics.SHA256 = actualSHA
	report.SHA256 = actualSHA
	report.Metrics = metrics

	findings := evaluateVfxGates(spec, metrics)
	if match, goldenFinding := evaluateGoldenHash(spec, actualSHA); goldenFinding != nil {
		report.GoldenMatch = match
		findings = append(findings, *goldenFinding)
	}

	report.Findings = findings
	for _, f := range findings {
		if !f.Passed {
			report.Failures = append(report.Failures, f)
		} else if f.Severity == StatusWarn {
			report.Advisories = append(report.Advisories, f)
		}
	}
	report.Passed = len(report.Failures) == 0
	return report
}

// AuditVfxManifest decodes and audits every specimen declared in manifest against
// images (looked up by specimen key, falling back to specimen path).
func AuditVfxManifest(manifest VfxPreviewManifest, images map[string][]byte) (VfxAuditReport, error) {
	if len(manifest.Specimens) == 0 {
		return VfxAuditReport{}, domain.InvalidInputError("vfx preview manifest contains no specimens", nil)
	}

	report := VfxAuditReport{
		ManifestID: manifest.ID,
		Specimens:  make([]VfxSpecimenReport, 0, len(manifest.Specimens)),
	}

	for _, spec := range manifest.Specimens {
		raw, ok := lookupSpecimenBytes(images, spec)
		if !ok {
			sr := failedDecodeSpecimen(spec, fmt.Sprintf("Missing PNG bytes for specimen %q (%s).", spec.Key, spec.Path))
			appendSpecimenReport(&report, sr)
			continue
		}
		if _, cfgErr := domain.ValidatePNGConfigBytes(raw); cfgErr != nil {
			sr := failedDecodeSpecimen(spec, fmt.Sprintf("Rejected oversized or invalid PNG for specimen %q: %v", spec.Key, cfgErr))
			appendSpecimenReport(&report, sr)
			continue
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			sr := failedDecodeSpecimen(spec, fmt.Sprintf("Failed to decode PNG for specimen %q: %v", spec.Key, err))
			appendSpecimenReport(&report, sr)
			continue
		}
		sr := AuditSpecimenPNG(img, spec, manifest.BackgroundRGB, raw)
		appendSpecimenReport(&report, sr)
	}

	report.Passed = report.FailCount == 0
	return report, nil
}

func lookupSpecimenBytes(images map[string][]byte, spec VfxSpecimenSpec) ([]byte, bool) {
	if raw, ok := images[spec.Key]; ok && len(raw) > 0 {
		return raw, true
	}
	if raw, ok := images[spec.Path]; ok && len(raw) > 0 {
		return raw, true
	}
	return nil, false
}

func failedDecodeSpecimen(spec VfxSpecimenSpec, message string) VfxSpecimenReport {
	f := VfxGateFinding{
		Gate:        GateVFX001,
		SpecimenKey: spec.Key,
		Severity:    StatusFail,
		Passed:      false,
		Message:     message,
		Threshold:   vfxMinCoverage,
	}
	return VfxSpecimenReport{
		Key:      spec.Key,
		Name:     spec.Name,
		Category: spec.Category,
		Path:     spec.Path,
		Passed:   false,
		Findings: []VfxGateFinding{f},
		Failures: []VfxGateFinding{f},
	}
}

func appendSpecimenReport(report *VfxAuditReport, sr VfxSpecimenReport) {
	report.Specimens = append(report.Specimens, sr)
	report.Findings = append(report.Findings, sr.Findings...)
	for _, f := range sr.Findings {
		if !f.Passed {
			report.FailCount++
		} else if f.Severity == StatusWarn {
			report.AdvisoryCount++
			report.PassCount++
		} else {
			report.PassCount++
		}
	}
}

func measureSpecimenMetrics(img image.Image, bgRGB [3]uint8) VfxSpecimenMetrics {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	total := w * h
	bgLuma := rgbLuma(bgRGB[0], bgRGB[1], bgRGB[2])
	hasTransparency := detectTransparency(img, b)

	fgLumas := make([]float64, 0, total/4)
	minX, minY := w, h
	maxX, maxY := -1, -1
	lumaSum := 0.0
	brightCount := 0

	for y := b.Min.Y; y < b.Max.Y; y++ {
		ly := y - b.Min.Y
		for x := b.Min.X; x < b.Max.X; x++ {
			c := nrgbaAt(img, x, y)
			if !isForegroundPixel(c, bgRGB, hasTransparency) {
				continue
			}
			lx := x - b.Min.X
			if lx < minX {
				minX = lx
			}
			if lx > maxX {
				maxX = lx
			}
			if ly < minY {
				minY = ly
			}
			if ly > maxY {
				maxY = ly
			}
			luma := rgbLuma(c.R, c.G, c.B)
			fgLumas = append(fgLumas, luma)
			lumaSum += luma
			if luma >= vfxBrightLumaCut {
				brightCount++
			}
		}
	}

	fgCount := len(fgLumas)
	metrics := VfxSpecimenMetrics{
		Width:            w,
		Height:           h,
		TotalPixels:      total,
		ForegroundPixels: fgCount,
		Coverage:         roundTo(float64(fgCount)/float64(total), 6),
		BgLuma:           roundTo(bgLuma, 6),
	}
	if fgCount == 0 {
		return metrics
	}

	slices.Sort(fgLumas)
	p10 := percentile(fgLumas, 0.10)
	p85 := percentile(fgLumas, 0.85)
	p90 := percentile(fgLumas, 0.90)
	meanLuma := lumaSum / float64(fgCount)
	edgeMargin := min(min(minX, minY), min((w-1)-maxX, (h-1)-maxY))

	metrics.EdgeMarginPx = edgeMargin
	metrics.MeanFgLuma = roundTo(meanLuma, 6)
	metrics.P10FgLuma = roundTo(p10, 6)
	metrics.P85FgLuma = roundTo(p85, 6)
	metrics.P90FgLuma = roundTo(p90, 6)
	metrics.BgContrastDelta = roundTo(math.Max(math.Abs(p85-bgLuma), math.Abs(p10-bgLuma)), 6)
	metrics.LumaSpread = roundTo(p90-p10, 6)
	metrics.BrightAccentRate = roundTo(float64(brightCount)/float64(fgCount), 6)
	return metrics
}

func detectTransparency(img image.Image, b image.Rectangle) bool {
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if nrgbaAt(img, x, y).A < 255 {
				return true
			}
		}
	}
	return false
}

func isForegroundPixel(c color.NRGBA, bgRGB [3]uint8, hasTransparency bool) bool {
	if hasTransparency {
		return c.A > vfxFgAlphaThreshold
	}
	return rgbDist(c.R, c.G, c.B, bgRGB) > vfxFgDistThreshold
}

func nrgbaAt(img image.Image, x, y int) color.NRGBA {
	if nrgba, ok := img.(*image.NRGBA); ok {
		return nrgba.NRGBAAt(x, y)
	}
	return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
}

func evaluateVfxGates(spec VfxSpecimenSpec, m VfxSpecimenMetrics) []VfxGateFinding {
	return []VfxGateFinding{
		evaluateVFX001(spec, m),
		evaluateVFX002(spec, m),
		evaluateVFX003(spec, m),
		evaluateVFX004(spec, m),
		evaluateVFX005(spec, m),
	}
}

func evaluateVFX001(spec VfxSpecimenSpec, m VfxSpecimenMetrics) VfxGateFinding {
	if m.Coverage < vfxMinCoverage {
		return VfxGateFinding{
			Gate: GateVFX001, SpecimenKey: spec.Key, Severity: StatusFail, Passed: false,
			Message: fmt.Sprintf("Coverage %.4f below minimum %.3f (invisible or broken draw).", m.Coverage, vfxMinCoverage),
			Metric:  m.Coverage, Threshold: vfxMinCoverage,
		}
	}
	if m.Coverage > vfxMaxCoverage {
		return VfxGateFinding{
			Gate: GateVFX001, SpecimenKey: spec.Key, Severity: StatusFail, Passed: false,
			Message: fmt.Sprintf("Coverage %.4f exceeds maximum %.2f (full-canvas flood).", m.Coverage, vfxMaxCoverage),
			Metric:  m.Coverage, Threshold: vfxMaxCoverage,
		}
	}
	return VfxGateFinding{
		Gate: GateVFX001, SpecimenKey: spec.Key, Severity: StatusPass, Passed: true,
		Message: fmt.Sprintf("Coverage %.4f within [%.3f, %.2f].", m.Coverage, vfxMinCoverage, vfxMaxCoverage),
		Metric:  m.Coverage, Threshold: vfxMinCoverage,
	}
}

func evaluateVFX002(spec VfxSpecimenSpec, m VfxSpecimenMetrics) VfxGateFinding {
	if strings.EqualFold(spec.Category, CategoryVFX) {
		return VfxGateFinding{
			Gate: GateVFX002, SpecimenKey: spec.Key, Severity: StatusPass, Passed: true,
			Message: fmt.Sprintf("VFX specimen exempt from edge-margin clip check (margin=%d px).", m.EdgeMarginPx),
			Metric:  float64(m.EdgeMarginPx), Threshold: 0,
		}
	}
	if m.ForegroundPixels == 0 || m.EdgeMarginPx == 0 {
		return VfxGateFinding{
			Gate: GateVFX002, SpecimenKey: spec.Key, Severity: StatusFail, Passed: false,
			Message: "Foreground geometry touches canvas edge (0 px margin; clipped viewport).",
			Metric:  float64(m.EdgeMarginPx), Threshold: 1,
		}
	}
	if m.EdgeMarginPx < vfxAdvisoryMarginPx {
		return VfxGateFinding{
			Gate: GateVFX002, SpecimenKey: spec.Key, Severity: StatusWarn, Passed: true,
			Message: fmt.Sprintf("Edge margin %d px is below advisory target >= %d px.", m.EdgeMarginPx, vfxAdvisoryMarginPx),
			Metric:  float64(m.EdgeMarginPx), Threshold: float64(vfxAdvisoryMarginPx),
		}
	}
	return VfxGateFinding{
		Gate: GateVFX002, SpecimenKey: spec.Key, Severity: StatusPass, Passed: true,
		Message: fmt.Sprintf("Edge margin %d px clears >= %d px target.", m.EdgeMarginPx, vfxAdvisoryMarginPx),
		Metric:  float64(m.EdgeMarginPx), Threshold: float64(vfxAdvisoryMarginPx),
	}
}

func evaluateVFX003(spec VfxSpecimenSpec, m VfxSpecimenMetrics) VfxGateFinding {
	if m.ForegroundPixels == 0 || m.BgContrastDelta < vfxMinBgContrast {
		return VfxGateFinding{
			Gate: GateVFX003, SpecimenKey: spec.Key, Severity: StatusFail, Passed: false,
			Message: fmt.Sprintf("Background contrast delta %.4f below minimum %.2f.", m.BgContrastDelta, vfxMinBgContrast),
			Metric:  m.BgContrastDelta, Threshold: vfxMinBgContrast,
		}
	}
	return VfxGateFinding{
		Gate: GateVFX003, SpecimenKey: spec.Key, Severity: StatusPass, Passed: true,
		Message: fmt.Sprintf("Background contrast delta %.4f >= %.2f.", m.BgContrastDelta, vfxMinBgContrast),
		Metric:  m.BgContrastDelta, Threshold: vfxMinBgContrast,
	}
}

func evaluateVFX004(spec VfxSpecimenSpec, m VfxSpecimenMetrics) VfxGateFinding {
	if m.ForegroundPixels == 0 || m.LumaSpread < vfxMinLumaSpread {
		return VfxGateFinding{
			Gate: GateVFX004, SpecimenKey: spec.Key, Severity: StatusFail, Passed: false,
			Message: fmt.Sprintf("Luma spread %.4f below minimum %.2f (flat shading).", m.LumaSpread, vfxMinLumaSpread),
			Metric:  m.LumaSpread, Threshold: vfxMinLumaSpread,
		}
	}
	return VfxGateFinding{
		Gate: GateVFX004, SpecimenKey: spec.Key, Severity: StatusPass, Passed: true,
		Message: fmt.Sprintf("Luma spread %.4f >= %.2f.", m.LumaSpread, vfxMinLumaSpread),
		Metric:  m.LumaSpread, Threshold: vfxMinLumaSpread,
	}
}

func evaluateVFX005(spec VfxSpecimenSpec, m VfxSpecimenMetrics) VfxGateFinding {
	if strings.EqualFold(spec.Category, CategoryVFX) {
		return VfxGateFinding{
			Gate: GateVFX005, SpecimenKey: spec.Key, Severity: StatusPass, Passed: true,
			Message: fmt.Sprintf("VFX specimen exempt from bright-accent cap (share=%.4f).", m.BrightAccentRate),
			Metric:  m.BrightAccentRate, Threshold: vfxMaxBrightAccent,
		}
	}
	if m.BrightAccentRate > vfxMaxBrightAccent {
		return VfxGateFinding{
			Gate: GateVFX005, SpecimenKey: spec.Key, Severity: StatusFail, Passed: false,
			Message: fmt.Sprintf("Bright accent share %.4f exceeds maximum %.2f.", m.BrightAccentRate, vfxMaxBrightAccent),
			Metric:  m.BrightAccentRate, Threshold: vfxMaxBrightAccent,
		}
	}
	return VfxGateFinding{
		Gate: GateVFX005, SpecimenKey: spec.Key, Severity: StatusPass, Passed: true,
		Message: fmt.Sprintf("Bright accent share %.4f <= %.2f.", m.BrightAccentRate, vfxMaxBrightAccent),
		Metric:  m.BrightAccentRate, Threshold: vfxMaxBrightAccent,
	}
}

func evaluateGoldenHash(spec VfxSpecimenSpec, actualSHA string) (*bool, *VfxGateFinding) {
	expected := strings.TrimSpace(spec.GoldenSHA256)
	if expected == "" {
		return nil, nil
	}
	matched := strings.EqualFold(actualSHA, expected)
	if !matched {
		return &matched, &VfxGateFinding{
			Gate:        GateVFXGolden,
			SpecimenKey: spec.Key,
			Severity:    StatusFail,
			Passed:      false,
			Message:     fmt.Sprintf("Golden SHA-256 mismatch: expected %s, got %s.", strings.ToLower(expected), actualSHA),
		}
	}
	return &matched, &VfxGateFinding{
		Gate:        GateVFXGolden,
		SpecimenKey: spec.Key,
		Severity:    StatusPass,
		Passed:      true,
		Message:     fmt.Sprintf("Golden SHA-256 matched (%s).", actualSHA),
	}
}

func computePNGSHA256(img image.Image, pngBytes []byte) string {
	data := pngBytes
	if len(data) == 0 && img != nil {
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err == nil {
			data = buf.Bytes()
		}
	}
	if len(data) == 0 {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func rgbLuma(r, g, b uint8) float64 {
	return (vfxLumaR*float64(r) + vfxLumaG*float64(g) + vfxLumaB*float64(b)) / 255.0
}

func rgbDist(r, g, b uint8, bg [3]uint8) float64 {
	dr := float64(r) - float64(bg[0])
	dg := float64(g) - float64(bg[1])
	db := float64(b) - float64(bg[2])
	return math.Sqrt(dr*dr + dg*dg + db*db)
}

func percentile(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n == 1 {
		return sorted[0]
	}
	idx := p * float64(n-1)
	lo := int(math.Floor(idx))
	hi := int(math.Ceil(idx))
	frac := idx - float64(lo)
	return sorted[lo]*(1-frac) + sorted[hi]*frac
}

func roundTo(v float64, decimals int) float64 {
	pow := math.Pow10(decimals)
	return math.Round(v*pow) / pow
}
