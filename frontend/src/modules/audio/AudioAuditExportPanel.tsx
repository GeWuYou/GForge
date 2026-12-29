import { useEffect, useState } from 'react'
import { formatApiError } from '@/api/formatError'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  AppCheckbox,
  AppSelect,
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from '@gewuyou/gkit-ui'
import { CheckCircle2, Download, ExternalLink, RefreshCw, ShieldCheck, XCircle } from 'lucide-react'
import {
  auditAudioPack,
  exportAudioPack,
  type AssetFeedback,
  type AudioLoudnessReport,
  type AudioPackAuditReport,
  type ExportAudioPackRequest,
  type ExportAudioPackResponse,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { SnapshotHistoryPanel } from '@/components/SnapshotHistoryPanel'
import { AssetReviewPanel } from '@/components/review/AssetReviewPanel'
import { useI18n } from '@/locales'

export interface AudioAuditExportPanelProps {
  workspaceSlug: string
  packId: string
  audit: AudioPackAuditReport
  loudness?: AudioLoudnessReport
  feedback: AssetFeedback
}

type AudioExportFormat = NonNullable<ExportAudioPackRequest['format']>
type AudioOggCodec = NonNullable<ExportAudioPackRequest['oggCodec']>

function LoudnessReportSection({ report }: { report: AudioLoudnessReport }) {
  const { t } = useI18n()
  return (
    <div className="space-y-2 text-xs" data-testid="audio-loudness-report">
      <div className="flex flex-wrap items-center justify-between gap-1.5">
        <span className="font-semibold text-[var(--app-fg)]">{t.p2.audioLoudnessTitle}</span>
        <div className="flex items-center gap-1">
          <Badge variant="info" className="font-mono text-[10px]">
            {report.targetEngine} · {report.defaultTargetLufs.toFixed(1)} LUFS
          </Badge>
          <Badge variant={report.passed ? 'success' : 'danger'} className="font-mono text-[10px]">
            {report.passed ? t.p2.audioLoudnessWithinTarget : t.p2.audioLoudnessOutOfRange}
          </Badge>
        </div>
      </div>

      {report.loudness.map((entry) => (
        <div
          key={`${entry.cueId}-${entry.filename}`}
          className="rounded-xs border border-[var(--app-border)] bg-[var(--app-surface)] px-2 py-1.5"
        >
          <div className="flex items-center justify-between gap-2">
            <span className="truncate font-mono text-[11px] font-medium text-[var(--app-fg)]">
              {entry.filename}
            </span>
            <Badge
              variant={entry.withinTarget ? 'success' : 'warning'}
              className="font-mono text-[10px]"
            >
              {entry.integratedLufs.toFixed(1)} LUFS
            </Badge>
          </div>
          <div className="mt-0.5 flex flex-wrap gap-2 font-mono text-[10px] text-[var(--app-fg-muted)]">
            <span>
              {t.p2.audioLoudnessTarget}: {entry.targetLufs.toFixed(1)} LUFS (Δ
              {entry.deltaLufs >= 0 ? '+' : ''}
              {entry.deltaLufs.toFixed(1)})
            </span>
            <span>
              {t.p2.audioLoudnessTruePeak}: {entry.truePeakDbtp.toFixed(1)} dBTP
            </span>
          </div>
        </div>
      ))}

      {report.containers.length > 0 ? (
        <div className="space-y-1">
          <div className="text-[10px] font-medium text-[var(--app-fg-faint)]">
            {t.p2.audioLoudnessContainer}
          </div>
          {report.containers.map((c) => (
            <div
              key={`${c.cueId}-${c.filename}-container`}
              className="flex flex-wrap items-center justify-between gap-1 rounded-xs border border-[var(--app-border)] bg-[var(--app-surface)] px-2 py-1 font-mono text-[10px]"
            >
              <span className="truncate text-[var(--app-fg)]">{c.filename}</span>
              <span className="text-[var(--app-fg-muted)]">
                {c.recommendedDistributionFormat.toUpperCase()} · {c.sampleRate}Hz ·{' '}
                {c.channelLayout} · {c.bitDepth}b
              </span>
            </div>
          ))}
        </div>
      ) : null}
    </div>
  )
}

export function AudioAuditExportPanel({
  workspaceSlug,
  packId,
  audit,
  loudness,
  feedback,
}: AudioAuditExportPanelProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [liveAudit, setLiveAudit] = useState<AudioPackAuditReport>(audit)
  const [targetEngine, setTargetEngine] = useState<'godot' | 'unity' | 'unreal' | 'ogg'>('godot')
  const [exportFormat, setExportFormat] = useState<AudioExportFormat>('wav')
  const [oggCodec, setOggCodec] = useState<AudioOggCodec>('vorbis')
  const [createDelivery, setCreateDelivery] = useState(true)
  const [exportResult, setExportResult] = useState<ExportAudioPackResponse | null>(null)

  useEffect(() => {
    setLiveAudit(audit)
  }, [audit])

  useEffect(() => {
    setExportResult(null)
  }, [workspaceSlug, packId])

  const reAuditMutation = useMutation({
    mutationFn: () => auditAudioPack(workspaceSlug, packId),
    onSuccess: (report) => {
      setLiveAudit(report)
      void queryClient.invalidateQueries({ queryKey: ['audio-packs', workspaceSlug] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const exportMutation = useMutation({
    mutationFn: () =>
      exportAudioPack(workspaceSlug, packId, {
        target: targetEngine,
        format: targetEngine === 'ogg' ? 'ogg' : exportFormat,
        ...(targetEngine === 'ogg' || exportFormat !== 'wav' ? { oggCodec } : {}),
        createDelivery,
      }),
    onSuccess: (res) => {
      setExportResult(res)
      void queryClient.invalidateQueries({ queryKey: ['deliveries'] })
      showToast('success', `${t.audio.exportArtifactsTitle}: ${res.artifacts.length}`)
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const activeLoudness = exportResult?.loudness ?? loudness
  const showOggCodec = targetEngine === 'ogg' || exportFormat !== 'wav'

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <ShieldCheck className="h-4 w-4 text-[var(--app-primary)]" />
            <CardTitle>{t.audio.gatesTitle}</CardTitle>
          </div>
          <div className="flex items-center gap-1.5">
            <Badge variant={liveAudit.passed ? 'success' : 'danger'}>
              {liveAudit.passed
                ? t.audio.gatesAllPassed
                : `${liveAudit.failCount} ${t.audio.gatesFailures}`}
            </Badge>
            <Button
              size="sm"
              variant="ghost"
              disabled={reAuditMutation.isPending}
              onClick={() => reAuditMutation.mutate()}
            >
              <RefreshCw className="h-3.5 w-3.5" />
              {reAuditMutation.isPending ? t.audio.auditing : t.audio.reAudit}
            </Button>
          </div>
        </CardHeader>
        <CardContent className="space-y-2 text-xs">
          {liveAudit.results.map((res) => (
            <div
              key={res.file}
              className="rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2"
            >
              <div className="flex items-center justify-between gap-2">
                <span className="truncate font-mono font-medium text-[var(--app-fg)]">
                  {res.file}
                </span>
                <Badge variant={res.passed ? 'success' : 'danger'}>
                  {res.passed ? (
                    <CheckCircle2 className="h-3 w-3" />
                  ) : (
                    <XCircle className="h-3 w-3" />
                  )}
                  <span>{res.passed ? t.p1.statusPass : t.p1.statusFail}</span>
                </Badge>
              </div>
              <div className="mt-1 flex flex-wrap gap-2 font-mono text-[10px] text-[var(--app-fg-muted)]">
                {typeof res.integratedLufs === 'number' ? (
                  <span className="font-semibold text-[var(--app-fg)]">
                    {res.integratedLufs.toFixed(1)} LUFS
                  </span>
                ) : null}
                {typeof res.truePeakDbtp === 'number' ? (
                  <span className="font-semibold text-[var(--app-fg)]">
                    {res.truePeakDbtp.toFixed(1)} dBTP
                  </span>
                ) : null}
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

          {activeLoudness ? (
            <div className="rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5">
              <LoudnessReportSection report={activeLoudness} />
            </div>
          ) : null}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Download className="h-4 w-4 text-[var(--app-primary)]" />
            <CardTitle>{t.audio.exportTitle}</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="space-y-3 text-xs">
          <div className="space-y-1">
            <span className="text-[11px] font-medium text-[var(--app-fg-muted)]">
              {t.p2.exportEngineLabel}
            </span>
            <AppSelect
              layout="field"
              value={targetEngine}
              onValueChange={(v) => setTargetEngine(v as 'godot' | 'unity' | 'unreal' | 'ogg')}
              ariaLabel={t.p2.exportEngineLabel}
              options={[
                { value: 'godot', label: t.p2.exportEngineGodot },
                { value: 'unity', label: t.p2.exportEngineUnity },
                { value: 'unreal', label: t.p2.exportEngineUnreal },
                { value: 'ogg', label: t.wave3.audioExportFormatOgg },
              ]}
            />
          </div>

          {targetEngine !== 'ogg' ? (
            <div className="space-y-1">
              <span className="text-[11px] font-medium text-[var(--app-fg-muted)]">
                {t.wave3.audioExportFormatLabel}
              </span>
              <AppSelect
                layout="field"
                value={exportFormat}
                onValueChange={(v) => setExportFormat(v as AudioExportFormat)}
                ariaLabel={t.wave3.audioExportFormatLabel}
                options={[
                  { value: 'wav', label: t.wave3.audioExportFormatWav },
                  { value: 'ogg', label: t.wave3.audioExportFormatOgg },
                  { value: 'both', label: t.wave3.audioExportFormatBoth },
                ]}
              />
            </div>
          ) : null}

          {showOggCodec ? (
            <div className="space-y-1">
              <span className="text-[11px] font-medium text-[var(--app-fg-muted)]">
                {t.wave3.audioOggCodecLabel}
              </span>
              <AppSelect
                layout="field"
                value={oggCodec}
                onValueChange={(v) => setOggCodec(v as AudioOggCodec)}
                ariaLabel={t.wave3.audioOggCodecLabel}
                options={[
                  { value: 'vorbis', label: t.wave3.audioOggVorbis },
                  { value: 'opus', label: t.wave3.audioOggOpus },
                ]}
              />
            </div>
          ) : null}

          <label className="flex cursor-pointer items-center gap-2 text-xs text-[var(--app-fg-muted)]">
            <AppCheckbox
              checked={createDelivery}
              onCheckedChange={setCreateDelivery}
              ariaLabel={t.audio.exportCreateDelivery}
            />
            <span>{t.audio.exportCreateDelivery}</span>
          </label>

          <Button
            variant="default"
            data-action-layout="block"
            className="w-full"
            disabled={exportMutation.isPending}
            onClick={() => exportMutation.mutate()}
          >
            <Download className="h-3.5 w-3.5" />
            {exportMutation.isPending ? t.audio.exporting : t.audio.exportRun}
          </Button>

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
        </CardContent>
      </Card>

      <SnapshotHistoryPanel
        workspaceSlug={workspaceSlug}
        domain="audio"
        targetId={packId}
        invalidateKeys={[
          ['audio-pack', workspaceSlug, packId],
          ['audio-packs', workspaceSlug],
        ]}
      />

      <AssetReviewPanel
        workspaceSlug={workspaceSlug}
        domain="audio"
        targetId={packId}
        title={t.audio.feedbackTitle}
        notesPlaceholder={t.audio.feedbackNotesPlaceholder}
        feedback={feedback}
        invalidateKeys={[
          ['audio-pack', workspaceSlug, packId],
          ['audio-packs', workspaceSlug],
        ]}
      />
    </div>
  )
}
