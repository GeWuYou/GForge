import { create } from 'zustand'
import {
  createInitialWorkbenchTabsState,
  createWorkbenchTabsReducer,
  getCloseImpact as computeTabCloseImpact,
  type WorkbenchTabCloseAction,
  type WorkbenchTabCloseImpact,
  type WorkbenchTabRecord,
  type WorkbenchTabsAction,
  type WorkbenchTabsState,
} from '@gewuyou/gkit-ui'
import type { AssetDomain } from '@/api/client'

export type WorkbenchTabDomain = AssetDomain | 'overview' | 'reviews' | 'doctor' | 'pipeline'

export interface WorkbenchTab {
  id: string
  path: string
  title: string
  shortTitle?: string
  workspaceName?: string
  workspaceSlug?: string
  domain?: WorkbenchTabDomain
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

const reducer = createWorkbenchTabsReducer({
  maxTabs: MAX_TABS,
  maxClosedHistory: MAX_CLOSED_HISTORY,
  pinnedFirst: true,
})

export function makeTabId(path: string): string {
  return path.split('?')[0] || '/'
}

function recordToTab(rec: WorkbenchTabRecord): WorkbenchTab {
  const meta = (rec.meta ?? {}) as {
    workspaceName?: string
    workspaceSlug?: string
    domain?: WorkbenchTabDomain
  }
  return {
    id: rec.id,
    path: rec.path,
    title: rec.label,
    shortTitle: rec.shortLabel,
    workspaceName: meta.workspaceName,
    workspaceSlug: meta.workspaceSlug,
    domain: meta.domain,
    pinned: Boolean(rec.pinned),
    dirty: Boolean(rec.dirty),
  }
}

function tabToRecord(tab: Omit<WorkbenchTab, 'id'> & { id?: string }): WorkbenchTabRecord {
  return {
    id: tab.id ?? makeTabId(tab.path),
    path: tab.path,
    label: tab.title,
    shortLabel: tab.shortTitle,
    pinned: Boolean(tab.pinned),
    closable: !tab.pinned,
    dirty: Boolean(tab.dirty),
    meta: {
      workspaceName: tab.workspaceName,
      workspaceSlug: tab.workspaceSlug,
      domain: tab.domain,
    },
  }
}

function loadInitialRecords(): WorkbenchTabRecord[] {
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
      .map((item) => tabToRecord({ ...item, dirty: false }))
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

interface TabState {
  _state: WorkbenchTabsState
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
  getCloseImpact: (action: WorkbenchTabCloseAction) => WorkbenchTabCloseImpact
  reopenLastClosed: () => WorkbenchTab | null
  togglePinTab: (id: string) => void
  setTabDirty: (path: string, dirty: boolean) => void
  syncRouteTab: (
    path: string,
    title: string,
    workspaceSlug?: string,
    domain?: WorkbenchTabDomain,
    meta?: SyncTabMeta,
  ) => void
  resetTabs: () => void
}

const initialState = createInitialWorkbenchTabsState({
  maxTabs: MAX_TABS,
  maxClosedHistory: MAX_CLOSED_HISTORY,
  pinnedFirst: true,
  initialTabs: loadInitialRecords(),
})

function projectState(next: WorkbenchTabsState, persist = true) {
  const tabs = next.tabs.map(recordToTab)
  const closedHistory = next.closedHistory.map(recordToTab)
  if (persist) persistTabs(tabs)
  return {
    _state: next,
    tabs,
    activeTabId: next.activeId,
    closedHistory,
  }
}

export const useTabStore = create<TabState>((set, get) => {
  const dispatch = (action: WorkbenchTabsAction, persist = true): WorkbenchTabsState => {
    const next = reducer(get()._state, action)
    set(projectState(next, persist))
    return next
  }

  return {
    ...projectState(initialState, false),
    openTab: (input) => {
      const id = input.id ?? makeTabId(input.path)
      const existing = get().tabs.find((t) => t.id === id)
      const rec = tabToRecord({
        id,
        path: input.path,
        title: input.title || existing?.title || input.path,
        shortTitle: input.shortTitle ?? existing?.shortTitle,
        workspaceName: input.workspaceName ?? existing?.workspaceName,
        workspaceSlug: input.workspaceSlug ?? existing?.workspaceSlug,
        domain: input.domain ?? existing?.domain,
        pinned: existing?.pinned ?? input.pinned,
        dirty: existing?.dirty ?? input.dirty,
      })
      const next = dispatch({ type: 'open', tab: rec })
      const opened = next.tabs.find((t) => t.id === id)
      return opened ? recordToTab(opened) : recordToTab(rec)
    },
    focusTab: (id) => {
      dispatch({ type: 'focus', id }, false)
    },
    closeTab: (id) => {
      const prevActive = get().activeTabId
      const target = get().tabs.find((t) => t.id === id)
      if (!target || target.pinned) return null
      const next = dispatch({ type: 'close', id })
      if (prevActive === id) {
        return next.tabs.find((t) => t.id === next.activeId)?.path ?? null
      }
      return null
    },
    closeLeftTabs: (id) => {
      const prevActive = get().activeTabId
      const next = dispatch({ type: 'closeLeft', id })
      if (prevActive && !next.tabs.some((t) => t.id === prevActive)) {
        return next.tabs.find((t) => t.id === next.activeId)?.path ?? null
      }
      return null
    },
    closeRightTabs: (id) => {
      const prevActive = get().activeTabId
      const next = dispatch({ type: 'closeRight', id })
      if (prevActive && !next.tabs.some((t) => t.id === prevActive)) {
        return next.tabs.find((t) => t.id === next.activeId)?.path ?? null
      }
      return null
    },
    closeOtherTabs: (id) => {
      const prevActive = get().activeTabId
      const next = dispatch({ type: 'closeOthers', id })
      if (prevActive && !next.tabs.some((t) => t.id === prevActive)) {
        return next.tabs.find((t) => t.id === next.activeId)?.path ?? null
      }
      return null
    },
    closeAllClosableTabs: () => {
      const current = get().tabs
      const hasPinned = current.some((t) => t.pinned)
      if (!hasPinned && current.length <= 1) return null
      if (!hasPinned) {
        const keepId = get().activeTabId ?? current[0]?.id
        if (!keepId) return null
        return get().closeOtherTabs(keepId)
      }
      const prevActive = get().activeTabId
      const next = dispatch({ type: 'closeAll' })
      if (prevActive && !next.tabs.some((t) => t.id === prevActive)) {
        return next.tabs.find((t) => t.id === next.activeId)?.path ?? null
      }
      return null
    },
    getCloseImpact: (action) => {
      const state = get()._state
      if (action.type === 'closeAll' && !state.tabs.some((t) => t.pinned)) {
        const keepId = state.activeId ?? state.tabs[0]?.id
        if (keepId) {
          return computeTabCloseImpact(state, { type: 'closeOthers', id: keepId })
        }
      }
      return computeTabCloseImpact(state, action)
    },
    reopenLastClosed: () => {
      const latest = get().closedHistory[0]
      if (!latest) return null
      const next = dispatch({ type: 'reopenLastClosed' })
      const reopened = next.tabs.find((t) => t.id === latest.id)
      return reopened ? recordToTab(reopened) : null
    },
    togglePinTab: (id) => {
      dispatch({ type: 'togglePin', id })
    },
    setTabDirty: (path, dirty) => {
      dispatch({ type: 'setDirty', id: makeTabId(path), dirty }, false)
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
      dispatch({ type: 'reset' })
    },
  }
})
