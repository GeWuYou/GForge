import { create } from 'zustand'
import type { RealtimeConnectionStatus } from '@/api/eventStream'
import { useLocaleStore, type Locale } from '@/locales'

export type ThemeMode = 'light' | 'dark'
export type AccentPreset = 'cobalt' | 'sakura' | 'astral' | 'emerald'

export interface ToastMessage {
  id: number
  kind: 'success' | 'error' | 'info'
  text: string
}

const THEME_STORAGE_KEY = 'gforge.theme'
const ACCENT_STORAGE_KEY = 'gforge.accent'
const SIDEBAR_STORAGE_KEY = 'gforge.sidebarCollapsed'
const WORKSPACE_STORAGE_KEY = 'gforge.activeWorkspaceSlug'
const PAGE_TABS_STORAGE_KEY = 'gforge.pageTabsEnabled'

function readInitialTheme(): ThemeMode {
  if (typeof window !== 'undefined') {
    try {
      const saved = window.localStorage.getItem(THEME_STORAGE_KEY)
      if (saved === 'dark' || saved === 'light') return saved
    } catch {
      // Ignore storage access errors.
    }
  }
  return 'light'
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

function syncFavicon(theme: ThemeMode, accent: AccentPreset): void {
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

function applyAppearanceToDocument(theme: ThemeMode, accent: AccentPreset): void {
  if (typeof document !== 'undefined') {
    document.documentElement.dataset.theme = theme
    document.documentElement.dataset.accent = accent
    document.documentElement.classList.toggle('dark', theme === 'dark')
    syncFavicon(theme, accent)
  }
  if (typeof window !== 'undefined') {
    try {
      window.localStorage.setItem(THEME_STORAGE_KEY, theme)
      window.localStorage.setItem(ACCENT_STORAGE_KEY, accent)
    } catch {
      // Ignore storage access errors.
    }
  }
}

let toastSeq = 1
let toastTimer: ReturnType<typeof setTimeout> | null = null

interface AppState {
  theme: ThemeMode
  accent: AccentPreset
  locale: Locale
  sidebarCollapsed: boolean
  pageTabsEnabled: boolean
  activeWorkspaceSlug: string | null
  updateModalOpen: boolean
  commandOpen: boolean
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
  setActiveWorkspaceSlug: (slug: string | null) => void
  setUpdateModalOpen: (open: boolean) => void
  setCommandOpen: (open: boolean) => void
  setRealtimeStatus: (status: RealtimeConnectionStatus) => void
  showToast: (kind: ToastMessage['kind'], text: string) => void
  clearToast: () => void
}

export const useAppStore = create<AppState>((set, get) => ({
  theme: readInitialTheme(),
  accent: readInitialAccent(),
  locale: useLocaleStore.getState().locale,
  sidebarCollapsed: readInitialSidebar(),
  pageTabsEnabled: readInitialPageTabsEnabled(),
  activeWorkspaceSlug: readInitialWorkspaceSlug(),
  updateModalOpen: false,
  commandOpen: false,
  realtimeStatus: 'connecting',
  toast: null,
  setTheme: (theme) => {
    applyAppearanceToDocument(theme, get().accent)
    set({ theme })
  },
  toggleTheme: () => {
    const next: ThemeMode = get().theme === 'dark' ? 'light' : 'dark'
    applyAppearanceToDocument(next, get().accent)
    set({ theme: next })
  },
  setAccent: (accent) => {
    applyAppearanceToDocument(get().theme, accent)
    set({ accent })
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
  setRealtimeStatus: (realtimeStatus) => set({ realtimeStatus }),
  showToast: (kind, text) => {
    if (toastTimer) {
      clearTimeout(toastTimer)
      toastTimer = null
    }
    const id = toastSeq++
    set({ toast: { id, kind, text } })
    if (typeof window !== 'undefined') {
      toastTimer = setTimeout(() => {
        set((state) => (state.toast?.id === id ? { toast: null } : state))
        toastTimer = null
      }, 3600)
    }
  },
  clearToast: () => {
    if (toastTimer) {
      clearTimeout(toastTimer)
      toastTimer = null
    }
    set({ toast: null })
  },
}))
