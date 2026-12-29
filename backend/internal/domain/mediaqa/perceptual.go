// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package mediaqa

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/GeWuYou/GForge/internal/domain"
)

const (
	defaultMinSSIM       = 0.98
	defaultMaxMeanDeltaE = 2.0
	defaultMaxPeakDeltaE = 12.0
	ssimWindowSize       = 8
	ssimConstC1          = (0.01 * 255.0) * (0.01 * 255.0) // 6.5025
	ssimConstC2          = (0.03 * 255.0) * (0.03 * 255.0) // 58.5225
	labEpsilon           = 216.0 / 24389.0
	labKappa             = 24389.0 / 27.0
)

// PerceptualOptions configures SSIM and CIELAB CIE76 DeltaE perceptual visual regression thresholds.
type PerceptualOptions struct {
	MinSSIM       float64 `json:"minSsim"`
	MaxMeanDeltaE float64 `json:"maxMeanDeltaE"`
	MaxPeakDeltaE float64 `json:"maxPeakDeltaE"`
}

// DefaultPerceptualOptions returns standard perceptual regression thresholds.
func DefaultPerceptualOptions() PerceptualOptions {
	return PerceptualOptions{
		MinSSIM:       defaultMinSSIM,
		MaxMeanDeltaE: defaultMaxMeanDeltaE,
		MaxPeakDeltaE: defaultMaxPeakDeltaE,
	}
}

// PerceptualDiffReport summarizes windowed SSIM and CIELAB CIE76 DeltaE comparison metrics.
type PerceptualDiffReport struct {
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	DimensionMatch bool    `json:"dimensionMatch"`
	SSIM           float64 `json:"ssim"`
	MeanDeltaE     float64 `json:"meanDeltaE"`
	MaxDeltaE      float64 `json:"maxDeltaE"`
	DiffPixelRatio float64 `json:"diffPixelRatio"`
	ExactMatch     bool    `json:"exactMatch"`
	Passed         bool    `json:"passed"`
	Reason         string  `json:"reason,omitempty"`
}

// CompareImagesPerceptual evaluates 8x8 windowed luminance SSIM, exact sRGB->XYZ(D65)->CIELAB
// CIE76 mean/peak DeltaE, and exact pixel parity between expected and actual images.
func CompareImagesPerceptual(expected, actual image.Image, opts PerceptualOptions) (PerceptualDiffReport, error) {
	if expected == nil || actual == nil {
		return PerceptualDiffReport{}, domain.InvalidInputError("both expected and actual images are required", nil)
	}
	opts = normalizePerceptualOptions(opts)

	eb, ab := expected.Bounds(), actual.Bounds()
	ew, eh := eb.Dx(), eb.Dy()
	aw, ah := ab.Dx(), ab.Dy()
	if ew <= 0 || eh <= 0 || aw <= 0 || ah <= 0 {
		return PerceptualDiffReport{}, domain.InvalidInputError("images must have positive dimensions", nil)
	}
	if ew != aw || eh != ah {
		return PerceptualDiffReport{
			Width:          aw,
			Height:         ah,
			DimensionMatch: false,
			SSIM:           0,
			Passed:         false,
			Reason:         fmt.Sprintf("dimension mismatch: expected %dx%d, got %dx%d", ew, eh, aw, ah),
		}, nil
	}

	lumExp := make([]float64, ew*eh)
	lumAct := make([]float64, ew*eh)
	var sumDE, maxDE float64
	diffCount := 0

	for y := range eh {
		row := y * ew
		for x := range ew {
			ce := nrgbaAt(expected, eb.Min.X+x, eb.Min.Y+y)
			ca := nrgbaAt(actual, ab.Min.X+x, ab.Min.Y+y)
			lumExp[row+x] = pixelLuma255(ce)
			lumAct[row+x] = pixelLuma255(ca)
			if ce != ca {
				diffCount++
				de := pixelPerceptualDeltaE(ce, ca)
				sumDE += de
				if de > maxDE {
					maxDE = de
				}
			}
		}
	}

	total := ew * eh
	exactMatch := diffCount == 0
	meanDE := sumDE / float64(total)
	diffRatio := float64(diffCount) / float64(total)
	ssim := 1.0
	if !exactMatch {
		ssim = computeWindowedSSIM(lumExp, lumAct, ew, eh)
	}

	passed, reason := evaluatePerceptualPass(exactMatch, ssim, meanDE, maxDE, opts)
	return PerceptualDiffReport{
		Width:          aw,
		Height:         ah,
		DimensionMatch: true,
		SSIM:           roundTo(ssim, 6),
		MeanDeltaE:     roundTo(meanDE, 4),
		MaxDeltaE:      roundTo(maxDE, 4),
		DiffPixelRatio: roundTo(diffRatio, 6),
		ExactMatch:     exactMatch,
		Passed:         passed,
		Reason:         reason,
	}, nil
}

