import { NavLink } from 'react-router-dom'
import { Activity, Menu, Palette } from 'lucide-react'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'

export interface AppShellMobileBottomNavProps {
  pathname: string
  paletteHref: string
  hasUpdate: boolean
  onOpenMore: () => void
}

export function AppShellMobileBottomNav({
  pathname,
  paletteHref,
  hasUpdate,
  onOpenMore,
}: AppShellMobileBottomNavProps) {
  const { t } = useI18n()
  const isDoctor = pathname === '/' || pathname.startsWith('/doctor')
  const isPalette = pathname.startsWith('/w/')

  return (
    <nav
      aria-label={t.nav.mobileNavigation}
      className="app-glass-header z-20 shrink-0 border-t border-[var(--app-border)] pb-[env(safe-area-inset-bottom)] md:hidden"
    >
      <div className="grid h-[var(--app-mobile-nav-h)] grid-cols-3 items-center px-2">
        <NavLink
          to="/doctor"
          data-active={isDoctor ? 'true' : 'false'}
          className={cn(
            'flex h-full flex-col items-center justify-center gap-1 rounded-xl text-[11px] font-medium no-underline transition-colors',
            isDoctor ? 'text-[var(--app-primary-text)]' : 'text-[var(--app-fg-muted)]',
          )}
        >
          <Activity className="h-4 w-4 shrink-0" />
          <span className="truncate">{t.nav.doctorShort}</span>
        </NavLink>

        <NavLink
          to={paletteHref}
          data-active={isPalette ? 'true' : 'false'}
          className={cn(
            'flex h-full flex-col items-center justify-center gap-1 rounded-xl text-[11px] font-medium no-underline transition-colors',
            isPalette ? 'text-[var(--app-primary-text)]' : 'text-[var(--app-fg-muted)]',
          )}
        >
          <Palette className="h-4 w-4 shrink-0" />
          <span className="truncate">{t.nav.paletteShort}</span>
        </NavLink>

        <button
          type="button"
          onClick={onOpenMore}
          className="relative flex h-full cursor-pointer flex-col items-center justify-center gap-1 rounded-xl text-[11px] font-medium text-[var(--app-fg-muted)] transition-colors hover:text-[var(--app-fg)]"
        >
          <span className="relative inline-flex">
            <Menu className="h-4 w-4 shrink-0" />
            {hasUpdate ? (
              <span
                aria-hidden="true"
                className="absolute -top-0.5 -right-1 h-2 w-2 rounded-full bg-[var(--app-primary)]"
              />
            ) : null}
          </span>
          <span className="truncate">{t.nav.more}</span>
        </button>
      </div>
    </nav>
  )
}
