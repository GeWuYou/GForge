import { useMemo, useState } from 'react'
import { formatApiError } from '@/api/formatError'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AppDrawer,
  AppHistoryList,
  AppScrollArea,
  AppShortcutDialog,
  Badge,
  Button,
  EmptyState,
} from '@gewuyou/gkit-ui'
import { formatTimeOnly } from '@gewuyou/gkit-ui/format'
import {
  AlertCircle,
  Ban,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  Clock,
  History,
  Loader2,
  RotateCcw,
  Terminal,
  XCircle,
} from 'lucide-react'
import { cancelJob, listJobs, submitWorkspaceJob, type JobItem } from '@/api/client'
import { useAppStore } from '@/app/store'
import type { DraftHistoryEntry } from '@/components/useStudioDraft'
import { useI18n } from '@/locales'
import { StudioJobLauncher } from './StudioJobLauncher'

export { AppShortcutDialog as StudioShortcutDialog }
export { WorkspaceContextDrawer, type WorkspaceContextDrawerProps } from './WorkspaceContextDrawer'

const JOB_STATUS_BADGE: Record<
  JobItem['status'],
  'neutral' | 'primary' | 'success' | 'danger' | 'warning'
> = {
  queued: 'neutral',
  running: 'primary',
  succeeded: 'success',
  failed: 'danger',
  cancelled: 'warning',
}

function JobStatusIcon({ status }: { status: JobItem['status'] }) {
  if (status === 'running') {
    return <Loader2 className="h-3.5 w-3.5 animate-spin text-[var(--app-primary)]" />
  }
  if (status === 'succeeded') {
    return <CheckCircle2 className="h-3.5 w-3.5 text-[var(--app-success)]" />
  }
  if (status === 'failed') {
    return <XCircle className="h-3.5 w-3.5 text-[var(--app-danger)]" />
  }
  if (status === 'cancelled') {
    return <Ban className="h-3.5 w-3.5 text-[var(--app-warning)]" />
  }
  return <Clock className="h-3.5 w-3.5 text-[var(--app-fg-muted)]" />
}

export interface StudioJobsDrawerProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  workspaceSlug?: string
}

