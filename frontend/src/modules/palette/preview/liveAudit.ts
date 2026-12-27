import type {
  BiomeSpec,
  BiomeThemeSpec,
  OklchAnchor,
  PaletteAuditReport,
  PaletteBudget,
  PaletteGateFinding,
} from '@/api/client'
import {
  apcaLc,
  linearRgbToOklab,
  linearRgbToSrgb,
  oklabDistance,
  oklchToSrgb,
  srgbToLinearRgb,
  wcagContrast,
  type LinearRgb,
  type OklabColor,
  type SrgbColor,
} from './colorMath'

type CvdKind = 'deuteranopia' | 'protanopia' | 'tritanopia'

const CVD_KINDS: readonly CvdKind[] = ['deuteranopia', 'protanopia', 'tritanopia'] as const

function roundTo(v: number, decimals: number): number {
  const pow = Math.pow(10, decimals)
  return Math.round(v * pow) / pow
}

function shortestHueDelta(from: number, to: number): number {
  return ((((to - from + 540) % 360) + 360) % 360) - 180
}

function simulateCvdSrgb(rgb: SrgbColor, kind: CvdKind): SrgbColor {
  const lin = srgbToLinearRgb(rgb)
  let out: LinearRgb
  if (kind === 'deuteranopia') {
    out = {
      r: 0.367322 * lin.r + 0.860646 * lin.g - 0.227968 * lin.b,
      g: 0.280085 * lin.r + 0.672501 * lin.g + 0.047413 * lin.b,
      b: -0.01182 * lin.r + 0.04294 * lin.g + 0.968881 * lin.b,
    }
  } else if (kind === 'protanopia') {
    out = {
      r: 0.152286 * lin.r + 1.052583 * lin.g - 0.204868 * lin.b,
      g: 0.114503 * lin.r + 0.786281 * lin.g + 0.099216 * lin.b,
      b: -0.003882 * lin.r - 0.048116 * lin.g + 1.051998 * lin.b,
    }
  } else {
    const sep = 0.34478 * lin.r - 0.65518 * lin.g
    if (sep >= 0) {
      out = {
        r: 1.01354 * lin.r + 0.14268 * lin.g - 0.15622 * lin.b,
        g: -0.01181 * lin.r + 0.87561 * lin.g + 0.13619 * lin.b,
        b: 0.07707 * lin.r + 0.81208 * lin.g + 0.11085 * lin.b,
      }
    } else {
      out = {
        r: 0.93337 * lin.r + 0.19999 * lin.g - 0.13336 * lin.b,
        g: 0.05809 * lin.r + 0.82565 * lin.g + 0.11626 * lin.b,
        b: -0.37923 * lin.r + 1.13825 * lin.g + 0.24098 * lin.b,
      }
    }
  }
  return linearRgbToSrgb(out)
}

function suggestSeparationNudge(a: OklchAnchor, b: OklchAnchor, minDeltaE: number): string {
  const deltaL = Math.abs(a.l - b.l)
  const hueDiff = Math.abs(shortestHueDelta(a.h, b.h))
  if (deltaL < minDeltaE) {
    const need = Math.max(0.1, minDeltaE - deltaL + 0.04)
    const direction = a.l < b.l ? 'lower' : 'raise'
    return `Separate lightness by at least ${minDeltaE.toFixed(2)} (${direction} first anchor L by ~${need.toFixed(2)}) and shift hue toward a blue-vs-orange axis (current ΔH=${hueDiff.toFixed(0)}°).`
  }
  return `Rotate hue by ~35°-50° toward a deuteranopia/tritanopia-safe axis (blue ~245° vs warm amber/red ~30°) and keep |ΔL| >= ${Math.max(0.14, minDeltaE).toFixed(2)} (current ΔH=${hueDiff.toFixed(0)}°).`
}

function anchorToSrgb(a: OklchAnchor): SrgbColor {
  return oklchToSrgb(a.l, a.c, a.h)
}

