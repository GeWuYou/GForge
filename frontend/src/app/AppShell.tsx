import { useEffect, useMemo } from 'react'
import { Link, NavLink, Outlet, useLocation, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AppShortcutDialog,
  AppWorkbenchShell,
  ShortcutProvider,
  ToastProvider,
  UnsavedChangesProvider,
  useMediaQuery,
  WorkbenchUiProvider,
} from '@gewuyou/gkit-ui'
import { ArrowUpCircle, Server } from 'lucide-react'
import {
  activateWorkspaceCheckout,
  checkUpdate,
  getDaemonStatus,
  getHealth,
  getWorkspaceContext,
  listJobs,
  listWorkspaces,
} from '@/api/client'
import { useRealtimeStream, WORKSPACE_SCOPED_QUERY_PREFIXES } from '@/api/useRealtimeStream'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { BrandMark } from '@/components/branding/BrandMark'
import { cn } from '@/components/cn'
import { ErrorBoundary } from '@/components/ErrorBoundary'
import { UpdateDialog } from '@/components/UpdateDialog'
import { AppearanceMenu } from '@/components/layout/AppearanceMenu'
import { CommandPalette } from '@/components/layout/CommandPalette'
import { LocaleMenu } from '@/components/layout/LocaleMenu'
import { StudioJobsDrawer, WorkspaceContextDrawer } from '@/components/layout/StudioDrawers'
import { WorkbenchTabBar } from '@/components/layout/WorkbenchTabBar'
import { WorkspaceSwitcher } from '@/components/layout/WorkspaceSwitcher'
import { useI18n } from '@/locales'
import {
  AppShellHeaderTrailing,
  GlobalStudioShortcuts,
  StoreToastBridge,
  buildStudioNavGroups,
  buildStudioRouteLinks,
  deriveStudioRouteMeta,
  safeDecodeURIComponent,
} from './AppShellExtras'
import { applyAppearanceToDocument, useAppStore } from './store'
import { useTabStore } from './tabStore'

