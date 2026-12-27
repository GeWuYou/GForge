import { create } from 'zustand'
import { useLocaleStore, type Locale } from '@/locales'

export type ThemeMode = 'light' | 'dark'

const THEME_STORAGE_KEY = 'gforge.theme'
const SIDEBAR_STORAGE_KEY = 'gforge.sidebarCollapsed'
const WORKSPACE_STORAGE_KEY = 'gforge.activeWorkspaceSlug'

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

function applyThemeToDocument(theme: ThemeMode): void {
  if (typeof document !== 'undefined') {
    document.documentElement.dataset.theme = theme
    document.documentElement.classList.toggle('dark', theme === 'dark')
  }
  if (typeof window !== 'undefined') {
    try {
      window.localStorage.setItem(THEME_STORAGE_KEY, theme)
    } catch {
      // Ignore storage access errors.
    }
  }
}

interface AppState {
  theme: ThemeMode
  locale: Locale
  sidebarCollapsed: boolean
  activeWorkspaceSlug: string | null
  setTheme: (theme: ThemeMode) => void
  toggleTheme: () => void
  setLocale: (locale: Locale) => void
  toggleLocale: () => void
  setSidebarCollapsed: (collapsed: boolean) => void
  toggleSidebar: () => void
  setActiveWorkspaceSlug: (slug: string | null) => void
}

export const useAppStore = create<AppState>((set, get) => ({
  theme: readInitialTheme(),
  locale: useLocaleStore.getState().locale,
  sidebarCollapsed: readInitialSidebar(),
  activeWorkspaceSlug: readInitialWorkspaceSlug(),
  setTheme: (theme) => {
    applyThemeToDocument(theme)
    set({ theme })
  },
  toggleTheme: () => {
    const next: ThemeMode = get().theme === 'dark' ? 'light' : 'dark'
    applyThemeToDocument(next)
    set({ theme: next })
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
}))