function anchorToOklab(a: OklchAnchor): OklabColor {
  return linearRgbToOklab(srgbToLinearRgb(anchorToSrgb(a)))
}

function auditPAL001(biome: BiomeSpec, budget: PaletteBudget): PaletteGateFinding[] {
  const pairs: readonly { name: string; fg: OklchAnchor; bg: OklchAnchor }[] = [
    { name: 'interactive vs ground', fg: biome.anchors.interactive, bg: biome.anchors.ground },
    { name: 'interactive vs foliage', fg: biome.anchors.interactive, bg: biome.anchors.foliage },
    { name: 'hazard vs ground', fg: biome.anchors.hazard, bg: biome.anchors.ground },
    { name: 'hazard vs foliage', fg: biome.anchors.hazard, bg: biome.anchors.foliage },
  ]
  const threshold = budget.minFigureGroundDeltaL
  return pairs.map((p) => {
    const fgLab = anchorToOklab(p.fg)
    const bgLab = anchorToOklab(p.bg)
    const deltaL = Math.abs(fgLab.l - bgLab.l)
    const dist = oklabDistance(fgLab, bgLab)
    const passed = deltaL >= threshold && dist >= threshold
    return {
      code: 'PAL001',
      biomeId: biome.id,
      severity: 'error',
      passed,
      pair: p.name,
      metric: roundTo(deltaL, 4),
      threshold,
      message: `Figure-ground ${p.name} |ΔL|=${deltaL.toFixed(3)} (ΔE_OK=${dist.toFixed(3)}, min ${threshold.toFixed(2)})`,
      remediation: passed ? undefined : suggestSeparationNudge(p.fg, p.bg, threshold),
    }
  })
}

function auditPAL002(biome: BiomeSpec, budget: PaletteBudget): PaletteGateFinding {
  const textRgb = anchorToSrgb(biome.anchors.uiText)
  const surfRgb = anchorToSrgb(biome.anchors.uiSurface)
  const absLc = Math.abs(apcaLc(textRgb, surfRgb))
  const wcag = wcagContrast(textRgb, surfRgb)
  const threshold = budget.minUiTextApcaLc
  const passed = absLc >= threshold && wcag >= 4.5
  return {
    code: 'PAL002',
    biomeId: biome.id,
    severity: 'error',
    passed,
    pair: 'uiText on uiSurface',
    metric: roundTo(absLc, 2),
    threshold,
    message: `UI contrast |APCA Lc|=${absLc.toFixed(1)}, WCAG=${wcag.toFixed(2)}:1 (min Lc=${threshold.toFixed(0)}, WCAG=4.5:1)`,
    remediation: passed
      ? undefined
      : `Increase uiText vs uiSurface lightness spread so |APCA Lc| >= ${threshold.toFixed(0)} and WCAG >= 4.5:1 (current Lc=${absLc.toFixed(1)}, WCAG=${wcag.toFixed(2)}).`,
  }
}

function auditPAL003(biome: BiomeSpec, budget: PaletteBudget): PaletteGateFinding[] {
  const pairs: readonly { name: string; a: OklchAnchor; b: OklchAnchor }[] = [
    { name: 'interactive vs hazard', a: biome.anchors.interactive, b: biome.anchors.hazard },
    { name: 'hazard vs ground', a: biome.anchors.hazard, b: biome.anchors.ground },
    { name: 'interactive vs ground', a: biome.anchors.interactive, b: biome.anchors.ground },
  ]
  const threshold = budget.minCvdSeparationDeltaE
  const out: PaletteGateFinding[] = []

  for (const p of pairs) {
    const rgbA = anchorToSrgb(p.a)
    const rgbB = anchorToSrgb(p.b)
    for (const kind of CVD_KINDS) {
      const simA = linearRgbToOklab(srgbToLinearRgb(simulateCvdSrgb(rgbA, kind)))
      const simB = linearRgbToOklab(srgbToLinearRgb(simulateCvdSrgb(rgbB, kind)))
      const dist = oklabDistance(simA, simB)
      const passed = dist >= threshold
      const pairLabel = `${p.name} (${kind})`
      out.push({
        code: 'PAL003',
        biomeId: biome.id,
        severity: 'error',
        passed,
        pair: pairLabel,
        metric: roundTo(dist, 4),
        threshold,
        message: `CVD separation ${pairLabel} ΔE_OK=${dist.toFixed(3)} (min ${threshold.toFixed(2)})`,
        remediation: passed ? undefined : suggestSeparationNudge(p.a, p.b, threshold),
      })
    }
  }
  return out
}

