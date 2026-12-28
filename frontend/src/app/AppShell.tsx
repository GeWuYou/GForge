import { useEffect, useMemo, useState } from 'react'
import { TooltipProvider, WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { Outlet, useLocation, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  activateWorkspaceCheckout,
  checkUpdate,
  getDaemonStatus,
  getHealth,
  getWorkspaceContext,
  listWorkspaces,
} from '@/api/client'
import { useRealtimeStream } from '@/api/useRealtimeStream'
import { ErrorBoundary } from '@/components/ErrorBoundary'
import { ToastBanner } from '@/components/ToastBanner'
import { UpdateDialog } from '@/components/UpdateDialog'
import { AppShellHeader } from '@/components/layout/AppShellHeader'
import { AppShellMobileBottomNav } from '@/components/layout/AppShellMobileBottomNav'
import { AppShellMobileDrawer } from '@/components/layout/AppShellMobileDrawer'
import { AppShellSidebar } from '@/components/layout/AppShellSidebar'
import { CommandPalette } from '@/components/layout/CommandPalette'
import { WorkbenchTabBar } from '@/components/layout/WorkbenchTabBar'
import { useMediaQuery } from '@/components/useMediaQuery'
import { useI18n } from '@/locales'
import { useAppStore } from './store'
import { useTabStore, type WorkbenchTab } from './tabStore'

export function AppShell() {
  const { locale, t } = useI18n()
  const navigate = useNavigate()
  const location = useLocation()
  const queryClient = useQueryClient()
  const params = useParams<{ slug?: string }>()
  const showToast = useAppStore((s) => s.showToast)
  const syncRouteTab = useTabStore((s) => s.syncRouteTab)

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

  const workspaceContextQuery = useQuery({
    queryKey: ['workspace-context', effectiveSlug],
    queryFn: ({ signal }) => getWorkspaceContext(effectiveSlug, undefined, signal),
    enabled: Boolean(effectiveSlug),
    retry: false,
  })

  const switchCheckoutMutation = useMutation({
    mutationFn: (checkoutId: string) => activateWorkspaceCheckout(effectiveSlug, checkoutId),
    onSuccess: () => {
      showToast('success', t.contextMeta.switchedCheckout)
      void queryClient.invalidateQueries({ queryKey: ['workspaces'] })
      void queryClient.invalidateQueries({ queryKey: ['workspace-context', effectiveSlug] })
      void queryClient.invalidateQueries({ queryKey: ['observed', effectiveSlug] })
      void queryClient.invalidateQueries({ queryKey: ['reviews', effectiveSlug] })
      void queryClient.invalidateQueries({ queryKey: ['review-summary', effectiveSlug] })
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const reviewSummary = workspaceContextQuery.data?.reviewSummary
  const pendingReviewCount = (reviewSummary?.pending ?? 0) + (reviewSummary?.revise ?? 0)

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
    const encoded = encodeURIComponent(slug)
    if (location.pathname.includes('/ui-chrome')) {
      navigate(`/w/${encoded}/ui-chrome`)
    } else if (location.pathname.includes('/sprites')) {
      navigate(`/w/${encoded}/sprites`)
    } else if (location.pathname.includes('/audio')) {
      navigate(`/w/${encoded}/audio`)
    } else if (location.pathname.includes('/portraits')) {
      navigate(`/w/${encoded}/portraits`)
    } else if (location.pathname.includes('/media-qa')) {
      navigate(`/w/${encoded}/media-qa`)
    } else if (location.pathname.includes('/reviews')) {
      navigate(`/w/${encoded}/reviews`)
    } else {
      navigate(`/w/${encoded}/palette`)
    }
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
  const encodedSlug = effectiveSlug ? encodeURIComponent(effectiveSlug) : ''
  const paletteHref = encodedSlug ? `/w/${encodedSlug}/palette` : '/doctor'
  const uiChromeHref = encodedSlug ? `/w/${encodedSlug}/ui-chrome` : '/doctor'
  const spriteHref = encodedSlug ? `/w/${encodedSlug}/sprites` : '/doctor'
  const audioHref = encodedSlug ? `/w/${encodedSlug}/audio` : '/doctor'
  const portraitHref = encodedSlug ? `/w/${encodedSlug}/portraits` : '/doctor'
  const mediaQaHref = encodedSlug ? `/w/${encodedSlug}/media-qa` : '/doctor'
  const reviewsHref = encodedSlug ? `/w/${encodedSlug}/reviews` : '/doctor'

  const currentPageLabel = location.pathname.includes('/ui-chrome')
    ? t.nav.uiChrome
    : location.pathname.includes('/sprites')
      ? t.nav.sprites
      : location.pathname.includes('/audio')
        ? t.nav.audio
        : location.pathname.includes('/portraits')
          ? t.nav.portraits
          : location.pathname.includes('/media-qa')
            ? t.nav.mediaQa
            : location.pathname.includes('/reviews')
              ? t.nav.reviews
              : location.pathname.includes('/palette')
                ? t.nav.palette
                : t.nav.doctor

  const currentDomain: WorkbenchTab['domain'] = location.pathname.includes('/ui-chrome')
    ? 'uichrome'
    : location.pathname.includes('/sprites')
      ? 'sprite'
      : location.pathname.includes('/audio')
        ? 'audio'
        : location.pathname.includes('/portraits')
          ? 'portrait'
          : location.pathname.includes('/media-qa')
            ? 'mediaqa'
            : location.pathname.includes('/reviews')
              ? 'reviews'
              : location.pathname.includes('/palette')
                ? 'palette'
                : 'doctor'

  useEffect(() => {
    document.title =
      isLabRoute && activeWorkspace
        ? `${activeWorkspace.name} · ${currentPageLabel} — ${t.app.brand}`
        : `${currentPageLabel} — ${t.app.brand}`
  }, [currentPageLabel, t.app.brand, isLabRoute, activeWorkspace])

  useEffect(() => {
    const parts = location.pathname.split('/').filter(Boolean)
    const leaf = parts.length >= 4 ? decodeURIComponent(parts[parts.length - 1]) : ''
    const shortTitle = leaf || currentPageLabel
    const workspaceName = isLabRoute && activeWorkspace ? activeWorkspace.name : undefined
    const tabTitle = workspaceName
      ? leaf
        ? `${workspaceName}: ${leaf}`
        : `${workspaceName} · ${currentPageLabel}`
      : currentPageLabel
    syncRouteTab(location.pathname, tabTitle, effectiveSlug || undefined, currentDomain, {
      shortTitle,
      workspaceName,
    })
  }, [
    location.pathname,
    currentPageLabel,
    currentDomain,
    isLabRoute,
    activeWorkspace,
    effectiveSlug,
    syncRouteTab,
  ])

  return (
    <WorkbenchUiProvider locale={locale}>
      <TooltipProvider delayDuration={200}>
        <div className="app-canvas-bg flex h-dvh w-full overflow-hidden text-[var(--app-fg)]">
          <AppShellSidebar
            collapsed={effectiveSidebarCollapsed}
            pathname={location.pathname}
            paletteHref={paletteHref}
            uiChromeHref={uiChromeHref}
            spriteHref={spriteHref}
            audioHref={audioHref}
            portraitHref={portraitHref}
            mediaQaHref={mediaQaHref}
            reviewsHref={reviewsHref}
            pendingReviewCount={pendingReviewCount}
            workspaces={workspaces}
            activeSlug={effectiveSlug}
            workspaceContext={workspaceContextQuery.data}
            onSwitchCheckout={(id) => switchCheckoutMutation.mutate(id)}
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

            <WorkbenchTabBar reviewsHref={reviewsHref} />

            <main className="min-h-0 flex-1 overflow-hidden">
              <ErrorBoundary
                title={t.errorBoundary.title}
                retryLabel={t.errorBoundary.retry}
                resetKey={location.pathname}
              >
                <Outlet />
              </ErrorBoundary>
            </main>

            <AppShellMobileBottomNav
              pathname={location.pathname}
              paletteHref={paletteHref}
              spriteHref={spriteHref}
              reviewsHref={reviewsHref}
              hasUpdate={hasUpdate}
              pendingReviewCount={pendingReviewCount}
              onOpenMore={() => setMobileMenuOpen(true)}
            />
          </div>

          <AppShellMobileDrawer
            open={mobileMenuOpen}
            onOpenChange={setMobileMenuOpen}
            pathname={location.pathname}
            paletteHref={paletteHref}
            uiChromeHref={uiChromeHref}
            spriteHref={spriteHref}
            audioHref={audioHref}
            portraitHref={portraitHref}
            mediaQaHref={mediaQaHref}
            reviewsHref={reviewsHref}
            pendingReviewCount={pendingReviewCount}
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

          <CommandPalette
            workspaces={workspaces}
            activeSlug={effectiveSlug}
            paletteHref={paletteHref}
            uiChromeHref={uiChromeHref}
            spriteHref={spriteHref}
            audioHref={audioHref}
            portraitHref={portraitHref}
            mediaQaHref={mediaQaHref}
            reviewsHref={reviewsHref}
          />

          <UpdateDialog
            open={updateModalOpen}
            onOpenChange={setUpdateModalOpen}
            currentVersion={currentVersion}
            gitCommit={healthQuery.data?.gitCommit ?? daemonQuery.data?.gitCommit}
          />

          <ToastBanner toast={toast} onDismiss={clearToast} />
        </div>
      </TooltipProvider>
    </WorkbenchUiProvider>
  )
}
