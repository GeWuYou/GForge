import { NavLink } from 'react-router-dom'
import { Film, Inbox, Menu, Palette } from 'lucide-react'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'

export interface AppShellMobileBottomNavProps {
  pathname: string
  paletteHref: string
  spriteHref: string
  reviewsHref: string
  hasUpdate: boolean
  pendingReviewCount?: number
  onOpenMore: () => void
}

export function AppShellMobileBottomNav({
  pathname,
  paletteHref,
  spriteHref,
  reviewsHref,
  hasUpdate,
  pendingReviewCount = 0,
  onOpenMore,
}: AppShellMobileBottomNavProps) {
  const { t } = useI18n()
  const isPalette = pathname.includes('/palette')
  const isSprites = pathname.includes('/sprites')
  const isReviews = pathname.includes('/reviews')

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

        <NavLink
          to={reviewsHref}
          data-active={isReviews ? 'true' : 'false'}
          className={cn(
            'relative flex h-full flex-col items-center justify-center gap-1 rounded-xl text-[11px] font-medium no-underline transition-colors',
            isReviews ? 'text-[var(--app-primary-text)]' : 'text-[var(--app-fg-muted)]',
          )}
        >
          <span className="relative inline-flex">
            <Inbox className="h-4 w-4 shrink-0" />
            {pendingReviewCount > 0 ? (
              <span
                aria-label={`${pendingReviewCount} ${t.nav.pendingReviewsAria}`}
                className="absolute -top-1.5 -right-2.5 inline-flex h-4 min-w-4 items-center justify-center rounded-full bg-[var(--app-primary)] px-1 font-mono text-[9px] font-semibold text-[var(--app-on-primary)]"
              >
                {pendingReviewCount > 99 ? '99+' : pendingReviewCount}
              </span>
            ) : null}
          </span>
          <span className="truncate">{t.nav.reviewsShort}</span>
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
