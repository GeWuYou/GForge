import { describe, expect, it } from 'vitest'
import { buildDefaultSamplePalette, createBlankBiome } from './colorMath'
import { auditThemeLive } from './liveAudit'

describe('auditThemeLive (PAL001–PAL004 parity)', () => {
  it('passes all gates for default sample palette and newly created blank biome', () => {
    const sample = buildDefaultSamplePalette('sample', 'Sample')
    sample.biomes.push(createBlankBiome('blank-1', 'Blank Biome'))

    const report = auditThemeLive(sample)
    expect(report.passed).toBe(true)
    expect(report.failCount).toBe(0)
    expect(report.findings.length).toBe(sample.biomes.length * 16 + 1)
  })

  it('flags PAL001 when interactive lightness is too close to ground', () => {
    const sample = buildDefaultSamplePalette('p1', 'Test')
    sample.biomes[0].anchors.interactive.l = sample.biomes[0].anchors.ground.l + 0.04

    const report = auditThemeLive(sample)
    expect(report.passed).toBe(false)
    const pal001Fail = report.findings.find(
      (f) => f.code === 'PAL001' && f.pair === 'interactive vs ground' && !f.passed,
    )
    expect(pal001Fail).toBeDefined()
    expect(pal001Fail?.remediation).toBeTruthy()
  })

  it('flags PAL002 when uiText lacks APCA/WCAG contrast on uiSurface', () => {
    const sample = buildDefaultSamplePalette('p2', 'Test')
    sample.biomes[0].anchors.uiText.l = sample.biomes[0].anchors.uiSurface.l + 0.08

    const report = auditThemeLive(sample)
    expect(report.passed).toBe(false)
    const pal002Fail = report.findings.find((f) => f.code === 'PAL002' && !f.passed)
    expect(pal002Fail).toBeDefined()
  })

  it('flags PAL003 when interactive and hazard collapse under CVD simulation', () => {
    const sample = buildDefaultSamplePalette('p3', 'Test')
    sample.biomes[0].anchors.interactive = { l: 0.65, c: 0.14, h: 145, rampStops: 5 }
    sample.biomes[0].anchors.hazard = { l: 0.65, c: 0.14, h: 25, rampStops: 5 }

    const report = auditThemeLive(sample)
    expect(report.passed).toBe(false)
    const pal003Fail = report.findings.find(
      (f) => f.code === 'PAL003' && f.pair?.includes('interactive vs hazard') && !f.passed,
    )
    expect(pal003Fail).toBeDefined()
  })

  it('flags PAL004 when ground chroma, uiSurface chroma, or ratio budget exceed thresholds', () => {
    const sample = buildDefaultSamplePalette('p4', 'Test')
    sample.styleProfile = 'balanced-stylized'
    sample.biomes[0].anchors.ground.c = 0.2
    sample.biomes[0].anchors.uiSurface.c = 0.12
    sample.budget.groundRatio = 0.8

    const report = auditThemeLive(sample)
    expect(report.passed).toBe(false)
    const pal004Fails = report.findings.filter((f) => f.code === 'PAL004' && !f.passed)
    expect(pal004Fails.length).toBeGreaterThanOrEqual(3)

    // high-key-stylized raises ground chroma threshold to 0.18
    sample.styleProfile = 'high-key-stylized'
    sample.biomes[0].anchors.ground.c = 0.16
    const highKeyReport = auditThemeLive(sample)
    const groundFinding = highKeyReport.findings.find(
      (f) => f.code === 'PAL004' && f.biomeId === sample.biomes[0].id && f.pair === 'ground chroma',
    )
    expect(groundFinding?.passed).toBe(true)
    expect(groundFinding?.threshold).toBe(0.18)
  })
})
