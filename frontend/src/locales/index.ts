import { create } from 'zustand'
import { createLocaleRegistry } from '@gewuyou/gkit-ui'
import type { LocaleMessages } from './en'

export type Locale = 'en' | 'zh-CN'

export const LOCALE_STORAGE_KEY = 'gforge_locale'

const loadedCatalogs: Partial<Record<Locale, LocaleMessages>> = {}

export const localeRegistry = createLocaleRegistry<Locale, LocaleMessages>({
  supportedLocales: ['en', 'zh-CN'] as const,
  defaultLocale: 'en',
  storageKey: LOCALE_STORAGE_KEY,
  syncDocumentLang: true,
  detectBrowserLocale: true,
  loaders: {
    en: () => import('./en').then((mod) => mod.en),
    'zh-CN': () => import('./zh-CN').then((mod) => mod.zhCN),
  },
})

export function registerLocaleMessages(locale: Locale, messages: LocaleMessages): void {
  loadedCatalogs[locale] = messages
  const current = useLocaleStore.getState()
  if (current.locale === locale || !current.messages) {
    useLocaleStore.setState({ messages })
  }
}

export function normalizeLocale(value: string | null | undefined): Locale {
  return localeRegistry.normalizeLocale(value) ?? 'en'
}

export async function ensureLocaleLoaded(locale: Locale): Promise<LocaleMessages> {
  const existing = loadedCatalogs[locale] ?? localeRegistry.getMessages(locale)
  const loaded = existing ?? (await localeRegistry.loadLocale(locale))
  loadedCatalogs[locale] = loaded
  useLocaleStore.setState((state) => ({
    messages: state.locale === locale || !state.messages ? loaded : state.messages,
  }))
  return loaded
}

export function getLoadedMessages(locale: Locale): LocaleMessages | undefined {
  return (
    loadedCatalogs[locale] ??
    localeRegistry.getMessages(locale) ??
    loadedCatalogs.en ??
    localeRegistry.getMessages('en')
  )
}

export function detectInitialLocale(): Locale {
  return localeRegistry.getLocale()
}

interface LocaleState {
  locale: Locale
  messages: LocaleMessages
  setLocale: (locale: Locale) => void
  toggleLocale: () => void
}

function syncLocaleDocument(locale: Locale): void {
  if (typeof document !== 'undefined') {
    document.documentElement.lang = locale
  }
}

const initialSnap = localeRegistry.getSnapshot()

export const useLocaleStore = create<LocaleState>((set, get) => ({
  locale: initialSnap.locale,
  messages:
    initialSnap.messages ??
    loadedCatalogs[initialSnap.locale] ??
    loadedCatalogs.en ??
    (undefined as unknown as LocaleMessages),
  setLocale: (locale) => {
    const resolved = normalizeLocale(locale)
    syncLocaleDocument(resolved)
    const cached = loadedCatalogs[resolved] ?? localeRegistry.getMessages(resolved)
    set({ locale: resolved, messages: cached ?? get().messages })
    void localeRegistry
      .setLocale(resolved)
      .then(() => {
        const fetched = localeRegistry.getMessages(resolved)
        if (fetched) {
          loadedCatalogs[resolved] = fetched
        }
      })
      .catch(() => {
        // Keep current loaded catalog if async locale chunk fails.
      })
  },
  toggleLocale: () => {
    const next: Locale = get().locale === 'zh-CN' ? 'en' : 'zh-CN'
    get().setLocale(next)
  },
}))

localeRegistry.subscribe(() => {
  const snap = localeRegistry.getSnapshot()
  if (snap.messages) {
    loadedCatalogs[snap.locale] = snap.messages
  }
  useLocaleStore.setState((prev) => {
    const nextMessages = snap.messages ?? loadedCatalogs[snap.locale] ?? prev.messages
    return prev.locale === snap.locale && prev.messages === nextMessages
      ? prev
      : {
          locale: snap.locale,
          messages: nextMessages,
        }
  })
})

export function useI18n(): {
  locale: Locale
  t: LocaleMessages
  setLocale: (locale: Locale) => void
  toggleLocale: () => void
} {
  const locale = useLocaleStore((s) => s.locale)
  const messages = useLocaleStore((s) => s.messages)
  const setLocale = useLocaleStore((s) => s.setLocale)
  const toggleLocale = useLocaleStore((s) => s.toggleLocale)
  return {
    locale,
    t: messages,
    setLocale,
    toggleLocale,
  }
}

export type { LocaleMessages }
