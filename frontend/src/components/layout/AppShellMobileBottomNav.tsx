import { NavLink } from 'react-router-dom'
import { Film, Layers, Menu, Palette } from 'lucide-react'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'

export interface AppShellMobileBottomNavProps {
  pathname: string
  paletteHref: string
  uiChromeHref: string
  spriteHref: string
  hasUpdate: boolean
  pendingReviewCount?: number
  onOpenMore: () => void
}

export function AppShellMobileBottomNav({
  pathname,
  paletteHref,
  uiChromeHref,
  spriteHref,
  hasUpdate,
  pendingReviewCount = 0,
  onOpenMore,
}: AppShellMobileBottomNavProps) {
  const { t } = useI18n()
  const isPalette = pathname.includes('/palette')
  const isUiChrome = pathname.includes('/ui-chrome')
  const isSprites = pathname.includes('/sprites')

  return (
    <nav
      aria-label={t.nav.mobileNavigation}
      className="app-glass-header z-20 shrink-0 border-t border-[var(--app-border)] pb-[env(safe-area-inset-bottom)] md:hidden"
    >
      <div className="grid h-[var(--app-mobile-nav-h)] grid-cols-4 items-center px-1.5">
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

        <NavLink
          to={uiChromeHref}
          data-active={isUiChrome ? 'true' : 'false'}
          className={cn(
            'flex h-full flex-col items-center justify-center gap-1 rounded-xl text-[11px] font-medium no-underline transition-colors',
            isUiChrome ? 'text-[var(--app-primary-text)]' : 'text-[var(--app-fg-muted)]',
          )}
        >
          <Layers className="h-4 w-4 shrink-0" />
          <span className="truncate">{t.nav.uiChromeShort}</span>
        </NavLink>

        <NavLink
          to={spriteHref}
          data-active={isSprites ? 'true' : 'false'}
          className={cn(
            'flex h-full flex-col items-center justify-center gap-1 rounded-xl text-[11px] font-medium no-underline transition-colors',
            isSprites ? 'text-[var(--app-primary-text)]' : 'text-[var(--app-fg-muted)]',
          )}
        >
          <Film className="h-4 w-4 shrink-0" />
          <span className="truncate">{t.nav.spritesShort}</span>
        </NavLink>

        <button
          type="button"
          onClick={onOpenMore}
          className="relative flex h-full cursor-pointer flex-col items-center justify-center gap-1 rounded-xl text-[11px] font-medium text-[var(--app-fg-muted)] transition-colors hover:text-[var(--app-fg)]"
        >
          <span className="relative inline-flex">
            <Menu className="h-4 w-4 shrink-0" />
            {hasUpdate || pendingReviewCount > 0 ? (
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
