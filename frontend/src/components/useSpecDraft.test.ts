import { act, renderHook } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { useSpecDraft } from './useSpecDraft'

interface SampleSpec {
  id: string
  name: string
}

describe('useSpecDraft', () => {
  it('never raises false conflict on first local edit and raises conflict only on external update while dirty', () => {
    const initial: SampleSpec = { id: 'spec-1', name: 'Initial' }
    const { result, rerender } = renderHook(
      ({
        workspaceSlug,
        specId,
        sourceSpec,
      }: {
        workspaceSlug: string
        specId: string
        sourceSpec?: SampleSpec
      }) => useSpecDraft({ workspaceSlug, specId, sourceSpec }),
      {
        initialProps: {
          workspaceSlug: 'ws-a',
          specId: 'spec-1',
          sourceSpec: initial as SampleSpec | undefined,
        },
      },
    )

    expect(result.current.draftSpec?.name).toBe('Initial')
    expect(result.current.hasConflict).toBe(false)

    act(() => {
      result.current.mutateSpec((prev) => ({ ...prev, name: 'Local Edit' }))
    })
    expect(result.current.isDirty).toBe(true)
    expect(result.current.hasConflict).toBe(false)
    expect(result.current.draftSpec?.name).toBe('Local Edit')

    rerender({
      workspaceSlug: 'ws-a',
      specId: 'spec-1',
      sourceSpec: { id: 'spec-1', name: 'Disk Update' },
    })
    expect(result.current.hasConflict).toBe(true)
    expect(result.current.draftSpec?.name).toBe('Local Edit')

    act(() => {
      result.current.reloadDisk()
    })
    expect(result.current.hasConflict).toBe(false)
    expect(result.current.isDirty).toBe(false)
    expect(result.current.draftSpec?.name).toBe('Disk Update')
  })

  it('clears stale draft when switching to an empty workspace and avoids false conflict on same-id cross-workspace switch', () => {
    const wsASpec: SampleSpec = { id: 'shared-id', name: 'WS A Spec' }
    const wsBSpec: SampleSpec = { id: 'shared-id', name: 'WS B Spec' }
    const { result, rerender } = renderHook(
      ({
        workspaceSlug,
        specId,
        sourceSpec,
      }: {
        workspaceSlug: string
        specId: string
        sourceSpec?: SampleSpec
      }) => useSpecDraft({ workspaceSlug, specId, sourceSpec }),
      {
        initialProps: {
          workspaceSlug: 'ws-a',
          specId: 'shared-id',
          sourceSpec: wsASpec as SampleSpec | undefined,
        },
      },
    )

    act(() => {
      result.current.mutateSpec((prev) => ({ ...prev, name: 'Dirty A' }))
    })
    expect(result.current.isDirty).toBe(true)

    rerender({ workspaceSlug: 'ws-b', specId: '', sourceSpec: undefined })
    expect(result.current.draftSpec).toBeNull()
    expect(result.current.isDirty).toBe(false)
    expect(result.current.hasConflict).toBe(false)

    rerender({ workspaceSlug: 'ws-b', specId: 'shared-id', sourceSpec: wsBSpec })
    expect(result.current.draftSpec?.name).toBe('WS B Spec')
    expect(result.current.hasConflict).toBe(false)
  })
})
