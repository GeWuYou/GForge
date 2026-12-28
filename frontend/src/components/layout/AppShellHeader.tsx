import { Link } from 'react-router-dom'
import { ChevronRight, FolderGit2, PanelLeftClose, PanelLeftOpen, Search } from 'lucide-react'
import type { WorkspaceSummary } from '@/api/client'
import { AppButton } from '@/components/AppButton'
import { BrandMark } from '@/components/branding/BrandMark'
import { useI18n } from '@/locales'
import { AppearanceMenu } from './AppearanceMenu'
import { LocaleMenu } from './LocaleMenu'
import { RealtimeStatusBadge } from './RealtimeStatusBadge'

export interface AppShellHeaderProps {
  currentPageLabel: string
  isLabRoute: boolean
  activeWorkspace: WorkspaceSummary | null
  sidebarCollapsed: boolean
  onToggleSidebar: () => void
  onOpenMoreSheet: () => void
  onOpenCommandPalette: () => void
}

export function AppShellHeader({
  currentPageLabel,
  isLabRoute,
  activeWorkspace,
  sidebarCollapsed,
  onToggleSidebar,
  onOpenMoreSheet,
  onOpenCommandPalette,
}: AppShellHeaderProps) {
  const { t } = useI18n()

  return (
    <header className="app-glass-header z-10 flex h-[var(--app-header-h)] shrink-0 items-center justify-between gap-2 border-b border-[var(--app-border)] px-3 sm:gap-3 sm:px-5">
      <div className="flex min-w-0 flex-1 items-center gap-2 sm:gap-2.5">
        {/* Unified Tablet (md..lg) & Desktop (>= lg) Sidebar Toggle */}
        <AppButton
          variant="ghost"
          size="icon"
          className="hidden shrink-0 md:inline-flex"
          onClick={onToggleSidebar}
          aria-label={sidebarCollapsed ? t.nav.expandSidebar : t.nav.collapseSidebar}
        >
          {sidebarCollapsed ? (
            <PanelLeftOpen className="h-4 w-4" />
          ) : (
            <PanelLeftClose className="h-4 w-4" />
          )}
        </AppButton>

        {/* Mobile Brand Mark */}
        <Link to="/" aria-label={t.app.brand} className="shrink-0 md:hidden">
          <BrandMark className="h-7 w-7 rounded-lg" />
        </Link>

        {/* Mobile Compact Workspace Pill (< sm) */}
        {activeWorkspace ? (
          <button
            type="button"
            data-testid="mobile-header-workspace-pill"
            onClick={onOpenMoreSheet}
            aria-label={`${t.nav.workspaceSwitcher}: ${activeWorkspace.name}`}
            className="inline-flex max-w-[8.5rem] shrink-0 cursor-pointer items-center gap-1 rounded-full border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-2 py-0.5 text-[11px] font-medium text-[var(--app-fg-muted)] transition-colors hover:border-[var(--app-primary-border)] hover:text-[var(--app-fg)] sm:hidden"
          >
            <FolderGit2 className="h-3 w-3 shrink-0 text-[var(--app-primary)]" aria-hidden="true" />
            <span className="truncate">{activeWorkspace.name}</span>
          </button>
        ) : null}

        {/* Single-Line Semantic Breadcrumb */}
        <div className="flex min-w-0 flex-1 items-center gap-1.5 text-sm">
          {isLabRoute && activeWorkspace ? (
            <>
              <Link
                to="/doctor"
                className="hidden max-w-[180px] truncate text-[var(--app-fg-muted)] no-underline transition-colors hover:text-[var(--app-fg)] sm:inline"
              >
                {activeWorkspace.name}
              </Link>
              <ChevronRight className="hidden h-3.5 w-3.5 shrink-0 text-[var(--app-fg-faint)] sm:inline" />
              <span className="truncate font-semibold text-[var(--app-fg)]">
                {currentPageLabel}
              </span>
            </>
          ) : (
            <>
              <Link
                to="/"
                className="hidden truncate text-[var(--app-fg-muted)] no-underline transition-colors hover:text-[var(--app-fg)] xl:inline"
              >
                {t.app.brand}
              </Link>
              <ChevronRight className="hidden h-3.5 w-3.5 shrink-0 text-[var(--app-fg-faint)] xl:inline" />
              <span className="truncate font-semibold text-[var(--app-fg)]">
                {currentPageLabel}
              </span>
            </>
          )}
        </div>
      </div>

      {/* Right Utility Controls (strictly <= 3 on < sm) */}
      <div className="flex shrink-0 items-center gap-1.5">
        <RealtimeStatusBadge />

        {/* Mobile Search Icon (< sm) */}
        <AppButton
          variant="ghost"
          size="icon"
          className="sm:hidden"
          onClick={onOpenCommandPalette}
          aria-label={t.nav.quickJump}
        >
          <Search className="h-4 w-4" />
        </AppButton>

        {/* Command Palette Trigger (>= sm) */}
        <AppButton
          variant="secondary"
          size="sm"
          onClick={onOpenCommandPalette}
          className="hidden h-8 gap-2 px-2.5 text-[var(--app-fg-muted)] sm:inline-flex"
        >
          <Search className="h-3.5 w-3.5" />
          <span>{t.nav.quickJump}</span>
          <kbd className="rounded border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-1.5 py-px font-mono text-[10px] text-[var(--app-fg-faint)]">
            ⌘K
          </kbd>
        </AppButton>

        <AppearanceMenu triggerClassName="hidden sm:inline-flex" />
        <LocaleMenu triggerClassName="hidden sm:inline-flex" />
      </div>
    </header>
  )
}
