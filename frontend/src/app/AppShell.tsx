import { useEffect, useMemo, useState } from 'react'
import { Outlet, useLocation, useNavigate, useParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { checkUpdate, getDaemonStatus, getHealth, listWorkspaces } from '@/api/client'
import { useRealtimeStream } from '@/api/useRealtimeStream'
import type { SelectOption } from '@/components/AppSelect'
import { ToastBanner } from '@/components/ToastBanner'
import { UpdateDialog } from '@/components/UpdateDialog'
import { AppShellHeader } from '@/components/layout/AppShellHeader'
import { AppShellMobileDrawer } from '@/components/layout/AppShellMobileDrawer'
import { AppShellSidebar } from '@/components/layout/AppShellSidebar'
import { CommandPalette } from '@/components/layout/CommandPalette'
import { useI18n } from '@/locales'
import { useAppStore } from './store'

const REGISTER_ACTION_VALUE = '__register__'

export function AppShell() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const location = useLocation()
  const params = useParams<{ slug?: string }>()

  const sidebarCollapsed = useAppStore((s) => s.sidebarCollapsed)
  const activeWorkspaceSlug = useAppStore((s) => s.activeWorkspaceSlug)
  const setActiveWorkspaceSlug = useAppStore((s) => s.setActiveWorkspaceSlug)
  const updateModalOpen = useAppStore((s) => s.updateModalOpen)
  const setUpdateModalOpen = useAppStore((s) => s.setUpdateModalOpen)
  const setCommandOpen = useAppStore((s) => s.setCommandOpen)
  const toast = useAppStore((s) => s.toast)
  const clearToast = useAppStore((s) => s.clearToast)

  const [mobileMenuOpen, setMobileMenuOpen] = useState(false)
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

  useEffect(() => {
    if (params.slug && params.slug !== activeWorkspaceSlug) {
      setActiveWorkspaceSlug(params.slug)
    } else if (!activeWorkspaceSlug && workspaces[0]?.slug) {
      setActiveWorkspaceSlug(workspaces[0].slug)
    }
  }, [params.slug, activeWorkspaceSlug, workspaces, setActiveWorkspaceSlug])

  const workspaceOptions: SelectOption[] = useMemo(
    () => [
      ...workspaces.map((ws) => ({
        value: ws.slug,
        label: ws.name,
        hint: ws.engine,
      })),
      {
        value: REGISTER_ACTION_VALUE,
        label: t.nav.registerWorkspaceShortcut,
      },
    ],
    [workspaces, t.nav.registerWorkspaceShortcut],
  )

  const handleWorkspaceChange = (value: string) => {
    if (value === REGISTER_ACTION_VALUE) {
      navigate('/doctor')
      return
    }
    setActiveWorkspaceSlug(value)
    navigate(`/w/${encodeURIComponent(value)}/palette`)
  }

  const currentVersion = healthQuery.data?.version ?? daemonQuery.data?.version ?? 'dev'
  const displayVersion = currentVersion === 'dev' ? 'dev' : `v${currentVersion.replace(/^v/, '')}`
  const hasUpdate = Boolean(updateQuery.data?.updateAvailable)
  const latestTag = updateQuery.data?.latestTag
  const paletteHref = effectiveSlug ? `/w/${encodeURIComponent(effectiveSlug)}/palette` : '/doctor'
  const currentPageLabel = location.pathname.startsWith('/w/') ? t.nav.palette : t.nav.doctor

  useEffect(() => {
    const activeWs = workspaces.find((ws) => ws.slug === effectiveSlug)
    document.title =
      location.pathname.startsWith('/w/') && activeWs
        ? `${activeWs.name} · ${currentPageLabel} — ${t.app.brand}`
        : `${currentPageLabel} — ${t.app.brand}`
  }, [currentPageLabel, t.app.brand, location.pathname, workspaces, effectiveSlug])

  return (
    <div className="app-canvas-bg flex h-full w-full overflow-hidden text-[var(--app-fg)]">
      <AppShellSidebar
        collapsed={sidebarCollapsed}
        pathname={location.pathname}
        paletteHref={paletteHref}
        displayVersion={displayVersion}
        hasUpdate={hasUpdate}
        latestTag={latestTag}
        daemon={daemonQuery.data}
        onOpenUpdateModal={() => setUpdateModalOpen(true)}
      />

      <div className="flex min-w-0 flex-1 flex-col overflow-hidden">
        <AppShellHeader
          currentPageLabel={currentPageLabel}
          effectiveSlug={effectiveSlug}
          workspaceOptions={workspaceOptions}
          onWorkspaceChange={handleWorkspaceChange}
          onOpenMobileMenu={() => setMobileMenuOpen(true)}
          onOpenCommandPalette={() => setCommandOpen(true)}
        />

        <main className="min-h-0 flex-1 overflow-hidden">
          <Outlet />
        </main>
      </div>

      <AppShellMobileDrawer
        open={mobileMenuOpen}
        onOpenChange={setMobileMenuOpen}
        pathname={location.pathname}
        paletteHref={paletteHref}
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
  )
}
