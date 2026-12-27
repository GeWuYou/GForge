import * as Dialog from '@radix-ui/react-dialog'
import { Link, NavLink } from 'react-router-dom'
import { Activity, ArrowUpCircle, Check, Moon, Palette, Sun, X } from 'lucide-react'
import type { WorkspaceSummary } from '@/api/client'
import { useAppStore, type AccentPreset } from '@/app/store'
import { BrandMark } from '@/components/branding/BrandMark'
import { cn } from '@/components/cn'
import { useI18n, type Locale } from '@/locales'
import { WorkspaceSwitcher } from './WorkspaceSwitcher'

const ACCENT_SWATCHES: readonly { id: AccentPreset; swatchToken: string }[] = [
  { id: 'cobalt', swatchToken: 'var(--app-swatch-cobalt)' },
  { id: 'sakura', swatchToken: 'var(--app-swatch-sakura)' },
  { id: 'astral', swatchToken: 'var(--app-swatch-astral)' },
  { id: 'emerald', swatchToken: 'var(--app-swatch-emerald)' },
]

const LOCALE_OPTIONS: readonly { value: Locale; label: string }[] = [
  { value: 'zh-CN', label: '简体中文' },
  { value: 'en', label: 'English' },
]

export interface AppShellMobileDrawerProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  pathname: string
  paletteHref: string
  workspaces: readonly WorkspaceSummary[]
  activeSlug: string
  onWorkspaceSelect: (slug: string) => void
  onRegisterWorkspace: () => void
  onManageWorkspaces: () => void
  displayVersion: string
  hasUpdate: boolean
  latestTag?: string
  onOpenUpdateModal: () => void
}

