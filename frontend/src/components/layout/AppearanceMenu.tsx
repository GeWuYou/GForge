import { AppAppearanceMenu } from '@gewuyou/gkit-ui'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'

export interface AppearanceMenuProps {
  triggerClassName?: string
  align?: 'start' | 'center' | 'end'
}

export function AppearanceMenu({ triggerClassName, align = 'end' }: AppearanceMenuProps) {
  const { t } = useI18n()
  const theme = useAppStore((s) => s.theme)
  const setTheme = useAppStore((s) => s.setTheme)
  const accent = useAppStore((s) => s.accent)
  const setAccent = useAppStore((s) => s.setAccent)
  const pageTabsEnabled = useAppStore((s) => s.pageTabsEnabled)
  const setPageTabsEnabled = useAppStore((s) => s.setPageTabsEnabled)

  return (
    <AppAppearanceMenu
      theme={theme}
      onThemeChange={setTheme}
      allowSystemTheme
      accent={accent}
      onAccentChange={setAccent}
      title={t.appearance.title}
      modeLabel={t.appearance.mode}
      lightLabel={t.appearance.light}
      darkLabel={t.appearance.dark}
      systemLabel={t.p1.themeSystem}
      accentLabel={t.appearance.accent}
      presetLabels={t.appearance.presets}
      pageTabs={{
        enabled: pageTabsEnabled,
        onChange: setPageTabsEnabled,
        label: t.appearance.pageTabs,
      }}
      triggerClassName={triggerClassName}
      align={align}
    />
  )
}
