import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  ActivityQueueDrawer,
  AppAnsiLogViewer,
  AppDrawer,
  AppErrorFeedback,
  AppHistoryList,
  AppSelect,
  AppShortcutDialog,
  Badge,
  Button,
  type ActivityJobItem,
} from '@gewuyou/gkit-ui'
import { formatTimeOnly } from '@gewuyou/gkit-ui/format'
import { History, RotateCcw } from 'lucide-react'
import { cancelJob, listJobs, submitWorkspaceJob, type JobItem } from '@/api/client'
import { formatApiError } from '@/api/formatError'
import { useAppStore } from '@/app/store'
import type { DraftHistoryEntry } from '@/components/useStudioDraft'
import { useI18n } from '@/locales'
import { StudioJobLauncher } from './StudioJobLauncher'

export { AppShortcutDialog as StudioShortcutDialog }
export { WorkspaceContextDrawer, type WorkspaceContextDrawerProps } from './WorkspaceContextDrawer'

export interface StudioJobsDrawerProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  workspaceSlug?: string
}

export function StudioJobsDrawer({ open, onOpenChange, workspaceSlug }: StudioJobsDrawerProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)
  const [selectedLogJobId, setSelectedLogJobId] = useState<string>('')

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
  const jobsById = useMemo(() => new Map(rawJobs.map((job) => [job.id, job])), [rawJobs])
  const jobsWithLogs = useMemo(
    () => rawJobs.filter((job) => (job.logs?.length ?? 0) > 0),
    [rawJobs],
  )
  const inspectedJob = useMemo(
    () => jobsWithLogs.find((j) => j.id === selectedLogJobId) ?? jobsWithLogs[0] ?? null,
    [jobsWithLogs, selectedLogJobId],
  )

  const items = useMemo<ActivityJobItem[]>(
    () =>
      rawJobs.map((job) => {
        const kindLabel =
          (t.p1.jobsKindLabels as Record<string, string | undefined>)[job.kind] ?? job.kind
        const statusLabel = t.wave3.jobStatusLabels[job.status] ?? job.status
        return {
          id: job.id,
          title: `${kindLabel} · ${job.targetId || job.workspaceSlug}`,
          subtitle: job.message || job.id,
          status: job.status,
          statusLabel,
          progress: job.status === 'running' ? job.progressPct : undefined,
          createdAt: job.createdAt,
          logs: [],
          errorMessage: job.error || undefined,
          canCancel: job.status === 'queued' || job.status === 'running',
          canRetry: job.status === 'failed' || job.status === 'cancelled',
        }
      }),
    [rawJobs, t],
  )

  const inspectedKindLabel = inspectedJob
    ? ((t.p1.jobsKindLabels as Record<string, string | undefined>)[inspectedJob.kind] ??
      inspectedJob.kind)
    : ''

  return (
    <ActivityQueueDrawer
      open={open}
      onOpenChange={onOpenChange}
      side="right"
      size="md"
      title={t.p1.jobsTitle}
      description={t.p1.jobsDescription}
      items={items}
      loading={jobsQuery.isLoading}
      error={
        jobsQuery.isError ? (
          <AppErrorFeedback
            message={formatApiError(jobsQuery.error, t.app.unknownError)}
            retryLabel={t.app.retry}
            onRetry={() => void jobsQuery.refetch()}
          />
        ) : undefined
      }
      topSlot={
        <div className="space-y-3">
          <StudioJobLauncher workspaceSlug={workspaceSlug} />
          {inspectedJob ? (
            <div className="space-y-1.5" data-testid="job-ansi-log-section">
              {jobsWithLogs.length > 1 ? (
                <AppSelect
                  layout="field"
                  value={inspectedJob.id}
                  onValueChange={setSelectedLogJobId}
                  ariaLabel={t.wave3.jobLogSelectAria}
                  options={jobsWithLogs.map((job) => {
                    const kindLabel =
                      (t.p1.jobsKindLabels as Record<string, string | undefined>)[job.kind] ??
                      job.kind
                    return {
                      value: job.id,
                      label: `${kindLabel} · ${job.targetId || job.workspaceSlug}`,
                    }
                  })}
                />
              ) : null}
              <AppAnsiLogViewer
                testId="job-ansi-log-viewer"
                title={`${inspectedKindLabel} · ${inspectedJob.targetId || inspectedJob.workspaceSlug}`}
                badge={
                  <Badge variant={inspectedJob.status === 'failed' ? 'danger' : 'neutral'}>
                    {t.wave3.jobStatusLabels[inspectedJob.status] ?? inspectedJob.status}
                  </Badge>
                }
                content={(inspectedJob.logs ?? []).join('\n')}
                showLineNumbers
                searchable
                copyable
                collapsible
                defaultExpanded
                maxHeightClassName="max-h-56"
                onCopySuccess={() => showToast('success', t.app.copied)}
              />
            </div>
          ) : null}
        </div>
      }
      onCancel={(id) => {
        if (!cancelMutation.isPending) cancelMutation.mutate(id)
      }}
      onRetry={(id) => {
        const target = jobsById.get(id)
        if (target && !retryMutation.isPending) retryMutation.mutate(target)
      }}
      emptyTitle={t.p1.jobsEmpty}
      emptyDescription={t.p1.jobsEmptyDesc}
    />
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
