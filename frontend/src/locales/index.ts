import { create } from 'zustand'
import { en, type LocaleMessages } from './en'
import { zhCN } from './zh-CN'

export type Locale = 'en' | 'zh-CN'

export const LOCALE_STORAGE_KEY = 'gforge_locale'

export function normalizeLocale(value: string | null | undefined): Locale {
  return value === 'zh-CN' ? 'zh-CN' : 'en'
}

export const locales: Record<Locale, LocaleMessages> = {
  en,
  'zh-CN': zhCN,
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

export const useLocaleStore = create<LocaleState>((set, get) => ({
  locale: detectInitialLocale(),
  setLocale: (locale) => {
    syncLocaleDocument(locale)
    set({ locale })
  },
  toggleLocale: () => {
    const next: Locale = get().locale === 'zh-CN' ? 'en' : 'zh-CN'
    syncLocaleDocument(next)
    set({ locale: next })
  },
}))

export function useI18n(): {
  locale: Locale
  t: LocaleMessages
  setLocale: (locale: Locale) => void
  toggleLocale: () => void
} {
  const locale = useLocaleStore((s) => s.locale)
  const setLocale = useLocaleStore((s) => s.setLocale)
  const toggleLocale = useLocaleStore((s) => s.toggleLocale)
  return {
    locale,
    t: locales[locale],
    setLocale,
    toggleLocale,
  }
}

export { en, zhCN, type LocaleMessages }