// AuditSpecimenPNGWithGolden runs VFX001-VFX005 + exact SHA-256 golden checks via AuditSpecimenPNG,
// and appends VFX_PERCEPTUAL SSIM/CIELAB evaluation when golden is non-nil.
func AuditSpecimenPNGWithGolden(img, golden image.Image, spec VfxSpecimenSpec, bgRGB [3]uint8, pngBytes []byte) VfxSpecimenReport {
	report := AuditSpecimenPNG(img, spec, bgRGB, pngBytes)
	if golden == nil || img == nil || img.Bounds().Empty() {
		return report
	}

	opts := DefaultPerceptualOptions()
	if spec.MinSSIM != nil && *spec.MinSSIM > 0 {
		opts.MinSSIM = *spec.MinSSIM
	}
	if spec.MaxDeltaE != nil && *spec.MaxDeltaE > 0 {
		opts.MaxMeanDeltaE = *spec.MaxDeltaE
		if opts.MaxPeakDeltaE < opts.MaxMeanDeltaE {
			opts.MaxPeakDeltaE = opts.MaxMeanDeltaE * 4.0
		}
	}

	diff, err := CompareImagesPerceptual(golden, img, opts)
	if err != nil {
		f := VfxGateFinding{
			Gate:        GateVFXPerceptual,
			SpecimenKey: spec.Key,
			Severity:    StatusFail,
			Passed:      false,
			Message:     fmt.Sprintf("Perceptual comparison failed: %v", err),
			Threshold:   opts.MinSSIM,
		}
		report.Findings = append(report.Findings, f)
		report.Failures = append(report.Failures, f)
		report.Passed = false
		return report
	}

	report.PerceptualDiff = &diff
	finding := buildPerceptualFinding(spec.Key, diff, opts)
	report.Findings = append(report.Findings, finding)
	if !finding.Passed {
		report.Failures = append(report.Failures, finding)
	}
	report.Passed = len(report.Failures) == 0
	return report
}

func buildPerceptualFinding(specimenKey string, diff PerceptualDiffReport, opts PerceptualOptions) VfxGateFinding {
	if diff.Passed {
		return VfxGateFinding{
			Gate:        GateVFXPerceptual,
			SpecimenKey: specimenKey,
			Severity:    StatusPass,
			Passed:      true,
			Message: fmt.Sprintf("Perceptual regression passed (SSIM=%.4f >= %.4f, meanDeltaE=%.3f <= %.2f, maxDeltaE=%.2f <= %.2f).",
				diff.SSIM, opts.MinSSIM, diff.MeanDeltaE, opts.MaxMeanDeltaE, diff.MaxDeltaE, opts.MaxPeakDeltaE),
			Metric:    diff.SSIM,
			Threshold: opts.MinSSIM,
		}
	}
	return VfxGateFinding{
		Gate:        GateVFXPerceptual,
		SpecimenKey: specimenKey,
		Severity:    StatusFail,
		Passed:      false,
		Message:     fmt.Sprintf("Perceptual regression failed: %s", diff.Reason),
		Metric:      diff.SSIM,
		Threshold:   opts.MinSSIM,
	}
}

func normalizePerceptualOptions(opts PerceptualOptions) PerceptualOptions {
	if opts.MinSSIM <= 0 {
		opts.MinSSIM = defaultMinSSIM
	}
	if opts.MaxMeanDeltaE <= 0 {
		opts.MaxMeanDeltaE = defaultMaxMeanDeltaE
	}
	if opts.MaxPeakDeltaE <= 0 {
		opts.MaxPeakDeltaE = defaultMaxPeakDeltaE
	}
	return opts
}

func evaluatePerceptualPass(exact bool, ssim, meanDE, maxDE float64, opts PerceptualOptions) (bool, string) {
	if exact {
		return true, ""
	}
	if ssim < opts.MinSSIM {
		return false, fmt.Sprintf("SSIM %.4f below minimum %.4f", ssim, opts.MinSSIM)
	}
	if meanDE > opts.MaxMeanDeltaE {
		return false, fmt.Sprintf("mean CIELAB DeltaE %.3f exceeds maximum %.2f", meanDE, opts.MaxMeanDeltaE)
	}
	if maxDE > opts.MaxPeakDeltaE {
		return false, fmt.Sprintf("peak CIELAB DeltaE %.2f exceeds maximum %.2f", maxDE, opts.MaxPeakDeltaE)
	}
	return true, ""
}

