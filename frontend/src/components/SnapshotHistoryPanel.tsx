import { useEffect, useMemo, useState } from 'react'
import { formatApiError } from '@/api/formatError'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  ConfirmDialog,
  Input,
} from '@gewuyou/gkit-ui'
import { AppTextDiff } from '@gewuyou/gkit-ui/editor'
import { formatDateTime, formatRelativeTime } from '@gewuyou/gkit-ui/format'
import { Camera, GitCompare, History, RotateCcw } from 'lucide-react'
import {
  createSpecSnapshot,
  diffSpecSnapshot,
  listSpecSnapshots,
  rollbackSpecSnapshot,
  type SnapshotDiffEntry,
  type SnapshotDiffResponse,
  type SpecSnapshotItem,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'

function formatDiffVal(value: unknown): string {
  if (value === undefined) return '∅'
  if (value === null) return 'null'
  if (typeof value === 'string') return JSON.stringify(value)
  if (typeof value === 'number' || typeof value === 'boolean') return String(value)
  try {
    const raw = JSON.stringify(value)
    return raw.length > 64 ? `${raw.slice(0, 61)}…` : raw
  } catch {
    return String(value)
  }
}

function buildSnapshotDiffDocuments(changes: readonly SnapshotDiffEntry[]): {
  before: string
  after: string
} {
  const beforeObj: Record<string, unknown> = {}
  const afterObj: Record<string, unknown> = {}
  for (const entry of changes) {
    if (entry.op !== 'added' && entry.before !== undefined) {
      beforeObj[entry.path] = entry.before
    }
    if (entry.op !== 'removed' && entry.after !== undefined) {
      afterObj[entry.path] = entry.after
    }
  }
  return {
    before: JSON.stringify(beforeObj, null, 2),
    after: JSON.stringify(afterObj, null, 2),
  }
}

export interface SnapshotHistoryPanelProps {
  workspaceSlug: string
  domain: string
  targetId: string
  invalidateKeys?: readonly (readonly string[])[]
}

export function SnapshotHistoryPanel({
  workspaceSlug,
  domain,
  targetId,
  invalidateKeys = [],
}: SnapshotHistoryPanelProps) {
  const { locale, t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [label, setLabel] = useState('')
  const [activeDiff, setActiveDiff] = useState<SnapshotDiffResponse | null>(null)
  const [pendingRollback, setPendingRollback] = useState<SpecSnapshotItem | null>(null)

  useEffect(() => {
    setLabel('')
    setActiveDiff(null)
    setPendingRollback(null)
  }, [workspaceSlug, domain, targetId])

  const listQuery = useQuery({
    queryKey: ['spec-snapshots', workspaceSlug, domain, targetId],
    queryFn: ({ signal }) =>
      listSpecSnapshots(workspaceSlug, { domain, targetId, limit: 20 }, signal),
    enabled: Boolean(workspaceSlug && domain && targetId),
  })

  const createMutation = useMutation({
    mutationFn: () =>
      createSpecSnapshot(workspaceSlug, {
        domain,
        targetId,
        label: label.trim() || undefined,
        author: 'studio',
      }),
    onSuccess: () => {
      setLabel('')
      showToast('success', t.p2.snapshotCreatedToast)
      void queryClient.invalidateQueries({
        queryKey: ['spec-snapshots', workspaceSlug, domain, targetId],
      })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const diffMutation = useMutation({
    mutationFn: (snapshotId: string) => diffSpecSnapshot(workspaceSlug, snapshotId),
    onSuccess: (res) => setActiveDiff(res),
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const rollbackMutation = useMutation({
    mutationFn: (snapshotId: string) => rollbackSpecSnapshot(workspaceSlug, snapshotId, 'studio'),
    onSuccess: () => {
      setActiveDiff(null)
      setPendingRollback(null)
      showToast('success', t.p2.snapshotRolledBackToast)
      void queryClient.invalidateQueries({
        queryKey: ['spec-snapshots', workspaceSlug, domain, targetId],
      })
      for (const key of invalidateKeys) {
        void queryClient.invalidateQueries({ queryKey: [...key] })
      }
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const snapshots = listQuery.data?.snapshots ?? []
  const diffDocs = useMemo(
    () => (activeDiff ? buildSnapshotDiffDocuments(activeDiff.changes) : null),
    [activeDiff],
  )

  return (
    <>
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <History className="h-4 w-4 text-[var(--app-primary)]" />
            <CardTitle>{t.p2.snapshotsTitle}</CardTitle>
          </div>
          <Badge variant="neutral" className="font-mono">
            {snapshots.length}
          </Badge>
        </CardHeader>
        <CardContent className="space-y-3 text-xs">
          <div className="flex items-center gap-1.5">
            <Input
              value={label}
              onChange={(e) => setLabel(e.target.value)}
              placeholder={t.p2.snapshotLabelPlaceholder}
              aria-label={t.p2.snapshotLabelPlaceholder}
              className="h-8 flex-1 text-xs"
            />
            <Button
              size="sm"
              variant="secondary"
              disabled={createMutation.isPending}
              onClick={() => createMutation.mutate()}
            >
              <Camera className="h-3.5 w-3.5" />
              {t.p2.snapshotCreate}
            </Button>
          </div>

          {snapshots.length === 0 ? (
            <p className="text-[11px] text-[var(--app-fg-muted)]">{t.p2.snapshotEmpty}</p>
          ) : (
            <div className="space-y-1.5">
              {snapshots.map((snap) => (
                <div
                  key={snap.id}
                  className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-2.5 py-1.5"
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-1.5">
                      <Badge variant="info" className="font-mono text-[10px]">
                        v{snap.version}
                      </Badge>
                      <span className="truncate font-medium text-[var(--app-fg)]">
                        {snap.label || snap.contentSha256.slice(0, 10)}
                      </span>
                    </div>
                    <div className="mt-0.5 font-mono text-[10px] text-[var(--app-fg-faint)]">
                      {snap.author} · {formatDateTime(snap.createdAt, { locale })} (
                      {formatRelativeTime(snap.createdAt, locale)})
                    </div>
                  </div>
                  <div className="flex shrink-0 items-center gap-1">
                    <Button
                      size="sm"
                      variant="ghost"
                      disabled={diffMutation.isPending}
                      onClick={() => diffMutation.mutate(snap.id)}
                    >
                      <GitCompare className="h-3 w-3" />
                      {t.p2.snapshotDiff}
                    </Button>
                    <Button
                      size="sm"
                      variant="secondary"
                      disabled={rollbackMutation.isPending}
                      onClick={() => setPendingRollback(snap)}
                    >
                      <RotateCcw className="h-3 w-3" />
                      {t.p2.snapshotRollback}
                    </Button>
                  </div>
                </div>
              ))}
            </div>
          )}

          {activeDiff && diffDocs ? (
            <div className="space-y-2 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5 text-[11px]">
              <div className="flex items-center justify-between font-medium text-[var(--app-fg)]">
                <span>
                  {activeDiff.identical
                    ? t.p2.snapshotIdentical
                    : `${activeDiff.changeCount} ${t.p2.snapshotChanges}`}
                </span>
                <span className="font-mono text-[10px] text-[var(--app-fg-faint)]">
                  vs {activeDiff.compareTo}
                </span>
              </div>

              {activeDiff.changes.length > 0 ? (
                <div className="space-y-1">
                  {activeDiff.changes.slice(0, 8).map((c) => (
                    <div
                      key={`${c.op}-${c.path}`}
                      className="flex flex-wrap items-center justify-between gap-1 rounded border border-[var(--app-border)] bg-[var(--app-surface)] px-2 py-1 font-mono text-[10px]"
                    >
                      <div className="min-w-0 truncate">
                        <span className="text-[var(--app-primary-text)]">[{c.op}]</span>{' '}
                        <span className="text-[var(--app-fg)]">{c.path}</span>
                      </div>
                      <div className="flex min-w-0 max-w-full items-center gap-1">
                        <span className="min-w-0 truncate text-[var(--app-danger)]">
                          {formatDiffVal(c.before)}
                        </span>
                        <span className="shrink-0 text-[var(--app-fg-faint)]">→</span>
                        <span className="min-w-0 truncate text-[var(--app-success)]">
                          {formatDiffVal(c.after)}
                        </span>
                      </div>
                    </div>
                  ))}
                </div>
              ) : null}

              {activeDiff.identical ? (
                <p className="text-[11px] text-[var(--app-fg-muted)]">
                  {t.wave3.diffIdenticalSummary}
                </p>
              ) : (
                <AppTextDiff
                  before={diffDocs.before}
                  after={diffDocs.after}
                  defaultMode="unified"
                  beforeLabel={t.p2.snapshotBefore}
                  afterLabel={`${t.p2.snapshotAfter} (${activeDiff.compareTo})`}
                  maxHeight={220}
                />
              )}
            </div>
          ) : null}
        </CardContent>
      </Card>

      <ConfirmDialog
        open={Boolean(pendingRollback)}
        onOpenChange={(open) => {
          if (!open) setPendingRollback(null)
        }}
        title={
          pendingRollback
            ? `${t.p2.snapshotRollbackConfirmTitle} (v${pendingRollback.version})`
            : t.p2.snapshotRollbackConfirmTitle
        }
        description={t.p2.snapshotRollbackConfirmDesc}
        confirmLabel={t.p2.snapshotRollbackConfirmAction}
        cancelLabel={t.app.cancel}
        danger
        loading={rollbackMutation.isPending}
        onConfirm={() => {
          if (pendingRollback) rollbackMutation.mutate(pendingRollback.id)
        }}
      />
    </>
  )
}
