import { NavLink } from 'react-router-dom'
import { Film, Inbox, LayoutGrid, Palette, Volume2 } from 'lucide-react'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'

export interface AppShellMobileBottomNavProps {
  pathname: string
  paletteHref: string
  spriteHref: string
  audioHref: string
  reviewsHref: string
  moreOpen?: boolean
  hasUpdate: boolean
  pendingReviewCount?: number
  onOpenMore: () => void
}

function isOverflowRoute(pathname: string): boolean {
  return (
    pathname === '/' ||
    pathname.startsWith('/doctor') ||
    pathname.includes('/ui-chrome') ||
    pathname.includes('/portraits') ||
    pathname.includes('/media-qa')
  )
}

export function AppShellMobileBottomNav({
  pathname,
  paletteHref,
  spriteHref,
  audioHref,
  reviewsHref,
  moreOpen = false,
  hasUpdate,
  pendingReviewCount = 0,
  onOpenMore,
}: AppShellMobileBottomNavProps) {
  const { t } = useI18n()
  const isReviews = pathname.includes('/reviews')
  const isPalette = pathname.includes('/palette')
  const isSprites = pathname.includes('/sprites')
  const isAudio = pathname.includes('/audio')
  const isMoreActive = moreOpen || isOverflowRoute(pathname)

  const linkClass = (active: boolean) =>
    cn(
      'flex h-full flex-col items-center justify-center gap-0.5 rounded-xl text-[11px] font-medium no-underline transition-colors',
      active ? 'text-[var(--app-primary-text)]' : 'text-[var(--app-fg-muted)]',
    )

  const iconPillClass = (active: boolean) =>
    cn(
      'relative inline-flex h-7 w-12 items-center justify-center rounded-full transition-colors',
      active && 'bg-[var(--app-primary-soft)]',
    )

  return (
    <nav
      aria-label={t.nav.mobileNavigation}
      className="app-glass-header z-20 shrink-0 border-t border-[var(--app-border)] pb-[env(safe-area-inset-bottom)] md:hidden"
    >
      <div className="grid h-[var(--app-mobile-nav-h)] grid-cols-5 items-center px-1">
        <NavLink
          to={reviewsHref}
          data-active={isReviews ? 'true' : 'false'}
          className={linkClass(isReviews)}
        >
          <span className={iconPillClass(isReviews)}>
            <Inbox className="h-4 w-4 shrink-0" aria-hidden="true" />
            {pendingReviewCount > 0 ? (
              <span
                aria-label={`${pendingReviewCount} ${t.nav.pendingReviewsAria}`}
                className="absolute -top-0.5 right-1 inline-flex h-4 min-w-4 items-center justify-center rounded-full bg-[var(--app-primary)] px-1 font-mono text-[9px] font-semibold text-[var(--app-on-primary)]"
              >
                {pendingReviewCount > 99 ? '99+' : pendingReviewCount}
              </span>
            ) : null}
          </span>
          <span className="truncate">{t.nav.reviewsShort}</span>
        </NavLink>

        <NavLink
          to={paletteHref}
          data-active={isPalette ? 'true' : 'false'}
          className={linkClass(isPalette)}
        >
          <span className={iconPillClass(isPalette)}>
            <Palette className="h-4 w-4 shrink-0" aria-hidden="true" />
          </span>
          <span className="truncate">{t.nav.paletteShort}</span>
        </NavLink>

        <NavLink
          to={spriteHref}
          data-active={isSprites ? 'true' : 'false'}
          className={linkClass(isSprites)}
        >
          <span className={iconPillClass(isSprites)}>
            <Film className="h-4 w-4 shrink-0" aria-hidden="true" />
          </span>
          <span className="truncate">{t.nav.spritesShort}</span>
        </NavLink>

        <NavLink
          to={audioHref}
          data-active={isAudio ? 'true' : 'false'}
          className={linkClass(isAudio)}
        >
          <span className={iconPillClass(isAudio)}>
            <Volume2 className="h-4 w-4 shrink-0" aria-hidden="true" />
          </span>
          <span className="truncate">{t.nav.audioShort}</span>
        </NavLink>

        <button
          type="button"
          data-active={isMoreActive ? 'true' : 'false'}
          onClick={onOpenMore}
          className={cn(
            'flex h-full cursor-pointer flex-col items-center justify-center gap-0.5 rounded-xl text-[11px] font-medium transition-colors',
            isMoreActive
              ? 'text-[var(--app-primary-text)]'
              : 'text-[var(--app-fg-muted)] hover:text-[var(--app-fg)]',
          )}
        >
          <span className={iconPillClass(isMoreActive)}>
            <LayoutGrid className="h-4 w-4 shrink-0" aria-hidden="true" />
            {hasUpdate ? (
              <span
                aria-hidden="true"
                className="absolute top-1 right-2.5 h-2 w-2 rounded-full bg-[var(--app-primary)]"
              />
            ) : null}
          </span>
          <span className="truncate">{t.nav.more}</span>
        </button>
      </div>
    </nav>
  )
}
