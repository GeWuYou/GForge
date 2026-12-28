import { NavLink } from 'react-router-dom'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@gewuyou/gkit-ui'
import {
  Activity,
  ArrowUpCircle,
  Check,
  Clapperboard,
  Layers,
  Moon,
  ScanFace,
  Server,
  Sun,
} from 'lucide-react'
import type { DaemonStatusResponse, WorkspaceContextResponse, WorkspaceSummary } from '@/api/client'
import { useAppStore, type AccentPreset } from '@/app/store'
import { AppBadge } from '@/components/AppBadge'
import { AppScrollArea } from '@/components/AppScrollArea'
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

export interface AppShellMoreSheetProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  pathname: string
  uiChromeHref: string
  portraitHref: string
  mediaQaHref: string
  workspaces: readonly WorkspaceSummary[]
  activeSlug: string
  workspaceContext?: WorkspaceContextResponse
  onSwitchCheckout?: (checkoutId: string) => void
  onWorkspaceSelect: (slug: string) => void
  onRegisterWorkspace: () => void
  onManageWorkspaces: () => void
  displayVersion: string
  hasUpdate: boolean
  latestTag?: string
  daemon?: DaemonStatusResponse
  onOpenUpdateModal: () => void
}

export function AppShellMoreSheet({
  open,
  onOpenChange,
  pathname,
  uiChromeHref,
  portraitHref,
  mediaQaHref,
  workspaces,
  activeSlug,
  workspaceContext,
  onSwitchCheckout,
  onWorkspaceSelect,
  onRegisterWorkspace,
  onManageWorkspaces,
  displayVersion,
  hasUpdate,
  latestTag,
  daemon,
  onOpenUpdateModal,
}: AppShellMoreSheetProps) {
  const { t, locale } = useI18n()
  const theme = useAppStore((s) => s.theme)
  const setTheme = useAppStore((s) => s.setTheme)
  const accent = useAppStore((s) => s.accent)
  const setAccent = useAppStore((s) => s.setAccent)
  const setLocale = useAppStore((s) => s.setLocale)

  const close = () => onOpenChange(false)
  const daemonRunning = Boolean(daemon?.running)

  const overflowRoutes = [
    {
      id: 'uichrome',
      to: uiChromeHref,
      label: t.nav.uiChrome,
      icon: Layers,
      active: pathname.includes('/ui-chrome'),
    },
    {
      id: 'portraits',
      to: portraitHref,
      label: t.nav.portraits,
      icon: ScanFace,
      active: pathname.includes('/portraits'),
    },
    {
      id: 'mediaqa',
      to: mediaQaHref,
      label: t.nav.mediaQa,
      icon: Clapperboard,
      active: pathname.includes('/media-qa'),
    },
    {
      id: 'doctor',
      to: '/doctor',
      label: t.nav.doctor,
      icon: Activity,
      active: pathname === '/' || pathname.startsWith('/doctor'),
    },
  ] as const

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        mobileSheet
        sheetBreakpoint="md"
        scrollable={false}
        showSheetHandle
        closeLabel={t.app.close}
        data-testid="mobile-more-sheet"
        className="flex max-h-[82dvh] flex-col gap-0 p-0 md:w-[min(92vw,28rem)]"
      >
        <DialogHeader className="shrink-0 border-b border-[var(--app-border)] px-4 pt-2 pb-3 pr-12 text-left">
          <DialogTitle className="text-sm font-semibold text-[var(--app-fg)]">
            {t.nav.more}
          </DialogTitle>
          <DialogDescription className="sr-only">{t.app.tagline}</DialogDescription>
        </DialogHeader>

        <AppScrollArea className="min-h-0 flex-1">
          <div className="space-y-4 p-4">
            {/* Compact Workspace & Checkout Switcher */}
            <WorkspaceSwitcher
              workspaces={workspaces}
              activeSlug={activeSlug}
              workspaceContext={workspaceContext}
              onSwitchCheckout={onSwitchCheckout}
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

            {/* 2-Column Overflow Route Tiles */}
            <nav aria-label={t.nav.mainNavigation} className="grid grid-cols-2 gap-2.5">
              {overflowRoutes.map((item) => {
                const Icon = item.icon
                return (
                  <NavLink
                    key={item.id}
                    to={item.to}
                    onClick={close}
                    data-active={item.active ? 'true' : 'false'}
                    className={cn(
                      'flex flex-col items-start gap-2 rounded-xl border p-3 text-left text-xs font-medium no-underline transition-colors',
                      item.active
                        ? 'border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                        : 'border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[var(--app-fg)] hover:border-[var(--app-primary-border)] hover:bg-[var(--app-surface-hover)]',
                    )}
                  >
                    <span
                      className={cn(
                        'inline-flex h-8 w-8 items-center justify-center rounded-lg border',
                        item.active
                          ? 'border-[var(--app-primary-border)] bg-[var(--app-surface)] text-[var(--app-primary-text)]'
                          : 'border-[var(--app-border)] bg-[var(--app-surface)] text-[var(--app-fg-muted)]',
                      )}
                    >
                      <Icon className="h-4 w-4" aria-hidden="true" />
                    </span>
                    <span className="line-clamp-2 leading-snug">{item.label}</span>
                  </NavLink>
                )
              })}
            </nav>

            {/* Compact Appearance, Accent & Locale Preferences (< sm) */}
            <div className="space-y-3 border-t border-[var(--app-border)] pt-3 sm:hidden">
              <div className="flex items-center justify-between gap-2">
                <span className="text-[11px] font-semibold text-[var(--app-fg-muted)]">
                  {t.appearance.title}
                </span>
                <div className="inline-flex items-center gap-1.5">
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
                          'flex h-6 w-6 cursor-pointer items-center justify-center rounded-full border-2 text-[var(--app-on-primary)] transition-transform',
                          active
                            ? 'scale-105 border-[var(--app-fg)]'
                            : 'border-transparent hover:scale-105',
                        )}
                        style={{ backgroundColor: sw.swatchToken }}
                      >
                        {active ? <Check className="h-3 w-3" /> : null}
                      </button>
                    )
                  })}
                </div>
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
                  <Sun className="h-3.5 w-3.5" aria-hidden="true" />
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
                  <Moon className="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{t.appearance.dark}</span>
                </button>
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
        </AppScrollArea>

        {/* Compact Single-Row Daemon Status + Version / Update Strip */}
        <div className="flex shrink-0 items-center justify-between gap-2 border-t border-[var(--app-border)] bg-[var(--app-surface-muted)]/60 px-4 py-2.5 pb-[max(0.625rem,env(safe-area-inset-bottom))]">
          <div className="flex min-w-0 items-center gap-2 text-xs">
            <Server className="h-3.5 w-3.5 shrink-0 text-[var(--app-primary)]" aria-hidden="true" />
            <AppBadge tone={daemonRunning ? 'success' : 'warning'}>
              {daemonRunning ? t.doctor.daemonRunning : t.doctor.daemonStopped}
            </AppBadge>
          </div>
          <button
            type="button"
            onClick={() => {
              close()
              onOpenUpdateModal()
            }}
            className="inline-flex shrink-0 cursor-pointer items-center gap-1.5 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface)] px-2.5 py-1 text-xs font-medium text-[var(--app-fg)] transition-colors hover:border-[var(--app-primary-border)]"
          >
            <ArrowUpCircle className="h-3.5 w-3.5 text-[var(--app-primary)]" aria-hidden="true" />
            <span className="font-mono text-[11px] text-[var(--app-primary-text)]">
              {hasUpdate && latestTag ? latestTag : displayVersion}
            </span>
          </button>
        </div>
      </DialogContent>
    </Dialog>
  )
}
