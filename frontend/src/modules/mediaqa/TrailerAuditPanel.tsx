import { useMemo, useRef, useState } from 'react'
import { AppSelect, AppSlider } from '@gewuyou/gkit-ui'
import {
  CheckCircle2,
  ChevronLeft,
  ChevronRight,
  Clapperboard,
  Film,
  PlayCircle,
  ShieldCheck,
  Volume2,
  XCircle,
} from 'lucide-react'
import type { TrailerAuditReport, TrailerManifest } from '@/api/client'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { useI18n } from '@/locales'

export interface TrailerAuditPanelProps {
  workspaceSlug?: string
  manifest: TrailerManifest
  audit?: TrailerAuditReport
  auditing: boolean
  onRunAudit: () => void
}

function encodeRelBlobRef(relPath: string): string {
  const clean = relPath.replace(/^\/+/, '').replace(/\\/g, '/')
  const bytes = new TextEncoder().encode(clean)
  let binary = ''
  for (const b of bytes) {
    binary += String.fromCharCode(b)
  }
  const b64 = btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/g, '')
  return `rel:${b64}`
}

export function TrailerAuditPanel({
  workspaceSlug,
  manifest,
  audit,
  auditing,
  onRunAudit,
}: TrailerAuditPanelProps) {
  const { t } = useI18n()
  const videoRef = useRef<HTMLVideoElement | null>(null)
  const deliverableEntries = useMemo(
    () => Object.entries(manifest.deliverables ?? {}),
    [manifest.deliverables],
  )
  const [selectedKey, setSelectedKey] = useState<string>(deliverableEntries[0]?.[0] ?? '')
  const [currentTimeSec, setCurrentTimeSec] = useState(0)
  const [durationSec, setDurationSec] = useState(manifest.targetDurationSec ?? 60)

  const activeKey =
    selectedKey && manifest.deliverables?.[selectedKey]
      ? selectedKey
      : (deliverableEntries[0]?.[0] ?? '')
  const activeSpec = activeKey ? manifest.deliverables?.[activeKey] : undefined
  const activeProbed = activeKey ? audit?.deliverables?.[activeKey] : undefined
  const fps = activeProbed?.video?.fps || activeSpec?.fps || 30
  const effectiveDuration = Math.max(
    0.1,
    activeProbed?.durationSec || durationSec || activeSpec?.durationSec || 60,
  )

  const videoSrc =
    activeSpec?.previewUrl ||
    (activeSpec && workspaceSlug
      ? `/api/v1/workspaces/${encodeURIComponent(workspaceSlug)}/blobs/${encodeRelBlobRef(activeSpec.path)}`
      : undefined)

  const stepFrames = (deltaFrames: number) => {
    const el = videoRef.current
    const stepSec = deltaFrames / Math.max(1, fps)
    const next = Math.max(
      0,
      Math.min(effectiveDuration, (el?.currentTime ?? currentTimeSec) + stepSec),
    )
    if (el) {
      el.pause()
      el.currentTime = next
    }
    setCurrentTimeSec(next)
  }

  const seekTo = (sec: number) => {
    const clamped = Math.max(0, Math.min(effectiveDuration, sec))
    if (videoRef.current) videoRef.current.currentTime = clamped
    setCurrentTimeSec(clamped)
  }

  const trl005Findings = (audit?.findings ?? []).filter((f) => f.gate === 'TRL005')
  const trl005Failed = trl005Findings.some((f) => f.status !== 'pass' && f.status !== 'ok')

  const meanDb = activeProbed?.audio?.meanVolumeDb
  const maxDb = activeProbed?.audio?.maxVolumeDb
  const meanPct =
    typeof meanDb === 'number' ? Math.max(0, Math.min(100, ((meanDb + 48) / 48) * 100)) : 0
  const maxPct =
    typeof maxDb === 'number' ? Math.max(0, Math.min(100, ((maxDb + 48) / 48) * 100)) : 0

  return (
    <div className="space-y-4">
      {/* Inline HTML5 Trailer Player + Frame Stepping + Filmstrip Scrubber + Loudness Meter */}
      {activeSpec ? (
        <AppCard>
          <AppCardHeader className="flex-wrap">
            <div className="flex items-center gap-2">
              <Film className="h-4 w-4 text-[var(--app-primary)]" />
              <AppCardTitle>{t.p1.mediaVideoPlayer}</AppCardTitle>
            </div>
            {deliverableEntries.length > 1 ? (
              <AppSelect
                layout="compact"
                value={activeKey}
                onValueChange={setSelectedKey}
                ariaLabel={t.mediaQa.deliverablesTitle}
                className="h-7 text-xs"
                options={deliverableEntries.map(([k]) => ({ value: k, label: k }))}
              />
            ) : null}
          </AppCardHeader>
          <AppCardContent className="space-y-3 text-xs">
            <div className="overflow-hidden rounded-lg border border-[var(--app-border)] bg-[var(--app-backdrop-dark)]">
              <video
                ref={videoRef}
                controls
                src={videoSrc}
                onTimeUpdate={(e) => setCurrentTimeSec(e.currentTarget.currentTime)}
                onLoadedMetadata={(e) => {
                  if (Number.isFinite(e.currentTarget.duration) && e.currentTarget.duration > 0) {
                    setDurationSec(e.currentTarget.duration)
                  }
                }}
                className="mx-auto max-h-[340px] w-full"
              />
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-1.5">
                <AppButton size="sm" variant="secondary" onClick={() => stepFrames(-1)}>
                  <ChevronLeft className="h-3.5 w-3.5" />
                  {t.p1.mediaStepBack}
                </AppButton>
                <AppButton size="sm" variant="secondary" onClick={() => stepFrames(1)}>
                  {t.p1.mediaStepForward}
                  <ChevronRight className="h-3.5 w-3.5" />
                </AppButton>
              </div>
              <span className="font-mono text-[11px] text-[var(--app-fg-muted)]">
                {currentTimeSec.toFixed(2)}s / {effectiveDuration.toFixed(2)}s ·{' '}
                {Math.round(currentTimeSec * fps)}f @ {fps.toFixed(0)}fps
              </span>
            </div>

            {/* Filmstrip Timeline Scrubber */}
            <div className="space-y-1.5 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5">
              <div className="grid grid-cols-8 gap-1">
                {Array.from({ length: 8 }, (_, idx) => {
                  const tSec = (idx / 7) * effectiveDuration
                  const activeCell = Math.abs(currentTimeSec - tSec) < effectiveDuration / 14
                  return (
                    <button
                      key={idx}
                      type="button"
                      onClick={() => seekTo(tSec)}
                      className={`cursor-pointer rounded border px-1 py-1.5 text-center font-mono text-[10px] transition-colors ${
                        activeCell
                          ? 'border-[var(--app-primary)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                          : 'border-[var(--app-border)] bg-[var(--app-surface)] text-[var(--app-fg-muted)] hover:text-[var(--app-fg)]'
                      }`}
                    >
                      {tSec.toFixed(1)}s
                    </button>
                  )
                })}
              </div>
              <AppSlider
                min={0}
                max={effectiveDuration}
                step={Number((1 / Math.max(1, fps)).toFixed(3))}
                value={currentTimeSec}
                onValueChange={seekTo}
                ariaLabel={t.p1.mediaVideoPlayer}
              />
            </div>

            {/* Loudness Meter */}
            {typeof meanDb === 'number' || typeof maxDb === 'number' ? (
              <div className="space-y-1.5 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5">
                <div className="flex items-center justify-between font-mono text-[11px]">
                  <span className="inline-flex items-center gap-1.5 text-[var(--app-fg-muted)]">
                    <Volume2 className="h-3.5 w-3.5 text-[var(--app-primary)]" />
                    {t.p1.mediaLoudnessMeter}
                  </span>
                  <span className="text-[var(--app-fg)]">
                    {meanDb !== undefined ? `${meanDb.toFixed(1)} dB` : '—'} /{' '}
                    {maxDb !== undefined ? `${maxDb.toFixed(1)} dB` : '—'}
                  </span>
                </div>
                <div className="relative h-2 w-full overflow-hidden rounded-full bg-[var(--app-surface)]">
                  <div
                    className="h-full rounded-full bg-[var(--app-primary)]"
                    style={{ width: `${meanPct.toFixed(0)}%` }}
                  />
                  {maxPct > 0 ? (
                    <div
                      className="absolute top-0 bottom-0 w-0.5 bg-[var(--app-warning)]"
                      style={{ left: `${maxPct.toFixed(0)}%` }}
                    />
                  ) : null}
                </div>
              </div>
            ) : null}
          </AppCardContent>
        </AppCard>
      ) : null}

      <AppCard>
        <AppCardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <Clapperboard className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle>{manifest.name}</AppCardTitle>
            {audit ? (
              <AppBadge tone={audit.passed ? 'success' : 'danger'}>
                {audit.passed ? 'PASS' : `${audit.failureCount} FAIL`}
              </AppBadge>
            ) : null}
          </div>
          <AppButton size="sm" variant="primary" disabled={auditing} onClick={onRunAudit}>
            <PlayCircle className="h-3.5 w-3.5" />
            {auditing ? t.mediaQa.runningTrailerAudit : t.mediaQa.runTrailerAudit}
          </AppButton>
        </AppCardHeader>

        <AppCardContent className="space-y-3 text-xs">
          <div className="text-[11px] font-semibold text-[var(--app-fg-muted)]">
            {t.mediaQa.deliverablesTitle} ({deliverableEntries.length})
          </div>

          <div className="grid gap-3 md:grid-cols-2">
            {deliverableEntries.map(([variantKey, spec]) => {
              const probed = audit?.deliverables?.[variantKey]
              return (
                <div
                  key={variantKey}
                  className="space-y-2 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-mono text-xs font-semibold text-[var(--app-fg)]">
                      {variantKey}
                    </span>
                    <AppBadge tone={probed ? 'info' : 'neutral'}>
                      <Film className="h-3 w-3" />
                      <span>{spec.path}</span>
                    </AppBadge>
                  </div>

                  <div className="space-y-1">
                    <div className="text-[10px] font-medium text-[var(--app-fg-faint)]">
                      {t.mediaQa.expectedSpecs}
                    </div>
                    <div className="flex flex-wrap gap-1.5 font-mono text-[10px] text-[var(--app-fg-muted)]">
                      {spec.width && spec.height ? (
                        <span>
                          {spec.width}×{spec.height}
                        </span>
                      ) : null}
                      {spec.fps ? <span>{spec.fps} fps</span> : null}
                      {spec.durationSec ? <span>{spec.durationSec}s</span> : null}
                      {spec.maxMb ? <span>≤ {spec.maxMb} MB</span> : null}
                    </div>
                  </div>

                  {probed ? (
                    <div className="space-y-1 border-t border-[var(--app-border)] pt-2">
                      <div className="text-[10px] font-medium text-[var(--app-fg-faint)]">
                        {t.mediaQa.probedMetrics}
                      </div>
                      <div className="grid grid-cols-2 gap-1.5 font-mono text-[10px]">
                        <div className="rounded bg-[var(--app-surface)] px-2 py-1">
                          <span className="block text-[9px] text-[var(--app-fg-faint)]">
                            {t.mediaQa.codecLabel}
                          </span>
                          <span className="text-[var(--app-fg)]">
                            {probed.video
                              ? `${probed.video.codec} (${probed.video.width}×${probed.video.height})`
                              : '—'}
                          </span>
                        </div>
                        <div className="rounded bg-[var(--app-surface)] px-2 py-1">
                          <span className="block text-[9px] text-[var(--app-fg-faint)]">
                            {t.mediaQa.fpsLabel} / {t.mediaQa.durationLabel}
                          </span>
                          <span className="text-[var(--app-fg)]">
                            {probed.video ? `${probed.video.fps.toFixed(1)} fps` : '—'} ·{' '}
                            {probed.durationSec.toFixed(1)}s
                          </span>
                        </div>
                        <div className="rounded bg-[var(--app-surface)] px-2 py-1">
                          <span className="block text-[9px] text-[var(--app-fg-faint)]">
                            {t.mediaQa.sizeLabel}
                          </span>
                          <span className="text-[var(--app-fg)]">
                            {probed.sizeMb.toFixed(2)} MB
                          </span>
                        </div>
                        <div className="rounded bg-[var(--app-surface)] px-2 py-1">
                          <span className="block text-[9px] text-[var(--app-fg-faint)]">
                            {t.mediaQa.loudnessLabel}
                          </span>
                          <span className="text-[var(--app-fg)]">
                            {probed.audio?.meanVolumeDb !== undefined
                              ? `${probed.audio.meanVolumeDb.toFixed(1)} / ${(probed.audio.maxVolumeDb ?? 0).toFixed(1)} dB`
                              : (probed.audio?.codec ?? '—')}
                          </span>
                        </div>
                      </div>
                    </div>
                  ) : null}
                </div>
              )
            })}
          </div>
        </AppCardContent>
      </AppCard>

      <AppCard>
        <AppCardHeader>
          <div className="flex items-center gap-2">
            <ShieldCheck className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle>{t.mediaQa.findingsTitle}</AppCardTitle>
          </div>
          {audit ? (
            <AppBadge tone={trl005Failed ? 'danger' : 'success'}>
              TRL005: {audit.rawShotsChecked} {t.mediaQa.rawShotsChecked}
            </AppBadge>
          ) : null}
        </AppCardHeader>
        <AppCardContent className="space-y-2 text-xs">
          {!audit ? (
            <div className="py-4 text-center text-xs text-[var(--app-fg-muted)]">
              {t.mediaQa.noTrailerAuditYet}
            </div>
          ) : audit.findings.length === 0 ? (
            <div className="flex items-center gap-2 rounded-lg border border-[var(--app-success-border)] bg-[var(--app-success-soft)] p-3 text-xs text-[var(--app-success)]">
              <CheckCircle2 className="h-4 w-4" />
              <span>{audit.status}</span>
            </div>
          ) : (
            audit.findings.map((finding, idx) => {
              const ok = finding.status === 'pass' || finding.status === 'ok'
              return (
                <div
                  key={`${finding.gate}-${finding.target}-${idx}`}
                  className="rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5"
                >
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <AppBadge tone={ok ? 'success' : 'danger'} className="font-mono">
                        {ok ? (
                          <CheckCircle2 className="h-3 w-3" />
                        ) : (
                          <XCircle className="h-3 w-3" />
                        )}
                        <span>{finding.gate}</span>
                      </AppBadge>
                      <span className="font-mono text-[11px] font-medium text-[var(--app-fg)]">
                        {finding.target}
                      </span>
                    </div>
                    <span className="font-mono text-[10px] uppercase text-[var(--app-fg-muted)]">
                      {finding.status}
                    </span>
                  </div>
                  <p className="mt-1 text-[var(--app-fg)]">{finding.message}</p>
                </div>
              )
            })
          )}
        </AppCardContent>
      </AppCard>
    </div>
  )
}
