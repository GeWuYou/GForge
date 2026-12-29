import { useEffect, useState } from 'react'
import { formatApiError } from '@/api/formatError'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  AppCheckbox,
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from '@gewuyou/gkit-ui'
import { CheckCircle2, Download, RefreshCw, ShieldCheck, XCircle } from 'lucide-react'
import {
  auditTileset,
  exportTileset,
  type AssetFeedback,
  type ExportTilesetResponse,
  type TilesetAuditReport,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { SnapshotHistoryPanel } from '@/components/SnapshotHistoryPanel'
import { AssetReviewPanel } from '@/components/review/AssetReviewPanel'
import { useI18n } from '@/locales'

export interface TilesetAuditExportPanelProps {
  workspaceSlug: string
  tilesetId: string
  audit: TilesetAuditReport
  feedback: AssetFeedback
}

export function TilesetAuditExportPanel({
  workspaceSlug,
  tilesetId,
  audit,
  feedback,
}: TilesetAuditExportPanelProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [liveAudit, setLiveAudit] = useState<TilesetAuditReport>(audit)
  const [targets, setTargets] = useState<('godot' | 'unity')[]>(['godot', 'unity'])
  const [exportRes, setExportRes] = useState<ExportTilesetResponse | null>(null)

  useEffect(() => {
    setLiveAudit(audit)
  }, [audit])

  useEffect(() => {
    setExportRes(null)
  }, [workspaceSlug, tilesetId])

  const reAuditMutation = useMutation({
    mutationFn: () => auditTileset(workspaceSlug, tilesetId),
    onSuccess: (report) => {
      setLiveAudit(report)
      showToast('success', t.p2.tileset.reAuditedToast)
      void queryClient.invalidateQueries({ queryKey: ['tilesets', workspaceSlug] })
      void queryClient.invalidateQueries({ queryKey: ['tileset', workspaceSlug, tilesetId] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const exportMutation = useMutation({
    mutationFn: () => exportTileset(workspaceSlug, tilesetId, { targets, createDelivery: true }),
    onSuccess: (res) => {
      setExportRes(res)
      showToast('success', `${t.p2.tileset.exportedToast} (${res.artifacts.length})`)
      void queryClient.invalidateQueries({ queryKey: ['deliveries'] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const toggleTarget = (target: 'godot' | 'unity') => {
    setTargets((prev) =>
      prev.includes(target) ? prev.filter((item) => item !== target) : [...prev, target],
    )
  }

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <ShieldCheck className="h-4 w-4 text-[var(--app-primary)]" />
            <CardTitle>{t.p2.tileset.gatesTitle}</CardTitle>
          </div>
          <div className="flex items-center gap-1.5">
            <Badge variant={liveAudit.passed ? 'success' : 'danger'}>
              {liveAudit.passed ? t.p1.statusPass : `${liveAudit.failCount} ${t.p1.statusFail}`}
            </Badge>
            <Button
              size="sm"
              variant="ghost"
              disabled={reAuditMutation.isPending}
              onClick={() => reAuditMutation.mutate()}
            >
              <RefreshCw className="h-3.5 w-3.5" />
              {reAuditMutation.isPending ? t.p2.tileset.auditing : t.p2.tileset.reAudit}
            </Button>
          </div>
        </CardHeader>
        <CardContent className="space-y-2 text-xs">
          <div className="grid grid-cols-2 gap-2">
            <div className="rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2">
              <div className="text-[10px] text-[var(--app-fg-faint)]">
                {t.p2.tileset.coverageLabel}
              </div>
              <div className="font-mono text-sm font-semibold text-[var(--app-fg)]">
                {liveAudit.coveragePct.toFixed(1)}% ({liveAudit.presentSlots}/
                {liveAudit.expectedSlots})
              </div>
            </div>
            <div className="rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2">
              <div className="text-[10px] text-[var(--app-fg-faint)]">
                {t.p2.tileset.maxSeamDelta}
              </div>
              <div className="font-mono text-sm font-semibold text-[var(--app-fg)]">
                {liveAudit.maxSeamDeltaE.toFixed(2)} · {liveAudit.maxEdgeBleedPx.toFixed(2)}px
              </div>
            </div>
          </div>

          {(liveAudit.findings ?? []).map((f) => (
            <div
              key={f.gate}
              className="rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2"
            >
              <div className="flex items-center justify-between gap-2">
                <Badge variant={f.passed ? 'success' : 'danger'} className="font-mono">
                  {f.passed ? (
                    <CheckCircle2 className="h-3 w-3" />
                  ) : (
                    <XCircle className="h-3 w-3" />
                  )}
                  <span>{f.gate}</span>
                </Badge>
                <span className="font-mono text-[10px] text-[var(--app-fg-muted)]">
                  {f.metric.toFixed(1)} / {f.threshold.toFixed(1)}
                </span>
              </div>
              <p className="mt-1 text-[var(--app-fg)]">{f.message}</p>
            </div>
          ))}

          {(liveAudit.missingBitmasks ?? []).length > 0 ? (
            <div className="rounded-lg border border-[var(--app-danger-border)] bg-[var(--app-danger-soft)] p-2 font-mono text-[11px] text-[var(--app-danger)]">
              {t.p2.tileset.missingMasks}:{' '}
              {(liveAudit.missingBitmasks ?? []).slice(0, 12).join(', ')}
            </div>
          ) : null}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Download className="h-4 w-4 text-[var(--app-primary)]" />
            <CardTitle>{t.p2.tileset.exportTitle}</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="space-y-3 text-xs">
          <div className="space-y-1.5">
            {(['godot', 'unity'] as const).map((target) => (
              <label key={target} className="flex cursor-pointer items-center gap-2">
                <AppCheckbox
                  checked={targets.includes(target)}
                  onCheckedChange={() => toggleTarget(target)}
                  ariaLabel={target === 'godot' ? t.p2.exportEngineGodot : t.p2.exportEngineUnity}
                />
                <span>
                  {target === 'godot'
                    ? `${t.p2.exportEngineGodot} TileSet (.tres)`
                    : `${t.p2.exportEngineUnity} RuleTile (.json)`}
                </span>
              </label>
            ))}
          </div>
          <Button
            variant="default"
            data-action-layout="block"
            className="w-full"
            disabled={targets.length === 0 || exportMutation.isPending}
            onClick={() => exportMutation.mutate()}
          >
            <Download className="h-3.5 w-3.5" />
            {exportMutation.isPending ? t.p2.tileset.exporting : t.p2.tileset.exportRun}
          </Button>
          {exportRes ? (
            <div className="space-y-1 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2 font-mono text-[10px]">
              {exportRes.artifacts.map((art) => (
                <div key={art.path} className="truncate text-[var(--app-fg)]">
                  [{art.target}] {art.path}
                </div>
              ))}
            </div>
          ) : null}
        </CardContent>
      </Card>

      <SnapshotHistoryPanel
        workspaceSlug={workspaceSlug}
        domain="tileset"
        targetId={tilesetId}
        invalidateKeys={[
          ['tileset', workspaceSlug, tilesetId],
          ['tilesets', workspaceSlug],
        ]}
      />

      <AssetReviewPanel
        workspaceSlug={workspaceSlug}
        domain="tileset"
        targetId={tilesetId}
        title={t.p2.tileset.feedbackTitle}
        notesPlaceholder={t.p2.tileset.feedbackPlaceholder}
        feedback={feedback}
        invalidateKeys={[
          ['tileset', workspaceSlug, tilesetId],
          ['tilesets', workspaceSlug],
        ]}
      />
    </div>
  )
}
