import * as Dialog from '@radix-ui/react-dialog'
import { Link, NavLink } from 'react-router-dom'
import { Activity, ArrowUpCircle, Palette, X } from 'lucide-react'
import { BrandMark } from '@/components/branding/BrandMark'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'

export interface AppShellMobileDrawerProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  pathname: string
  paletteHref: string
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
  displayVersion,
  hasUpdate,
  latestTag,
  onOpenUpdateModal,
}: AppShellMobileDrawerProps) {
  const { t } = useI18n()

  const close = () => onOpenChange(false)

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="app-overlay-backdrop fixed inset-0 z-50 bg-[var(--app-scrim)] backdrop-blur-xs" />
        <Dialog.Content className="app-drawer-motion-left fixed inset-y-0 left-0 z-50 flex w-72 max-w-[82vw] flex-col border-r border-[var(--app-border)] bg-[var(--app-surface)] shadow-[var(--app-shadow-floating)]">
          <Dialog.Title className="sr-only">{t.nav.mainNavigation}</Dialog.Title>
          <Dialog.Description className="sr-only">{t.app.tagline}</Dialog.Description>

          <div className="flex h-[var(--app-header-h)] items-center justify-between border-b border-[var(--app-border)] px-4">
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

          <nav className="flex-1 space-y-1.5 p-3">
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

          <div className="border-t border-[var(--app-border)] p-3">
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
