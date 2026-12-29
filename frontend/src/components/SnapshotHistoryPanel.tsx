import { useState } from 'react'
import { formatApiError } from '@/api/formatError'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Badge, Button, Card, CardContent, CardHeader, CardTitle, Input } from '@gewuyou/gkit-ui'
import { Camera, GitCompare, History, RotateCcw } from 'lucide-react'
import {
  createSpecSnapshot,
  diffSpecSnapshot,
  listSpecSnapshots,
  rollbackSpecSnapshot,
  type SnapshotDiffResponse,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'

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
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [label, setLabel] = useState('')
  const [activeDiff, setActiveDiff] = useState<SnapshotDiffResponse | null>(null)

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

  return (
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
                    {snap.author} · {snap.createdAt.slice(0, 19).replace('T', ' ')}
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
                    onClick={() => rollbackMutation.mutate(snap.id)}
                  >
                    <RotateCcw className="h-3 w-3" />
                    {t.p2.snapshotRollback}
                  </Button>
                </div>
              </div>
            ))}
          </div>
        )}

        {activeDiff ? (
          <div className="space-y-1 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2 text-[11px]">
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
            {activeDiff.changes.slice(0, 8).map((c) => (
              <div key={`${c.op}-${c.path}`} className="truncate font-mono text-[10px]">
                <span className="text-[var(--app-primary-text)]">[{c.op}]</span> {c.path}
              </div>
            ))}
          </div>
        ) : null}
      </CardContent>
    </Card>
  )
}
