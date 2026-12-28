import { act, renderHook } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { buildDefaultSamplePalette } from './preview/colorMath'
import { usePaletteDraft } from './usePaletteDraft'

describe('usePaletteDraft SSE conflict preservation', () => {
  it('preserves dirty draft and raises hasExternalConflict when sourceSpec updates', () => {
    const initial = buildDefaultSamplePalette('p1', 'Theme 1')
    const { result, rerender } = renderHook(
      ({ sourceSpec }) =>
        usePaletteDraft({
          sourceSpec,
          newBiomeDefaultName: 'Biome',
          copySuffix: 'Copy',
        }),
      { initialProps: { sourceSpec: initial } },
    )

    act(() => {
      result.current.renameBiome(initial.biomes[0].id, 'My Local Edit')
    })
    expect(result.current.isDirty).toBe(true)
    expect(result.current.draftSpec?.biomes[0].name).toBe('My Local Edit')

    // Simulate external SSE refetch updating sourceSpec on disk
    const updatedFromDisk = structuredClone(initial)
    updatedFromDisk.biomes[0].name = 'Disk Update'
    rerender({ sourceSpec: updatedFromDisk })

    expect(result.current.hasExternalConflict).toBe(true)
    expect(result.current.draftSpec?.biomes[0].name).toBe('My Local Edit')

    // User can explicitly reload disk version
    act(() => {
      result.current.reloadDiskSpec()
    })
    expect(result.current.hasExternalConflict).toBe(false)
    expect(result.current.isDirty).toBe(false)
    expect(result.current.draftSpec?.biomes[0].name).toBe('Disk Update')
  })
})
