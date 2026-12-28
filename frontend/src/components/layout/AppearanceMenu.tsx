import { AppAppearanceMenu, Switch } from '@gewuyou/gkit-ui'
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
      accent={accent}
      onAccentChange={setAccent}
      title={t.appearance.title}
      modeLabel={t.appearance.mode}
      lightLabel={t.appearance.light}
      darkLabel={t.appearance.dark}
      accentLabel={t.appearance.accent}
      presetLabels={t.appearance.presets}
      triggerClassName={triggerClassName}
      align={align}
      extraSections={
        <div className="space-y-2 border-t border-[var(--app-border)] pt-3">
          <div className="flex items-center justify-between gap-3">
            <label htmlFor="gforge-page-tabs-switch" className="min-w-0 flex-1 cursor-pointer">
              <span className="block text-xs font-medium text-[var(--app-fg)]">
                {t.appearance.pageTabs}
              </span>
              <span className="block text-[11px] text-[var(--app-fg-muted)]">
                {t.appearance.pageTabsHint}
              </span>
            </label>
            <Switch
              id="gforge-page-tabs-switch"
              checked={pageTabsEnabled}
              onCheckedChange={setPageTabsEnabled}
              aria-label={t.appearance.pageTabs}
            />
          </div>
        </div>
      }
    />
  )
}