// computeWindowedSSIM computes exact 8x8 sliding-window luminance SSIM in O(W*H) time
// using 2D integral images over X, Y, X^2, Y^2, and X*Y.
func computeWindowedSSIM(xLum, yLum []float64, w, h int) float64 {
	win := min(ssimWindowSize, min(w, h))
	stride := w + 1
	sz := (w + 1) * (h + 1)

	sumX := make([]float64, sz)
	sumY := make([]float64, sz)
	sumX2 := make([]float64, sz)
	sumY2 := make([]float64, sz)
	sumXY := make([]float64, sz)

	for y := range h {
		srcRow := y * w
		curRow := (y + 1) * stride
		prevRow := y * stride
		var rx, ry, rx2, ry2, rxy float64
		for x := range w {
			xv := xLum[srcRow+x]
			yv := yLum[srcRow+x]
			rx += xv
			ry += yv
			rx2 += xv * xv
			ry2 += yv * yv
			rxy += xv * yv

			idx := curRow + x + 1
			up := prevRow + x + 1
			sumX[idx] = sumX[up] + rx
			sumY[idx] = sumY[up] + ry
			sumX2[idx] = sumX2[up] + rx2
			sumY2[idx] = sumY2[up] + ry2
			sumXY[idx] = sumXY[up] + rxy
		}
	}

	invN := 1.0 / float64(win*win)
	var ssimTotal float64
	windows := 0
	for y := 0; y <= h-win; y++ {
		for x := 0; x <= w-win; x++ {
			mx := rectSum(sumX, stride, x, y, win) * invN
			my := rectSum(sumY, stride, x, y, win) * invN
			vx := math.Max(0, rectSum(sumX2, stride, x, y, win)*invN-mx*mx)
			vy := math.Max(0, rectSum(sumY2, stride, x, y, win)*invN-my*my)
			cov := rectSum(sumXY, stride, x, y, win)*invN - mx*my

			num := (2*mx*my + ssimConstC1) * (2*cov + ssimConstC2)
			den := (mx*mx + my*my + ssimConstC1) * (vx + vy + ssimConstC2)
			if den > 0 {
				ssimTotal += num / den
			} else {
				ssimTotal += 1.0
			}
			windows++
		}
	}
	if windows == 0 {
		return 1.0
	}
	return math.Max(-1.0, math.Min(1.0, ssimTotal/float64(windows)))
}

func rectSum(prefix []float64, stride, x, y, win int) float64 {
	x2 := x + win
	y2 := y + win
	return prefix[y2*stride+x2] - prefix[y*stride+x2] - prefix[y2*stride+x] + prefix[y*stride+x]
}

func pixelLuma255(c color.NRGBA) float64 {
	alpha := float64(c.A) / 255.0
	return (vfxLumaR*float64(c.R) + vfxLumaG*float64(c.G) + vfxLumaB*float64(c.B)) * alpha
}

func pixelPerceptualDeltaE(c1, c2 color.NRGBA) float64 {
	if c1.A == 0 && c2.A == 0 {
		return 0
	}
	l1, a1, b1 := srgbToCIELAB(c1.R, c1.G, c1.B)
	l2, a2, b2 := srgbToCIELAB(c2.R, c2.G, c2.B)
	dl, da, db := l1-l2, a1-a2, b1-b2
	de := math.Sqrt(dl*dl + da*da + db*db)
	if c1.A == c2.A {
		return de
	}
	alphaDiff := math.Abs(float64(c1.A)-float64(c2.A)) / 255.0 * 100.0
	return math.Hypot(de, alphaDiff)
}

func srgbToCIELAB(r, g, b uint8) (float64, float64, float64) {
	rl := srgbToLinear(float64(r) / 255.0)
	gl := srgbToLinear(float64(g) / 255.0)
	bl := srgbToLinear(float64(b) / 255.0)

	x := (0.4124564*rl + 0.3575761*gl + 0.1804375*bl) / 0.95047
	y := 0.2126729*rl + 0.7151522*gl + 0.0721750*bl
	z := (0.0193339*rl + 0.1191920*gl + 0.9503041*bl) / 1.08883

	fx := cielabF(x)
	fy := cielabF(y)
	fz := cielabF(z)
	return 116.0*fy - 16.0, 500.0 * (fx - fy), 200.0 * (fy - fz)
}

func srgbToLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func cielabF(t float64) float64 {
	if t > labEpsilon {
		return math.Cbrt(t)
	}
	return (labKappa*t + 16.0) / 116.0
}
