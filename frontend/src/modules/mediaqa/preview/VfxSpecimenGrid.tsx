import { useMemo, useState } from 'react'
import { AppIdentifier, AppSegmentedControl, Tooltip } from '@gewuyou/gkit-ui'
import {
  AppBackdropSwitcher,
  DEFAULT_MEDIA_BACKDROPS,
  getMediaBackdropStyle,
  type MediaBackdropId,
  type MediaBackdropPreset,
} from '@gewuyou/gkit-ui/media'
import { CheckCircle2, Eye, Sparkles, XCircle } from 'lucide-react'
import type { VfxAuditReport, VfxSpecimenPreview, VfxSpecimenReport } from '@/api/client'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { CompareLightbox, type CompareTarget } from '@/components/compare/CompareLightbox'
import { useI18n } from '@/locales'

type VfxZoom = 'fit' | '1' | '2' | '4'

export interface VfxSpecimenGridProps {
  workspaceSlug?: string
  specimens: readonly VfxSpecimenPreview[]
  audit: VfxAuditReport
}

export function VfxSpecimenGrid({ workspaceSlug, specimens, audit }: VfxSpecimenGridProps) {
  const { t } = useI18n()
  const [backdrop, setBackdrop] = useState<MediaBackdropId>('dark')
  const [zoom, setZoom] = useState<VfxZoom>('fit')
  const [compareTarget, setCompareTarget] = useState<CompareTarget | null>(null)

  const presets = useMemo<MediaBackdropPreset[]>(
    () => [
      ...DEFAULT_MEDIA_BACKDROPS,
      {
        id: 'clay',
        label: t.mediaQa.backdrops.clay,
        style: { backgroundColor: 'var(--app-backdrop-clay)' },
      },
    ],
    [t.mediaQa.backdrops.clay],
  )

  const reportByKey = new Map<string, VfxSpecimenReport>(audit.specimens.map((s) => [s.key, s]))

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface)] p-3">
        <div className="flex items-center gap-2">
          <Sparkles className="h-4 w-4 text-[var(--app-primary)]" />
          <span className="text-xs font-semibold text-[var(--app-fg)]">
            {t.mediaQa.vfxGatesTitle}
          </span>
          <AppBadge tone={audit.passed ? 'success' : 'danger'}>
            {audit.passed ? t.mediaQa.vfxPassed : `${audit.failCount} ${t.mediaQa.vfxFailed}`}
          </AppBadge>
          {audit.advisoryCount > 0 ? (
            <AppBadge tone="warning">
              {audit.advisoryCount} {t.mediaQa.advisories}
            </AppBadge>
          ) : null}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <AppBackdropSwitcher
            value={backdrop}
            onChange={setBackdrop}
            presets={presets}
            size="xs"
            ariaLabel={t.mediaQa.backdropLabel}
          />
          <AppSegmentedControl
            size="xs"
            value={zoom}
            onValueChange={(v) => setZoom(v as VfxZoom)}
            ariaLabel={t.p1.mediaVfxZoom}
            options={[
              { value: 'fit', label: t.compare.zoomFit },
              { value: '1', label: '1×' },
              { value: '2', label: '2×' },
              { value: '4', label: '4×' },
            ]}
          />
        </div>
      </div>

      <div className="grid gap-4 md:grid-cols-2">
        {specimens.map((spec) => {
          const rep = reportByKey.get(spec.key)
          const sha = rep?.sha256 || spec.sha256 || ''
          const metrics = rep?.metrics
          const src = spec.previewUrl || spec.dataUrl
          const headUrl =
            spec.headPreviewUrl ||
            (workspaceSlug
              ? `/api/v1/workspaces/${encodeURIComponent(workspaceSlug)}/blobs/head/${spec.path
                  .replace(/^\/+/, '')
                  .split('/')
                  .map((seg) => encodeURIComponent(seg))
                  .join('/')}`
              : undefined)
          return (
            <AppCard key={spec.key}>
              <AppCardHeader className="flex-wrap">
                <div className="min-w-0">
                  <AppCardTitle className="truncate">{spec.name}</AppCardTitle>
                  <div className="font-mono text-[10px] text-[var(--app-fg-faint)]">
                    {spec.key} · {spec.category}
                  </div>
                </div>
                <div className="flex items-center gap-1.5">
                  {src ? (
                    <AppButton
                      size="sm"
                      variant="ghost"
                      onClick={() =>
                        setCompareTarget({
                          id: spec.key,
                          workspaceSlug,
                          domain: 'mediaqa',
                          name: spec.name,
                          relPath: spec.path,
                          previewUrl: src,
                          headPreviewUrl: headUrl,
                        })
                      }
                    >
                      <Eye className="h-3.5 w-3.5" />
                      {t.p1.mediaGoldenDiff}
                    </AppButton>
                  ) : null}
                  {rep?.goldenMatch !== undefined ? (
                    <AppBadge tone={rep.goldenMatch ? 'success' : 'danger'}>
                      {rep.goldenMatch ? t.mediaQa.goldenMatched : t.mediaQa.goldenMismatch}
                    </AppBadge>
                  ) : null}
                  {rep ? (
                    <AppBadge tone={rep.passed ? 'success' : 'danger'}>
                      {rep.passed ? (
                        <CheckCircle2 className="h-3 w-3" />
                      ) : (
                        <XCircle className="h-3 w-3" />
                      )}
                      <span>{rep.passed ? 'PASS' : 'FAIL'}</span>
                    </AppBadge>
                  ) : null}
                </div>
              </AppCardHeader>

              <AppCardContent className="space-y-3">
                <div
                  className="flex h-48 items-center justify-center overflow-hidden rounded-lg border border-[var(--app-border)] p-3"
                  style={getMediaBackdropStyle(backdrop, presets)}
                >
                  {src ? (
                    <img
                      src={src}
                      alt={spec.name}
                      style={
                        zoom === 'fit'
                          ? { imageRendering: 'pixelated' }
                          : {
                              transform: `scale(${zoom})`,
                              transformOrigin: 'center center',
                              imageRendering: 'pixelated',
                            }
                      }
                      className="max-h-full max-w-full object-contain"
                    />
                  ) : (
                    <span className="font-mono text-xs text-[var(--app-fg-muted)]">
                      {spec.path}
                    </span>
                  )}
                </div>

                {rep && rep.findings.length > 0 ? (
                  <div className="flex flex-wrap gap-1.5">
                    {rep.findings.map((f, idx) => (
                      <Tooltip key={`${f.gate}-${idx}`} content={f.message} side="top">
                        <span>
                          <AppBadge
                            tone={
                              f.passed
                                ? 'success'
                                : f.severity === 'advisory'
                                  ? 'warning'
                                  : 'danger'
                            }
                            className="font-mono text-[10px]"
                          >
                            {f.passed ? (
                              <CheckCircle2 className="h-2.5 w-2.5" />
                            ) : (
                              <XCircle className="h-2.5 w-2.5" />
                            )}
                            <span>{f.gate}</span>
                          </AppBadge>
                        </span>
                      </Tooltip>
                    ))}
                  </div>
                ) : null}

                {metrics ? (
                  <div className="grid grid-cols-5 gap-1 text-center font-mono text-[10px]">
                    <div className="rounded border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-1 py-1">
                      <span className="block text-[9px] text-[var(--app-fg-faint)]">
                        {t.mediaQa.metricCoverage}
                      </span>
                      <span className="text-[var(--app-fg)]">
                        {(metrics.coverage * 100).toFixed(1)}%
                      </span>
                    </div>
                    <div className="rounded border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-1 py-1">
                      <span className="block text-[9px] text-[var(--app-fg-faint)]">
                        {t.mediaQa.metricEdgeMargin}
                      </span>
                      <span className="text-[var(--app-fg)]">{metrics.edgeMarginPx}px</span>
                    </div>
                    <div className="rounded border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-1 py-1">
                      <span className="block text-[9px] text-[var(--app-fg-faint)]">
                        {t.mediaQa.metricContrast}
                      </span>
                      <span className="text-[var(--app-fg)]">
                        {metrics.bgContrastDelta.toFixed(1)}
                      </span>
                    </div>
                    <div className="rounded border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-1 py-1">
                      <span className="block text-[9px] text-[var(--app-fg-faint)]">
                        {t.mediaQa.metricLumaSpread}
                      </span>
                      <span className="text-[var(--app-fg)]">{metrics.lumaSpread.toFixed(1)}</span>
                    </div>
                    <div className="rounded border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-1 py-1">
                      <span className="block text-[9px] text-[var(--app-fg-faint)]">
                        {t.mediaQa.metricBrightShare}
                      </span>
                      <span className="text-[var(--app-fg)]">
                        {(metrics.brightAccentRate * 100).toFixed(1)}%
                      </span>
                    </div>
                  </div>
                ) : null}

                {rep && rep.failures.length > 0 ? (
                  <div className="space-y-0.5 rounded border border-[var(--app-danger-border)] bg-[var(--app-danger-soft)] p-2 text-[11px] text-[var(--app-danger)]">
                    {rep.failures.map((f, idx) => (
                      <div key={`${f.gate}-fail-${idx}`}>
                        • [{f.gate}] {f.message}
                      </div>
                    ))}
                  </div>
                ) : null}

                {sha ? (
                  <div className="flex items-center justify-between gap-2 rounded border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-2.5 py-1.5 text-[11px]">
                    <span className="shrink-0 text-[var(--app-fg-faint)]">
                      {t.mediaQa.goldenShaLabel}:
                    </span>
                    <AppIdentifier value={sha} label={t.mediaQa.goldenShaLabel} />
                  </div>
                ) : null}
              </AppCardContent>
            </AppCard>
          )
        })}
      </div>

      <CompareLightbox
        open={Boolean(compareTarget)}
        onOpenChange={(open) => {
          if (!open) setCompareTarget(null)
        }}
        target={compareTarget}
      />
    </div>
  )
}
