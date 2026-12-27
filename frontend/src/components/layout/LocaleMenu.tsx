import * as DropdownMenu from '@radix-ui/react-dropdown-menu'
import { Check, Languages } from 'lucide-react'
import { useAppStore } from '@/app/store'
import { AppButton } from '@/components/AppButton'
import { useI18n, type Locale } from '@/locales'

const LOCALE_OPTIONS: readonly { value: Locale; label: string }[] = [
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
    <DropdownMenu.Root>
      <DropdownMenu.Trigger asChild>
        <AppButton
          variant="ghost"
          size="icon"
          aria-label={t.nav.languageToggle}
          className={triggerClassName}
        >
          <Languages className="h-4 w-4" />
        </AppButton>
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content
          align="end"
          sideOffset={6}
          className="app-popover-motion z-50 min-w-[9rem] rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface-raised)] p-1 text-[var(--app-fg)] shadow-[var(--app-shadow-floating)]"
        >
          <DropdownMenu.RadioGroup value={locale} onValueChange={(v) => setLocale(v as Locale)}>
            {LOCALE_OPTIONS.map((opt) => (
              <DropdownMenu.RadioItem
                key={opt.value}
                value={opt.value}
                className="relative flex cursor-pointer select-none items-center rounded-[var(--app-radius-control)] py-1.5 pr-3 pl-7 text-xs font-medium outline-none data-[highlighted]:bg-[var(--app-primary-soft)] data-[highlighted]:text-[var(--app-primary-text)]"
              >
                <span className="absolute left-2 inline-flex h-4 w-4 items-center justify-center">
                  <DropdownMenu.ItemIndicator>
                    <Check className="h-3.5 w-3.5 text-[var(--app-primary)]" />
                  </DropdownMenu.ItemIndicator>
                </span>
                {opt.label}
              </DropdownMenu.RadioItem>
            ))}
          </DropdownMenu.RadioGroup>
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  )
}
