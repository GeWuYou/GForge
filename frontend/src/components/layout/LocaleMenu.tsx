import { AppLocaleMenu, type LocaleOption } from '@gewuyou/gkit-ui'
import { useAppStore } from '@/app/store'
import { useI18n, type Locale } from '@/locales'

const LOCALE_OPTIONS: readonly LocaleOption<Locale>[] = [
  { value: 'zh-CN', label: '简体中文' },
  { value: 'en', label: 'English' },
]

export interface LocaleMenuProps {
  triggerClassName?: string
}

export function LocaleMenu({ triggerClassName }: LocaleMenuProps = {}) {
  const { t, locale } = useI18n()
  const setLocale = useAppStore((s) => s.setLocale)

  return (
    <AppLocaleMenu
      locale={locale}
      options={LOCALE_OPTIONS}
      onLocaleChange={setLocale}
      label={t.nav.languageToggle}
      triggerClassName={triggerClassName}
    />
  )
}
