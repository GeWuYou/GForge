import { useEffect, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  AlertTriangle,
  CheckCircle2,
  Link2,
  MessageSquare,
  RefreshCw,
  ShieldCheck,
  XCircle,
} from 'lucide-react'
import {
  auditPortrait,
  createDelivery,
  saveAssetFeedback,
  type AssetFeedback,
  type FeedbackStatus,
  type PortraitAuditReport,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AppSelect } from '@/components/AppSelect'
import { useI18n } from '@/locales'

const HARD_GATES = ['A', 'B', 'C', 'F', 'U', 'S6'] as const
const FEEDBACK_STATUSES: readonly FeedbackStatus[] = ['pending', 'approved', 'revise', 'dropped']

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
    mutationFn: () => auditPortrait(workspaceSlug, portraitId, { phases, grid }),
    onSuccess: (report) => {
      setLiveAudit(report)
      void queryClient.invalidateQueries({ queryKey: ['portraits', workspaceSlug] })
    },
    onError: (err: Error) => showToast('error', err.message),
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
    onError: (err: Error) => showToast('error', err.message),
  })

  const feedbackMutation = useMutation({
    mutationFn: () =>
      saveAssetFeedback(workspaceSlug, 'portrait', portraitId, {
        status: fbStatus,
        notes: fbNotes.trim() || undefined,
      }),
    onSuccess: () => {
      setFbSavedTick(true)
      setTimeout(() => setFbSavedTick(false), 2000)
      showToast('success', t.palette.feedbackSaved)
      void queryClient.invalidateQueries({ queryKey: ['portrait', workspaceSlug, portraitId] })
      void queryClient.invalidateQueries({ queryKey: ['portraits', workspaceSlug] })
      void queryClient.invalidateQueries({ queryKey: ['reviews', workspaceSlug] })
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const gateG = liveAudit.gates.G

  return (
    <div className="space-y-4">
      <AppCard>
        <AppCardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <ShieldCheck className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle>{t.portrait.gatesTitle}</AppCardTitle>
          </div>
          <AppBadge tone={liveAudit.passed ? 'success' : 'danger'}>
            {liveAudit.passed ? t.portrait.gatesAllPassed : t.portrait.gatesFailures}
          </AppBadge>
        </AppCardHeader>

        <AppCardContent className="space-y-3 text-xs">
          {/* Configurable Re-Audit Controls */}
          <div className="flex flex-wrap items-end gap-2 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2">
            <label className="w-20 space-y-0.5">
              <span className="text-[10px] text-[var(--app-fg-faint)]">
                {t.portrait.phasesLabel}
              </span>
              <input
                type="number"
                min={4}
                max={48}
                aria-label={t.portrait.phasesLabel}
                value={phases}
                onChange={(e) => setPhases(Math.max(4, Number(e.target.value) || 12))}
                className="h-7 w-full rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-1.5 font-mono text-[11px] text-[var(--app-fg)]"
              />
            </label>
            <label className="w-20 space-y-0.5">
              <span className="text-[10px] text-[var(--app-fg-faint)]">{t.portrait.gridLabel}</span>
              <input
                type="number"
                min={4}
                max={32}
                aria-label={t.portrait.gridLabel}
                value={grid}
                onChange={(e) => setGrid(Math.max(4, Number(e.target.value) || 12))}
                className="h-7 w-full rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-1.5 font-mono text-[11px] text-[var(--app-fg)]"
              />
            </label>
            <AppButton
              size="sm"
              variant="secondary"
              className="ml-auto"
              disabled={reAuditMutation.isPending}
              onClick={() => reAuditMutation.mutate()}
            >
              <RefreshCw className="h-3.5 w-3.5" />
              {reAuditMutation.isPending ? t.portrait.auditing : t.portrait.reAudit}
            </AppButton>
          </div>

          {/* 6 Hard Gates */}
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
                    <AppBadge tone={gate.passed ? 'success' : 'danger'}>
                      {gate.passed ? (
                        <CheckCircle2 className="h-3 w-3" />
                      ) : (
                        <XCircle className="h-3 w-3" />
                      )}
                      <span>{gate.passed ? t.portrait.gatePass : t.portrait.gateFail}</span>
                    </AppBadge>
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

          {/* Advisory Gate G */}
          {gateG ? (
            <div className="space-y-1.5 rounded-[var(--app-radius-control)] border border-[var(--app-warning-border)] bg-[var(--app-warning-soft)] p-2.5">
              <div className="flex items-center justify-between gap-2">
                <span className="flex items-center gap-1.5 font-mono font-semibold text-[var(--app-warning)]">
                  <AlertTriangle className="h-3.5 w-3.5" />
                  Gate G · {gateG.name}
                </span>
                <AppBadge tone="warning">
                  {gateG.warnings?.length ?? 0} {t.portrait.gateWarn}
                </AppBadge>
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

          <AppButton
            variant="soft"
            className="w-full"
            disabled={deliveryMutation.isPending}
            onClick={() => deliveryMutation.mutate()}
          >
            <Link2 className="h-3.5 w-3.5" />
            {deliveryMutation.isPending ? t.portrait.creatingDelivery : t.portrait.createDelivery}
          </AppButton>
        </AppCardContent>
      </AppCard>

      {/* Review Feedback */}
      <AppCard>
        <AppCardHeader>
          <div className="flex items-center gap-2">
            <MessageSquare className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle>{t.portrait.feedbackTitle}</AppCardTitle>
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
            placeholder={t.portrait.feedbackNotesPlaceholder}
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
