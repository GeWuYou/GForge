import { useEffect, useMemo, useState } from 'react'
import * as Tooltip from '@radix-ui/react-tooltip'
import { Outlet, useLocation, useNavigate, useParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { checkUpdate, getDaemonStatus, getHealth, listWorkspaces } from '@/api/client'
import { useRealtimeStream } from '@/api/useRealtimeStream'
import { ToastBanner } from '@/components/ToastBanner'
import { UpdateDialog } from '@/components/UpdateDialog'
import { AppShellHeader } from '@/components/layout/AppShellHeader'
import { AppShellMobileBottomNav } from '@/components/layout/AppShellMobileBottomNav'
import { AppShellMobileDrawer } from '@/components/layout/AppShellMobileDrawer'
import { AppShellSidebar } from '@/components/layout/AppShellSidebar'
import { CommandPalette } from '@/components/layout/CommandPalette'
import { useMediaQuery } from '@/components/useMediaQuery'
import { useI18n } from '@/locales'
import { useAppStore } from './store'

export function AppShell() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const location = useLocation()
  const params = useParams<{ slug?: string }>()

  const sidebarCollapsed = useAppStore((s) => s.sidebarCollapsed)
  const toggleSidebar = useAppStore((s) => s.toggleSidebar)
  const activeWorkspaceSlug = useAppStore((s) => s.activeWorkspaceSlug)
  const setActiveWorkspaceSlug = useAppStore((s) => s.setActiveWorkspaceSlug)
  const updateModalOpen = useAppStore((s) => s.updateModalOpen)
  const setUpdateModalOpen = useAppStore((s) => s.setUpdateModalOpen)
  const setCommandOpen = useAppStore((s) => s.setCommandOpen)
  const toast = useAppStore((s) => s.toast)
  const clearToast = useAppStore((s) => s.clearToast)

  const [mobileMenuOpen, setMobileMenuOpen] = useState(false)
  const isDesktop = useMediaQuery('(min-width: 1024px)', true)
  const isWideDesktop = useMediaQuery('(min-width: 1440px)', true)
  const isLabRoute = location.pathname.startsWith('/w/')
  const [labSidebarOverride, setLabSidebarOverride] = useState<boolean | null>(null)

  useEffect(() => {
    setLabSidebarOverride(null)
  }, [isLabRoute, isWideDesktop])

  useRealtimeStream(true)

  // Cmd/Ctrl + K shortcut for Command Palette
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        setCommandOpen(true)
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [setCommandOpen])

  const workspacesQuery = useQuery({
    queryKey: ['workspaces'],
    queryFn: ({ signal }) => listWorkspaces(signal),
  })

  const healthQuery = useQuery({
    queryKey: ['health'],
    queryFn: ({ signal }) => getHealth(signal),
    retry: false,
  })

  const daemonQuery = useQuery({
    queryKey: ['daemon'],
    queryFn: ({ signal }) => getDaemonStatus(signal),
    retry: false,
  })

  const updateQuery = useQuery({
    queryKey: ['update', 'stable'],
    queryFn: ({ signal }) => checkUpdate('stable', signal),
    staleTime: 5 * 60_000,
    refetchInterval: 15 * 60_000,
    retry: false,
  })

  const workspaces = useMemo(
    () => workspacesQuery.data?.workspaces ?? [],
    [workspacesQuery.data?.workspaces],
  )
  const effectiveSlug = params.slug ?? activeWorkspaceSlug ?? workspaces[0]?.slug ?? ''
  const activeWorkspace = useMemo(
    () => workspaces.find((ws) => ws.slug === effectiveSlug) ?? null,
    [workspaces, effectiveSlug],
  )

  useEffect(() => {
    if (params.slug && params.slug !== activeWorkspaceSlug) {
      setActiveWorkspaceSlug(params.slug)
    } else if (!activeWorkspaceSlug && workspaces[0]?.slug) {
      setActiveWorkspaceSlug(workspaces[0].slug)
    }
  }, [params.slug, activeWorkspaceSlug, workspaces, setActiveWorkspaceSlug])

  const effectiveSidebarCollapsed = !isDesktop
    ? true
    : !isWideDesktop && isLabRoute
      ? (labSidebarOverride ?? true)
      : sidebarCollapsed

  const handleToggleSidebar = () => {
    if (isDesktop && !isWideDesktop && isLabRoute) {
      setLabSidebarOverride((prev) => !(prev ?? true))
    } else {
      toggleSidebar()
    }
  }

  const handleWorkspaceSelect = (slug: string) => {
    setActiveWorkspaceSlug(slug)
    navigate(`/w/${encodeURIComponent(slug)}/palette`)
  }

  const handleRegisterWorkspace = () => {
    navigate('/doctor?register=1')
  }

  const handleManageWorkspaces = () => {
    navigate('/doctor')
  }

  const currentVersion = healthQuery.data?.version ?? daemonQuery.data?.version ?? 'dev'
  const displayVersion = currentVersion === 'dev' ? 'dev' : `v${currentVersion.replace(/^v/, '')}`
  const hasUpdate = Boolean(updateQuery.data?.updateAvailable)
  const latestTag = updateQuery.data?.latestTag
  const paletteHref = effectiveSlug ? `/w/${encodeURIComponent(effectiveSlug)}/palette` : '/doctor'
  const currentPageLabel = isLabRoute ? t.nav.palette : t.nav.doctor

  useEffect(() => {
    document.title =
      isLabRoute && activeWorkspace
        ? `${activeWorkspace.name} · ${currentPageLabel} — ${t.app.brand}`
        : `${currentPageLabel} — ${t.app.brand}`
  }, [currentPageLabel, t.app.brand, isLabRoute, activeWorkspace])

  return (
    <Tooltip.Provider delayDuration={200}>
      <div className="app-canvas-bg flex h-dvh w-full overflow-hidden text-[var(--app-fg)]">
        <AppShellSidebar
          collapsed={effectiveSidebarCollapsed}
          pathname={location.pathname}
          paletteHref={paletteHref}
          workspaces={workspaces}
          activeSlug={effectiveSlug}
          onWorkspaceSelect={handleWorkspaceSelect}
          onRegisterWorkspace={handleRegisterWorkspace}
          onManageWorkspaces={handleManageWorkspaces}
          displayVersion={displayVersion}
          hasUpdate={hasUpdate}
          latestTag={latestTag}
          daemon={daemonQuery.data}
          onOpenUpdateModal={() => setUpdateModalOpen(true)}
        />

        <div className="flex min-w-0 flex-1 flex-col overflow-hidden">
          <AppShellHeader
            currentPageLabel={currentPageLabel}
            isLabRoute={isLabRoute}
            activeWorkspace={activeWorkspace}
            sidebarCollapsed={effectiveSidebarCollapsed}
            onToggleSidebar={handleToggleSidebar}
            onOpenMobileMenu={() => setMobileMenuOpen(true)}
            onOpenCommandPalette={() => setCommandOpen(true)}
          />

          <main className="min-h-0 flex-1 overflow-hidden">
            <Outlet />
          </main>

          <AppShellMobileBottomNav
            pathname={location.pathname}
            paletteHref={paletteHref}
            hasUpdate={hasUpdate}
            onOpenMore={() => setMobileMenuOpen(true)}
          />
        </div>

        <AppShellMobileDrawer
          open={mobileMenuOpen}
          onOpenChange={setMobileMenuOpen}
          pathname={location.pathname}
          paletteHref={paletteHref}
          workspaces={workspaces}
          activeSlug={effectiveSlug}
          onWorkspaceSelect={handleWorkspaceSelect}
          onRegisterWorkspace={handleRegisterWorkspace}
          onManageWorkspaces={handleManageWorkspaces}
          displayVersion={displayVersion}
          hasUpdate={hasUpdate}
          latestTag={latestTag}
          onOpenUpdateModal={() => setUpdateModalOpen(true)}
        />

        <CommandPalette workspaces={workspaces} paletteHref={paletteHref} />

        <UpdateDialog
          open={updateModalOpen}
          onOpenChange={setUpdateModalOpen}
          currentVersion={currentVersion}
          gitCommit={healthQuery.data?.gitCommit ?? daemonQuery.data?.gitCommit}
        />

        <ToastBanner toast={toast} onDismiss={clearToast} />
      </div>
    </Tooltip.Provider>
  )
}
