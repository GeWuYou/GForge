import { formatApiError } from '@/api/formatError'
import { useEffect, useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AppErrorFeedback,
  AppResponsivePage,
  AppStatCard,
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  ConfirmDialog,
  EmptyState,
  PageHeader,
  Tooltip,
  useCopyWithFeedback,
} from '@gewuyou/gkit-ui'
import {
  Check,
  Copy,
  ExternalLink,
  FolderGit2,
  Palette,
  Plus,
  RefreshCw,
  Server,
  Trash2,
} from 'lucide-react'
import {
  deleteWorkspace,
  getDaemonStatus,
  getDoctorReport,
  getWorkspaceContext,
  listDeliveries,
  listWorkspaces,
  type WorkspaceListResponse,
  type WorkspaceSummary,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { useTabStore } from '@/app/tabStore'
import { StorageStatusCard } from '@/components/StorageStatusCard'
import { useI18n } from '@/locales'
import { DoctorToolsSection } from './DoctorToolsSection'
import { RegisterWorkspaceModal } from './RegisterWorkspaceModal'

function routePathFromUrl(studioUrl: string): string {
  try {
    const parsed = new URL(studioUrl)
    return parsed.pathname + parsed.search
  } catch {
    return studioUrl.startsWith('/') ? studioUrl : '/doctor'
  }
}

export function DoctorPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const activeWorkspaceSlug = useAppStore((s) => s.activeWorkspaceSlug)
  const setActiveWorkspaceSlug = useAppStore((s) => s.setActiveWorkspaceSlug)
  const showToast = useAppStore((s) => s.showToast)
  const openTab = useTabStore((s) => s.openTab)
  const [searchParams, setSearchParams] = useSearchParams()
  const [registerOpen, setRegisterOpen] = useState(false)
  const [pendingDelete, setPendingDelete] = useState<WorkspaceSummary | null>(null)
  const [reprobing, setReprobing] = useState(false)
  const { copiedKey, copy } = useCopyWithFeedback()

  useEffect(() => {
    if (searchParams.get('register') === '1') {
      setRegisterOpen(true)
      const next = new URLSearchParams(searchParams)
      next.delete('register')
      setSearchParams(next, { replace: true })
    }
  }, [searchParams, setSearchParams])

  const daemonQuery = useQuery({
    queryKey: ['daemon'],
    queryFn: ({ signal }) => getDaemonStatus(signal),
  })

  const workspacesQuery = useQuery({
    queryKey: ['workspaces'],
    queryFn: ({ signal }) => listWorkspaces(signal),
  })

  const deliveriesQuery = useQuery({
    queryKey: ['deliveries'],
    queryFn: ({ signal }) => listDeliveries({ limit: 12 }, signal),
  })

  const doctorQuery = useQuery({
    queryKey: ['doctor'],
    queryFn: ({ signal }) => getDoctorReport(undefined, signal),
  })

  const activeWsSlug = activeWorkspaceSlug || workspacesQuery.data?.workspaces[0]?.slug || ''
  const workspaceContextQuery = useQuery({
    queryKey: ['workspace-context', activeWsSlug],
    queryFn: ({ signal }) => getWorkspaceContext(activeWsSlug, undefined, signal),
    enabled: Boolean(activeWsSlug),
    retry: false,
  })

  const deleteMutation = useMutation({
    mutationFn: (slug: string) => deleteWorkspace(slug),
    onSuccess: (_data, removedSlug) => {
      queryClient.setQueryData<WorkspaceListResponse>(['workspaces'], (prev) => {
        if (!prev) return prev
        const remaining = prev.workspaces.filter((w) => w.slug !== removedSlug)
        if (activeWorkspaceSlug === removedSlug) {
          setActiveWorkspaceSlug(remaining[0]?.slug ?? null)
        }
        return { ...prev, workspaces: remaining }
      })
      setPendingDelete(null)
      void queryClient.invalidateQueries({ queryKey: ['workspaces'] })
      void queryClient.invalidateQueries({ queryKey: ['daemon'] })
      showToast('info', t.doctor.workspaceRemovedToast)
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const handleCopyLink = async (id: string, url: string) => {
    const ok = await copy(url, id)
    if (ok) showToast('success', t.app.copied)
  }

  const handleReprobeAll = async () => {
    setReprobing(true)
    try {
      await Promise.all([
        daemonQuery.refetch(),
        doctorQuery.refetch(),
        workspacesQuery.refetch(),
        deliveriesQuery.refetch(),
      ])
      showToast('success', t.p1.doctorReprobedToast)
    } finally {
      setReprobing(false)
    }
  }

  const daemon = daemonQuery.data
  const workspaces = workspacesQuery.data?.workspaces ?? []
  const deliveries = deliveriesQuery.data?.deliveries ?? []
  const tools = doctorQuery.data?.tools ?? []
  const plugins = doctorQuery.data?.plugins ?? []

  return (
    <>
      <AppResponsivePage
        measure="wide"
        header={<PageHeader title={t.doctor.title} description={t.doctor.subtitle} />}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Button
              variant="secondary"
              disabled={reprobing}
              onClick={() => void handleReprobeAll()}
            >
              <RefreshCw className={`h-4 w-4 ${reprobing ? 'animate-spin' : ''}`} />
              {reprobing ? t.p1.doctorReprobing : t.p1.doctorReprobeAll}
            </Button>
            <Button variant="default" onClick={() => setRegisterOpen(true)}>
              <Plus className="h-4 w-4" />
              {t.doctor.registerWorkspace}
            </Button>
          </div>
        }
      >
        {workspacesQuery.isError || doctorQuery.isError ? (
          <AppErrorFeedback
            tone="error"
            title={t.errorBoundary.queryFailed}
            message={formatApiError(
              workspacesQuery.error ?? doctorQuery.error,
              t.errorBoundary.queryFailed,
            )}
            retryLabel={t.errorBoundary.queryRetry}
            onRetry={() => {
              void workspacesQuery.refetch()
              void doctorQuery.refetch()
            }}
          />
        ) : null}

        {/* Daemon Status */}
        <Card>
          <CardHeader>
            <div className="flex items-center gap-2">
              <Server className="h-4 w-4 text-[var(--app-primary)]" />
              <CardTitle as="h2">{t.doctor.daemonTitle}</CardTitle>
              {daemon?.managedBy ? (
                <Badge variant={daemon.managedBy === 'systemd' ? 'primary' : 'neutral'}>
                  {daemon.managedBy === 'systemd'
                    ? t.doctor.daemonManagedSystemd
                    : t.doctor.daemonManagedLocal}
                </Badge>
              ) : null}
            </div>
            <Badge variant={daemon?.running ? 'success' : 'warning'}>
              {daemon?.running ? t.doctor.daemonRunning : t.doctor.daemonStopped}
            </Badge>
          </CardHeader>
          <CardContent>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
              <AppStatCard label={t.doctor.daemonPid} value={daemon?.pid ?? '—'} mono />
              <AppStatCard label={t.doctor.daemonUrl} value={daemon?.url ?? '—'} mono />
              <AppStatCard
                label={t.doctor.daemonWatched}
                value={daemon ? daemon.watchedWorkspaces.length : '—'}
                mono
              />
              <AppStatCard
                label={t.doctor.daemonVersion}
                value={daemon?.version ?? doctorQuery.data?.version ?? '—'}
                hint={
                  daemon?.gitCommit && daemon.gitCommit !== 'unknown'
                    ? daemon.gitCommit.slice(0, 7)
                    : undefined
                }
                mono
              />
              <AppStatCard label={t.doctor.daemonDataDir} value={daemon?.dataDir ?? '—'} mono />
              <AppStatCard label={t.doctor.daemonStateDir} value={daemon?.stateDir ?? '—'} mono />
            </div>
          </CardContent>
        </Card>

        {/* Workspaces & Deliveries */}
        <div className="grid grid-cols-1 items-start gap-5 lg:grid-cols-2">
          <Card>
            <CardHeader>
              <div className="flex items-center gap-2">
                <FolderGit2 className="h-4 w-4 text-[var(--app-primary)]" />
                <CardTitle as="h2">{t.doctor.workspacesTitle}</CardTitle>
              </div>
              <Badge variant="neutral">{workspaces.length}</Badge>
            </CardHeader>
            <CardContent className="space-y-2.5">
              {workspaces.length === 0 ? (
                <EmptyState
                  size="sm"
                  icon={FolderGit2}
                  title={t.doctor.workspacesEmpty}
                  action={
                    <Button size="sm" variant="soft" onClick={() => setRegisterOpen(true)}>
                      <Plus className="h-3.5 w-3.5" />
                      {t.doctor.registerWorkspace}
                    </Button>
                  }
                />
              ) : (
                workspaces.map((ws) => (
                  <div
                    key={ws.slug}
                    className="flex flex-wrap items-center justify-between gap-3 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3"
                  >
                    <div className="min-w-0 flex-1 space-y-1">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="max-w-full truncate text-sm font-semibold text-[var(--app-fg)]">
                          {ws.name}
                        </span>
                        <Badge variant="info">{ws.engine}</Badge>
                        <Badge variant="neutral">
                          {ws.paletteCount} {t.doctor.workspacePalettes}
                        </Badge>
                      </div>
                      <div className="truncate font-mono text-xs text-[var(--app-fg-muted)]">
                        {ws.path}
                      </div>
                    </div>
                    <div className="flex shrink-0 items-center gap-1.5">
                      <Button
                        size="sm"
                        variant="soft"
                        asChild
                        onClick={() => setActiveWorkspaceSlug(ws.slug)}
                      >
                        <Link to={`/w/${encodeURIComponent(ws.slug)}/palette`}>
                          <Palette className="h-3.5 w-3.5" />
                          {t.doctor.openPaletteLab}
                        </Link>
                      </Button>
                      <Tooltip content={`${t.doctor.unregister} ${ws.name}`} side="top">
                        <Button
                          size="icon"
                          variant="ghost"
                          aria-label={`${t.doctor.unregister} ${ws.name}`}
                          onClick={() => setPendingDelete(ws)}
                          disabled={deleteMutation.isPending}
                        >
                          <Trash2 className="h-3.5 w-3.5 text-[var(--app-danger)]" />
                        </Button>
                      </Tooltip>
                    </div>
                  </div>
                ))
              )}
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <div className="flex items-center gap-2">
                <ExternalLink className="h-4 w-4 text-[var(--app-primary)]" />
                <CardTitle as="h2">{t.doctor.deliveriesTitle}</CardTitle>
              </div>
              <Badge variant="neutral">{deliveries.length}</Badge>
            </CardHeader>
            <CardContent className="space-y-2.5">
              {deliveries.length === 0 ? (
                <EmptyState size="sm" icon={ExternalLink} title={t.doctor.deliveriesEmpty} />
              ) : (
                deliveries.map((item) => (
                  <div
                    key={item.id}
                    className="space-y-2 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3"
                  >
                    <div className="min-w-0 space-y-1">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="text-sm font-medium break-words text-[var(--app-fg)]">
                          {item.title}
                        </span>
                        <Badge variant="primary">{item.domain}</Badge>
                        <Badge variant="neutral" truncate className="max-w-[200px]">
                          {item.targetId}
                        </Badge>
                        {item.artifactPaths && item.artifactPaths.length > 0 ? (
                          <Badge variant="info">
                            {item.artifactPaths.length} {t.doctor.deliveryArtifacts}
                          </Badge>
                        ) : null}
                      </div>
                      {item.summary ? (
                        <p className="text-xs leading-relaxed text-[var(--app-fg-muted)]">
                          {item.summary}
                        </p>
                      ) : null}
                    </div>
                    <div className="flex flex-wrap items-center justify-end gap-1.5 border-t border-[var(--app-border)] pt-2">
                      <Button
                        size="sm"
                        variant="secondary"
                        onClick={() => void handleCopyLink(item.id, item.studioUrl)}
                      >
                        {copiedKey === item.id ? (
                          <Check className="h-3.5 w-3.5 text-[var(--app-success)]" />
                        ) : (
                          <Copy className="h-3.5 w-3.5" />
                        )}
                        {copiedKey === item.id ? t.app.copied : t.doctor.deliveryCopy}
                      </Button>
                      <Button
                        size="sm"
                        variant="soft"
                        onClick={() => {
                          const targetPath = routePathFromUrl(item.studioUrl)
                          openTab({
                            path: targetPath,
                            title: item.title,
                            workspaceSlug: item.workspaceSlug,
                          })
                          navigate(targetPath)
                        }}
                      >
                        <ExternalLink className="h-3.5 w-3.5" />
                        {t.doctor.deliveryOpen}
                      </Button>
                    </div>
                  </div>
                ))
              )}
            </CardContent>
          </Card>
        </div>

        <StorageStatusCard
          reviewStoreUri={workspaceContextQuery.data?.reviewStoreUri}
          previewStoreUri={workspaceContextQuery.data?.previewStoreUri}
          workspaceName={workspaceContextQuery.data?.name}
        />

        <DoctorToolsSection
          tools={tools}
          plugins={plugins}
          workspaceSlug={activeWsSlug || undefined}
        />
      </AppResponsivePage>

      <RegisterWorkspaceModal
        open={registerOpen}
        onOpenChange={setRegisterOpen}
        onRegistered={(ws) => setActiveWorkspaceSlug(ws.slug)}
      />

      <ConfirmDialog
        open={Boolean(pendingDelete)}
        onOpenChange={(open) => {
          if (!open) setPendingDelete(null)
        }}
        title={
          pendingDelete
            ? `${t.doctor.unregisterConfirmTitle} (${pendingDelete.name})`
            : t.doctor.unregisterConfirmTitle
        }
        description={t.doctor.unregisterConfirmDesc}
        confirmLabel={t.doctor.unregisterConfirmAction}
        cancelLabel={t.app.cancel}
        danger
        loading={deleteMutation.isPending}
        onConfirm={() => {
          if (pendingDelete) deleteMutation.mutate(pendingDelete.slug)
        }}
      />
    </>
  )
}
