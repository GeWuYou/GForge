import * as Popover from '@radix-ui/react-popover'
import { Switch } from '@gewuyou/gkit-ui'
import { Check, Moon, Palette, Sun } from 'lucide-react'
import { useAppStore, type AccentPreset } from '@/app/store'
import { AppButton } from '@/components/AppButton'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'

const ACCENT_SWATCHES: readonly { id: AccentPreset; swatchToken: string }[] = [
  { id: 'cobalt', swatchToken: 'var(--app-swatch-cobalt)' },
  { id: 'sakura', swatchToken: 'var(--app-swatch-sakura)' },
  { id: 'astral', swatchToken: 'var(--app-swatch-astral)' },
  { id: 'emerald', swatchToken: 'var(--app-swatch-emerald)' },
]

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
    <Popover.Root>
      <Popover.Trigger asChild>
        <AppButton
          variant="ghost"
          size="icon"
          aria-label={t.appearance.title}
          className={triggerClassName}
        >
          <Palette className="h-4 w-4" />
        </AppButton>
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Content
          align={align}
          sideOffset={6}
          className="app-popover-motion z-50 w-64 space-y-4 rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface-raised)] p-4 text-[var(--app-fg)] shadow-[var(--app-shadow-floating)]"
        >
          <div className="text-sm font-semibold text-[var(--app-fg)]">{t.appearance.title}</div>

          <div className="space-y-2">
            <div className="text-xs font-medium text-[var(--app-fg-muted)]">
              {t.appearance.mode}
            </div>
            <div className="grid grid-cols-2 gap-2">
              <button
                type="button"
                onClick={() => setTheme('light')}
                aria-pressed={theme === 'light'}
                className={cn(
                  'flex cursor-pointer items-center justify-center gap-2 rounded-lg border py-2 text-xs font-medium transition-colors',
                  theme === 'light'
                    ? 'border-[var(--app-primary)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                    : 'border-[var(--app-border)] bg-[var(--app-surface)] text-[var(--app-fg-muted)] hover:text-[var(--app-fg)]',
                )}
              >
                <Sun className="h-3.5 w-3.5" />
                <span>{t.appearance.light}</span>
              </button>
              <button
                type="button"
                onClick={() => setTheme('dark')}
                aria-pressed={theme === 'dark'}
                className={cn(
                  'flex cursor-pointer items-center justify-center gap-2 rounded-lg border py-2 text-xs font-medium transition-colors',
                  theme === 'dark'
                    ? 'border-[var(--app-primary)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                    : 'border-[var(--app-border)] bg-[var(--app-surface)] text-[var(--app-fg-muted)] hover:text-[var(--app-fg)]',
                )}
              >
                <Moon className="h-3.5 w-3.5" />
                <span>{t.appearance.dark}</span>
              </button>
            </div>
          </div>

          <div className="space-y-2">
            <div className="text-xs font-medium text-[var(--app-fg-muted)]">
              {t.appearance.accent}
            </div>
            <div className="grid grid-cols-2 gap-2">
              {ACCENT_SWATCHES.map((sw) => {
                const active = accent === sw.id
                return (
                  <button
                    key={sw.id}
                    type="button"
                    onClick={() => setAccent(sw.id)}
                    aria-pressed={active}
                    className={cn(
                      'flex cursor-pointer items-center gap-2 rounded-lg border px-2.5 py-2 text-xs font-medium transition-colors',
                      active
                        ? 'border-[var(--app-primary)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                        : 'border-[var(--app-border)] bg-[var(--app-surface)] text-[var(--app-fg-muted)] hover:text-[var(--app-fg)]',
                    )}
                  >
                    <span
                      className="flex h-4 w-4 shrink-0 items-center justify-center rounded-full text-[var(--app-on-primary)]"
                      style={{ backgroundColor: sw.swatchToken }}
                    >
                      {active ? <Check className="h-2.5 w-2.5" /> : null}
                    </span>
                    <span className="truncate">{t.appearance.presets[sw.id]}</span>
                  </button>
                )
              })}
            </div>
          </div>
          <div className="space-y-2 border-t border-[var(--app-border)] pt-3">
            <div className="flex items-center justify-between gap-3">
              <div className="min-w-0">
                <div className="text-xs font-medium text-[var(--app-fg)]">
                  {t.appearance.pageTabs}
                </div>
                <div className="text-[11px] text-[var(--app-fg-muted)]">
                  {t.appearance.pageTabsHint}
                </div>
              </div>
              <Switch
                checked={pageTabsEnabled}
                onCheckedChange={setPageTabsEnabled}
                aria-label={t.appearance.pageTabs}
              />
            </div>
          </div>
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  )
}
