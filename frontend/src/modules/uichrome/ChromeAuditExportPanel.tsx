import { useEffect, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  CheckCircle2,
  Download,
  ExternalLink,
  MessageSquare,
  RefreshCw,
  ShieldCheck,
  XCircle,
} from 'lucide-react'
import {
  auditUiChrome,
  exportUiChrome,
  saveAssetFeedback,
  type AssetFeedback,
  type ExportUiChromeResponse,
  type FeedbackStatus,
  type UiChromeAuditReport,
  type UiChromeExportTarget,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AppCheckbox } from '@/components/AppCheckbox'
import { AppSelect } from '@/components/AppSelect'
import { useI18n } from '@/locales'

const EXPORT_TARGETS: readonly UiChromeExportTarget[] = ['png', 'godot']
const FEEDBACK_STATUSES: readonly FeedbackStatus[] = ['pending', 'approved', 'revise', 'dropped']

export interface ChromeAuditExportPanelProps {
  workspaceSlug: string
  chromeId: string
  activePlateId: string
  audit: UiChromeAuditReport
  feedback: AssetFeedback
}

export function ChromeAuditExportPanel({
  workspaceSlug,
  chromeId,
  activePlateId,
  audit,
  feedback,
}: ChromeAuditExportPanelProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [liveAudit, setLiveAudit] = useState<UiChromeAuditReport>(audit)
  const [selectedTargets, setSelectedTargets] = useState<UiChromeExportTarget[]>(['png', 'godot'])
  const [createDelivery, setCreateDelivery] = useState(true)
  const [exportResult, setExportResult] = useState<ExportUiChromeResponse | null>(null)
  const [fbStatus, setFbStatus] = useState<FeedbackStatus>(feedback.status)
  const [fbNotes, setFbNotes] = useState(feedback.notes ?? '')
  const [fbSavedTick, setFbSavedTick] = useState(false)

  useEffect(() => {
    setLiveAudit(audit)
  }, [audit])

  useEffect(() => {
    setFbStatus(feedback.status)
    setFbNotes(feedback.notes ?? '')
  }, [feedback.targetId, feedback.status, feedback.notes])

  const reAuditMutation = useMutation({
    mutationFn: () => auditUiChrome(workspaceSlug, chromeId),
    onSuccess: (report) => {
      setLiveAudit(report)
      void queryClient.invalidateQueries({ queryKey: ['ui-chromes', workspaceSlug] })
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const exportMutation = useMutation({
    mutationFn: () =>
      exportUiChrome(workspaceSlug, chromeId, {
        targets: selectedTargets,
        createDelivery,
      }),
    onSuccess: (res) => {
      setExportResult(res)
      void queryClient.invalidateQueries({ queryKey: ['deliveries'] })
      showToast('success', `${t.uiChrome.exportArtifactsTitle}: ${res.artifacts.length}`)
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const feedbackMutation = useMutation({
    mutationFn: () =>
      saveAssetFeedback(workspaceSlug, 'uichrome', chromeId, {
        status: fbStatus,
        notes: fbNotes.trim() || undefined,
      }),
    onSuccess: () => {
      setFbSavedTick(true)
      setTimeout(() => setFbSavedTick(false), 2000)
      showToast('success', t.palette.feedbackSaved)
      void queryClient.invalidateQueries({ queryKey: ['ui-chrome', workspaceSlug, chromeId] })
      void queryClient.invalidateQueries({ queryKey: ['ui-chromes', workspaceSlug] })
      void queryClient.invalidateQueries({ queryKey: ['reviews', workspaceSlug] })
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const toggleTarget = (target: UiChromeExportTarget) => {
    setSelectedTargets((prev) =>
      prev.includes(target) ? prev.filter((item) => item !== target) : [...prev, target],
    )
  }

  const plateResults = liveAudit.plateResults.filter(
    (r) => !r.plateId || r.plateId === activePlateId || !r.passed,
  )

  return (
    <div className="space-y-4">
      {/* UIB001–UIB005 Quantitative Gates */}
      <AppCard>
        <AppCardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <ShieldCheck className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle>{t.uiChrome.gatesTitle}</AppCardTitle>
          </div>
          <div className="flex items-center gap-1.5">
            <AppBadge tone={liveAudit.passed ? 'success' : 'danger'}>
              {liveAudit.passed
                ? t.uiChrome.gatesAllPassed
                : `${liveAudit.failCount} ${t.uiChrome.gatesFailures}`}
            </AppBadge>
            <AppButton
              size="sm"
              variant="ghost"
              disabled={reAuditMutation.isPending}
              onClick={() => reAuditMutation.mutate()}
            >
              <RefreshCw className="h-3.5 w-3.5" />
              {reAuditMutation.isPending ? t.uiChrome.auditing : t.uiChrome.reAudit}
            </AppButton>
          </div>
        </AppCardHeader>
        <AppCardContent className="space-y-3">
          {plateResults.map((pr, idx) => {
            const deltas = pr.metrics.edgeDeltas ?? {}
            const cov = pr.metrics.edgeOpaqueCoverage ?? {}
            const covVals = Object.values(cov)
            const minCov = covVals.length > 0 ? Math.min(...covVals) : null
            return (
              <div
                key={`${pr.plateId ?? 'p'}-${pr.state ?? idx}`}
                className="space-y-1.5 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5 text-xs"
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="truncate font-mono font-semibold text-[var(--app-fg)]">
                    {pr.plateId ?? pr.path}
                    {pr.state ? ` · ${pr.state}` : ''}
                  </span>
                  <AppBadge tone={pr.passed ? 'success' : 'danger'}>
                    {pr.passed ? 'PASS' : 'FAIL'}
                  </AppBadge>
                </div>
                <div className="grid grid-cols-2 gap-1.5 text-[11px] text-[var(--app-fg-muted)]">
                  <div>
                    <span className="block text-[10px] text-[var(--app-fg-faint)]">
                      {t.uiChrome.edgeDeltas}
                    </span>
                    <span className="font-mono text-[var(--app-fg)]">
                      {(deltas.top ?? 0).toFixed(0)}/{(deltas.bottom ?? 0).toFixed(0)}/
                      {(deltas.left ?? 0).toFixed(0)}/{(deltas.right ?? 0).toFixed(0)}
                    </span>
                  </div>
                  <div>
                    <span className="block text-[10px] text-[var(--app-fg-faint)]">
                      {t.uiChrome.symmetryDiff}
                    </span>
                    <span className="font-mono text-[var(--app-fg)]">
                      {pr.metrics.horizontalSymmetryDiff.toFixed(2)}
                    </span>
                  </div>
                  <div>
                    <span className="block text-[10px] text-[var(--app-fg-faint)]">
                      {t.uiChrome.opaqueCoverage}
                    </span>
                    <span className="font-mono text-[var(--app-fg)]">
                      {minCov !== null ? `${Math.round(minCov * 100)}%` : '—'}
                    </span>
                  </div>
                  <div>
                    <span className="block text-[10px] text-[var(--app-fg-faint)]">
                      {t.uiChrome.marginBounds}
                    </span>
                    <span className="font-mono text-[var(--app-fg)]">
                      {pr.metrics.marginBounds
                        ? pr.metrics.marginBounds.passed
                          ? t.uiChrome.marginBoundsOk
                          : t.uiChrome.marginBoundsBad
                        : '—'}
                    </span>
                  </div>
                </div>
              </div>
            )
          })}

          {liveAudit.findings.length > 0 ? (
            <div className="space-y-1.5">
              {liveAudit.findings.map((finding, idx) => (
                <div
                  key={`${finding.gate}-${finding.plateId ?? ''}-${finding.state ?? idx}`}
                  className="rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2 text-xs"
                >
                  <div className="flex items-center justify-between gap-2">
                    <AppBadge tone={finding.passed ? 'success' : 'danger'} className="font-mono">
                      {finding.passed ? (
                        <CheckCircle2 className="h-3 w-3" />
                      ) : (
                        <XCircle className="h-3 w-3" />
                      )}
                      <span>{finding.gate}</span>
                    </AppBadge>
                    <span className="font-mono text-[11px] text-[var(--app-fg-muted)]">
                      {finding.metric.toFixed(2)} / {finding.threshold.toFixed(2)}
                    </span>
                  </div>
                  <p className="mt-1 text-[var(--app-fg)]">{finding.message}</p>
                </div>
              ))}
            </div>
          ) : null}
        </AppCardContent>
      </AppCard>

      {/* Export 9-Slice Assets */}
      <AppCard>
        <AppCardHeader>
          <div className="flex items-center gap-2">
            <Download className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle>{t.uiChrome.exportTitle}</AppCardTitle>
          </div>
        </AppCardHeader>
        <AppCardContent className="space-y-3">
          <div className="space-y-1.5">
            {EXPORT_TARGETS.map((target) => (
              <label
                key={target}
                className="flex cursor-pointer items-center gap-2 text-xs text-[var(--app-fg)]"
              >
                <AppCheckbox
                  checked={selectedTargets.includes(target)}
                  onCheckedChange={() => toggleTarget(target)}
                  ariaLabel={t.uiChrome.exportTargets[target]}
                />
                <span>{t.uiChrome.exportTargets[target]}</span>
              </label>
            ))}
          </div>

          <label className="flex cursor-pointer items-center gap-2 border-t border-[var(--app-border)] pt-2.5 text-xs text-[var(--app-fg-muted)]">
            <AppCheckbox
              checked={createDelivery}
              onCheckedChange={setCreateDelivery}
              ariaLabel={t.uiChrome.exportCreateDelivery}
            />
            <span>{t.uiChrome.exportCreateDelivery}</span>
          </label>

          <AppButton
            variant="primary"
            className="w-full"
            disabled={selectedTargets.length === 0 || exportMutation.isPending}
            onClick={() => exportMutation.mutate()}
          >
            <Download className="h-3.5 w-3.5" />
            {exportMutation.isPending ? t.uiChrome.exporting : t.uiChrome.exportRun}
          </AppButton>

          {exportResult ? (
            <div className="space-y-2 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5 text-xs">
              <div className="flex items-center justify-between gap-2">
                <span className="font-semibold text-[var(--app-fg)]">
                  {t.uiChrome.exportArtifactsTitle} ({exportResult.artifacts.length})
                </span>
                {exportResult.delivery ? (
                  <a
                    href={exportResult.delivery.studioUrl}
                    target="_blank"
                    rel="noreferrer"
                    className="inline-flex items-center gap-1 font-medium text-[var(--app-primary-text)] hover:underline"
                  >
                    <ExternalLink className="h-3 w-3" />
                    {t.uiChrome.exportDeliveryLink}
                  </a>
                ) : null}
              </div>
              <div className="space-y-1">
                {exportResult.artifacts.map((art) => (
                  <div
                    key={`${art.plateId}-${art.state}-${art.path}`}
                    className="rounded-xs border border-[var(--app-border)] bg-[var(--app-surface)] px-2 py-1"
                  >
                    <div className="truncate font-mono text-[11px] text-[var(--app-fg)]">
                      {art.path}
                    </div>
                    <div className="flex justify-between font-mono text-[10px] text-[var(--app-fg-faint)]">
                      <span>sha256: {art.sha256.slice(0, 12)}…</span>
                      <span>{art.bytes} B</span>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          ) : null}
        </AppCardContent>
      </AppCard>

      {/* Review Feedback */}
      <AppCard>
        <AppCardHeader>
          <div className="flex items-center gap-2">
            <MessageSquare className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle>{t.uiChrome.feedbackTitle}</AppCardTitle>
          </div>
          {fbSavedTick ? (
            <AppBadge tone="success">
              <CheckCircle2 className="h-3 w-3" />
              {t.palette.feedbackSaved}
            </AppBadge>
          ) : null}
        </AppCardHeader>
        <AppCardContent className="space-y-3">
          <AppSelect
            value={fbStatus}
            onValueChange={(val) => setFbStatus(val as FeedbackStatus)}
            ariaLabel={t.palette.feedbackStatus}
            className="w-full"
            options={FEEDBACK_STATUSES.map((status) => ({
              value: status,
              label: t.palette.feedbackStatuses[status],
            }))}
          />
          <textarea
            rows={3}
            aria-label={t.palette.feedbackNotes}
            value={fbNotes}
            onChange={(e) => setFbNotes(e.target.value)}
            placeholder={t.uiChrome.feedbackNotesPlaceholder}
            className="w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] p-2.5 text-xs text-[var(--app-fg)] placeholder:text-[var(--app-fg-faint)]"
          />
          <AppButton
            variant="soft"
            className="w-full"
            disabled={feedbackMutation.isPending}
            onClick={() => feedbackMutation.mutate()}
          >
            {feedbackMutation.isPending ? t.palette.feedbackSaving : t.palette.feedbackSave}
          </AppButton>
        </AppCardContent>
      </AppCard>
    </div>
  )
}
