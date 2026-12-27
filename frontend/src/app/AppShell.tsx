import { useEffect, useMemo, useState } from 'react'
import { Link, NavLink, Outlet, useNavigate, useParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import {
  Activity,
  ChevronLeft,
  ChevronRight,
  Cpu,
  Languages,
  Moon,
  Palette,
  Radio,
  Sun,
} from 'lucide-react'
import { getHealth, listWorkspaces } from '@/api/client'
import { useRealtimeStream } from '@/api/useRealtimeStream'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppSelect, type SelectOption } from '@/components/AppSelect'
import { UpdateDialog } from '@/components/UpdateDialog'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'
import { useAppStore } from './store'

const REGISTER_ACTION_VALUE = '__register__'

export function AppShell() {
  const { t, locale } = useI18n()
  const navigate = useNavigate()
  const params = useParams<{ slug?: string }>()

  const theme = useAppStore((s) => s.theme)
  const toggleTheme = useAppStore((s) => s.toggleTheme)
  const toggleLocale = useAppStore((s) => s.toggleLocale)
  const sidebarCollapsed = useAppStore((s) => s.sidebarCollapsed)
  const toggleSidebar = useAppStore((s) => s.toggleSidebar)
  const activeWorkspaceSlug = useAppStore((s) => s.activeWorkspaceSlug)
  const setActiveWorkspaceSlug = useAppStore((s) => s.setActiveWorkspaceSlug)

  const [updateOpen, setUpdateOpen] = useState(false)
  const streamStatus = useRealtimeStream(true)

  const workspacesQuery = useQuery({
    queryKey: ['workspaces'],
    queryFn: ({ signal }) => listWorkspaces(signal),
  })

  const healthQuery = useQuery({
    queryKey: ['health'],
    queryFn: ({ signal }) => getHealth(signal),
    retry: false,
  })

  const workspaces = useMemo(
    () => workspacesQuery.data?.workspaces ?? [],
    [workspacesQuery.data?.workspaces],
  )
  const effectiveSlug = params.slug ?? activeWorkspaceSlug ?? workspaces[0]?.slug ?? ''

  useEffect(() => {
    if (params.slug && params.slug !== activeWorkspaceSlug) {
      setActiveWorkspaceSlug(params.slug)
    } else if (!activeWorkspaceSlug && workspaces[0]?.slug) {
      setActiveWorkspaceSlug(workspaces[0].slug)
    }
  }, [params.slug, activeWorkspaceSlug, workspaces, setActiveWorkspaceSlug])

  const workspaceOptions: SelectOption[] = [
    ...workspaces.map((ws) => ({
      value: ws.slug,
      label: ws.name,
      hint: ws.engine,
    })),
    {
      value: REGISTER_ACTION_VALUE,
      label: t.nav.registerWorkspaceShortcut,
    },
  ]

  const handleWorkspaceChange = (value: string) => {
    if (value === REGISTER_ACTION_VALUE) {
      navigate('/doctor')
      return
    }
    setActiveWorkspaceSlug(value)
    navigate(`/w/${encodeURIComponent(value)}/palette`)
  }

  const streamTone =
    streamStatus === 'connected' ? 'success' : streamStatus === 'unavailable' ? 'danger' : 'warning'

  const streamLabel = t.stream[streamStatus]
  const currentVersion = healthQuery.data?.version ?? 'dev'
  const paletteHref = effectiveSlug ? `/w/${encodeURIComponent(effectiveSlug)}/palette` : '/doctor'

  return (
    <div className="flex h-full w-full overflow-hidden bg-[var(--app-bg)] text-[var(--app-fg)]">
      {/* Desktop Collapsible Sidebar */}
      <aside
        className={cn(
          'hidden shrink-0 flex-col border-r border-[var(--app-border)] bg-[var(--app-surface)] transition-[width] duration-150 md:flex',
          sidebarCollapsed ? 'w-[var(--app-sidebar-collapsed-w)]' : 'w-[var(--app-sidebar-w)]',
        )}
      >
        <div className="flex h-[var(--app-header-h)] items-center justify-between border-b border-[var(--app-border)] px-3">
          <Link
            to="/"
            className="flex min-w-0 items-center gap-2.5 text-[var(--app-fg)] no-underline"
          >
            <span className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-[var(--app-radius-control)] bg-[var(--app-primary)] text-[var(--app-on-primary)]">
              <Cpu className="h-4 w-4" />
            </span>
            {!sidebarCollapsed ? (
              <div className="min-w-0">
                <div className="truncate text-sm font-semibold">{t.app.brand}</div>
                <div className="truncate text-[11px] text-[var(--app-fg-muted)]">
                  {t.app.tagline}
                </div>
              </div>
            ) : null}
          </Link>
          <AppButton
            size="icon"
            variant="ghost"
            onClick={toggleSidebar}
            aria-label={sidebarCollapsed ? t.nav.expandSidebar : t.nav.collapseSidebar}
          >
            {sidebarCollapsed ? (
              <ChevronRight className="h-4 w-4" />
            ) : (
              <ChevronLeft className="h-4 w-4" />
            )}
          </AppButton>
        </div>

        <nav className="flex-1 space-y-1 p-2.5">
          <NavLink
            to="/doctor"
            className={({ isActive }) =>
              cn(
                'flex items-center gap-2.5 rounded-[var(--app-radius-control)] px-2.5 py-2 text-sm font-medium transition-colors',
                isActive
                  ? 'bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                  : 'text-[var(--app-fg-muted)] hover:bg-[var(--app-surface-hover)] hover:text-[var(--app-fg)]',
              )
            }
          >
            <Activity className="h-4 w-4 shrink-0" />
            {!sidebarCollapsed ? <span className="truncate">{t.nav.doctor}</span> : null}
          </NavLink>

          <NavLink
            to={paletteHref}
            className={({ isActive }) =>
              cn(
                'flex items-center gap-2.5 rounded-[var(--app-radius-control)] px-2.5 py-2 text-sm font-medium transition-colors',
                isActive
                  ? 'bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                  : 'text-[var(--app-fg-muted)] hover:bg-[var(--app-surface-hover)] hover:text-[var(--app-fg)]',
              )
            }
          >
            <Palette className="h-4 w-4 shrink-0" />
            {!sidebarCollapsed ? <span className="truncate">{t.nav.palette}</span> : null}
          </NavLink>
        </nav>
      </aside>

      {/* Main Content Area */}
      <div className="flex min-w-0 flex-1 flex-col overflow-hidden">
        <header className="flex h-[var(--app-header-h)] shrink-0 items-center justify-between gap-3 border-b border-[var(--app-border)] bg-[var(--app-header-bg)] px-4 shadow-[var(--app-shadow-header)] backdrop-blur-sm">
          <div className="flex min-w-0 items-center gap-3">
            <Link
              to="/"
              className="flex items-center gap-2 text-sm font-semibold text-[var(--app-fg)] md:hidden"
            >
              <Cpu className="h-4 w-4 text-[var(--app-primary)]" />
              <span>{t.app.brand}</span>
            </Link>

            <AppSelect
              value={effectiveSlug}
              onValueChange={handleWorkspaceChange}
              options={workspaceOptions}
              placeholder={t.nav.noWorkspaceSelected}
              ariaLabel={t.nav.workspaceSwitcher}
              className="w-52 max-w-[44vw]"
              triggerTestId="workspace-switcher"
            />
          </div>

          <div className="flex items-center gap-2">
            <AppBadge tone={streamTone} className="hidden sm:inline-flex">
              <Radio className="h-3 w-3" />
              <span>{streamLabel}</span>
            </AppBadge>

            <AppButton
              size="sm"
              variant="secondary"
              onClick={toggleLocale}
              aria-label={t.nav.languageToggle}
            >
              <Languages className="h-3.5 w-3.5" />
              <span>{locale === 'zh-CN' ? 'EN' : 'ZH'}</span>
            </AppButton>

            <AppButton
              size="icon"
              variant="secondary"
              onClick={toggleTheme}
              aria-label={theme === 'dark' ? t.nav.themeDark : t.nav.themeLight}
            >
              {theme === 'dark' ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
            </AppButton>

            <AppButton
              size="sm"
              variant="soft"
              onClick={() => setUpdateOpen(true)}
              aria-label={t.nav.versionLabel}
              className="font-mono"
            >
              v{currentVersion.replace(/^v/, '')}
            </AppButton>
          </div>
        </header>

        <main className="min-h-0 flex-1 overflow-hidden">
          <Outlet />
        </main>
      </div>

      <UpdateDialog
        open={updateOpen}
        onOpenChange={setUpdateOpen}
        currentVersion={currentVersion}
      />
    </div>
  )
}
