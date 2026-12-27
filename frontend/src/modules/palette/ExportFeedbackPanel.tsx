import { useEffect, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { CheckCircle2, Download, ExternalLink, MessageSquare, ShieldCheck } from 'lucide-react'
import {
  exportPalette,
  savePaletteFeedback,
  type ExportPaletteResponse,
  type ExportTarget,
  type FeedbackStatus,
  type PaletteAuditReport,
  type PaletteFeedback,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AppCheckbox } from '@/components/AppCheckbox'
import { AppSelect } from '@/components/AppSelect'
import { GateBadge } from '@/components/GateBadge'
import { useI18n } from '@/locales'

export interface ExportFeedbackPanelProps {
  workspaceSlug: string
  paletteId: string
  audit: PaletteAuditReport
  feedback: PaletteFeedback
  activeBiomeId: string
  isLivePreview?: boolean
  section?: 'all' | 'gates-export' | 'feedback'
}

const ALL_EXPORT_TARGETS: readonly ExportTarget[] = [
  'lut',
  'ramp',
  'godot',
  'aseprite',
  'gframework',
] as const

const FEEDBACK_STATUSES: readonly FeedbackStatus[] = [
  'pending',
  'approved',
  'revise',
  'dropped',
] as const

export function ExportFeedbackPanel({
  workspaceSlug,
  paletteId,
  audit,
  feedback,
  activeBiomeId,
  isLivePreview = false,
  section = 'all',
}: ExportFeedbackPanelProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [selectedTargets, setSelectedTargets] = useState<ExportTarget[]>([
    'lut',
    'ramp',
    'godot',
    'aseprite',
    'gframework',
  ])
  const [createDelivery, setCreateDelivery] = useState(true)
  const [exportResult, setExportResult] = useState<ExportPaletteResponse | null>(null)

  const [fbStatus, setFbStatus] = useState<FeedbackStatus>(feedback.status)
  const [fbNotes, setFbNotes] = useState(feedback.notes ?? '')
  const [biomeNote, setBiomeNote] = useState(
    () => feedback.biomeNotes?.find((n) => n.biomeId === activeBiomeId)?.note ?? '',
  )
  const [fbSavedTick, setFbSavedTick] = useState(false)

  useEffect(() => {
    setFbStatus(feedback.status)
    setFbNotes(feedback.notes ?? '')
  }, [feedback.paletteId, feedback.status, feedback.notes])

  useEffect(() => {
    setBiomeNote(feedback.biomeNotes?.find((n) => n.biomeId === activeBiomeId)?.note ?? '')
  }, [feedback.paletteId, feedback.biomeNotes, activeBiomeId])

  const exportMutation = useMutation({
    mutationFn: () =>
      exportPalette(workspaceSlug, paletteId, {
        targets: selectedTargets,
        createDelivery,
      }),
    onSuccess: (res) => {
      setExportResult(res)
      void queryClient.invalidateQueries({ queryKey: ['deliveries'] })
      showToast('success', `${t.palette.exportArtifactsTitle}: ${res.artifacts.length}`)
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const feedbackMutation = useMutation({
    mutationFn: () => {
      const existingOthers = (feedback.biomeNotes ?? []).filter(
        (entry) => entry.biomeId !== activeBiomeId,
      )
      const trimmedBiomeNote = biomeNote.trim()
      const nextBiomeNotes = trimmedBiomeNote
        ? [...existingOthers, { biomeId: activeBiomeId, status: fbStatus, note: trimmedBiomeNote }]
        : existingOthers
      return savePaletteFeedback(workspaceSlug, paletteId, {
        status: fbStatus,
        notes: fbNotes.trim() || undefined,
        ...(nextBiomeNotes.length > 0 ? { biomeNotes: nextBiomeNotes } : {}),
      })
    },
    onSuccess: () => {
      setFbSavedTick(true)
      setTimeout(() => setFbSavedTick(false), 2000)
      showToast('success', t.palette.feedbackSaved)
      void queryClient.invalidateQueries({ queryKey: ['palette', workspaceSlug, paletteId] })
      void queryClient.invalidateQueries({ queryKey: ['palettes', workspaceSlug] })
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const toggleTarget = (target: ExportTarget) => {
    setSelectedTargets((prev) =>
      prev.includes(target) ? prev.filter((item) => item !== target) : [...prev, target],
    )
  }

  const visibleFindings = audit.findings.filter(
    (f) => !f.biomeId || f.biomeId === activeBiomeId || !f.passed,
  )

  const showGatesAndExport = section === 'all' || section === 'gates-export'
  const showFeedback = section === 'all' || section === 'feedback'

  return (
    <div className="space-y-4">
      {/* PAL001-PAL004 Gate Status */}
      {showGatesAndExport ? (
        <AppCard>
          <AppCardHeader>
            <div className="flex items-center gap-2">
              <ShieldCheck className="h-4 w-4 text-[var(--app-primary)]" />
              <AppCardTitle>{t.palette.gatesTitle}</AppCardTitle>
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
              {isLivePreview ? <AppBadge tone="info">{t.palette.liveAuditBadge}</AppBadge> : null}
              <AppBadge tone={audit.passed ? 'success' : 'danger'}>
                {audit.passed
                  ? t.palette.gatesAllPassed
                  : `${audit.failCount} ${t.palette.gatesFailures}`}
              </AppBadge>
            </div>
          </AppCardHeader>
          <AppCardContent className="space-y-2">
            {visibleFindings.map((finding, idx) => (
              <div
                key={`${finding.code}-${finding.biomeId}-${finding.pair ?? idx}`}
                className="rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5 text-xs"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex items-center gap-1.5">
                    <GateBadge finding={finding} />
                    {finding.pair ? (
                      <span className="font-mono text-[11px] text-[var(--app-fg-muted)]">
                        {finding.pair}
                      </span>
                    ) : null}
                  </div>
                  <span className="font-mono text-[11px] text-[var(--app-fg-muted)]">
                    {t.palette.gateMetric}: {finding.metric.toFixed(2)} / {t.palette.gateThreshold}:{' '}
                    {finding.threshold.toFixed(2)}
                  </span>
                </div>
                <p className="mt-1 text-[var(--app-fg)]">{finding.message}</p>
                {finding.remediation ? (
                  <p className="mt-1 text-[11px] text-[var(--app-fg-muted)]">
                    {finding.remediation}
                  </p>
                ) : null}
              </div>
            ))}
          </AppCardContent>
        </AppCard>
      ) : null}

      {/* Export Assets */}
      {showGatesAndExport ? (
        <AppCard>
          <AppCardHeader>
            <div className="flex items-center gap-2">
              <Download className="h-4 w-4 text-[var(--app-primary)]" />
              <AppCardTitle>{t.palette.exportTitle}</AppCardTitle>
            </div>
          </AppCardHeader>
          <AppCardContent className="space-y-3">
            <div className="space-y-1.5">
              {ALL_EXPORT_TARGETS.map((target) => (
                <label
                  key={target}
                  className="flex cursor-pointer items-center gap-2 text-xs text-[var(--app-fg)]"
                >
                  <AppCheckbox
                    checked={selectedTargets.includes(target)}
                    onCheckedChange={() => toggleTarget(target)}
                    ariaLabel={t.palette.exportTargets[target]}
                  />
                  <span>{t.palette.exportTargets[target]}</span>
                </label>
              ))}
            </div>

            <label className="flex cursor-pointer items-center gap-2 border-t border-[var(--app-border)] pt-2.5 text-xs text-[var(--app-fg-muted)]">
              <AppCheckbox
                checked={createDelivery}
                onCheckedChange={setCreateDelivery}
                ariaLabel={t.palette.exportCreateDelivery}
              />
              <span>{t.palette.exportCreateDelivery}</span>
            </label>

            <AppButton
              variant="primary"
              className="w-full"
              disabled={selectedTargets.length === 0 || exportMutation.isPending}
              onClick={() => exportMutation.mutate()}
            >
              <Download className="h-3.5 w-3.5" />
              {exportMutation.isPending ? t.palette.exporting : t.palette.exportRun}
            </AppButton>

            {exportMutation.error instanceof Error ? (
              <div className="rounded-[var(--app-radius-control)] border border-[var(--app-danger-border)] bg-[var(--app-danger-soft)] p-2 text-xs text-[var(--app-danger)]">
                {exportMutation.error.message}
              </div>
            ) : null}

            {exportResult ? (
              <div className="space-y-2 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5 text-xs">
                <div className="flex items-center justify-between gap-2">
                  <span className="font-semibold text-[var(--app-fg)]">
                    {t.palette.exportArtifactsTitle} ({exportResult.artifacts.length})
                  </span>
                  {exportResult.delivery ? (
                    <a
                      href={exportResult.delivery.studioUrl}
                      target="_blank"
                      rel="noreferrer"
                      className="inline-flex items-center gap-1 font-medium text-[var(--app-primary-text)] hover:underline"
                    >
                      <ExternalLink className="h-3 w-3" />
                      {t.palette.exportDeliveryLink}
                    </a>
                  ) : null}
                </div>
                <div className="space-y-1.5">
                  {exportResult.artifacts.map((art) => (
                    <div
                      key={`${art.target}-${art.biomeId}-${art.path}`}
                      className="rounded-xs border border-[var(--app-border)] bg-[var(--app-surface)] px-2 py-1.5"
                    >
                      <div className="truncate font-mono text-[11px] text-[var(--app-fg)]">
                        {art.path}
                      </div>
                      <div className="mt-0.5 flex items-center justify-between font-mono text-[10px] text-[var(--app-fg-faint)]">
                        <span title={art.sha256}>sha256: {art.sha256.slice(0, 12)}…</span>
                        <span>{art.bytes} B</span>
                      </div>
                    </div>
                  ))}
                </div>
              </div>
            ) : null}
          </AppCardContent>
        </AppCard>
      ) : null}

      {/* Human Review Feedback */}
      {showFeedback ? (
        <AppCard>
          <AppCardHeader>
            <div className="flex items-center gap-2">
              <MessageSquare className="h-4 w-4 text-[var(--app-primary)]" />
              <AppCardTitle>{t.palette.feedbackTitle}</AppCardTitle>
            </div>
            {fbSavedTick ? (
              <AppBadge tone="success">
                <CheckCircle2 className="h-3 w-3" />
                {t.palette.feedbackSaved}
              </AppBadge>
            ) : null}
          </AppCardHeader>
          <AppCardContent className="space-y-3">
            <p className="text-xs text-[var(--app-fg-muted)]">{t.palette.feedbackSubtitle}</p>

            <div className="space-y-1">
              <span className="text-xs font-medium text-[var(--app-fg-muted)]">
                {t.palette.feedbackStatus}
              </span>
              <AppSelect
                value={fbStatus}
                onValueChange={(val) => {
                  if (
                    val === 'pending' ||
                    val === 'approved' ||
                    val === 'revise' ||
                    val === 'dropped'
                  ) {
                    setFbStatus(val)
                  }
                }}
                ariaLabel={t.palette.feedbackStatus}
                className="w-full"
                options={FEEDBACK_STATUSES.map((status) => ({
                  value: status,
                  label: t.palette.feedbackStatuses[status],
                }))}
              />
            </div>

            <div className="space-y-1">
              <label
                htmlFor="palette-feedback-notes"
                className="text-xs font-medium text-[var(--app-fg-muted)]"
              >
                {t.palette.feedbackNotes}
              </label>
              <textarea
                id="palette-feedback-notes"
                rows={3}
                value={fbNotes}
                onChange={(e) => setFbNotes(e.target.value)}
                placeholder={t.palette.feedbackNotesPlaceholder}
                className="w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] p-2.5 text-xs text-[var(--app-fg)] placeholder:text-[var(--app-fg-faint)]"
              />
            </div>

            <div className="space-y-1">
              <label
                htmlFor="palette-biome-note"
                className="text-xs font-medium text-[var(--app-fg-muted)]"
              >
                {t.palette.biomeNoteLabel} ({activeBiomeId})
              </label>
              <textarea
                id="palette-biome-note"
                rows={2}
                value={biomeNote}
                onChange={(e) => setBiomeNote(e.target.value)}
                placeholder={t.palette.biomeNotePlaceholder}
                className="w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] p-2.5 text-xs text-[var(--app-fg)] placeholder:text-[var(--app-fg-faint)]"
              />
            </div>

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
      ) : null}
    </div>
  )
}
