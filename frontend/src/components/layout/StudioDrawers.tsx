import { useMemo } from 'react'
import { formatApiError } from '@/api/formatError'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  ActivityQueueDrawer,
  AppCodeBlock,
  AppDrawer,
  AppHistoryList,
  AppShortcutDialog,
  Badge,
  Button,
  EmptyState,
  type ActivityJobItem,
} from '@gewuyou/gkit-ui'

export { AppShortcutDialog as StudioShortcutDialog }
import { formatTimeOnly } from '@gewuyou/gkit-ui/format'
import { AlertTriangle, BookOpen, FileCheck2, History, RotateCcw } from 'lucide-react'
import {
  cancelJob,
  listJobs,
  submitWorkspaceJob,
  type JobItem,
  type WorkspaceContextResponse,
} from '@/api/client'
import { useAppStore, type ContextDrawerKind } from '@/app/store'
import type { DraftHistoryEntry } from '@/components/useStudioDraft'
import { useI18n } from '@/locales'

export interface StudioJobsDrawerProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  workspaceSlug?: string
}

export function StudioJobsDrawer({ open, onOpenChange, workspaceSlug }: StudioJobsDrawerProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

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
      }),
    onSuccess: () => {
      showToast('success', t.p1.jobsRetriedToast)
      void queryClient.invalidateQueries({ queryKey: ['jobs'] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const rawJobs = useMemo(() => jobsQuery.data?.jobs ?? [], [jobsQuery.data?.jobs])
  const jobById = useMemo(() => new Map(rawJobs.map((j) => [j.id, j])), [rawJobs])

  const items = useMemo<ActivityJobItem[]>(
    () =>
      rawJobs.map((job) => ({
        id: job.id,
        title: `${job.kind} · ${job.workspaceSlug}`,
        subtitle: job.message || job.id,
        status: job.status,
        progress: job.status === 'running' ? job.progressPct : undefined,
        createdAt: job.createdAt,
        logs: job.logs,
        errorMessage: job.error,
        canCancel: job.status === 'queued' || job.status === 'running',
        canRetry: job.status === 'failed' || job.status === 'cancelled',
      })),
    [rawJobs],
  )

  return (
    <ActivityQueueDrawer
      open={open}
      onOpenChange={onOpenChange}
      items={items}
      title={t.p1.jobsTitle}
      description={t.p1.jobsDescription}
      emptyTitle={t.p1.jobsEmpty}
      emptyDescription={t.p1.jobsEmptyDesc}
      onCancel={(id) => cancelMutation.mutate(id)}
      onRetry={(id) => {
        const found = jobById.get(id)
        if (found) retryMutation.mutate(found)
      }}
    />
  )
}

export interface WorkspaceContextDrawerProps {
  kind: ContextDrawerKind
  onClose: () => void
  context?: WorkspaceContextResponse
}

export function WorkspaceContextDrawer({ kind, onClose, context }: WorkspaceContextDrawerProps) {
  const { t } = useI18n()
  const showToast = useAppStore((s) => s.showToast)

  const title =
    kind === 'styleBible'
      ? t.p1.contextStyleBible
      : kind === 'provenance'
        ? t.p1.contextProvenance
        : t.p1.contextWarnings

  const warnings = context?.warnings ?? []

  return (
    <AppDrawer
      open={kind !== null}
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
      side="right"
      size="md"
      title={title}
      description={context ? `${context.name} · ${context.activeCheckout}` : undefined}
      closeLabel={t.app.close}
    >
      {kind === 'styleBible' ? (
        context?.styleBible ? (
          <div className="space-y-3 text-xs">
            <Badge variant="primary" className="font-mono">
              {context.styleBible}
            </Badge>
            <AppCodeBlock
              code={context.styleBible}
              copyLabel={t.app.copy}
              onCopied={() => showToast('success', t.app.copied)}
            />
          </div>
        ) : (
          <EmptyState minimal icon={BookOpen} title={t.p1.contextEmpty} />
        )
      ) : kind === 'provenance' ? (
        context?.provenance ? (
          <div className="space-y-3 text-xs">
            <Badge variant="info" className="font-mono">
              {context.provenance}
            </Badge>
            <AppCodeBlock
              code={context.provenance}
              copyLabel={t.app.copy}
              onCopied={() => showToast('success', t.app.copied)}
            />
          </div>
        ) : (
          <EmptyState minimal icon={FileCheck2} title={t.p1.contextEmpty} />
        )
      ) : warnings.length === 0 ? (
        <EmptyState minimal icon={AlertTriangle} title={t.p1.contextWarningsEmpty} />
      ) : (
        <div className="space-y-2">
          {warnings.map((w, idx) => (
            <div
              key={`${idx}-${w}`}
              className="rounded-[var(--app-radius-control)] border border-[var(--app-warning-border)] bg-[var(--app-warning-soft)] p-3 text-xs text-[var(--app-warning)]"
            >
              {w}
            </div>
          ))}
        </div>
      )}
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
