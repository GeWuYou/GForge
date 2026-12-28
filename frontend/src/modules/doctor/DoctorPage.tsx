import { useEffect, useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AppResponsivePage,
  AppStatCard,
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
  Plug,
  Plus,
  Server,
  Trash2,
  Wrench,
} from 'lucide-react'
import {
  deleteWorkspace,
  getDaemonStatus,
  getDoctorReport,
  listDeliveries,
  listWorkspaces,
  type WorkspaceListResponse,
  type WorkspaceSummary,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { useTabStore } from '@/app/tabStore'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { QueryErrorBanner } from '@/components/ErrorBoundary'
import { useI18n } from '@/locales'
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
    onError: (err: Error) => showToast('error', err.message),
  })

  const handleCopyLink = async (id: string, url: string) => {
    const ok = await copy(url, id)
    if (ok) showToast('success', t.app.copied)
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
          <AppButton variant="primary" onClick={() => setRegisterOpen(true)}>
            <Plus className="h-4 w-4" />
            {t.doctor.registerWorkspace}
          </AppButton>
        }
      >
        {workspacesQuery.isError || doctorQuery.isError ? (
          <QueryErrorBanner
            error={workspacesQuery.error ?? doctorQuery.error}
            title={t.errorBoundary.queryFailed}
            retryLabel={t.errorBoundary.queryRetry}
            onRetry={() => {
              void workspacesQuery.refetch()
              void doctorQuery.refetch()
            }}
          />
        ) : null}

        {/* Daemon Status */}
        <AppCard>
          <AppCardHeader>
            <div className="flex items-center gap-2">
              <Server className="h-4 w-4 text-[var(--app-primary)]" />
              <AppCardTitle as="h2">{t.doctor.daemonTitle}</AppCardTitle>
              {daemon?.managedBy ? (
                <AppBadge tone={daemon.managedBy === 'systemd' ? 'primary' : 'neutral'}>
                  {daemon.managedBy === 'systemd'
                    ? t.doctor.daemonManagedSystemd
                    : t.doctor.daemonManagedLocal}
                </AppBadge>
              ) : null}
            </div>
            <AppBadge tone={daemon?.running ? 'success' : 'warning'}>
              {daemon?.running ? t.doctor.daemonRunning : t.doctor.daemonStopped}
            </AppBadge>
          </AppCardHeader>
          <AppCardContent>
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
          </AppCardContent>
        </AppCard>

        {/* Workspaces & Deliveries */}
        <div className="grid grid-cols-1 items-start gap-5 lg:grid-cols-2">
          <AppCard>
            <AppCardHeader>
              <div className="flex items-center gap-2">
                <FolderGit2 className="h-4 w-4 text-[var(--app-primary)]" />
                <AppCardTitle as="h2">{t.doctor.workspacesTitle}</AppCardTitle>
              </div>
              <AppBadge tone="neutral">{workspaces.length}</AppBadge>
            </AppCardHeader>
            <AppCardContent className="space-y-2.5">
              {workspaces.length === 0 ? (
                <EmptyState
                  size="sm"
                  icon={FolderGit2}
                  title={t.doctor.workspacesEmpty}
                  action={
                    <AppButton size="sm" variant="soft" onClick={() => setRegisterOpen(true)}>
                      <Plus className="h-3.5 w-3.5" />
                      {t.doctor.registerWorkspace}
                    </AppButton>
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
                        <AppBadge tone="info">{ws.engine}</AppBadge>
                        <AppBadge tone="neutral">
                          {ws.paletteCount} {t.doctor.workspacePalettes}
                        </AppBadge>
                      </div>
                      <div className="truncate font-mono text-xs text-[var(--app-fg-muted)]">
                        {ws.path}
                      </div>
                    </div>
                    <div className="flex shrink-0 items-center gap-1.5">
                      <AppButton
                        size="sm"
                        variant="soft"
                        asChild
                        onClick={() => setActiveWorkspaceSlug(ws.slug)}
                      >
                        <Link to={`/w/${encodeURIComponent(ws.slug)}/palette`}>
                          <Palette className="h-3.5 w-3.5" />
                          {t.doctor.openPaletteLab}
                        </Link>
                      </AppButton>
                      <Tooltip content={`${t.doctor.unregister} ${ws.name}`} side="top">
                        <AppButton
                          size="icon"
                          variant="ghost"
                          aria-label={`${t.doctor.unregister} ${ws.name}`}
                          onClick={() => setPendingDelete(ws)}
                          disabled={deleteMutation.isPending}
                        >
                          <Trash2 className="h-3.5 w-3.5 text-[var(--app-danger)]" />
                        </AppButton>
                      </Tooltip>
                    </div>
                  </div>
                ))
              )}
            </AppCardContent>
          </AppCard>

          <AppCard>
            <AppCardHeader>
              <div className="flex items-center gap-2">
                <ExternalLink className="h-4 w-4 text-[var(--app-primary)]" />
                <AppCardTitle as="h2">{t.doctor.deliveriesTitle}</AppCardTitle>
              </div>
              <AppBadge tone="neutral">{deliveries.length}</AppBadge>
            </AppCardHeader>
            <AppCardContent className="space-y-2.5">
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
                        <AppBadge tone="primary">{item.domain}</AppBadge>
                        <AppBadge tone="neutral">{item.targetId}</AppBadge>
                        {item.artifactPaths && item.artifactPaths.length > 0 ? (
                          <AppBadge tone="info">
                            {item.artifactPaths.length} {t.doctor.deliveryArtifacts}
                          </AppBadge>
                        ) : null}
                      </div>
                      {item.summary ? (
                        <p className="text-xs leading-relaxed text-[var(--app-fg-muted)]">
                          {item.summary}
                        </p>
                      ) : null}
                    </div>
                    <div className="flex flex-wrap items-center justify-end gap-1.5 border-t border-[var(--app-border)] pt-2">
                      <AppButton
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
                      </AppButton>
                      <AppButton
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
                      </AppButton>
                    </div>
                  </div>
                ))
              )}
            </AppCardContent>
          </AppCard>
        </div>

        {/* External Tool Probes */}
        <AppCard>
          <AppCardHeader>
            <div className="flex items-center gap-2">
              <Wrench className="h-4 w-4 text-[var(--app-primary)]" />
              <AppCardTitle as="h2">{t.doctor.toolsTitle}</AppCardTitle>
            </div>
            <AppBadge tone="neutral">{tools.length}</AppBadge>
          </AppCardHeader>
          <AppCardContent>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
              {tools.map((tool) => (
                <div
                  key={tool.name}
                  className="rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-mono text-sm font-semibold text-[var(--app-fg)]">
                      {tool.name}
                    </span>
                    <AppBadge tone={tool.status === 'available' ? 'success' : 'warning'}>
                      {tool.status === 'available'
                        ? t.doctor.toolsAvailable
                        : t.doctor.toolsMissing}
                    </AppBadge>
                  </div>
                  <div className="mt-2 flex flex-wrap items-center gap-1.5">
                    <AppBadge tone="neutral">{tool.license}</AppBadge>
                    {tool.version ? (
                      <span className="truncate font-mono text-xs text-[var(--app-fg-muted)]">
                        {tool.version}
                      </span>
                    ) : null}
                  </div>
                  {tool.path ? (
                    <Tooltip content={tool.path} side="bottom">
                      <div className="mt-1.5 truncate font-mono text-[11px] text-[var(--app-fg-faint)]">
                        {tool.path}
                      </div>
                    </Tooltip>
                  ) : null}
                </div>
              ))}
            </div>
          </AppCardContent>
        </AppCard>

        {/* External Plugins */}
        <AppCard>
          <AppCardHeader>
            <div className="flex items-center gap-2">
              <Plug className="h-4 w-4 text-[var(--app-primary)]" />
              <AppCardTitle as="h2">{t.doctor.pluginsTitle}</AppCardTitle>
            </div>
            <AppBadge tone="neutral">{plugins.length}</AppBadge>
          </AppCardHeader>
          <AppCardContent>
            {plugins.length === 0 ? (
              <EmptyState minimal title={t.doctor.pluginsEmpty} />
            ) : (
              <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
                {plugins.map((plugin) => (
                  <div
                    key={plugin.name}
                    className="rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="font-mono text-sm font-semibold text-[var(--app-fg)]">
                        {plugin.name}
                      </span>
                      <div className="flex items-center gap-1.5">
                        <AppBadge tone="primary">{plugin.version}</AppBadge>
                        <AppBadge tone="neutral">{plugin.license}</AppBadge>
                      </div>
                    </div>
                    <p className="mt-1 text-xs text-[var(--app-fg-muted)]">{plugin.description}</p>
                    <div className="mt-2 flex flex-wrap gap-1.5">
                      {plugin.commands.map((cmd) => (
                        <AppBadge key={cmd.name} tone="info" className="font-mono">
                          {cmd.name}
                        </AppBadge>
                      ))}
                      {plugin.mcpTools?.map((tool) => (
                        <AppBadge key={tool.name} tone="neutral" className="font-mono">
                          mcp:{tool.name}
                        </AppBadge>
                      ))}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </AppCardContent>
        </AppCard>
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
