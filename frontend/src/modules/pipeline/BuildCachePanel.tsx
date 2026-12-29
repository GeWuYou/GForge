import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AppErrorFeedback,
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  ConfirmDialog,
  EmptyState,
  Input,
  NumberScrubberInput,
} from '@gewuyou/gkit-ui'
import { CloudDownload, CloudUpload, HardDrive, Trash2 } from 'lucide-react'
import {
  getBuildCacheStatus,
  pruneBuildCache,
  pullBuildCache,
  pushBuildCache,
  type BuildCachePruneReport,
  type BuildCacheSyncReport,
} from '@/api/client'
import { formatApiError } from '@/api/formatError'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'

export interface BuildCachePanelProps {
  workspaceSlug: string
  selectedStepId?: string | null
}

export function BuildCachePanel({ workspaceSlug, selectedStepId }: BuildCachePanelProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [remoteUriOverride, setRemoteUriOverride] = useState('')
  const [lastSyncReport, setLastSyncReport] = useState<BuildCacheSyncReport | null>(null)
  const [pruneMaxAgeDays, setPruneMaxAgeDays] = useState(30)
  const [pruneMaxMb, setPruneMaxMb] = useState(512)
  const [prunePreview, setPrunePreview] = useState<BuildCachePruneReport | null>(null)
  const [confirmPruneOpen, setConfirmPruneOpen] = useState(false)

  const cacheQuery = useQuery({
    queryKey: ['build-cache-status', workspaceSlug],
    queryFn: ({ signal }) => getBuildCacheStatus(workspaceSlug, signal),
    enabled: Boolean(workspaceSlug),
    retry: false,
  })

  const pushMutation = useMutation({
    mutationFn: () =>
      pushBuildCache(workspaceSlug, { remoteUri: remoteUriOverride.trim() || undefined }),
    onSuccess: (res) => {
      setLastSyncReport(res.report)
      showToast(
        'success',
        t.wave4.cachePushToast
          .replace('{entries}', String(res.report.entriesSynced))
          .replace('{blobs}', String(res.report.blobsUploaded)),
      )
      void queryClient.invalidateQueries({ queryKey: ['build-cache-status', workspaceSlug] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const pullMutation = useMutation({
    mutationFn: () =>
      pullBuildCache(workspaceSlug, {
        remoteUri: remoteUriOverride.trim() || undefined,
        target: selectedStepId || undefined,
      }),
    onSuccess: (res) => {
      setLastSyncReport(res.report)
      showToast(
        'success',
        t.wave4.cachePullToast
          .replace('{entries}', String(res.report.entriesSynced))
          .replace('{blobs}', String(res.report.blobsDownloaded)),
      )
      void queryClient.invalidateQueries({ queryKey: ['workspace-build-plan', workspaceSlug] })
      void queryClient.invalidateQueries({ queryKey: ['build-cache-status', workspaceSlug] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const pruneMutation = useMutation({
    mutationFn: (dryRun: boolean) =>
      pruneBuildCache(workspaceSlug, {
        dryRun,
        maxAgeSec: pruneMaxAgeDays > 0 ? pruneMaxAgeDays * 86400 : undefined,
        maxBytes: pruneMaxMb > 0 ? pruneMaxMb * 1024 * 1024 : undefined,
      }),
    onSuccess: (res) => {
      setPrunePreview(res.report)
      if (!res.report.dryRun) {
        showToast(
          'success',
          t.wave4.cachePruneDoneToast
            .replace('{entries}', String(res.report.entriesRemoved))
            .replace('{kb}', (res.report.bytesReclaimed / 1024).toFixed(1)),
        )
        void queryClient.invalidateQueries({ queryKey: ['build-cache-status', workspaceSlug] })
        void queryClient.invalidateQueries({ queryKey: ['workspace-build-plan', workspaceSlug] })
      }
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const cacheStatus = cacheQuery.data

  return (
    <>
      <Card data-testid="build-cache-panel">
        <CardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <HardDrive className="h-4 w-4 text-[var(--app-primary)]" />
            <CardTitle as="h2">{t.wave4.cacheTitle}</CardTitle>
          </div>
          {cacheStatus ? (
            <Badge variant={cacheStatus.remoteConfigured ? 'success' : 'neutral'}>
              {cacheStatus.remoteConfigured
                ? t.wave4.cacheRemoteConfigured
                : t.wave4.cacheRemoteLocalOnly}
            </Badge>
          ) : null}
        </CardHeader>
        <CardContent className="space-y-4 text-xs">
          {cacheQuery.isError ? (
            <AppErrorFeedback
              tone="error"
              message={formatApiError(cacheQuery.error, t.errorBoundary.queryFailed)}
              retryLabel={t.app.retry}
              onRetry={() => void cacheQuery.refetch()}
            />
          ) : cacheStatus ? (
            <>
              <div className="grid grid-cols-2 gap-2 font-mono sm:grid-cols-4">
                <div className="rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5">
                  <div className="text-[10px] text-[var(--app-fg-faint)]">
                    {t.wave4.cacheEntries}
                  </div>
                  <div className="text-sm font-semibold text-[var(--app-fg)]">
                    {cacheStatus.stats.entryCount}
                  </div>
                </div>
                <div className="rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5">
                  <div className="text-[10px] text-[var(--app-fg-faint)]">{t.wave4.cacheBlobs}</div>
                  <div className="text-sm font-semibold text-[var(--app-fg)]">
                    {cacheStatus.stats.blobCount}
                  </div>
                </div>
                <div className="rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5">
                  <div className="text-[10px] text-[var(--app-fg-faint)]">
                    {t.wave4.cacheLocalSize}
                  </div>
                  <div className="text-sm font-semibold text-[var(--app-fg)]">
                    {(cacheStatus.stats.totalBytes / (1024 * 1024)).toFixed(2)} MB
                  </div>
                </div>
                <div className="rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5">
                  <div className="text-[10px] text-[var(--app-fg-faint)]">
                    {t.wave4.cacheRemoteUri}
                  </div>
                  <div className="truncate text-xs font-semibold text-[var(--app-fg)]">
                    {cacheStatus.remoteCasUri || t.app.none}
                  </div>
                </div>
              </div>

              <div className="flex flex-wrap items-center gap-2">
                <Input
                  value={remoteUriOverride}
                  onChange={(e) => setRemoteUriOverride(e.target.value)}
                  placeholder={t.wave4.cacheRemotePlaceholder}
                  aria-label={t.wave4.cacheRemoteUri}
                  className="h-8 min-w-56 flex-1 text-xs"
                />
                <Button
                  size="sm"
                  variant="secondary"
                  disabled={pushMutation.isPending}
                  onClick={() => pushMutation.mutate()}
                >
                  <CloudUpload className="h-3.5 w-3.5" />
                  {pushMutation.isPending ? t.wave4.cachePushing : t.wave4.cachePush}
                </Button>
                <Button
                  size="sm"
                  variant="secondary"
                  disabled={pullMutation.isPending}
                  onClick={() => pullMutation.mutate()}
                >
                  <CloudDownload className="h-3.5 w-3.5" />
                  {pullMutation.isPending ? t.wave4.cachePulling : t.wave4.cachePull}
                </Button>
              </div>

              {lastSyncReport ? (
                <div className="rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-3 py-2 font-mono text-[11px] text-[var(--app-fg)]">
                  {t.wave4.cacheSyncSummary
                    .replace('{direction}', lastSyncReport.direction)
                    .replace('{synced}', String(lastSyncReport.entriesSynced))
                    .replace('{scanned}', String(lastSyncReport.entriesScanned))
                    .replace('{up}', String(lastSyncReport.blobsUploaded))
                    .replace('{down}', String(lastSyncReport.blobsDownloaded))
                    .replace('{skipped}', String(lastSyncReport.blobsSkipped))
                    .replace('{kb}', (lastSyncReport.bytesTransferred / 1024).toFixed(1))}
                </div>
              ) : null}

              <div className="space-y-2 border-t border-[var(--app-border)] pt-3">
                <div className="font-semibold text-[var(--app-fg)]">{t.wave4.cachePruneTitle}</div>
                <div className="flex flex-wrap items-end gap-2">
                  <div className="w-36">
                    <NumberScrubberInput
                      label={t.wave4.cachePruneMaxAgeDays}
                      ariaLabel={t.wave4.cachePruneMaxAgeDays}
                      min={0}
                      max={365}
                      step={1}
                      value={pruneMaxAgeDays}
                      onChange={(v) => setPruneMaxAgeDays(Math.max(0, Math.round(v)))}
                    />
                  </div>
                  <div className="w-36">
                    <NumberScrubberInput
                      label={t.wave4.cachePruneMaxMb}
                      ariaLabel={t.wave4.cachePruneMaxMb}
                      min={0}
                      max={10240}
                      step={32}
                      value={pruneMaxMb}
                      onChange={(v) => setPruneMaxMb(Math.max(0, Math.round(v)))}
                    />
                  </div>
                  <Button
                    size="sm"
                    variant="secondary"
                    disabled={pruneMutation.isPending}
                    onClick={() => pruneMutation.mutate(true)}
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                    {t.wave4.cachePruneDryRun}
                  </Button>
                  {prunePreview && prunePreview.dryRun ? (
                    <Button
                      size="sm"
                      variant="danger"
                      disabled={pruneMutation.isPending}
                      onClick={() => setConfirmPruneOpen(true)}
                    >
                      {t.wave4.cachePruneExecute}
                    </Button>
                  ) : null}
                </div>
                {prunePreview ? (
                  <p className="font-mono text-[11px] text-[var(--app-fg-muted)]">
                    {t.wave4.cachePrunePreviewText
                      .replace('{entries}', String(prunePreview.entriesRemoved))
                      .replace('{blobs}', String(prunePreview.blobsRemoved))
                      .replace('{kb}', (prunePreview.bytesReclaimed / 1024).toFixed(1))
                      .replace('{remKb}', (prunePreview.remainingBytes / 1024).toFixed(1))}
                  </p>
                ) : null}
              </div>
            </>
          ) : (
            <EmptyState minimal title={t.app.loading} />
          )}
        </CardContent>
      </Card>

      <ConfirmDialog
        open={confirmPruneOpen}
        onOpenChange={setConfirmPruneOpen}
        title={t.wave4.cachePruneConfirmTitle}
        description={t.wave4.cachePruneConfirmDesc}
        confirmLabel={t.wave4.cachePruneConfirmAction}
        cancelLabel={t.app.cancel}
        danger
        loading={pruneMutation.isPending}
        onConfirm={() => {
          setConfirmPruneOpen(false)
          pruneMutation.mutate(false)
        }}
      />
    </>
  )
}
