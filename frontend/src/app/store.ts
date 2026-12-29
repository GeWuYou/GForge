import { create } from 'zustand'
import {
  createAppearanceController,
  createToastChannel,
  type ResolvedTheme,
  type ThemePreference,
} from '@gewuyou/gkit-ui'
import type { RealtimeConnectionStatus } from '@gewuyou/gkit-ui/realtime'
import { detectInitialLocale, normalizeLocale, useLocaleStore, type Locale } from '@/locales'

export type ThemeMode = ThemePreference
export type { ResolvedTheme }
export type AccentPreset = 'cobalt' | 'sakura' | 'astral' | 'emerald'
export type ContextDrawerKind = 'styleBible' | 'provenance' | 'warnings' | null

export interface ToastMessage {
  id: number
  kind: 'success' | 'error' | 'warning' | 'info'
  text: string
}

const WORKSPACE_STORAGE_KEY = 'gforge.activeWorkspaceSlug'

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

export const appToastChannel = createToastChannel()

export const appearanceController = createAppearanceController<AccentPreset>({
  storagePrefix: 'gforge',
  defaultTheme: 'system',
  defaultAccent: 'cobalt',
  validAccents: ['cobalt', 'sakura', 'astral', 'emerald'],
  defaultSurface: 'calibrated',
  defaultPageTabsEnabled: true,
  defaultSidebarCollapsed: false,
  defaultLocale: detectInitialLocale(),
  onChange: (next) => {
    syncFavicon(next.resolvedTheme, next.accent)
    const nextLocale = normalizeLocale(next.locale)
    if (useLocaleStore.getState().locale !== nextLocale) {
      useLocaleStore.getState().setLocale(nextLocale)
    }
    useAppStore.setState({
      theme: next.theme,
      resolvedTheme: next.resolvedTheme,
      accent: next.accent,
      sidebarCollapsed: next.sidebarCollapsed,
      pageTabsEnabled: next.pageTabsEnabled,
      locale: nextLocale,
    })
  },
})

const initialAppearance = appearanceController.getSnapshot()
syncFavicon(initialAppearance.resolvedTheme, initialAppearance.accent)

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

export const useAppStore = create<AppState>((set) => ({
  theme: initialAppearance.theme,
  resolvedTheme: initialAppearance.resolvedTheme,
  accent: initialAppearance.accent,
  locale: useLocaleStore.getState().locale,
  sidebarCollapsed: initialAppearance.sidebarCollapsed,
  pageTabsEnabled: initialAppearance.pageTabsEnabled,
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
    appearanceController.setTheme(theme)
  },
  toggleTheme: () => {
    appearanceController.toggleTheme()
  },
  setAccent: (accent) => {
    appearanceController.setAccent(accent)
  },
  setLocale: (locale) => {
    useLocaleStore.getState().setLocale(locale)
    appearanceController.setLocale(locale)
    set({ locale })
  },
  toggleLocale: () => {
    useLocaleStore.getState().toggleLocale()
    const next = useLocaleStore.getState().locale
    appearanceController.setLocale(next)
    set({ locale: next })
  },
  setSidebarCollapsed: (collapsed) => {
    appearanceController.setSidebarCollapsed(collapsed)
  },
  toggleSidebar: () => {
    appearanceController.toggleSidebar()
  },
  setPageTabsEnabled: (enabled) => {
    appearanceController.setPageTabsEnabled(enabled)
  },
  togglePageTabs: () => {
    appearanceController.togglePageTabs()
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
    const id = appToastChannel.toast(kind, text)
    set({ toast: { id, kind, text } })
  },
  clearToast: () => {
    appToastChannel.dismissAll()
    set({ toast: null })
  },
}))
