import { create } from 'zustand'
import type { AssetDomain } from '@/api/client'

export interface WorkbenchTab {
  id: string
  path: string
  title: string
  shortTitle?: string
  workspaceName?: string
  workspaceSlug?: string
  domain?: AssetDomain | 'reviews' | 'doctor'
  pinned?: boolean
  dirty?: boolean
}

export interface SyncTabMeta {
  shortTitle?: string
  workspaceName?: string
}

const STORAGE_KEY = 'gforge.workbenchTabs.v1'
const MAX_TABS = 18
const MAX_CLOSED_HISTORY = 20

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

function pushClosedHistory(
  history: readonly WorkbenchTab[],
  closed: readonly WorkbenchTab[],
): WorkbenchTab[] {
  if (closed.length === 0) return [...history]
  const closedIds = new Set(closed.map((t) => t.id))
  const sanitized = closed.map(({ dirty: _dirty, pinned: _pinned, ...rest }) => rest)
  const kept = history.filter((t) => !closedIds.has(t.id))
  return [...sanitized, ...kept].slice(0, MAX_CLOSED_HISTORY)
}

export function makeTabId(path: string): string {
  return path.split('?')[0] || '/'
}

interface TabState {
  tabs: WorkbenchTab[]
  activeTabId: string | null
  closedHistory: WorkbenchTab[]
  openTab: (tab: Omit<WorkbenchTab, 'id'> & { id?: string }) => WorkbenchTab
  focusTab: (id: string) => void
  closeTab: (id: string) => string | null
  closeLeftTabs: (id: string) => string | null
  closeRightTabs: (id: string) => string | null
  closeOtherTabs: (id: string) => string | null
  closeAllClosableTabs: () => string | null
  reopenLastClosed: () => WorkbenchTab | null
  togglePinTab: (id: string) => void
  setTabDirty: (path: string, dirty: boolean) => void
  syncRouteTab: (
    path: string,
    title: string,
    workspaceSlug?: string,
    domain?: WorkbenchTab['domain'],
    meta?: SyncTabMeta,
  ) => void
  resetTabs: () => void
}

