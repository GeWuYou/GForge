import { createElement, StrictMode, type ReactNode } from 'react'
import { act, renderHook } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { useTabStore } from '@/app/tabStore'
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

  it('records history cleanly under StrictMode, keeps keydown listener stable, and scopes dirty state to tabPath', () => {
    useTabStore.getState().resetTabs()
    useTabStore.getState().openTab({ path: '/w/ws-a/tilesets/t1', title: 'T1' })
    useTabStore.getState().openTab({ path: '/w/ws-a/tilesets/t2', title: 'T2' })

    const addSpy = vi.spyOn(window, 'addEventListener')
    const wrapper = ({ children }: { children: ReactNode }) =>
      createElement(StrictMode, null, children)

    const { result } = renderHook(
      () =>
        useSpecDraft({
          workspaceSlug: 'ws-a',
          specId: 't1',
          tabPath: '/w/ws-a/tilesets/t1',
          sourceSpec: { id: 't1', name: 'Start' },
        }),
      { wrapper },
    )

    const initialKeydownAdds = addSpy.mock.calls.filter(([ev]) => ev === 'keydown').length

    act(() => {
      result.current.mutateSpec((prev) => ({ ...prev, name: 'Step 1' }), {
        label: 'Rename 1',
        immediate: true,
      })
    })
    act(() => {
      result.current.mutateSpec((prev) => ({ ...prev, name: 'Step 2' }), {
        label: 'Rename 2',
        immediate: true,
      })
    })

    expect(result.current.historyEntries).toHaveLength(2)
    expect(result.current.historyEntries[0]?.label).toBe('Rename 2')
    expect(result.current.historyEntries[1]?.label).toBe('Rename 1')

    // Keydown listener must not re-attach on draft mutations.
    const afterKeydownAdds = addSpy.mock.calls.filter(([ev]) => ev === 'keydown').length
    expect(afterKeydownAdds).toBe(initialKeydownAdds)

    // Only the tab matching tabPath is marked dirty (not the currently focused T2 tab).
    const tabs = useTabStore.getState().tabs
    expect(tabs.find((tab) => tab.path === '/w/ws-a/tilesets/t1')?.dirty).toBe(true)
    expect(tabs.find((tab) => tab.path === '/w/ws-a/tilesets/t2')?.dirty).toBe(false)

    addSpy.mockRestore()
  })
})
