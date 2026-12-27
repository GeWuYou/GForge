import { Link } from 'react-router-dom'
import { ChevronRight, Menu, PanelLeftClose, PanelLeftOpen, Search } from 'lucide-react'
import { useAppStore } from '@/app/store'
import { AppButton } from '@/components/AppButton'
import { AppSelect, type SelectOption } from '@/components/AppSelect'
import { BrandMark } from '@/components/branding/BrandMark'
import { useI18n } from '@/locales'
import { AppearanceMenu } from './AppearanceMenu'
import { LocaleMenu } from './LocaleMenu'
import { RealtimeStatusBadge } from './RealtimeStatusBadge'

export interface AppShellHeaderProps {
  currentPageLabel: string
  effectiveSlug: string
  workspaceOptions: readonly SelectOption[]
  onWorkspaceChange: (slug: string) => void
  onOpenMobileMenu: () => void
  onOpenCommandPalette: () => void
}

export function AppShellHeader({
  currentPageLabel,
  effectiveSlug,
  workspaceOptions,
  onWorkspaceChange,
  onOpenMobileMenu,
  onOpenCommandPalette,
}: AppShellHeaderProps) {
  const { t } = useI18n()
  const sidebarCollapsed = useAppStore((s) => s.sidebarCollapsed)
  const toggleSidebar = useAppStore((s) => s.toggleSidebar)

  return (
    <header className="app-glass-header z-10 flex h-[var(--app-header-h)] shrink-0 items-center justify-between gap-2 border-b border-[var(--app-border)] px-3 sm:gap-3 sm:px-5">
      <div className="flex min-w-0 flex-1 items-center gap-2 sm:gap-2.5">
        {/* Mobile Drawer Trigger (< md) */}
        <AppButton
          variant="ghost"
          size="icon"
          className="shrink-0 md:hidden"
          onClick={onOpenMobileMenu}
          aria-label={t.nav.openMenu}
        >
          <Menu className="h-4 w-4" />
        </AppButton>

        {/* Desktop Sidebar Collapse Toggle (>= md) */}
        <AppButton
          variant="ghost"
          size="icon"
          className="hidden shrink-0 md:inline-flex"
          onClick={toggleSidebar}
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

        {/* Breadcrumb */}
        <div className="hidden min-w-0 items-center gap-1.5 text-sm lg:flex">
          <Link
            to="/"
            className="truncate text-[var(--app-fg-muted)] no-underline transition-colors hover:text-[var(--app-fg)]"
          >
            {t.app.brand}
          </Link>
          <ChevronRight className="h-3.5 w-3.5 shrink-0 text-[var(--app-fg-faint)]" />
          <span className="truncate font-semibold text-[var(--app-fg)]">{currentPageLabel}</span>
        </div>

        {/* Workspace Switcher */}
        <AppSelect
          value={effectiveSlug}
          onValueChange={onWorkspaceChange}
          options={workspaceOptions}
          placeholder={t.nav.noWorkspaceSelected}
          ariaLabel={t.nav.workspaceSwitcher}
          className="w-44 max-w-[42vw] sm:w-52"
          triggerTestId="workspace-switcher"
        />
      </div>

      {/* Right Utility Controls */}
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

        <AppearanceMenu />
        <LocaleMenu />
      </div>
    </header>
  )
}
