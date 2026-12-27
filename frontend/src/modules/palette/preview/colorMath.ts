import type { AnchorRole, BiomeSpec, BiomeThemeSpec, OklchAnchor, RampStop } from '@/api/client'

export type VisionFilterMode = 'normal' | 'grayscale' | 'deuteranopia' | 'protanopia' | 'tritanopia'

export const ANCHOR_ROLES: readonly AnchorRole[] = [
  'ground',
  'foliage',
  'structural',
  'interactive',
  'hazard',
  'uiSurface',
  'uiText',
] as const

interface LinearRgb {
  r: number
  g: number
  b: number
}

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value))
}

function srgbChannelToLinear(c: number): number {
  const v = clamp(c, 0, 1)
  return v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4)
}

function linearChannelToSrgb(c: number): number {
  const v = clamp(c, 0, 1)
  return v <= 0.0031308 ? 12.92 * v : 1.055 * Math.pow(v, 1 / 2.4) - 0.055
}

export function oklchToLinearRgbRaw(l: number, c: number, hDeg: number): LinearRgb {
  const rad = (hDeg * Math.PI) / 180
  const a = c * Math.cos(rad)
  const b = c * Math.sin(rad)

  const l_ = l + 0.3963377774 * a + 0.2158037573 * b
  const m_ = l - 0.1055613458 * a - 0.0638541728 * b
  const s_ = l - 0.0894841775 * a - 1.291485548 * b

  const l3 = l_ * l_ * l_
  const m3 = m_ * m_ * m_
  const s3 = s_ * s_ * s_

  return {
    r: +4.0767416621 * l3 - 3.3077115913 * m3 + 0.2309699292 * s3,
    g: -1.2684380046 * l3 + 2.6097574011 * m3 - 0.3413193965 * s3,
    b: -0.0041960863 * l3 - 0.7034186147 * m3 + 1.707614701 * s3,
  }
}

function inSrgbGamut(rgb: LinearRgb): boolean {
  const eps = 1e-4
  return (
    rgb.r >= -eps &&
    rgb.r <= 1 + eps &&
    rgb.g >= -eps &&
    rgb.g <= 1 + eps &&
    rgb.b >= -eps &&
    rgb.b <= 1 + eps
  )
}

export function linearRgbToHex(rgb: LinearRgb): string {
  const r = Math.round(clamp(linearChannelToSrgb(rgb.r), 0, 1) * 255)
  const g = Math.round(clamp(linearChannelToSrgb(rgb.g), 0, 1) * 255)
  const b = Math.round(clamp(linearChannelToSrgb(rgb.b), 0, 1) * 255)
  return (
    '#' +
    r.toString(16).padStart(2, '0') +
    g.toString(16).padStart(2, '0') +
    b.toString(16).padStart(2, '0')
  )
}

