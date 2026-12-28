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
  auditAudioPack,
  exportAudioPack,
  saveAssetFeedback,
  type AssetFeedback,
  type AudioPackAuditReport,
  type ExportAudioPackResponse,
  type FeedbackStatus,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AppCheckbox } from '@/components/AppCheckbox'
import { AppSelect } from '@/components/AppSelect'
import { useI18n } from '@/locales'

const FEEDBACK_STATUSES: readonly FeedbackStatus[] = ['pending', 'approved', 'revise', 'dropped']

export interface AudioAuditExportPanelProps {
  workspaceSlug: string
  packId: string
  audit: AudioPackAuditReport
  feedback: AssetFeedback
}

export function AudioAuditExportPanel({
  workspaceSlug,
  packId,
  audit,
  feedback,
}: AudioAuditExportPanelProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [liveAudit, setLiveAudit] = useState<AudioPackAuditReport>(audit)
  const [createDelivery, setCreateDelivery] = useState(true)
  const [exportResult, setExportResult] = useState<ExportAudioPackResponse | null>(null)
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
    mutationFn: () => auditAudioPack(workspaceSlug, packId),
    onSuccess: (report) => {
      setLiveAudit(report)
      void queryClient.invalidateQueries({ queryKey: ['audio-packs', workspaceSlug] })
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const exportMutation = useMutation({
    mutationFn: () =>
      exportAudioPack(workspaceSlug, packId, {
        createDelivery,
      }),
    onSuccess: (res) => {
      setExportResult(res)
      void queryClient.invalidateQueries({ queryKey: ['deliveries'] })
      showToast('success', `${t.audio.exportArtifactsTitle}: ${res.artifacts.length}`)
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const feedbackMutation = useMutation({
    mutationFn: () =>
      saveAssetFeedback(workspaceSlug, 'audio', packId, {
        status: fbStatus,
        notes: fbNotes.trim() || undefined,
      }),
    onSuccess: () => {
      setFbSavedTick(true)
      setTimeout(() => setFbSavedTick(false), 2000)
      showToast('success', t.palette.feedbackSaved)
      void queryClient.invalidateQueries({ queryKey: ['audio-pack', workspaceSlug, packId] })
      void queryClient.invalidateQueries({ queryKey: ['audio-packs', workspaceSlug] })
      void queryClient.invalidateQueries({ queryKey: ['reviews', workspaceSlug] })
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  return (
    <div className="space-y-4">
      <AppCard>
        <AppCardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <ShieldCheck className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle>{t.audio.gatesTitle}</AppCardTitle>
          </div>
          <div className="flex items-center gap-1.5">
            <AppBadge tone={liveAudit.passed ? 'success' : 'danger'}>
              {liveAudit.passed
                ? t.audio.gatesAllPassed
                : `${liveAudit.failCount} ${t.audio.gatesFailures}`}
            </AppBadge>
            <AppButton
              size="sm"
              variant="ghost"
              disabled={reAuditMutation.isPending}
              onClick={() => reAuditMutation.mutate()}
            >
              <RefreshCw className="h-3.5 w-3.5" />
              {reAuditMutation.isPending ? t.audio.auditing : t.audio.reAudit}
            </AppButton>
          </div>
        </AppCardHeader>
        <AppCardContent className="space-y-2 text-xs">
          {liveAudit.results.map((res) => (
            <div
              key={res.file}
              className="rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2"
            >
              <div className="flex items-center justify-between gap-2">
                <span className="truncate font-mono font-medium text-[var(--app-fg)]">
                  {res.file}
                </span>
                <AppBadge tone={res.passed ? 'success' : 'danger'}>
                  {res.passed ? (
                    <CheckCircle2 className="h-3 w-3" />
                  ) : (
                    <XCircle className="h-3 w-3" />
                  )}
                  <span>{res.passed ? 'PASS' : 'FAIL'}</span>
                </AppBadge>
              </div>
              <div className="mt-1 flex flex-wrap gap-2 font-mono text-[10px] text-[var(--app-fg-muted)]">
                <span>RMS {res.rmsDb.toFixed(1)} dB</span>
                <span>Peak {res.peakDb.toFixed(1)} dB</span>
                <span>DC {res.dcOffset.toFixed(4)}</span>
              </div>
              {res.issues.length > 0 ? (
                <div className="mt-1 space-y-0.5 text-[11px] text-[var(--app-danger)]">
                  {res.issues.map((issue) => (
                    <div key={issue}>• {issue}</div>
                  ))}
                </div>
              ) : null}
            </div>
          ))}
        </AppCardContent>
      </AppCard>

      <AppCard>
        <AppCardHeader>
          <div className="flex items-center gap-2">
            <Download className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle>{t.audio.exportTitle}</AppCardTitle>
          </div>
        </AppCardHeader>
        <AppCardContent className="space-y-3 text-xs">
          <label className="flex cursor-pointer items-center gap-2 text-xs text-[var(--app-fg-muted)]">
            <AppCheckbox
              checked={createDelivery}
              onCheckedChange={setCreateDelivery}
              ariaLabel={t.audio.exportCreateDelivery}
            />
            <span>{t.audio.exportCreateDelivery}</span>
          </label>

          <AppButton
            variant="primary"
            className="w-full"
            disabled={exportMutation.isPending}
            onClick={() => exportMutation.mutate()}
          >
            <Download className="h-3.5 w-3.5" />
            {exportMutation.isPending ? t.audio.exporting : t.audio.exportRun}
          </AppButton>

          {exportResult ? (
            <div className="space-y-2 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5 text-xs">
              <div className="flex items-center justify-between gap-2">
                <span className="font-semibold text-[var(--app-fg)]">
                  {t.audio.exportArtifactsTitle} ({exportResult.artifacts.length})
                </span>
                {exportResult.delivery ? (
                  <a
                    href={exportResult.delivery.studioUrl}
                    target="_blank"
                    rel="noreferrer"
                    className="inline-flex items-center gap-1 font-medium text-[var(--app-primary-text)] hover:underline"
                  >
                    <ExternalLink className="h-3 w-3" />
                    {t.audio.exportDeliveryLink}
                  </a>
                ) : null}
              </div>
              <div className="truncate font-mono text-[10px] text-[var(--app-fg-muted)]">
                {t.audio.exportManifestLabel}: {exportResult.manifestPath}
              </div>
              <div className="space-y-1">
                {exportResult.artifacts.map((art) => (
                  <div
                    key={`${art.cueId}-${art.path}`}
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

      <AppCard>
        <AppCardHeader>
          <div className="flex items-center gap-2">
            <MessageSquare className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle>{t.audio.feedbackTitle}</AppCardTitle>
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
            placeholder={t.audio.feedbackNotesPlaceholder}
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
