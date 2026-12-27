// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package palette

import (
	"fmt"
	"math"
)

// AuditTheme evaluates PAL001-PAL004 perceptual, accessibility, CVD, and saturation gates
// across all biomes in a BiomeThemeSpec.
func AuditTheme(spec BiomeThemeSpec) AuditReport {
	findings := make([]GateFinding, 0, len(spec.Biomes)*16+1)
	budget := spec.Budget

	for _, biome := range spec.Biomes {
		findings = append(findings, auditPAL001(biome, budget)...)
		findings = append(findings, auditPAL002(biome, budget))
		findings = append(findings, auditPAL003(biome, budget)...)
		findings = append(findings, auditPAL004Biome(biome, spec.StyleProfile)...)
	}
	findings = append(findings, auditPAL004Budget(budget))

	passCount := 0
	failCount := 0
	for _, f := range findings {
		if f.Passed {
			passCount++
		} else {
			failCount++
		}
	}

	return AuditReport{
		PaletteID: spec.ID,
		Passed:    failCount == 0,
		PassCount: passCount,
		FailCount: failCount,
		Findings:  findings,
	}
}

func auditPAL001(biome BiomeSpec, budget PaletteBudget) []GateFinding {
	type pairDef struct {
		name string
		fg   OklchAnchor
		bg   OklchAnchor
	}
	pairs := []pairDef{
		{name: "interactive vs ground", fg: biome.Anchors.Interactive, bg: biome.Anchors.Ground},
		{name: "interactive vs foliage", fg: biome.Anchors.Interactive, bg: biome.Anchors.Foliage},
		{name: "hazard vs ground", fg: biome.Anchors.Hazard, bg: biome.Anchors.Ground},
		{name: "hazard vs foliage", fg: biome.Anchors.Hazard, bg: biome.Anchors.Foliage},
	}

	threshold := budget.MinFigureGroundDeltaL
	out := make([]GateFinding, 0, len(pairs))
	for _, p := range pairs {
		fgLab := anchorToOKLab(p.fg)
		bgLab := anchorToOKLab(p.bg)
		deltaL := math.Abs(fgLab.L - bgLab.L)
		dist := OKLabDistance(fgLab, bgLab)
		passed := deltaL >= threshold && dist >= threshold

		remediation := ""
		if !passed {
			remediation = SuggestSeparationNudge(p.fg, p.bg, threshold)
		}
		out = append(out, GateFinding{
			Code:        GatePAL001,
			BiomeID:     biome.ID,
			Severity:    SeverityError,
			Passed:      passed,
			Pair:        p.name,
			Metric:      roundTo(deltaL, 4),
			Threshold:   threshold,
			Message:     fmt.Sprintf("Figure-ground %s |ΔL|=%.3f (ΔE_OK=%.3f, min %.2f)", p.name, deltaL, dist, threshold),
			Remediation: remediation,
		})
	}
	return out
}

func auditPAL002(biome BiomeSpec, budget PaletteBudget) GateFinding {
	textRGB := anchorToRGB(biome.Anchors.UIText)
	surfRGB := anchorToRGB(biome.Anchors.UISurface)
	absLc := math.Abs(APCALc(textRGB, surfRGB))
	wcag := WCAGContrast(textRGB, surfRGB)
	threshold := budget.MinUITextApcaLc
	passed := absLc >= threshold && wcag >= 4.5

	remediation := ""
	if !passed {
		remediation = fmt.Sprintf(
			"Increase uiText vs uiSurface lightness spread so |APCA Lc| >= %.0f and WCAG >= 4.5:1 (current Lc=%.1f, WCAG=%.2f).",
			threshold, absLc, wcag,
		)
	}
	return GateFinding{
		Code:        GatePAL002,
		BiomeID:     biome.ID,
		Severity:    SeverityError,
		Passed:      passed,
		Pair:        "uiText on uiSurface",
		Metric:      roundTo(absLc, 2),
		Threshold:   threshold,
		Message:     fmt.Sprintf("UI contrast |APCA Lc|=%.1f, WCAG=%.2f:1 (min Lc=%.0f, WCAG=4.5:1)", absLc, wcag, threshold),
		Remediation: remediation,
	}
}

