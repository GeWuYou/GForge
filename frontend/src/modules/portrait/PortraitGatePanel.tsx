import { useEffect, useState } from 'react'
import { formatApiError } from '@/api/formatError'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  AppSelect,
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  NumberScrubberInput,
} from '@gewuyou/gkit-ui'
import {
  AlertTriangle,
  CheckCircle2,
  Download,
  Link2,
  RefreshCw,
  ShieldCheck,
  XCircle,
} from 'lucide-react'
import {
  auditPortrait,
  createDelivery,
  exportPortrait,
  type AssetFeedback,
  type PortraitAuditReport,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { SnapshotHistoryPanel } from '@/components/SnapshotHistoryPanel'
import { AssetReviewPanel } from '@/components/review/AssetReviewPanel'
import { useI18n } from '@/locales'

const HARD_GATES = ['A', 'B', 'C', 'F', 'U', 'S6'] as const

export interface PortraitGatePanelProps {
  workspaceSlug: string
  portraitId: string
  portraitName: string
  audit: PortraitAuditReport
  feedback: AssetFeedback
}

export function PortraitGatePanel({
  workspaceSlug,
  portraitId,
  portraitName,
  audit,
  feedback,
}: PortraitGatePanelProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [liveAudit, setLiveAudit] = useState<PortraitAuditReport>(audit)
  const [phases, setPhases] = useState<number>(audit.phases || 12)
  const [grid, setGrid] = useState<number>(audit.grid || 12)
  const [exportTarget, setExportTarget] = useState<'godot' | 'unity' | 'unreal'>('godot')

  useEffect(() => {
    setLiveAudit(audit)
  }, [audit])

  const reAuditMutation = useMutation({
    mutationFn: () => auditPortrait(workspaceSlug, portraitId, { phases, grid }),
    onSuccess: (report) => {
      setLiveAudit(report)
      void queryClient.invalidateQueries({ queryKey: ['portraits', workspaceSlug] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const deliveryMutation = useMutation({
    mutationFn: () =>
      createDelivery({
        workspaceSlug,
        domain: 'portrait',
        targetId: portraitId,
        title: `Portrait ${portraitName || portraitId}`,
      }),
    onSuccess: () => {
      showToast('success', t.portrait.deliveryCreated)
      void queryClient.invalidateQueries({ queryKey: ['deliveries'] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const exportMutation = useMutation({
    mutationFn: () =>
      exportPortrait(workspaceSlug, portraitId, { targets: [exportTarget], layerFormat: 'webp' }),
    onSuccess: (res) => {
      showToast('success', `${t.palette.exportArtifactsTitle}: ${res.artifacts.length}`)
      void queryClient.invalidateQueries({ queryKey: ['deliveries'] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const gateG = liveAudit.gates.G

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <ShieldCheck className="h-4 w-4 text-[var(--app-primary)]" />
            <CardTitle>{t.portrait.gatesTitle}</CardTitle>
          </div>
          <Badge variant={liveAudit.passed ? 'success' : 'danger'}>
            {liveAudit.passed ? t.portrait.gatesAllPassed : t.portrait.gatesFailures}
          </Badge>
        </CardHeader>

        <CardContent className="space-y-3 text-xs">
          <div className="flex flex-wrap items-center gap-2 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2">
            <div className="w-24">
              <NumberScrubberInput
                label="Ph"
                min={4}
                max={48}
                step={1}
                ariaLabel={t.portrait.phasesLabel}
                value={phases}
                onChange={(v) => setPhases(Math.max(4, Math.min(48, Math.round(v))))}
              />
            </div>
            <div className="w-24">
              <NumberScrubberInput
                label="Gr"
                min={4}
                max={32}
                step={1}
                ariaLabel={t.portrait.gridLabel}
                value={grid}
                onChange={(v) => setGrid(Math.max(4, Math.min(32, Math.round(v))))}
              />
            </div>
            <Button
              size="sm"
              variant="secondary"
              className="ml-auto"
              disabled={reAuditMutation.isPending}
              onClick={() => reAuditMutation.mutate()}
            >
              <RefreshCw className="h-3.5 w-3.5" />
              {reAuditMutation.isPending ? t.portrait.auditing : t.portrait.reAudit}
            </Button>
          </div>

          <div className="space-y-2">
            {HARD_GATES.map((key) => {
              const gate = liveAudit.gates[key]
              if (!gate) return null
              const dispEntries = gate.maxDispPx ? Object.entries(gate.maxDispPx) : []
              return (
                <div
                  key={key}
                  className="space-y-1.5 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-mono font-semibold text-[var(--app-fg)]">
                      Gate {key} · {gate.name}
                    </span>
                    <Badge variant={gate.passed ? 'success' : 'danger'}>
                      {gate.passed ? (
                        <CheckCircle2 className="h-3 w-3" />
                      ) : (
                        <XCircle className="h-3 w-3" />
                      )}
                      <span>{gate.passed ? t.portrait.gatePass : t.portrait.gateFail}</span>
                    </Badge>
                  </div>

                  {dispEntries.length > 0 ? (
                    <div className="flex flex-wrap gap-1.5 font-mono text-[10px]">
                      {dispEntries.map(([lid, px]) => (
                        <span
                          key={lid}
                          className="rounded border border-[var(--app-border)] bg-[var(--app-surface)] px-1.5 py-0.5 text-[var(--app-fg-muted)]"
                        >
                          {lid}: {px.toFixed(1)}px
                        </span>
                      ))}
                    </div>
                  ) : null}

                  {gate.failures && gate.failures.length > 0 ? (
                    <div className="space-y-0.5 text-[11px] text-[var(--app-danger)]">
                      {gate.failures.map((msg) => (
                        <div key={msg}>• {msg}</div>
                      ))}
                    </div>
                  ) : null}
                </div>
              )
            })}
          </div>

          {gateG ? (
            <div className="space-y-1.5 rounded-[var(--app-radius-control)] border border-[var(--app-warning-border)] bg-[var(--app-warning-soft)] p-2.5">
              <div className="flex items-center justify-between gap-2">
                <span className="flex items-center gap-1.5 font-mono font-semibold text-[var(--app-warning)]">
                  <AlertTriangle className="h-3.5 w-3.5" />
                  Gate G · {gateG.name}
                </span>
                <Badge variant="warning">
                  {gateG.warnings?.length ?? 0} {t.portrait.gateWarn}
                </Badge>
              </div>
              {gateG.warnings && gateG.warnings.length > 0 ? (
                <div className="space-y-0.5 text-[11px] text-[var(--app-fg)]">
                  {gateG.warnings.map((w) => (
                    <div key={w}>• {w}</div>
                  ))}
                </div>
              ) : null}
            </div>
          ) : null}

          <div className="flex items-center gap-2 border-t border-[var(--app-border)] pt-2.5">
            <div className="flex-1">
              <AppSelect
                layout="field"
                value={exportTarget}
                onValueChange={(v) => setExportTarget(v as 'godot' | 'unity' | 'unreal')}
                ariaLabel={t.p2.exportEngineLabel}
                options={[
                  { value: 'godot', label: t.p2.exportEngineGodot },
                  { value: 'unity', label: t.p2.exportEngineUnity },
                  { value: 'unreal', label: t.p2.exportEngineUnreal },
                ]}
              />
            </div>
            <Button
              variant="default"
              size="sm"
              disabled={exportMutation.isPending}
              onClick={() => exportMutation.mutate()}
            >
              <Download className="h-3.5 w-3.5" />
              {exportMutation.isPending ? t.palette.exporting : t.palette.exportRun}
            </Button>
          </div>

          <Button
            variant="soft"
            data-action-layout="block"
            className="w-full"
            disabled={deliveryMutation.isPending}
            onClick={() => deliveryMutation.mutate()}
          >
            <Link2 className="h-3.5 w-3.5" />
            {deliveryMutation.isPending ? t.portrait.creatingDelivery : t.portrait.createDelivery}
          </Button>
        </CardContent>
      </Card>

      <SnapshotHistoryPanel
        workspaceSlug={workspaceSlug}
        domain="portrait"
        targetId={portraitId}
        invalidateKeys={[
          ['portrait', workspaceSlug, portraitId],
          ['portraits', workspaceSlug],
        ]}
      />

      <AssetReviewPanel
        workspaceSlug={workspaceSlug}
        domain="portrait"
        targetId={portraitId}
        title={t.portrait.feedbackTitle}
        notesPlaceholder={t.portrait.feedbackNotesPlaceholder}
        feedback={feedback}
        invalidateKeys={[
          ['portrait', workspaceSlug, portraitId],
          ['portraits', workspaceSlug],
        ]}
      />
    </div>
  )
}