export function hexToLinearRgb(hex: string): LinearRgb {
  const clean = hex.trim().replace(/^#/, '')
  const normalized =
    clean.length === 3
      ? clean
          .split('')
          .map((ch) => ch + ch)
          .join('')
      : clean.slice(0, 6).padEnd(6, '0')

  const num = Number.parseInt(normalized, 16)
  if (Number.isNaN(num)) {
    return { r: 0, g: 0, b: 0 }
  }
  return {
    r: srgbChannelToLinear(((num >> 16) & 255) / 255),
    g: srgbChannelToLinear(((num >> 8) & 255) / 255),
    b: srgbChannelToLinear((num & 255) / 255),
  }
}

export function oklchToHex(l: number, c: number, hDeg: number): string {
  const clampedL = clamp(l, 0, 1)
  const clampedC = Math.max(0, c)
  const wrappedH = ((hDeg % 360) + 360) % 360

  const direct = oklchToLinearRgbRaw(clampedL, clampedC, wrappedH)
  if (inSrgbGamut(direct)) {
    return linearRgbToHex(direct)
  }

  let lo = 0
  let hi = clampedC
  for (let i = 0; i < 16; i += 1) {
    const mid = (lo + hi) * 0.5
    if (inSrgbGamut(oklchToLinearRgbRaw(clampedL, mid, wrappedH))) {
      lo = mid
    } else {
      hi = mid
    }
  }
  return linearRgbToHex(oklchToLinearRgbRaw(clampedL, lo, wrappedH))
}

type Matrix3 = readonly [
  readonly [number, number, number],
  readonly [number, number, number],
  readonly [number, number, number],
]

// Viénot / Brettel-aligned linear sRGB CVD simulation matrices
const CVD_MATRICES: Record<Exclude<VisionFilterMode, 'normal' | 'grayscale'>, Matrix3> = {
  deuteranopia: [
    [0.29031, 0.70969, 0.0],
    [0.29031, 0.70969, 0.0],
    [-0.02197, 0.02197, 1.0],
  ],
  protanopia: [
    [0.11238, 0.88762, 0.0],
    [0.11238, 0.88762, 0.0],
    [0.00401, -0.00401, 1.0],
  ],
  tritanopia: [
    [1.0, 0.14461, -0.14461],
    [0.0, 0.85924, 0.14076],
    [0.0, 0.85924, 0.14076],
  ],
}

export function toGrayscaleHex(hex: string): string {
  const rgb = hexToLinearRgb(hex)
  const lum = 0.2126 * rgb.r + 0.7152 * rgb.g + 0.0722 * rgb.b
  return linearRgbToHex({ r: lum, g: lum, b: lum })
}

export function simulateCvdHex(
  hex: string,
  mode: Exclude<VisionFilterMode, 'normal' | 'grayscale'>,
): string {
  const rgb = hexToLinearRgb(hex)
  const m = CVD_MATRICES[mode]
  return linearRgbToHex({
    r: m[0][0] * rgb.r + m[0][1] * rgb.g + m[0][2] * rgb.b,
    g: m[1][0] * rgb.r + m[1][1] * rgb.g + m[1][2] * rgb.b,
    b: m[2][0] * rgb.r + m[2][1] * rgb.g + m[2][2] * rgb.b,
  })
}

export function applyVisionFilter(hex: string, mode: VisionFilterMode): string {
  if (mode === 'normal') return hex
  if (mode === 'grayscale') return toGrayscaleHex(hex)
  return simulateCvdHex(hex, mode)
}

function shortestHueDelta(from: number, to: number): number {
  let diff = ((((to - from) % 360) + 540) % 360) - 180
  if (diff === -180) diff = 180
  return diff
}

export function synthesizeRamp(
  anchor: OklchAnchor,
  shadowCoolShift = 18,
  highlightWarmShift = 14,
): RampStop[] {
  const count = anchor.rampStops
  const mid = (count - 1) / 2
  const stops: RampStop[] = []

  for (let i = 0; i < count; i += 1) {
    const t = mid === 0 ? 0 : (i - mid) / mid // -1 (dark shadow) .. 0 (mid) .. +1 (highlight)
    const lOffset = t < 0 ? t * 0.24 : t * 0.22
    const stopL = clamp(anchor.l + lOffset, 0.08, 0.96)
    const chromaFactor = 1 - Math.abs(t) * 0.22
    const stopC = clamp(anchor.c * chromaFactor, 0, 0.37)

    // Hue-shifted ramp: shadows drift gently toward cool indigo (~255°), highlights toward warm gold (~75°)
    let hueShift = 0
    if (t < 0) {
      hueShift = Math.sign(shortestHueDelta(anchor.h, 255)) * Math.abs(t) * shadowCoolShift
    } else if (t > 0) {
      hueShift = Math.sign(shortestHueDelta(anchor.h, 75)) * Math.abs(t) * highlightWarmShift
    }
    const stopH = (((anchor.h + hueShift) % 360) + 360) % 360
    const hex = oklchToHex(stopL, stopC, stopH)

    stops.push({
      index: i,
      hex,
      l: Number(stopL.toFixed(4)),
      c: Number(stopC.toFixed(4)),
      h: Number(stopH.toFixed(2)),
      deuteranopiaHex: simulateCvdHex(hex, 'deuteranopia'),
      protanopiaHex: simulateCvdHex(hex, 'protanopia'),
      tritanopiaHex: simulateCvdHex(hex, 'tritanopia'),
    })
  }

  return stops
}

export function synthesizeBiomeRamps(biome: BiomeSpec): Record<AnchorRole, RampStop[]> {
  const cool = biome.lut.shadowCoolShift ?? 18
  const warm = biome.lut.highlightWarmShift ?? 14
  return {
    ground: synthesizeRamp(biome.anchors.ground, cool, warm),
    foliage: synthesizeRamp(biome.anchors.foliage, cool, warm),
    structural: synthesizeRamp(biome.anchors.structural, cool, warm),
    interactive: synthesizeRamp(biome.anchors.interactive, cool, warm),
    hazard: synthesizeRamp(biome.anchors.hazard, cool, warm),
    uiSurface: synthesizeRamp(biome.anchors.uiSurface, cool, warm),
    uiText: synthesizeRamp(biome.anchors.uiText, cool, warm),
  }
}

export function buildDefaultSamplePalette(id: string, name: string): BiomeThemeSpec {
  return {
    schemaVersion: 1,
    id,
    name,
    styleProfile: 'balanced-stylized',
    budget: {
      groundRatio: 0.55,
      structuralRatio: 0.25,
      accentMaxRatio: 0.12,
      minFigureGroundDeltaL: 0.22,
      minUiTextApcaLc: 60,
      minCvdSeparationDeltaE: 14,
    },
    biomes: [
      {
        id: 'sunlit-highland',
        name: 'Sunlit Highland',
        anchors: {
          ground: { l: 0.44, c: 0.055, h: 112, rampStops: 5 },
          foliage: { l: 0.52, c: 0.115, h: 146, rampStops: 5 },
          structural: { l: 0.37, c: 0.032, h: 252, rampStops: 5 },
          interactive: { l: 0.78, c: 0.15, h: 202, rampStops: 5 },
          hazard: { l: 0.64, c: 0.22, h: 28, rampStops: 5 },
          uiSurface: { l: 0.21, c: 0.025, h: 256, rampStops: 5 },
          uiText: { l: 0.93, c: 0.014, h: 95, rampStops: 3 },
        },
        atmosphere: {
          keyLight: '#fff4d6',
          shadowTint: '#253254',
          fogColor: '#bfd4e8',
          rimColor: '#9be7ff',
          biomeStrength: 0.65,
        },
        lut: {
          size: 32,
          contrast: 1.04,
          saturation: 1.02,
          shadowCoolShift: 18,
          highlightWarmShift: 14,
        },
      },
      {
        id: 'basalt-sanctuary',
        name: 'Basalt Sanctuary',
        anchors: {
          ground: { l: 0.3, c: 0.028, h: 258, rampStops: 5 },
          foliage: { l: 0.45, c: 0.095, h: 172, rampStops: 5 },
          structural: { l: 0.41, c: 0.04, h: 280, rampStops: 5 },
          interactive: { l: 0.81, c: 0.145, h: 188, rampStops: 5 },
          hazard: { l: 0.66, c: 0.225, h: 36, rampStops: 5 },
          uiSurface: { l: 0.18, c: 0.028, h: 266, rampStops: 5 },
          uiText: { l: 0.94, c: 0.012, h: 220, rampStops: 3 },
        },
        atmosphere: {
          keyLight: '#e3ecff',
          shadowTint: '#171c32',
          fogColor: '#48597a',
          rimColor: '#76e8d4',
          biomeStrength: 0.72,
        },
        lut: {
          size: 32,
          contrast: 1.08,
          saturation: 1.0,
          shadowCoolShift: 20,
          highlightWarmShift: 12,
        },
      },
    ],
  }
}
