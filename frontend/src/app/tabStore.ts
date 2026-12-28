import { create } from 'zustand'
import type { AssetDomain } from '@/api/client'

export interface WorkbenchTab {
  id: string
  path: string
  title: string
  workspaceSlug?: string
  domain?: AssetDomain | 'reviews' | 'doctor'
  pinned?: boolean
  dirty?: boolean
}

const STORAGE_KEY = 'gforge.workbenchTabs.v1'
const MAX_TABS = 18

function loadInitialTabs(): WorkbenchTab[] {
  if (typeof window === 'undefined') return []
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY)
    if (!raw) return []
    const parsed = JSON.parse(raw) as unknown
    if (!Array.isArray(parsed)) return []
    return parsed
      .filter(
        (item): item is WorkbenchTab =>
          Boolean(item) &&
          typeof item === 'object' &&
          typeof (item as WorkbenchTab).id === 'string' &&
          typeof (item as WorkbenchTab).path === 'string' &&
          typeof (item as WorkbenchTab).title === 'string',
      )
      .slice(0, MAX_TABS)
  } catch {
    return []
  }
}

function persistTabs(tabs: readonly WorkbenchTab[]): void {
  if (typeof window === 'undefined') return
  try {
    const clean = tabs.map(({ dirty: _dirty, ...rest }) => rest)
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(clean))
  } catch {
    // Ignore storage access errors.
  }
}

export function makeTabId(path: string): string {
  return path.split('?')[0] || '/'
}

interface TabState {
  tabs: WorkbenchTab[]
  activeTabId: string | null
  openTab: (tab: Omit<WorkbenchTab, 'id'> & { id?: string }) => WorkbenchTab
  focusTab: (id: string) => void
  closeTab: (id: string) => string | null
  closeOtherTabs: (id: string) => void
  togglePinTab: (id: string) => void
  setTabDirty: (path: string, dirty: boolean) => void
  syncRouteTab: (
    path: string,
    title: string,
    workspaceSlug?: string,
    domain?: WorkbenchTab['domain'],
  ) => void
  resetTabs: () => void
}

export const useTabStore = create<TabState>((set, get) => ({
  tabs: loadInitialTabs(),
  activeTabId: null,
  openTab: (input) => {
    const id = input.id ?? makeTabId(input.path)
    const existing = get().tabs.find((t) => t.id === id)
    if (existing) {
      const updated: WorkbenchTab = {
        ...existing,
        path: input.path,
        title: input.title || existing.title,
        workspaceSlug: input.workspaceSlug ?? existing.workspaceSlug,
        domain: input.domain ?? existing.domain,
      }
      const next = get().tabs.map((t) => (t.id === id ? updated : t))
      persistTabs(next)
      set({ tabs: next, activeTabId: id })
      return updated
    }
    const created: WorkbenchTab = {
      id,
      path: input.path,
      title: input.title,
      workspaceSlug: input.workspaceSlug,
      domain: input.domain,
      pinned: Boolean(input.pinned),
      dirty: Boolean(input.dirty),
    }
    let next = [...get().tabs, created]
    if (next.length > MAX_TABS) {
      const evictIdx = next.findIndex((t) => !t.pinned && !t.dirty && t.id !== id)
      if (evictIdx >= 0) {
        next = [...next.slice(0, evictIdx), ...next.slice(evictIdx + 1)]
      } else {
        next = next.slice(-MAX_TABS)
      }
    }
    persistTabs(next)
    set({ tabs: next, activeTabId: id })
    return created
  },
  focusTab: (id) => set({ activeTabId: id }),
  closeTab: (id) => {
    const current = get().tabs
    const idx = current.findIndex((t) => t.id === id)
    if (idx < 0) return null
    if (current[idx].pinned) return null
    const next = current.filter((t) => t.id !== id)
    let nextActivePath: string | null = null
    let nextActiveId = get().activeTabId
    if (get().activeTabId === id) {
      const fallback = next[Math.min(idx, next.length - 1)] ?? null
      nextActiveId = fallback?.id ?? null
      nextActivePath = fallback?.path ?? null
    }
    persistTabs(next)
    set({ tabs: next, activeTabId: nextActiveId })
    return nextActivePath
  },
  closeOtherTabs: (id) => {
    const next = get().tabs.filter((t) => t.id === id || t.pinned)
    persistTabs(next)
    set({ tabs: next, activeTabId: id })
  },
  togglePinTab: (id) => {
    const next = get().tabs.map((t) => (t.id === id ? { ...t, pinned: !t.pinned } : t))
    next.sort((a, b) => Number(Boolean(b.pinned)) - Number(Boolean(a.pinned)))
    persistTabs(next)
    set({ tabs: next })
  },
  setTabDirty: (path, dirty) => {
    const id = makeTabId(path)
    const next = get().tabs.map((t) => (t.id === id ? { ...t, dirty } : t))
    set({ tabs: next })
  },
  syncRouteTab: (path, title, workspaceSlug, domain) => {
    get().openTab({ path, title, workspaceSlug, domain })
  },
  resetTabs: () => {
    persistTabs([])
    set({ tabs: [], activeTabId: null })
  },
}))
