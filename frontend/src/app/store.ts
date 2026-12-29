import { create } from 'zustand'
import type { RealtimeConnectionStatus } from '@/api/eventStream'
import { useLocaleStore, type Locale } from '@/locales'

export type ThemeMode = 'system' | 'light' | 'dark'
export type ResolvedTheme = 'light' | 'dark'
export type AccentPreset = 'cobalt' | 'sakura' | 'astral' | 'emerald'
export type ContextDrawerKind = 'styleBible' | 'provenance' | 'warnings' | null

export interface ToastMessage {
  id: number
  kind: 'success' | 'error' | 'warning' | 'info'
  text: string
}

const THEME_STORAGE_KEY = 'gforge.theme'
const ACCENT_STORAGE_KEY = 'gforge.accent'
const SIDEBAR_STORAGE_KEY = 'gforge.sidebarCollapsed'
const WORKSPACE_STORAGE_KEY = 'gforge.activeWorkspaceSlug'
const PAGE_TABS_STORAGE_KEY = 'gforge.pageTabsEnabled'

export function resolveThemeMode(mode: ThemeMode): ResolvedTheme {
  if (mode === 'dark' || mode === 'light') return mode
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
  }
  return 'light'
}

function readInitialTheme(): ThemeMode {
  if (typeof window !== 'undefined') {
    try {
      const saved = window.localStorage.getItem(THEME_STORAGE_KEY)
      if (saved === 'dark' || saved === 'light' || saved === 'system') return saved
    } catch {
      // Ignore storage access errors.
    }
  }
  return 'system'
}

function readInitialAccent(): AccentPreset {
  if (typeof window !== 'undefined') {
    try {
      const saved = window.localStorage.getItem(ACCENT_STORAGE_KEY)
      if (saved === 'cobalt' || saved === 'sakura' || saved === 'astral' || saved === 'emerald') {
        return saved
      }
    } catch {
      // Ignore storage access errors.
    }
  }
  return 'cobalt'
}

function readInitialSidebar(): boolean {
  if (typeof window !== 'undefined') {
    try {
      return window.localStorage.getItem(SIDEBAR_STORAGE_KEY) === '1'
    } catch {
      // Ignore storage access errors.
    }
  }
  return false
}

function readInitialWorkspaceSlug(): string | null {
  if (typeof window !== 'undefined') {
    try {
      return window.localStorage.getItem(WORKSPACE_STORAGE_KEY) || null
    } catch {
      // Ignore storage access errors.
    }
  }
  return null
}

function readInitialPageTabsEnabled(): boolean {
  if (typeof window !== 'undefined') {
    try {
      return window.localStorage.getItem(PAGE_TABS_STORAGE_KEY) !== '0'
    } catch {
      // Ignore storage access errors.
    }
  }
  return true
}

function syncFavicon(theme: ResolvedTheme, accent: AccentPreset): void {
  if (typeof document === 'undefined') return
  const href = `/favicons/${theme}-${accent}.svg`
  let link = document.getElementById('app-favicon') as HTMLLinkElement | null
  if (!link) {
    link = document.createElement('link')
    link.id = 'app-favicon'
    link.rel = 'icon'
    link.type = 'image/svg+xml'
    document.head.appendChild(link)
  }
  if (link.getAttribute('href') !== href) {
    link.setAttribute('href', href)
  }
}

export function applyAppearanceToDocument(mode: ThemeMode, accent: AccentPreset): ResolvedTheme {
  const resolved = resolveThemeMode(mode)
  if (typeof document !== 'undefined') {
    document.documentElement.dataset.theme = resolved
    document.documentElement.dataset.accent = accent
    document.documentElement.dataset.surface = 'calibrated'
    document.documentElement.classList.toggle('dark', resolved === 'dark')
    syncFavicon(resolved, accent)
  }
  if (typeof window !== 'undefined') {
    try {
      window.localStorage.setItem(THEME_STORAGE_KEY, mode)
      window.localStorage.setItem(ACCENT_STORAGE_KEY, accent)
    } catch {
      // Ignore storage access errors.
    }
  }
  return resolved
}

type ToastListener = (entry: ToastMessage) => void
const toastListeners = new Set<ToastListener>()

export function subscribeAppToasts(listener: ToastListener): () => void {
  toastListeners.add(listener)
  return () => {
    toastListeners.delete(listener)
  }
}

let toastSeq = 1