export const useTabStore = create<TabState>((set, get) => ({
  tabs: loadInitialTabs(),
  activeTabId: null,
  closedHistory: [],
  openTab: (input) => {
    const id = input.id ?? makeTabId(input.path)
    const existing = get().tabs.find((t) => t.id === id)
    const nextHistory = get().closedHistory.filter((t) => t.id !== id)
    if (existing) {
      const updated: WorkbenchTab = {
        ...existing,
        path: input.path,
        title: input.title || existing.title,
        shortTitle: input.shortTitle ?? existing.shortTitle,
        workspaceName: input.workspaceName ?? existing.workspaceName,
        workspaceSlug: input.workspaceSlug ?? existing.workspaceSlug,
        domain: input.domain ?? existing.domain,
      }
      const next = get().tabs.map((t) => (t.id === id ? updated : t))
      persistTabs(next)
      set({ tabs: next, activeTabId: id, closedHistory: nextHistory })
      return updated
    }
    const created: WorkbenchTab = {
      id,
      path: input.path,
      title: input.title,
      shortTitle: input.shortTitle,
      workspaceName: input.workspaceName,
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
    set({ tabs: next, activeTabId: id, closedHistory: nextHistory })
    return created
  },
  focusTab: (id) => set({ activeTabId: id }),
  closeTab: (id) => {
    const current = get().tabs
    const idx = current.findIndex((t) => t.id === id)
    if (idx < 0) return null
    const target = current[idx]
    if (target.pinned) return null
    const next = current.filter((t) => t.id !== id)
    let nextActivePath: string | null = null
    let nextActiveId = get().activeTabId
    if (get().activeTabId === id) {
      const fallback = next[Math.min(idx, next.length - 1)] ?? null
      nextActiveId = fallback?.id ?? null
      nextActivePath = fallback?.path ?? null
    }
    persistTabs(next)
    set({
      tabs: next,
      activeTabId: nextActiveId,
      closedHistory: pushClosedHistory(get().closedHistory, [target]),
    })
    return nextActivePath
  },
  closeLeftTabs: (id) => {
    const current = get().tabs
    const idx = current.findIndex((t) => t.id === id)
    if (idx <= 0) return null
    const closed = current.slice(0, idx).filter((t) => !t.pinned)
    if (closed.length === 0) return null
    const closedIds = new Set(closed.map((t) => t.id))
    const next = current.filter((t) => !closedIds.has(t.id))
    const activeRemoved = get().activeTabId !== null && closedIds.has(get().activeTabId!)
    const targetTab = next.find((t) => t.id === id) ?? next[0] ?? null
    const nextActiveId = activeRemoved ? (targetTab?.id ?? null) : get().activeTabId
    persistTabs(next)
    set({
      tabs: next,
      activeTabId: nextActiveId,
      closedHistory: pushClosedHistory(get().closedHistory, closed),
    })
    return activeRemoved ? (targetTab?.path ?? null) : null
  },
  closeRightTabs: (id) => {
    const current = get().tabs
    const idx = current.findIndex((t) => t.id === id)
    if (idx < 0 || idx >= current.length - 1) return null
    const closed = current.slice(idx + 1).filter((t) => !t.pinned)
    if (closed.length === 0) return null
    const closedIds = new Set(closed.map((t) => t.id))
    const next = current.filter((t) => !closedIds.has(t.id))
    const activeRemoved = get().activeTabId !== null && closedIds.has(get().activeTabId!)
    const targetTab = next.find((t) => t.id === id) ?? next[next.length - 1] ?? null
    const nextActiveId = activeRemoved ? (targetTab?.id ?? null) : get().activeTabId
    persistTabs(next)
    set({
      tabs: next,
      activeTabId: nextActiveId,
      closedHistory: pushClosedHistory(get().closedHistory, closed),
    })
    return activeRemoved ? (targetTab?.path ?? null) : null
  },
  closeOtherTabs: (id) => {
    const current = get().tabs
    const closed = current.filter((t) => t.id !== id && !t.pinned)
    if (closed.length === 0) return null
    const closedIds = new Set(closed.map((t) => t.id))
    const next = current.filter((t) => !closedIds.has(t.id))
    const activeRemoved = get().activeTabId !== null && closedIds.has(get().activeTabId!)
    const targetTab = next.find((t) => t.id === id) ?? next[0] ?? null
    persistTabs(next)
    set({
      tabs: next,
      activeTabId: targetTab?.id ?? null,
      closedHistory: pushClosedHistory(get().closedHistory, closed),
    })
    return activeRemoved ? (targetTab?.path ?? null) : null
  },
  closeAllClosableTabs: () => {
    const current = get().tabs
    const pinned = current.filter((t) => t.pinned)
    // Keep at least one tab open if nothing is pinned (prefer active tab)
    const fallbackUnpinned =
      pinned.length === 0
        ? (current.find((t) => t.id === get().activeTabId) ?? current[0] ?? null)
        : null
    const keepIds = new Set<string>([
      ...pinned.map((t) => t.id),
      ...(fallbackUnpinned ? [fallbackUnpinned.id] : []),
    ])
    const closed = current.filter((t) => !keepIds.has(t.id))
    if (closed.length === 0) return null
    const next = current.filter((t) => keepIds.has(t.id))
    const activeRemoved = get().activeTabId !== null && !keepIds.has(get().activeTabId!)
    const nextActive = activeRemoved ? (next[0] ?? null) : null
    persistTabs(next)
    set({
      tabs: next,
      activeTabId: activeRemoved ? (nextActive?.id ?? null) : get().activeTabId,
      closedHistory: pushClosedHistory(get().closedHistory, closed),
    })
    return activeRemoved ? (nextActive?.path ?? null) : null
  },
  reopenLastClosed: () => {
    const history = get().closedHistory
    if (history.length === 0) return null
    const [latest, ...rest] = history
    set({ closedHistory: rest })
    return get().openTab({
      id: latest.id,
      path: latest.path,
      title: latest.title,
      shortTitle: latest.shortTitle,
      workspaceName: latest.workspaceName,
      workspaceSlug: latest.workspaceSlug,
      domain: latest.domain,
    })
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
  syncRouteTab: (path, title, workspaceSlug, domain, meta) => {
    get().openTab({
      path,
      title,
      shortTitle: meta?.shortTitle,
      workspaceName: meta?.workspaceName,
      workspaceSlug,
      domain,
    })
  },
  resetTabs: () => {
    persistTabs([])
    set({ tabs: [], activeTabId: null, closedHistory: [] })
  },
}))
