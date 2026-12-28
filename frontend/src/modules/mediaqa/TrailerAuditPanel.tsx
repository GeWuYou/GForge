import { CheckCircle2, Clapperboard, Film, PlayCircle, ShieldCheck, XCircle } from 'lucide-react'
import type { TrailerAuditReport, TrailerManifest } from '@/api/client'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { useI18n } from '@/locales'

export interface TrailerAuditPanelProps {
  manifest: TrailerManifest
  audit?: TrailerAuditReport
  auditing: boolean
  onRunAudit: () => void
}

export function TrailerAuditPanel({
  manifest,
  audit,
  auditing,
  onRunAudit,
}: TrailerAuditPanelProps) {
  const { t } = useI18n()
  const deliverableEntries = Object.entries(manifest.deliverables ?? {})
  const trl005Findings = (audit?.findings ?? []).filter((f) => f.gate === 'TRL005')
  const trl005Failed = trl005Findings.some((f) => f.status !== 'pass' && f.status !== 'ok')

  return (
    <div className="space-y-4">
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

                  {/* Expected specs */}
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

                  {/* Probed metrics */}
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

      {/* TRL001-TRL005 Findings & Raw Capture TRL005 */}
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