export function StudioJobsDrawer({ open, onOpenChange, workspaceSlug }: StudioJobsDrawerProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)
  const [expandedLogs, setExpandedLogs] = useState<Set<string>>(() => new Set())

  const jobsQuery = useQuery({
    queryKey: ['jobs', workspaceSlug || 'all'],
    queryFn: ({ signal }) => listJobs({ workspace: workspaceSlug || undefined, limit: 40 }, signal),
    enabled: open,
    refetchInterval: open ? 4_000 : false,
  })

  const cancelMutation = useMutation({
    mutationFn: (id: string) => cancelJob(id),
    onSuccess: () => {
      showToast('info', t.p1.jobsCancelledToast)
      void queryClient.invalidateQueries({ queryKey: ['jobs'] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const retryMutation = useMutation({
    mutationFn: (job: JobItem) =>
      submitWorkspaceJob(job.workspaceSlug, {
        kind: job.kind,
        targetId: job.targetId || undefined,
        params: job.params,
      }),
    onSuccess: () => {
      showToast('success', t.p1.jobsRetriedToast)
      void queryClient.invalidateQueries({ queryKey: ['jobs'] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const rawJobs = useMemo(() => jobsQuery.data?.jobs ?? [], [jobsQuery.data?.jobs])

  const toggleLogs = (id: string) => {
    setExpandedLogs((prev) => {
      const next = new Set(prev)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
  }

  return (
    <AppDrawer
      open={open}
      onOpenChange={onOpenChange}
      side="right"
      size="md"
      title={t.p1.jobsTitle}
      description={t.p1.jobsDescription}
      closeLabel={t.app.close}
    >
      <div className="space-y-3">
        <StudioJobLauncher workspaceSlug={workspaceSlug} />

        {rawJobs.length === 0 ? (
          <EmptyState title={t.p1.jobsEmpty} description={t.p1.jobsEmptyDesc} size="sm" />
        ) : (
          <div className="space-y-3">
            {rawJobs.map((job) => {
              const logs = job.logs ?? []
              const logsOpen = expandedLogs.has(job.id)
              const canCancel = job.status === 'queued' || job.status === 'running'
              const canRetry = job.status === 'failed' || job.status === 'cancelled'
              return (
                <div
                  key={job.id}
                  data-slot="activity-job-item"
                  data-status={job.status}
                  className="space-y-2 rounded-xl border border-[var(--app-border)] bg-[var(--app-surface)] p-3"
                >
                  <div className="flex items-start justify-between gap-2">
                    <div className="flex min-w-0 items-start gap-2">
                      <span className="mt-0.5 shrink-0">
                        <JobStatusIcon status={job.status} />
                      </span>
                      <div className="min-w-0">
                        <div className="truncate text-sm font-medium text-[var(--app-fg)]">
                          {job.kind}
                          {job.targetId ? ` · ${job.targetId}` : ` · ${job.workspaceSlug}`}
                        </div>
                        <div className="truncate text-xs text-[var(--app-fg-muted)]">
                          {job.message || job.id}
                        </div>
                      </div>
                    </div>
                    <div className="flex shrink-0 items-center gap-1.5">
                      <span className="font-mono text-[11px] text-[var(--app-fg-faint)]">
                        {formatTimeOnly(job.createdAt)}
                      </span>
                      <Badge variant={JOB_STATUS_BADGE[job.status]}>{job.status}</Badge>
                    </div>
                  </div>

                  {job.status === 'running' ? (
                    <div className="space-y-1">
                      <div
                        role="progressbar"
                        aria-label={job.kind}
                        aria-valuemin={0}
                        aria-valuemax={100}
                        aria-valuenow={job.progressPct}
                        className="h-1.5 w-full overflow-hidden rounded-full bg-[var(--app-surface-muted)]"
                      >
                        <div
                          className="h-full rounded-full bg-[var(--app-primary)] transition-all"
                          style={{ width: `${Math.max(0, Math.min(100, job.progressPct))}%` }}
                        />
                      </div>
                      <div className="text-right font-mono text-[10px] text-[var(--app-fg-faint)]">
                        {job.progressPct}%
                      </div>
                    </div>
                  ) : null}

                  {job.error ? (
                    <div
                      role="alert"
                      className="flex items-start gap-1.5 rounded-lg border border-[var(--app-danger-border)] bg-[var(--app-danger-soft)] px-2.5 py-2 text-xs text-[var(--app-danger)]"
                    >
                      <AlertCircle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
                      <span className="min-w-0 break-words">{job.error}</span>
                    </div>
                  ) : null}

                  {logs.length > 0 || canCancel || canRetry ? (
                    <div className="flex flex-wrap items-center justify-between gap-2 pt-0.5">
                      <div>
                        {logs.length > 0 ? (
                          <Button
                            size="sm"
                            variant="ghost"
                            aria-expanded={logsOpen}
                            onClick={() => toggleLogs(job.id)}
                            className="h-7 px-2 text-xs"
                          >
                            <Terminal className="h-3.5 w-3.5" />
                            <span>{t.p1.jobsLogsToggle}</span>
                            {logsOpen ? (
                              <ChevronUp className="h-3.5 w-3.5" />
                            ) : (
                              <ChevronDown className="h-3.5 w-3.5" />
                            )}
                          </Button>
                        ) : null}
                      </div>
                      <div className="flex items-center gap-1.5">
                        {canCancel ? (
                          <Button
                            size="sm"
                            variant="outline"
                            disabled={cancelMutation.isPending}
                            onClick={() => cancelMutation.mutate(job.id)}
                          >
                            {t.p1.jobsCancel}
                          </Button>
                        ) : null}
                        {canRetry ? (
                          <Button
                            size="sm"
                            variant="soft"
                            disabled={retryMutation.isPending}
                            onClick={() => retryMutation.mutate(job)}
                          >
                            <RotateCcw className="h-3.5 w-3.5" />
                            {t.p1.jobsRetry}
                          </Button>
                        ) : null}
                      </div>
                    </div>
                  ) : null}

                  {logsOpen && logs.length > 0 ? (
                    <AppScrollArea
                      className="h-36 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)]"
                      viewportClassName="p-2.5"
                    >
                      <pre className="m-0 font-mono text-[11px] leading-relaxed whitespace-pre-wrap [overflow-wrap:anywhere] text-[var(--app-fg)]">
                        {logs.join('\n')}
                      </pre>
                    </AppScrollArea>
                  ) : null}
                </div>
              )
            })}
          </div>
        )}
      </div>
    </AppDrawer>
  )
}

export interface DraftHistoryDrawerProps<T> {
  open: boolean
  onOpenChange: (open: boolean) => void
  entries: readonly DraftHistoryEntry<T>[]
  onRestore: (entry: DraftHistoryEntry<T>) => void
}

export function DraftHistoryDrawer<T>({
  open,
  onOpenChange,
  entries,
  onRestore,
}: DraftHistoryDrawerProps<T>) {
  const { t } = useI18n()

  return (
    <AppDrawer
      open={open}
      onOpenChange={onOpenChange}
      side="right"
      size="sm"
      title={
        <span className="inline-flex items-center gap-2">
          <History className="h-4 w-4 text-[var(--app-primary)]" />
          <span>{t.p1.historyTitle}</span>
        </span>
      }
      closeLabel={t.app.close}
    >
      <AppHistoryList
        items={entries}
        itemKey={(item) => item.id}
        label={t.p1.historyTitle}
        emptyText={t.p1.historyEmpty}
        renderSummary={(item) => (
          <div className="flex items-center justify-between gap-2 text-xs">
            <span className="font-medium text-[var(--app-fg)]">{item.label}</span>
            <span className="font-mono text-[10px] text-[var(--app-fg-faint)]">
              {formatTimeOnly(item.timestamp)}
            </span>
          </div>
        )}
        renderActions={(item) => (
          <Button
            size="sm"
            variant="ghost"
            onClick={() => {
              onRestore(item)
              onOpenChange(false)
            }}
          >
            <RotateCcw className="h-3 w-3" />
            {t.p1.historyRestore}
          </Button>
        )}
      />
    </AppDrawer>
  )
}