export function AppShellMobileDrawer({
  open,
  onOpenChange,
  pathname,
  paletteHref,
  workspaces,
  activeSlug,
  onWorkspaceSelect,
  onRegisterWorkspace,
  onManageWorkspaces,
  displayVersion,
  hasUpdate,
  latestTag,
  onOpenUpdateModal,
}: AppShellMobileDrawerProps) {
  const { t, locale } = useI18n()
  const theme = useAppStore((s) => s.theme)
  const setTheme = useAppStore((s) => s.setTheme)
  const accent = useAppStore((s) => s.accent)
  const setAccent = useAppStore((s) => s.setAccent)
  const setLocale = useAppStore((s) => s.setLocale)

  const close = () => onOpenChange(false)

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="app-overlay-backdrop fixed inset-0 z-50 bg-[var(--app-scrim)] backdrop-blur-xs" />
        <Dialog.Content className="app-drawer-motion-left fixed inset-y-0 left-0 z-50 flex w-72 max-w-[82vw] flex-col border-r border-[var(--app-border)] bg-[var(--app-surface)] shadow-[var(--app-shadow-floating)]">
          <Dialog.Title className="sr-only">{t.nav.mainNavigation}</Dialog.Title>
          <Dialog.Description className="sr-only">{t.app.tagline}</Dialog.Description>

          <div className="flex h-[var(--app-header-h)] shrink-0 items-center justify-between border-b border-[var(--app-border)] px-4">
            <Link
              to="/"
              onClick={close}
              className="flex min-w-0 items-center gap-2.5 text-[var(--app-fg)] no-underline"
            >
              <BrandMark className="h-8 w-8" />
              <div className="min-w-0">
                <div className="truncate text-sm font-semibold">{t.app.brand}</div>
                <div className="truncate font-mono text-[11px] text-[var(--app-fg-muted)]">
                  {displayVersion}
                </div>
              </div>
            </Link>
            <Dialog.Close asChild>
              <button
                type="button"
                aria-label={t.app.close}
                className="inline-flex h-8 w-8 cursor-pointer items-center justify-center rounded-lg text-[var(--app-fg-muted)] hover:bg-[var(--app-surface-hover)] hover:text-[var(--app-fg)]"
              >
                <X className="h-4 w-4" />
              </button>
            </Dialog.Close>
          </div>

          <div className="shrink-0 border-b border-[var(--app-border)] p-3">
            <WorkspaceSwitcher
              workspaces={workspaces}
              activeSlug={activeSlug}
              triggerTestId="mobile-workspace-switcher"
              onSelect={(slug) => {
                close()
                onWorkspaceSelect(slug)
              }}
              onRegister={() => {
                close()
                onRegisterWorkspace()
              }}
              onManageAll={() => {
                close()
                onManageWorkspaces()
              }}
            />
          </div>

          <div className="min-h-0 flex-1 overflow-y-auto">
            <nav className="space-y-1.5 p-3">
              <NavLink
                to="/doctor"
                onClick={close}
                data-active={pathname === '/' || pathname.startsWith('/doctor') ? 'true' : 'false'}
                className={cn(
                  'app-rail-indicator flex h-10 items-center gap-3 rounded-xl px-3.5 text-sm font-medium no-underline transition-colors',
                  !(pathname === '/' || pathname.startsWith('/doctor')) &&
                    'text-[var(--app-fg-muted)] hover:bg-[var(--app-surface-muted)] hover:text-[var(--app-fg)]',
                )}
              >
                <Activity className="h-4 w-4 shrink-0" />
                <span>{t.nav.doctor}</span>
              </NavLink>
              <NavLink
                to={paletteHref}
                onClick={close}
                data-active={pathname.startsWith('/w/') ? 'true' : 'false'}
                className={cn(
                  'app-rail-indicator flex h-10 items-center gap-3 rounded-xl px-3.5 text-sm font-medium no-underline transition-colors',
                  !pathname.startsWith('/w/') &&
                    'text-[var(--app-fg-muted)] hover:bg-[var(--app-surface-muted)] hover:text-[var(--app-fg)]',
                )}
              >
                <Palette className="h-4 w-4 shrink-0" />
                <span>{t.nav.palette}</span>
              </NavLink>
            </nav>

            {/* Compact Appearance & Locale Controls for Mobile */}
            <div className="space-y-3 border-t border-[var(--app-border)] p-3">
              <div className="space-y-1.5">
                <div className="text-[11px] font-semibold text-[var(--app-fg-muted)]">
                  {t.appearance.title}
                </div>
                <div className="grid grid-cols-2 gap-1.5">
                  <button
                    type="button"
                    onClick={() => setTheme('light')}
                    aria-pressed={theme === 'light'}
                    className={cn(
                      'flex cursor-pointer items-center justify-center gap-1.5 rounded-lg border py-1.5 text-xs font-medium transition-colors',
                      theme === 'light'
                        ? 'border-[var(--app-primary)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                        : 'border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[var(--app-fg-muted)]',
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
                      'flex cursor-pointer items-center justify-center gap-1.5 rounded-lg border py-1.5 text-xs font-medium transition-colors',
                      theme === 'dark'
                        ? 'border-[var(--app-primary)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                        : 'border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[var(--app-fg-muted)]',
                    )}
                  >
                    <Moon className="h-3.5 w-3.5" />
                    <span>{t.appearance.dark}</span>
                  </button>
                </div>
                <div className="flex items-center gap-2 pt-1">
                  {ACCENT_SWATCHES.map((sw) => {
                    const active = accent === sw.id
                    return (
                      <button
                        key={sw.id}
                        type="button"
                        onClick={() => setAccent(sw.id)}
                        aria-label={t.appearance.presets[sw.id]}
                        aria-pressed={active}
                        className={cn(
                          'flex h-7 w-7 cursor-pointer items-center justify-center rounded-full border-2 text-[var(--app-on-primary)] transition-transform',
                          active
                            ? 'scale-105 border-[var(--app-fg)]'
                            : 'border-transparent hover:scale-105',
                        )}
                        style={{ backgroundColor: sw.swatchToken }}
                      >
                        {active ? <Check className="h-3.5 w-3.5" /> : null}
                      </button>
                    )
                  })}
                </div>
              </div>

              <div className="space-y-1.5">
                <div className="text-[11px] font-semibold text-[var(--app-fg-muted)]">
                  {t.nav.languageToggle}
                </div>
                <div className="grid grid-cols-2 gap-1.5">
                  {LOCALE_OPTIONS.map((opt) => (
                    <button
                      key={opt.value}
                      type="button"
                      onClick={() => setLocale(opt.value)}
                      aria-pressed={locale === opt.value}
                      className={cn(
                        'cursor-pointer rounded-lg border py-1.5 text-xs font-medium transition-colors',
                        locale === opt.value
                          ? 'border-[var(--app-primary)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                          : 'border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[var(--app-fg-muted)]',
                      )}
                    >
                      {opt.label}
                    </button>
                  ))}
                </div>
              </div>
            </div>
          </div>

          <div className="shrink-0 border-t border-[var(--app-border)] p-3">
            <button
              type="button"
              onClick={() => {
                close()
                onOpenUpdateModal()
              }}
              className="flex w-full cursor-pointer items-center justify-between rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-3 py-2.5 text-xs font-medium text-[var(--app-fg)] hover:border-[var(--app-primary-border)]"
            >
              <span className="flex items-center gap-2">
                <ArrowUpCircle className="h-4 w-4 text-[var(--app-primary)]" />
                <span>{t.update.title}</span>
              </span>
              <span className="font-mono text-[11px] text-[var(--app-primary-text)]">
                {hasUpdate && latestTag ? latestTag : displayVersion}
              </span>
            </button>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