function AppShellInner() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const location = useLocation()
  const queryClient = useQueryClient()
  const params = useParams<{ slug?: string }>()
  const showToast = useAppStore((s) => s.showToast)
  const syncRouteTab = useTabStore((s) => s.syncRouteTab)

  const theme = useAppStore((s) => s.theme)
  const accent = useAppStore((s) => s.accent)
  const sidebarCollapsed = useAppStore((s) => s.sidebarCollapsed)
  const toggleSidebar = useAppStore((s) => s.toggleSidebar)
  const activeWorkspaceSlug = useAppStore((s) => s.activeWorkspaceSlug)
  const setActiveWorkspaceSlug = useAppStore((s) => s.setActiveWorkspaceSlug)
  const updateModalOpen = useAppStore((s) => s.updateModalOpen)
  const setUpdateModalOpen = useAppStore((s) => s.setUpdateModalOpen)
  const setCommandOpen = useAppStore((s) => s.setCommandOpen)
  const shortcutDialogOpen = useAppStore((s) => s.shortcutDialogOpen)
  const setShortcutDialogOpen = useAppStore((s) => s.setShortcutDialogOpen)
  const jobsDrawerOpen = useAppStore((s) => s.jobsDrawerOpen)
  const setJobsDrawerOpen = useAppStore((s) => s.setJobsDrawerOpen)
  const contextDrawer = useAppStore((s) => s.contextDrawer)
  const setContextDrawer = useAppStore((s) => s.setContextDrawer)

  useRealtimeStream(true)

  useEffect(() => {
    applyAppearanceToDocument(theme, accent)
    if (theme !== 'system' || typeof window === 'undefined' || !window.matchMedia) return
    const media = window.matchMedia('(prefers-color-scheme: dark)')
    const onChange = () => {
      const resolved = applyAppearanceToDocument('system', useAppStore.getState().accent)
      useAppStore.setState({ resolvedTheme: resolved })
    }
    media.addEventListener?.('change', onChange)
    return () => media.removeEventListener?.('change', onChange)
  }, [theme, accent])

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
  const jobsBadgeQuery = useQuery({
    queryKey: ['jobs', 'active-badge'],
    queryFn: ({ signal }) => listJobs({ limit: 20 }, signal),
    staleTime: 10_000,
    retry: false,
  })

  const activeJobsCount = useMemo(
    () =>
      (jobsBadgeQuery.data?.jobs ?? []).filter(
        (j) => j.status === 'queued' || j.status === 'running',
      ).length,
    [jobsBadgeQuery.data?.jobs],
  )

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
      for (const prefix of WORKSPACE_SCOPED_QUERY_PREFIXES) {
        void queryClient.invalidateQueries({ queryKey: [prefix, effectiveSlug] })
      }
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const reviewSummary = workspaceContextQuery.data?.reviewSummary
  const pendingReviewCount = (reviewSummary?.pending ?? 0) + (reviewSummary?.revise ?? 0)
  const warningCount = workspaceContextQuery.data?.warnings?.length ?? 0

  useEffect(() => {
    if (params.slug && params.slug !== activeWorkspaceSlug) {
      setActiveWorkspaceSlug(params.slug)
    } else if (!activeWorkspaceSlug && workspaces[0]?.slug) {
      setActiveWorkspaceSlug(workspaces[0].slug)
    }
  }, [params.slug, activeWorkspaceSlug, workspaces, setActiveWorkspaceSlug])

  const handleWorkspaceSelect = (slug: string) => {
    setActiveWorkspaceSlug(slug)
    const encoded = encodeURIComponent(slug)
    if (location.pathname.includes('/overview')) navigate(`/w/${encoded}/overview`)
    else if (location.pathname.includes('/ui-chrome')) navigate(`/w/${encoded}/ui-chrome`)
    else if (location.pathname.includes('/sprites')) navigate(`/w/${encoded}/sprites`)
    else if (location.pathname.includes('/audio')) navigate(`/w/${encoded}/audio`)
    else if (location.pathname.includes('/portraits')) navigate(`/w/${encoded}/portraits`)
    else if (location.pathname.includes('/media-qa')) navigate(`/w/${encoded}/media-qa`)
    else if (location.pathname.includes('/tilesets')) navigate(`/w/${encoded}/tilesets`)
    else if (location.pathname.includes('/typography')) navigate(`/w/${encoded}/typography`)
    else if (location.pathname.includes('/reviews')) navigate(`/w/${encoded}/reviews`)
    else navigate(`/w/${encoded}/palette`)
  }

  const currentVersion = healthQuery.data?.version ?? daemonQuery.data?.version ?? 'dev'
  const displayVersion = currentVersion === 'dev' ? 'dev' : `v${currentVersion.replace(/^v/, '')}`
  const hasUpdate = Boolean(updateQuery.data?.updateAvailable)
  const latestTag = updateQuery.data?.latestTag
  const encodedSlug = effectiveSlug ? encodeURIComponent(effectiveSlug) : ''

  const links = useMemo(() => buildStudioRouteLinks(encodedSlug), [encodedSlug])
  const { label: currentPageLabel, domain: currentDomain } = deriveStudioRouteMeta(
    location.pathname,
    t,
  )
  const isWorkspaceRoute = location.pathname.startsWith('/w/')

  useEffect(() => {
    document.title =
      isWorkspaceRoute && activeWorkspace
        ? `${activeWorkspace.name} · ${currentPageLabel} — ${t.app.brand}`
        : `${currentPageLabel} — ${t.app.brand}`
  }, [currentPageLabel, t.app.brand, isWorkspaceRoute, activeWorkspace])

  useEffect(() => {
    const parts = location.pathname.split('/').filter(Boolean)
    const leaf = parts.length >= 4 ? safeDecodeURIComponent(parts[parts.length - 1]) : ''
    const shortTitle = leaf || currentPageLabel
    const workspaceName = isWorkspaceRoute && activeWorkspace ? activeWorkspace.name : undefined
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
    isWorkspaceRoute,
    activeWorkspace,
    effectiveSlug,
    syncRouteTab,
  ])

  const navGroups = useMemo(
    () => buildStudioNavGroups(t, links, pendingReviewCount),
    [t, links, pendingReviewCount],
  )
  const isDesktop = useMediaQuery('(min-width: 1024px)', true)
  const railCollapsed = isDesktop ? sidebarCollapsed : true
  const navLabelByPath = useMemo(() => {
    const map = new Map<string, string>()
    for (const group of navGroups) {
      for (const item of group.items) map.set(item.to, item.label)
    }
    return map
  }, [navGroups])

  const daemon = daemonQuery.data
  const daemonRunning = Boolean(daemon?.running)
  const watchedCount = daemon?.watchedWorkspaces?.length ?? 0

  const brandNode = (
    <div className="flex min-w-0 flex-1 items-center gap-2.5">
      <Link to="/" aria-label={t.app.brand} className="shrink-0">
        <BrandMark className="h-8 w-8 rounded-lg" />
      </Link>
      {!sidebarCollapsed ? (
        <div className="min-w-0 flex-1">
          <Link
            to="/"
            className="block truncate text-sm font-semibold tracking-tight text-[var(--app-fg)] no-underline hover:text-[var(--app-primary-text)]"
          >
            {t.app.brand}
          </Link>
          <button
            type="button"
            onClick={() => setUpdateModalOpen(true)}
            className="-ml-1 inline-flex max-w-full cursor-pointer items-center gap-1 rounded px-1 py-px text-[11px] text-[var(--app-fg-muted)] hover:bg-[var(--app-surface-muted)]"
          >
            <span className="sr-only">{t.update.title} </span>
            <span className="truncate font-mono">{displayVersion}</span>
            {hasUpdate && latestTag ? (
              <span className="inline-flex items-center gap-0.5 rounded-full border border-[var(--app-primary-border)] bg-[var(--app-primary-soft-strong)] px-1.5 text-[10px] font-semibold text-[var(--app-primary-text)]">
                <ArrowUpCircle className="h-2.5 w-2.5" />
                {latestTag}
              </span>
            ) : null}
          </button>
        </div>
      ) : null}
    </div>
  )

  const sidebarFooter = (
    <div className="space-y-2.5">
      <WorkspaceSwitcher
        workspaces={workspaces}
        activeSlug={effectiveSlug}
        workspaceContext={workspaceContextQuery.data}
        onSwitchCheckout={(id) => switchCheckoutMutation.mutate(id)}
        collapsed={sidebarCollapsed}
        onSelect={handleWorkspaceSelect}
        onRegister={() => navigate('/doctor?register=1')}
        onManageAll={() => navigate('/doctor')}
      />
      {!sidebarCollapsed ? (
        <div className="space-y-1.5 rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5">
          <div className="flex items-center justify-between gap-2">
            <span className="flex items-center gap-1.5 text-xs font-medium text-[var(--app-fg)]">
              <Server className="h-3.5 w-3.5 text-[var(--app-primary)]" />
              <span>{t.doctor.daemonTitle}</span>
            </span>
            <AppBadge tone={daemonRunning ? 'success' : 'warning'}>
              {daemonRunning ? t.doctor.daemonRunning : t.doctor.daemonStopped}
            </AppBadge>
          </div>
          <div className="flex items-center justify-between gap-2 text-[11px] text-[var(--app-fg-muted)]">
            <span className="font-mono">
              {watchedCount} {t.nav.watchedShort}
            </span>
            {daemon?.pid ? <span className="font-mono">#{daemon.pid}</span> : null}
          </div>
        </div>
      ) : null}
    </div>
  )

  return (
    <>
      <GlobalStudioShortcuts />
      <StoreToastBridge />

      <AppWorkbenchShell
        navGroups={navGroups}
        pathname={location.pathname}
        pageTitle={
          isWorkspaceRoute && activeWorkspace
            ? `${activeWorkspace.name} · ${currentPageLabel}`
            : currentPageLabel
        }
        brand={brandNode}
        sidebarFooter={sidebarFooter}
        headerTrailing={
          <AppShellHeaderTrailing
            effectiveSlug={effectiveSlug}
            warningCount={warningCount}
            activeJobsCount={activeJobsCount}
          />
        }
        tabStrip={<WorkbenchTabBar reviewsHref={links.reviewsHref} />}
        moreSheetFooter={
          <div className="space-y-3">
            <WorkspaceSwitcher
              workspaces={workspaces}
              activeSlug={effectiveSlug}
              workspaceContext={workspaceContextQuery.data}
              onSwitchCheckout={(id) => switchCheckoutMutation.mutate(id)}
              onSelect={handleWorkspaceSelect}
              onRegister={() => navigate('/doctor?register=1')}
              onManageAll={() => navigate('/doctor')}
              triggerTestId="mobile-workspace-switcher"
            />
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-1.5">
                <AppearanceMenu align="start" />
                <LocaleMenu />
              </div>
              <AppButton size="sm" variant="secondary" onClick={() => setUpdateModalOpen(true)}>
                <ArrowUpCircle className="h-3.5 w-3.5" />
                {displayVersion}
              </AppButton>
            </div>
          </div>
        }
        sidebarCollapsed={sidebarCollapsed}
        onToggleSidebar={toggleSidebar}
        onOpenCommandPalette={() => setCommandOpen(true)}
        commandPaletteShortcut="⌘K"
        hasMoreIndicator={hasUpdate}
        renderLink={({ to, active, className, ariaCurrent, onClick, children }) => (
          <NavLink
            to={to}
            aria-current={ariaCurrent}
            aria-label={railCollapsed ? navLabelByPath.get(to) : undefined}
            data-active={active ? 'true' : 'false'}
            onClick={onClick}
            className={cn(className)}
          >
            {children}
          </NavLink>
        )}
        mainClassName="flex h-full min-h-0 flex-1 flex-col overflow-hidden"
      >
        <div className="flex h-full min-h-0 flex-1 flex-col overflow-hidden">
          <ErrorBoundary
            title={t.errorBoundary.title}
            retryLabel={t.errorBoundary.retry}
            resetKey={location.pathname}
          >
            <Outlet />
          </ErrorBoundary>
        </div>
      </AppWorkbenchShell>

      <CommandPalette workspaces={workspaces} activeSlug={effectiveSlug} {...links} />

      <UpdateDialog
        open={updateModalOpen}
        onOpenChange={setUpdateModalOpen}
        currentVersion={currentVersion}
        gitCommit={healthQuery.data?.gitCommit ?? daemonQuery.data?.gitCommit}
      />

      <StudioJobsDrawer
        open={jobsDrawerOpen}
        onOpenChange={setJobsDrawerOpen}
        workspaceSlug={effectiveSlug || undefined}
      />

      <WorkspaceContextDrawer
        kind={contextDrawer}
        onClose={() => setContextDrawer(null)}
        context={workspaceContextQuery.data}
      />

      <AppShortcutDialog
        open={shortcutDialogOpen}
        onOpenChange={setShortcutDialogOpen}
        title={t.p1.shortcutsTitle}
      />
    </>
  )
}

export function AppShell() {
  const { locale } = useI18n()
  const workbenchMessages = useMemo(
    () => ({
      shell: {
        commandSearch: locale === 'zh-CN' ? '命令面板 ⌘K' : 'Command palette ⌘K',
      },
    }),
    [locale],
  )
  return (
    <WorkbenchUiProvider locale={locale} messages={workbenchMessages} storagePrefix="gforge">
      <ShortcutProvider>
        <UnsavedChangesProvider warnOnBeforeUnload>
          <ToastProvider renderToaster>
            <AppShellInner />
          </ToastProvider>
        </UnsavedChangesProvider>
      </ShortcutProvider>
    </WorkbenchUiProvider>
  )
}
