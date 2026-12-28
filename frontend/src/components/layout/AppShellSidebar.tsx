import * as Tooltip from '@radix-ui/react-tooltip'
import { Link, NavLink } from 'react-router-dom'
import {
  Activity,
  ArrowUpCircle,
  Clapperboard,
  Film,
  Inbox,
  Layers,
  Palette,
  ScanFace,
  Server,
  Volume2,
} from 'lucide-react'
import type { DaemonStatusResponse, WorkspaceContextResponse, WorkspaceSummary } from '@/api/client'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppScrollArea } from '@/components/AppScrollArea'
import { BrandMark } from '@/components/branding/BrandMark'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'
import { WorkspaceSwitcher } from './WorkspaceSwitcher'

export interface AppShellSidebarProps {
  collapsed: boolean
  pathname: string
  paletteHref: string
  uiChromeHref: string
  spriteHref: string
  audioHref: string
  portraitHref: string
  mediaQaHref: string
  reviewsHref: string
  pendingReviewCount?: number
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

const TOOLTIP_CONTENT_CLASS =
  'z-50 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-raised)] px-2.5 py-1.5 text-xs font-medium text-[var(--app-fg)] shadow-[var(--app-shadow-floating)]'

export function AppShellSidebar({
  collapsed,
  pathname,
  paletteHref,
  uiChromeHref,
  spriteHref,
  audioHref,
  portraitHref,
  mediaQaHref,
  reviewsHref,
  pendingReviewCount = 0,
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
}: AppShellSidebarProps) {
  const { t } = useI18n()

  const navGroups = [
    {
      id: 'studio',
      title: t.nav.groupStudio,
      items: [
        {
          id: 'palette',
          to: paletteHref,
          label: t.nav.palette,
          icon: Palette,
          active: pathname.includes('/palette'),
          badgeCount: 0,
        },
        {
          id: 'uichrome',
          to: uiChromeHref,
          label: t.nav.uiChrome,
          icon: Layers,
          active: pathname.includes('/ui-chrome'),
          badgeCount: 0,
        },
        {
          id: 'sprites',
          to: spriteHref,
          label: t.nav.sprites,
          icon: Film,
          active: pathname.includes('/sprites'),
          badgeCount: 0,
        },
        {
          id: 'audio',
          to: audioHref,
          label: t.nav.audio,
          icon: Volume2,
          active: pathname.includes('/audio'),
          badgeCount: 0,
        },
        {
          id: 'portraits',
          to: portraitHref,
          label: t.nav.portraits,
          icon: ScanFace,
          active: pathname.includes('/portraits'),
          badgeCount: 0,
        },
        {
          id: 'mediaqa',
          to: mediaQaHref,
          label: t.nav.mediaQa,
          icon: Clapperboard,
          active: pathname.includes('/media-qa'),
          badgeCount: 0,
        },
      ],
    },
    {
      id: 'ops',
      title: t.nav.groupOps,
      items: [
        {
          id: 'reviews',
          to: reviewsHref,
          label: t.nav.reviews,
          icon: Inbox,
          active: pathname.includes('/reviews'),
          badgeCount: pendingReviewCount,
        },
        {
          id: 'doctor',
          to: '/doctor',
          label: t.nav.doctor,
          icon: Activity,
          active: pathname === '/' || pathname.startsWith('/doctor'),
          badgeCount: 0,
        },
      ],
    },
  ]

  const daemonRunning = Boolean(daemon?.running)
  const watchedCount = daemon?.watchedWorkspaces?.length ?? 0
  const managedLabel =
    daemon?.managedBy === 'systemd' ? t.doctor.daemonManagedSystemd : t.doctor.daemonManagedLocal
  const daemonTooltip = `${t.doctor.daemonTitle} · ${daemonRunning ? t.doctor.daemonRunning : t.doctor.daemonStopped}`

  return (
    <aside
      className={cn(
        'z-20 hidden shrink-0 flex-col border-r border-[var(--app-border)] bg-[var(--app-surface)] transition-[width] duration-200 ease-out md:flex',
        collapsed ? 'w-[var(--app-sidebar-collapsed-w)]' : 'w-[var(--app-sidebar-w)]',
      )}
    >
      {/* Top-Left Brand vs Separated Version/Update Trigger (MergeRail pattern) */}
      <div
        className={cn(
          'flex h-[var(--app-header-h)] shrink-0 items-center overflow-hidden border-b border-[var(--app-border)]',
          collapsed ? 'justify-center px-2' : 'gap-2.5 px-3.5',
        )}
      >
        {collapsed ? (
          <Link
            to="/"
            aria-label={t.app.brand}
            className="group flex items-center justify-center rounded-xl p-1 transition-colors hover:bg-[var(--app-surface-muted)]"
          >
            <BrandMark className="h-9 w-9 transition-transform group-hover:scale-[1.04]" />
          </Link>
        ) : (
          <div className="flex min-w-0 flex-1 items-center gap-3">
            <Link to="/" aria-label={t.app.brand} className="group h-9 w-9 shrink-0 rounded-[10px]">
              <BrandMark className="h-9 w-9 transition-transform group-hover:scale-[1.04]" />
            </Link>
            <div className="min-w-0 flex-1">
              <Link
                to="/"
                className="block truncate text-sm font-semibold tracking-tight text-[var(--app-fg)] no-underline transition-colors hover:text-[var(--app-primary-text)]"
              >
                {t.app.brand}
              </Link>
              <button
                type="button"
                onClick={onOpenUpdateModal}
                aria-label={t.update.title}
                className="-ml-1 inline-flex max-w-full cursor-pointer items-center gap-1.5 rounded-md px-1 py-0.5 text-left transition-colors hover:bg-[var(--app-surface-muted)]"
              >
                <span className="truncate font-mono text-[11px] text-[var(--app-fg-muted)]">
                  {displayVersion}
                </span>
                {hasUpdate && latestTag ? (
                  <span className="inline-flex items-center gap-1 rounded-full border border-[var(--app-primary-border)] bg-[var(--app-primary-soft-strong)] px-1.5 py-px text-[10px] font-semibold text-[var(--app-primary-text)]">
                    <ArrowUpCircle className="h-2.5 w-2.5" />
                    {latestTag}
                  </span>
                ) : (
                  <span className="shrink-0 text-[10px] text-[var(--app-fg-faint)]">
                    · {t.update.checkNow}
                  </span>
                )}
              </button>
            </div>
          </div>
        )}
      </div>

      {/* Workspace Switcher */}
      <div
        className={cn(
          'shrink-0 border-b border-[var(--app-border)] p-2.5',
          collapsed && 'flex justify-center',
        )}
      >
        <WorkspaceSwitcher
          workspaces={workspaces}
          activeSlug={activeSlug}
          workspaceContext={workspaceContext}
          onSwitchCheckout={onSwitchCheckout}
          collapsed={collapsed}
          onSelect={onWorkspaceSelect}
          onRegister={onRegisterWorkspace}
          onManageAll={onManageWorkspaces}
        />
      </div>

      {/* Navigation */}
      <AppScrollArea className="min-h-0 flex-1">
        <nav className="space-y-4 px-2.5 py-3" aria-label={t.nav.mainNavigation}>
          {navGroups.map((group) => (
            <div key={group.id} className="space-y-1">
              {!collapsed ? (
                <div className="px-3 pb-1 text-[11px] font-semibold tracking-wider text-[var(--app-fg-faint)] uppercase">
                  {group.title}
                </div>
              ) : null}
              {group.items.map((item) => {
                const Icon = item.icon
                const link = (
                  <NavLink
                    key={item.id}
                    to={item.to}
                    aria-label={collapsed ? item.label : undefined}
                    data-active={item.active ? 'true' : 'false'}
                    className={cn(
                      'app-rail-indicator relative flex items-center rounded-xl text-sm font-medium no-underline transition-colors',
                      collapsed ? 'mx-auto h-11 w-11 justify-center' : 'h-10 gap-3 px-3.5',
                      !item.active &&
                        'text-[var(--app-fg-muted)] hover:bg-[var(--app-surface-muted)] hover:text-[var(--app-fg)]',
                    )}
                  >
                    <span className="relative inline-flex shrink-0">
                      <Icon className="h-[18px] w-[18px] shrink-0" />
                      {collapsed && item.badgeCount > 0 ? (
                        <span
                          aria-label={`${item.badgeCount} ${t.nav.pendingReviewsAria}`}
                          className="absolute -top-1 -right-1 h-2 w-2 rounded-full bg-[var(--app-primary)]"
                        />
                      ) : null}
                    </span>
                    {!collapsed ? (
                      <>
                        <span className="min-w-0 flex-1 truncate">{item.label}</span>
                        {item.badgeCount > 0 ? (
                          <span
                            aria-label={`${item.badgeCount} ${t.nav.pendingReviewsAria}`}
                            className="inline-flex h-5 min-w-5 items-center justify-center rounded-full border border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] px-1.5 font-mono text-[10px] font-semibold text-[var(--app-primary-text)]"
                          >
                            {item.badgeCount > 99 ? '99+' : item.badgeCount}
                          </span>
                        ) : null}
                      </>
                    ) : null}
                  </NavLink>
                )

                if (!collapsed) return link

                return (
                  <Tooltip.Root key={item.id}>
                    <Tooltip.Trigger asChild>{link}</Tooltip.Trigger>
                    <Tooltip.Portal>
                      <Tooltip.Content
                        side="right"
                        sideOffset={8}
                        className={TOOLTIP_CONTENT_CLASS}
                      >
                        {item.badgeCount > 0 ? `${item.label} (${item.badgeCount})` : item.label}
                      </Tooltip.Content>
                    </Tooltip.Portal>
                  </Tooltip.Root>
                )
              })}
            </div>
          ))}
        </nav>
      </AppScrollArea>

      {/* Sidebar Footer: Studio Daemon Card */}
      <div className="shrink-0 border-t border-[var(--app-border)] p-3">
        {collapsed ? (
          <div className="flex flex-col items-center gap-2">
            <Tooltip.Root>
              <Tooltip.Trigger asChild>
                <AppButton
                  variant={hasUpdate ? 'soft' : 'ghost'}
                  size="icon"
                  className="relative"
                  onClick={onOpenUpdateModal}
                  aria-label={t.update.title}
                >
                  <ArrowUpCircle className="h-4 w-4" />
                  {hasUpdate ? (
                    <span className="absolute top-1 right-1 flex h-2 w-2">
                      <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-[var(--app-primary)] opacity-75" />
                      <span className="relative inline-flex h-2 w-2 rounded-full bg-[var(--app-primary)]" />
                    </span>
                  ) : null}
                </AppButton>
              </Tooltip.Trigger>
              <Tooltip.Portal>
                <Tooltip.Content side="right" sideOffset={8} className={TOOLTIP_CONTENT_CLASS}>
                  {hasUpdate && latestTag ? `${t.update.title} (${latestTag})` : t.update.title}
                </Tooltip.Content>
              </Tooltip.Portal>
            </Tooltip.Root>

            <Tooltip.Root>
              <Tooltip.Trigger asChild>
                <div
                  tabIndex={0}
                  aria-label={daemonTooltip}
                  className="relative flex h-9 w-9 items-center justify-center rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[var(--app-fg-muted)]"
                >
                  <Server className="h-4 w-4" />
                  <span
                    className={cn(
                      'absolute -right-0.5 -bottom-0.5 h-2.5 w-2.5 rounded-full border-2 border-[var(--app-surface)]',
                      daemonRunning ? 'bg-[var(--app-success)]' : 'bg-[var(--app-warning)]',
                    )}
                  />
                </div>
              </Tooltip.Trigger>
              <Tooltip.Portal>
                <Tooltip.Content side="right" sideOffset={8} className={TOOLTIP_CONTENT_CLASS}>
                  {daemonTooltip}
                </Tooltip.Content>
              </Tooltip.Portal>
            </Tooltip.Root>
          </div>
        ) : (
          <div className="space-y-2 rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3">
            <div className="flex items-center justify-between gap-2">
              <span className="flex items-center gap-1.5 text-xs font-medium text-[var(--app-fg)]">
                <Server className="h-3.5 w-3.5 text-[var(--app-primary)]" />
                <span>{t.doctor.daemonTitle}</span>
              </span>
              <AppBadge tone={daemonRunning ? 'success' : 'warning'}>
                {daemonRunning ? t.doctor.daemonRunning : t.doctor.daemonStopped}
              </AppBadge>
            </div>
            <div className="flex items-center justify-between gap-2 border-t border-[var(--app-border)] pt-2 text-[11px] text-[var(--app-fg-muted)]">
              <span className="font-mono">
                {managedLabel} · {watchedCount} {t.nav.watchedShort}
              </span>
              {daemon?.pid ? <span className="font-mono">#{daemon.pid}</span> : null}
            </div>
          </div>
        )}
      </div>
    </aside>
  )
}
