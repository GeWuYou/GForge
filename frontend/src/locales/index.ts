import { create } from 'zustand'
import { createLocaleRegistry } from '@gewuyou/gkit-ui'
import { en, type LocaleMessages } from './en'

export type Locale = 'en' | 'zh-CN'

export const LOCALE_STORAGE_KEY = 'gforge_locale'

export const localeRegistry = createLocaleRegistry<Locale, LocaleMessages>({
  supportedLocales: ['en', 'zh-CN'] as const,
  defaultLocale: 'en',
  storageKey: LOCALE_STORAGE_KEY,
  syncDocumentLang: true,
  detectBrowserLocale: true,
  initialCatalogs: {
    en,
  },
  loaders: {
    'zh-CN': () => import('./zh-CN').then((mod) => mod.zhCN),
  },
})

export function normalizeLocale(value: string | null | undefined): Locale {
  return localeRegistry.normalizeLocale(value) ?? 'en'
}

export async function ensureLocaleLoaded(locale: Locale): Promise<LocaleMessages> {
  const loaded = await localeRegistry.loadLocale(locale)
  useLocaleStore.setState((state) => ({
    messages: state.locale === locale ? loaded : state.messages,
  }))
  return loaded
}

export function getLoadedMessages(locale: Locale): LocaleMessages {
  return localeRegistry.getMessages(locale) ?? en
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
  messages: initialSnap.messages ?? en,
  setLocale: (locale) => {
    const resolved = normalizeLocale(locale)
    syncLocaleDocument(resolved)
    const cached = localeRegistry.getMessages(resolved)
    set({ locale: resolved, messages: cached ?? get().messages })
    void localeRegistry.setLocale(resolved).catch(() => {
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
  useLocaleStore.setState((prev) =>
    prev.locale === snap.locale && prev.messages === (snap.messages ?? en)
      ? prev
      : {
          locale: snap.locale,
          messages: snap.messages ?? en,
        },
  )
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

export { en, type LocaleMessages }