function auditPAL004Biome(
  biome: BiomeSpec,
  styleProfile: BiomeThemeSpec['styleProfile'],
): PaletteGateFinding[] {
  const maxGroundC = styleProfile === 'high-key-stylized' ? 0.18 : 0.14
  const groundPassed = biome.anchors.ground.c <= maxGroundC
  const maxUiSurfC = 0.08
  const uiPassed = biome.anchors.uiSurface.c <= maxUiSurfC

  return [
    {
      code: 'PAL004',
      biomeId: biome.id,
      severity: 'error',
      passed: groundPassed,
      pair: 'ground chroma',
      metric: roundTo(biome.anchors.ground.c, 4),
      threshold: maxGroundC,
      message: `Ground chroma C=${biome.anchors.ground.c.toFixed(3)} (max ${maxGroundC.toFixed(2)} for ${styleProfile})`,
      remediation: groundPassed
        ? undefined
        : `Reduce ground chroma C to <= ${maxGroundC.toFixed(2)} so gameplay silhouettes stay dominant.`,
    },
    {
      code: 'PAL004',
      biomeId: biome.id,
      severity: 'error',
      passed: uiPassed,
      pair: 'uiSurface chroma',
      metric: roundTo(biome.anchors.uiSurface.c, 4),
      threshold: maxUiSurfC,
      message: `UI surface chroma C=${biome.anchors.uiSurface.c.toFixed(3)} (max ${maxUiSurfC.toFixed(2)})`,
      remediation: uiPassed
        ? undefined
        : 'Reduce uiSurface chroma C to <= 0.08 to keep HUD surfaces visually calm.',
    },
  ]
}

function auditPAL004Budget(budget: PaletteBudget): PaletteGateFinding {
  const maxRatioSum = 1.05
  const sum = budget.groundRatio + budget.structuralRatio + budget.accentMaxRatio
  const passed = sum <= maxRatioSum
  return {
    code: 'PAL004',
    biomeId: 'global',
    severity: 'error',
    passed,
    pair: 'area ratio budget',
    metric: roundTo(sum, 4),
    threshold: maxRatioSum,
    message: `Area budget sum=${sum.toFixed(2)} (max ${maxRatioSum.toFixed(2)})`,
    remediation: passed
      ? undefined
      : 'Reduce groundRatio, structuralRatio, or accentMaxRatio so their total stays <= 1.05.',
  }
}

export function auditThemeLive(spec: BiomeThemeSpec): PaletteAuditReport {
  const findings: PaletteGateFinding[] = []
  for (const biome of spec.biomes) {
    findings.push(...auditPAL001(biome, spec.budget))
    findings.push(auditPAL002(biome, spec.budget))
    findings.push(...auditPAL003(biome, spec.budget))
    findings.push(...auditPAL004Biome(biome, spec.styleProfile))
  }
  findings.push(auditPAL004Budget(spec.budget))

  let passCount = 0
  let failCount = 0
  for (const f of findings) {
    if (f.passed) passCount += 1
    else failCount += 1
  }

  return {
    paletteId: spec.id,
    passed: failCount === 0,
    passCount,
    failCount,
    findings,
  }
}
