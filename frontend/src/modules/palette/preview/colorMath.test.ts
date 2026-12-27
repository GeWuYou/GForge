import { describe, expect, it } from 'vitest'
import {
  applyVisionFilter,
  buildDefaultSamplePalette,
  oklchToHex,
  simulateCvdHex,
  synthesizeBiomeRamps,
  synthesizeRamp,
  toGrayscaleHex,
} from './colorMath'

describe('colorMath OKLCH & CVD utilities', () => {
  it('converts extreme lightness OKLCH values to valid sRGB hex', () => {
    expect(oklchToHex(0, 0, 0)).toBe('#000000')
    expect(oklchToHex(1, 0, 0)).toBe('#ffffff')
    expect(oklchToHex(0.65, 0.25, 145)).toMatch(/^#[0-9a-f]{6}$/)
  })

  it('produces equal RGB channels for grayscale conversion', () => {
    const gray = toGrayscaleHex('#e63946')
    expect(gray).toMatch(/^#[0-9a-f]{6}$/)
    expect(gray.slice(1, 3)).toBe(gray.slice(3, 5))
    expect(gray.slice(3, 5)).toBe(gray.slice(5, 7))
  })

  it('simulates deuteranopia, protanopia, and tritanopia distinctly for chromatic colors', () => {
    const base = '#d93829'
    const deut = simulateCvdHex(base, 'deuteranopia')
    const prot = simulateCvdHex(base, 'protanopia')
    const trit = simulateCvdHex(base, 'tritanopia')

    expect(deut).toMatch(/^#[0-9a-f]{6}$/)
    expect(prot).toMatch(/^#[0-9a-f]{6}$/)
    expect(trit).toMatch(/^#[0-9a-f]{6}$/)
    expect(deut).not.toBe(base)
    expect(prot).not.toBe(base)
    expect(applyVisionFilter(base, 'normal')).toBe(base)
    expect(applyVisionFilter(base, 'grayscale')).toBe(toGrayscaleHex(base))
  })

  it('synthesizes ordered hue-shifted ramps with increasing lightness', () => {
    const ramp = synthesizeRamp({ l: 0.5, c: 0.12, h: 140, rampStops: 5 })
    expect(ramp).toHaveLength(5)
    for (let i = 1; i < ramp.length; i += 1) {
      expect(ramp[i].l).toBeGreaterThan(ramp[i - 1].l)
      expect(ramp[i].hex).toMatch(/^#[0-9a-f]{6}$/)
      expect(ramp[i].deuteranopiaHex).toMatch(/^#[0-9a-f]{6}$/)
    }
  })

  it('synthesizes all 7 semantic roles for a default sample palette', () => {
    const sample = buildDefaultSamplePalette('test-palette', 'Test Palette')
    expect(sample.biomes.length).toBeGreaterThanOrEqual(2)
    const ramps = synthesizeBiomeRamps(sample.biomes[0])
    expect(Object.keys(ramps)).toEqual([
      'ground',
      'foliage',
      'structural',
      'interactive',
      'hazard',
      'uiSurface',
      'uiText',
    ])
  })
})
