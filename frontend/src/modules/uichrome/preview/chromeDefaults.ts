import type { UiChromePlateSpec, UiChromeSpec } from '@/api/client'

export const DEFAULT_CHROME_RAMP: readonly string[] = [
  '#131822',
  '#1E2636',
  '#2D3950',
  '#415270',
  '#647AA0',
  '#9AB0D4',
  '#DCE6F7',
]

export const DEFAULT_CHROME_BACKDROP = '#1A1F2B'

export const CHROME_BACKDROP_HEX = {
  dark: '#15171C',
  mid: '#4A505C',
  white: '#FFFFFF',
  checkerA: '#2B2F38',
  checkerB: '#3E4452',
} as const

export function buildNewChromePlate(id: string, name: string): UiChromePlateSpec {
  return {
    id,
    name,
    kind: 'panel_elevated',
    width: 96,
    height: 96,
    margins: { left: 16, top: 16, right: 16, bottom: 16 },
    contentMargins: { left: 12, top: 12, right: 12, bottom: 12 },
    cornerChamfer: 6,
    bevelWidth: 3,
    grainStrength: 0.08,
    states: ['normal', 'hover', 'pressed', 'disabled'],
  }
}

export function buildSampleUiChromeSpec(
  id: string,
  name: string,
  paletteRef?: { paletteId: string; biomeId: string },
): UiChromeSpec {
  return {
    schemaVersion: 1,
    id,
    name,
    ...(paletteRef ? { paletteRef } : {}),
    rampHex: [...DEFAULT_CHROME_RAMP],
    backdropHex: DEFAULT_CHROME_BACKDROP,
    seed: 104729,
    plates: [
      {
        id: 'panel-hud',
        name: 'HUD Elevated Panel',
        kind: 'panel_elevated',
        width: 96,
        height: 96,
        margins: { left: 18, top: 18, right: 18, bottom: 18 },
        contentMargins: { left: 14, top: 14, right: 14, bottom: 14 },
        cornerChamfer: 8,
        bevelWidth: 3,
        grainStrength: 0.06,
        states: ['normal', 'disabled'],
      },
      {
        id: 'btn-primary',
        name: 'Action Button',
        kind: 'button',
        width: 80,
        height: 44,
        margins: { left: 14, top: 12, right: 14, bottom: 12 },
        contentMargins: { left: 12, top: 8, right: 12, bottom: 8 },
        cornerChamfer: 6,
        bevelWidth: 2,
        grainStrength: 0.05,
        states: ['normal', 'hover', 'pressed', 'disabled'],
      },
      {
        id: 'card-item',
        name: 'Inventory Card',
        kind: 'card',
        width: 88,
        height: 104,
        margins: { left: 16, top: 16, right: 16, bottom: 16 },
        contentMargins: { left: 12, top: 12, right: 12, bottom: 12 },
        cornerChamfer: 6,
        bevelWidth: 3,
        grainStrength: 0.08,
        states: ['normal', 'hover', 'disabled'],
      },
    ],
  }
}
