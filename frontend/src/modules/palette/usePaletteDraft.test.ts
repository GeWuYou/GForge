import { act, renderHook } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { BiomeThemeSpec } from '@/api/client'
import { buildDefaultSamplePalette } from './preview/colorMath'
import { usePaletteDraft } from './usePaletteDraft'

describe('usePaletteDraft SSE conflict preservation', () => {
  it('does not raise false conflict on first local edit and raises hasExternalConflict only when sourceSpec updates while dirty', () => {
    const initial = buildDefaultSamplePalette('p1', 'Theme 1')
    const { result, rerender } = renderHook(
      ({ workspaceSlug, sourceSpec }: { workspaceSlug: string; sourceSpec?: BiomeThemeSpec }) =>
        usePaletteDraft({
          workspaceSlug,
          sourceSpec,
          newBiomeDefaultName: 'Biome',
          copySuffix: 'Copy',
        }),
      {
        initialProps: { workspaceSlug: 'ws-a', sourceSpec: initial as BiomeThemeSpec | undefined },
      },
    )

    expect(result.current.hasExternalConflict).toBe(false)

    act(() => {
      result.current.renameBiome(initial.biomes[0].id, 'My Local Edit')
    })
    expect(result.current.isDirty).toBe(true)
    expect(result.current.hasExternalConflict).toBe(false)
    expect(result.current.draftSpec?.biomes[0].name).toBe('My Local Edit')

    // Simulate external SSE refetch updating sourceSpec on disk
    const updatedFromDisk = structuredClone(initial)
    updatedFromDisk.biomes[0].name = 'Disk Update'
    rerender({ workspaceSlug: 'ws-a', sourceSpec: updatedFromDisk })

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

  it('clears stale draft when switching to an empty workspace', () => {
    const initial = buildDefaultSamplePalette('p1', 'Theme 1')
    const { result, rerender } = renderHook(
      ({ workspaceSlug, sourceSpec }: { workspaceSlug: string; sourceSpec?: BiomeThemeSpec }) =>
        usePaletteDraft({
          workspaceSlug,
          sourceSpec,
          newBiomeDefaultName: 'Biome',
          copySuffix: 'Copy',
        }),
      {
        initialProps: { workspaceSlug: 'ws-a', sourceSpec: initial as BiomeThemeSpec | undefined },
      },
    )

    act(() => {
      result.current.renameBiome(initial.biomes[0].id, 'Dirty In WS A')
    })
    expect(result.current.draftSpec?.id).toBe('p1')
    expect(result.current.isDirty).toBe(true)

    rerender({ workspaceSlug: 'ws-b', sourceSpec: undefined })
    expect(result.current.draftSpec).toBeNull()
    expect(result.current.isDirty).toBe(false)
    expect(result.current.hasExternalConflict).toBe(false)
  })
})
