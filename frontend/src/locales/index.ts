import { create } from 'zustand'
import { en, type LocaleMessages } from './en'

export type Locale = 'en' | 'zh-CN'

export const LOCALE_STORAGE_KEY = 'gforge_locale'

export function normalizeLocale(value: string | null | undefined): Locale {
  return value === 'zh-CN' ? 'zh-CN' : 'en'
}

const loadedLocales: Partial<Record<Locale, LocaleMessages>> = {
  en,
}

let zhLoadPromise: Promise<LocaleMessages> | null = null

export async function ensureLocaleLoaded(locale: Locale): Promise<LocaleMessages> {
  const existing = loadedLocales[locale]
  if (existing) return existing
  if (locale === 'zh-CN') {
    if (!zhLoadPromise) {
      zhLoadPromise = import('./zh-CN')
        .then((mod) => {
          loadedLocales['zh-CN'] = mod.zhCN
          useLocaleStore.setState((state) => ({
            messages: state.locale === 'zh-CN' ? mod.zhCN : state.messages,
          }))
          return mod.zhCN
        })
        .catch((err) => {
          zhLoadPromise = null
          throw err
        })
    }
    return zhLoadPromise
  }
  return en
}

export function getLoadedMessages(locale: Locale): LocaleMessages {
  return loadedLocales[locale] ?? en
}

export function detectInitialLocale(): Locale {
  if (typeof window !== 'undefined') {
    try {
      const saved = window.localStorage.getItem(LOCALE_STORAGE_KEY)
      if (saved === 'en' || saved === 'zh-CN') {
        return saved
      }
    } catch {
      // Ignore storage access errors.
    }
    const navLang = window.navigator?.language?.toLowerCase() ?? ''
    if (navLang.startsWith('zh')) {
      return 'zh-CN'
    }
  }
  return 'en'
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
  if (typeof window !== 'undefined') {
    try {
      window.localStorage.setItem(LOCALE_STORAGE_KEY, locale)
    } catch {
      // Ignore storage access errors.
    }
  }
}

const initialLocale = detectInitialLocale()

export const useLocaleStore = create<LocaleState>((set, get) => ({
  locale: initialLocale,
  messages: getLoadedMessages(initialLocale),
  setLocale: (locale) => {
    syncLocaleDocument(locale)
    const cached = loadedLocales[locale]
    if (cached) {
      set({ locale, messages: cached })
      return
    }
    set({ locale })
    void ensureLocaleLoaded(locale).catch(() => {
      // Fallback to already-loaded messages if the async locale bundle fails to load.
    })
  },
  toggleLocale: () => {
    const next: Locale = get().locale === 'zh-CN' ? 'en' : 'zh-CN'
    get().setLocale(next)
  },
}))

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