interface AppState {
  theme: ThemeMode
  resolvedTheme: ResolvedTheme
  accent: AccentPreset
  locale: Locale
  sidebarCollapsed: boolean
  pageTabsEnabled: boolean
  zenMode: boolean
  activeWorkspaceSlug: string | null
  updateModalOpen: boolean
  commandOpen: boolean
  shortcutDialogOpen: boolean
  jobsDrawerOpen: boolean
  contextDrawer: ContextDrawerKind
  realtimeStatus: RealtimeConnectionStatus
  toast: ToastMessage | null
  setTheme: (theme: ThemeMode) => void
  toggleTheme: () => void
  setAccent: (accent: AccentPreset) => void
  setLocale: (locale: Locale) => void
  toggleLocale: () => void
  setSidebarCollapsed: (collapsed: boolean) => void
  toggleSidebar: () => void
  setPageTabsEnabled: (enabled: boolean) => void
  togglePageTabs: () => void
  setZenMode: (zen: boolean) => void
  toggleZenMode: () => void
  setActiveWorkspaceSlug: (slug: string | null) => void
  setUpdateModalOpen: (open: boolean) => void
  setCommandOpen: (open: boolean) => void
  setShortcutDialogOpen: (open: boolean) => void
  setJobsDrawerOpen: (open: boolean) => void
  setContextDrawer: (drawer: ContextDrawerKind) => void
  setRealtimeStatus: (status: RealtimeConnectionStatus) => void
  showToast: (kind: ToastMessage['kind'], text: string) => void
  clearToast: () => void
}

const initialTheme = readInitialTheme()
const initialAccent = readInitialAccent()

export const useAppStore = create<AppState>((set, get) => ({
  theme: initialTheme,
  resolvedTheme: resolveThemeMode(initialTheme),
  accent: initialAccent,
  locale: useLocaleStore.getState().locale,
  sidebarCollapsed: readInitialSidebar(),
  pageTabsEnabled: readInitialPageTabsEnabled(),
  zenMode: false,
  activeWorkspaceSlug: readInitialWorkspaceSlug(),
  updateModalOpen: false,
  commandOpen: false,
  shortcutDialogOpen: false,
  jobsDrawerOpen: false,
  contextDrawer: null,
  realtimeStatus: 'connecting',
  toast: null,
  setTheme: (theme) => {
    const resolvedTheme = applyAppearanceToDocument(theme, get().accent)
    set({ theme, resolvedTheme })
  },
  toggleTheme: () => {
    const next: ThemeMode = get().resolvedTheme === 'dark' ? 'light' : 'dark'
    const resolvedTheme = applyAppearanceToDocument(next, get().accent)
    set({ theme: next, resolvedTheme })
  },
  setAccent: (accent) => {
    const resolvedTheme = applyAppearanceToDocument(get().theme, accent)
    set({ accent, resolvedTheme })
  },
  setLocale: (locale) => {
    useLocaleStore.getState().setLocale(locale)
    set({ locale })
  },
  toggleLocale: () => {
    useLocaleStore.getState().toggleLocale()
    set({ locale: useLocaleStore.getState().locale })
  },
  setSidebarCollapsed: (collapsed) => {
    if (typeof window !== 'undefined') {
      try {
        window.localStorage.setItem(SIDEBAR_STORAGE_KEY, collapsed ? '1' : '0')
      } catch {
        // Ignore storage access errors.
      }
    }
    set({ sidebarCollapsed: collapsed })
  },
  toggleSidebar: () => {
    get().setSidebarCollapsed(!get().sidebarCollapsed)
  },
  setPageTabsEnabled: (enabled) => {
    if (typeof window !== 'undefined') {
      try {
        window.localStorage.setItem(PAGE_TABS_STORAGE_KEY, enabled ? '1' : '0')
      } catch {
        // Ignore storage access errors.
      }
    }
    set({ pageTabsEnabled: enabled })
  },
  togglePageTabs: () => {
    get().setPageTabsEnabled(!get().pageTabsEnabled)
  },
  setZenMode: (zenMode) => set({ zenMode }),
  toggleZenMode: () => set((s) => ({ zenMode: !s.zenMode })),
  setActiveWorkspaceSlug: (slug) => {
    if (typeof window !== 'undefined') {
      try {
        if (slug) {
          window.localStorage.setItem(WORKSPACE_STORAGE_KEY, slug)
        } else {
          window.localStorage.removeItem(WORKSPACE_STORAGE_KEY)
        }
      } catch {
        // Ignore storage access errors.
      }
    }
    set({ activeWorkspaceSlug: slug })
  },
  setUpdateModalOpen: (updateModalOpen) => set({ updateModalOpen }),
  setCommandOpen: (commandOpen) => set({ commandOpen }),
  setShortcutDialogOpen: (shortcutDialogOpen) => set({ shortcutDialogOpen }),
  setJobsDrawerOpen: (jobsDrawerOpen) => set({ jobsDrawerOpen }),
  setContextDrawer: (contextDrawer) => set({ contextDrawer }),
  setRealtimeStatus: (realtimeStatus) => set({ realtimeStatus }),
  showToast: (kind, text) => {
    const entry: ToastMessage = { id: toastSeq++, kind, text }
    set({ toast: entry })
    for (const listener of toastListeners) {
      listener(entry)
    }
  },
  clearToast: () => set({ toast: null }),
}))