func auditPAL003(biome BiomeSpec, budget PaletteBudget) []GateFinding {
	type pairDef struct {
		name string
		a    OklchAnchor
		b    OklchAnchor
	}
	pairs := []pairDef{
		{name: "interactive vs hazard", a: biome.Anchors.Interactive, b: biome.Anchors.Hazard},
		{name: "hazard vs ground", a: biome.Anchors.Hazard, b: biome.Anchors.Ground},
		{name: "interactive vs ground", a: biome.Anchors.Interactive, b: biome.Anchors.Ground},
	}
	cvdTypes := []CVDType{CVDDeuteranopia, CVDProtanopia, CVDTritanopia}
	threshold := budget.MinCvdSeparationDeltaE
	out := make([]GateFinding, 0, len(pairs)*len(cvdTypes))

	for _, p := range pairs {
		rgbA := anchorToRGB(p.a)
		rgbB := anchorToRGB(p.b)
		for _, kind := range cvdTypes {
			simA := LinearSRGBToOKLab(toLinear(SimulateCVD(rgbA, kind)))
			simB := LinearSRGBToOKLab(toLinear(SimulateCVD(rgbB, kind)))
			dist := OKLabDistance(simA, simB)
			passed := dist >= threshold

			remediation := ""
			if !passed {
				remediation = SuggestSeparationNudge(p.a, p.b, threshold)
			}
			pairLabel := fmt.Sprintf("%s (%s)", p.name, kind)
			out = append(out, GateFinding{
				Code:        GatePAL003,
				BiomeID:     biome.ID,
				Severity:    SeverityError,
				Passed:      passed,
				Pair:        pairLabel,
				Metric:      roundTo(dist, 4),
				Threshold:   threshold,
				Message:     fmt.Sprintf("CVD separation %s ΔE_OK=%.3f (min %.2f)", pairLabel, dist, threshold),
				Remediation: remediation,
			})
		}
	}
	return out
}

func auditPAL004Biome(biome BiomeSpec, styleProfile string) []GateFinding {
	maxGroundC := 0.14
	if styleProfile == StyleHighKeyStylized {
		maxGroundC = 0.18
	}
	groundPassed := biome.Anchors.Ground.C <= maxGroundC
	groundRem := ""
	if !groundPassed {
		groundRem = fmt.Sprintf("Reduce ground chroma C to <= %.2f so gameplay silhouettes stay dominant.", maxGroundC)
	}

	const maxUISurfC = 0.08
	uiPassed := biome.Anchors.UISurface.C <= maxUISurfC
	uiRem := ""
	if !uiPassed {
		uiRem = "Reduce uiSurface chroma C to <= 0.08 to keep HUD surfaces visually calm."
	}

	return []GateFinding{
		{
			Code:        GatePAL004,
			BiomeID:     biome.ID,
			Severity:    SeverityError,
			Passed:      groundPassed,
			Pair:        "ground chroma",
			Metric:      roundTo(biome.Anchors.Ground.C, 4),
			Threshold:   maxGroundC,
			Message:     fmt.Sprintf("Ground chroma C=%.3f (max %.2f for %s)", biome.Anchors.Ground.C, maxGroundC, styleProfile),
			Remediation: groundRem,
		},
		{
			Code:        GatePAL004,
			BiomeID:     biome.ID,
			Severity:    SeverityError,
			Passed:      uiPassed,
			Pair:        "uiSurface chroma",
			Metric:      roundTo(biome.Anchors.UISurface.C, 4),
			Threshold:   maxUISurfC,
			Message:     fmt.Sprintf("UI surface chroma C=%.3f (max %.2f)", biome.Anchors.UISurface.C, maxUISurfC),
			Remediation: uiRem,
		},
	}
}

func auditPAL004Budget(budget PaletteBudget) GateFinding {
	const maxRatioSum = 1.05
	sum := budget.GroundRatio + budget.StructuralRatio + budget.AccentMaxRatio
	passed := sum <= maxRatioSum
	rem := ""
	if !passed {
		rem = "Reduce groundRatio, structuralRatio, or accentMaxRatio so their total stays <= 1.05."
	}
	return GateFinding{
		Code:        GatePAL004,
		BiomeID:     "global",
		Severity:    SeverityError,
		Passed:      passed,
		Pair:        "area ratio budget",
		Metric:      roundTo(sum, 4),
		Threshold:   maxRatioSum,
		Message:     fmt.Sprintf("Area budget sum=%.2f (max %.2f)", sum, maxRatioSum),
		Remediation: rem,
	}
}

func anchorToRGB(a OklchAnchor) RGB {
	return OKLCHToSRGB(OKLCH{L: a.L, C: a.C, H: a.H})
}

func anchorToOKLab(a OklchAnchor) OKLab {
	return LinearSRGBToOKLab(toLinear(anchorToRGB(a)))
}
