import { beforeEach, describe, expect, it } from 'vitest'
import { useTabStore } from './tabStore'

describe('useTabStore', () => {
  beforeEach(() => {
    window.localStorage.clear()
    useTabStore.getState().resetTabs()
  })

  it('opens, focuses, pins, and closes tabs without closing pinned tabs', () => {
    const store = useTabStore.getState()
    const tab1 = store.openTab({ path: '/w/demo/reviews', title: 'Reviews', domain: 'reviews' })
    const tab2 = store.openTab({ path: '/w/demo/audio', title: 'Audio', domain: 'audio' })

    expect(useTabStore.getState().tabs).toHaveLength(2)
    expect(useTabStore.getState().activeTabId).toBe(tab2.id)

    useTabStore.getState().togglePinTab(tab1.id)
    expect(useTabStore.getState().tabs[0].pinned).toBe(true)

    // Pinned tab cannot be closed directly
    expect(useTabStore.getState().closeTab(tab1.id)).toBeNull()
    expect(useTabStore.getState().tabs).toHaveLength(2)

    // Closing active unpinned tab falls back to remaining tab
    const fallback = useTabStore.getState().closeTab(tab2.id)
    expect(fallback).toBe('/w/demo/reviews')
    expect(useTabStore.getState().tabs).toHaveLength(1)
  })

  it('tracks dirty indicator per tab path', () => {
    useTabStore.getState().openTab({ path: '/w/demo/palette/p1', title: 'Palette' })
    useTabStore.getState().setTabDirty('/w/demo/palette/p1', true)
    expect(useTabStore.getState().tabs[0].dirty).toBe(true)
    useTabStore.getState().setTabDirty('/w/demo/palette/p1', false)
    expect(useTabStore.getState().tabs[0].dirty).toBe(false)
  })
})
