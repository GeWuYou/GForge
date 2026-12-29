import type { TypographyAuditReport, TypographySpec } from '@/api/client'
import { AppBadge } from '@/components/AppBadge'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { useI18n } from '@/locales'

export interface TypographyPreviewCanvasProps {
  spec: TypographySpec
  audit: TypographyAuditReport
  activeLocale: string
}

export function TypographyPreviewCanvas({
  spec,
  audit,
  activeLocale,
}: TypographyPreviewCanvasProps) {
  const { t } = useI18n()
  const activeSims = audit.overflows.filter((sim) => sim.locale === activeLocale)
  const localeObj = spec.locales.find((l) => l.locale === activeLocale) ?? spec.locales[0]
  const lineHeightPx = Math.round(
    Math.max(12, spec.baseSizePx) * Math.max(1, spec.lineHeight) * (localeObj?.lineHeightMult || 1),
  )
  const boxHeightPx = lineHeightPx * Math.max(1, spec.boxBudgetLines) + 16

  return (
    <div className="space-y-4">
      <AppCard>
        <AppCardHeader className="flex-wrap">
          <AppCardTitle>{t.p2.typography.previewTitle}</AppCardTitle>
          <div className="flex items-center gap-1.5">
            <AppBadge tone="info" className="font-mono">
              {activeLocale}
            </AppBadge>
            <AppBadge tone={localeObj?.rtl ? 'warning' : 'neutral'} className="font-mono">
              {localeObj?.rtl ? t.p2.typography.rtlBadge : t.p2.typography.ltrBadge}
            </AppBadge>
          </div>
        </AppCardHeader>
        <AppCardContent className="space-y-3">
          <div className="grid gap-3 sm:grid-cols-2" data-testid="typography-overflow-stage">
            {activeSims.map((sim) => (
              <div
                key={`${sim.locale}-${sim.key}`}
                className="space-y-1.5 rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3"
              >
                <div className="flex items-center justify-between gap-2 text-xs">
                  <span className="truncate font-mono font-semibold text-[var(--app-fg)]">
                    {sim.key}
                  </span>
                  <AppBadge tone={sim.overflows ? 'danger' : 'success'} className="font-mono">
                    {sim.overflows ? t.p2.typography.overflowBadge : t.p2.typography.fitBadge}
                  </AppBadge>
                </div>
                <div
                  dir={sim.rtl ? 'rtl' : 'ltr'}
                  className="relative overflow-hidden rounded-lg border border-dashed bg-[var(--app-surface)] p-2 text-[var(--app-fg)]"
                  style={{
                    maxWidth: `${Math.min(420, Math.max(140, spec.boxBudgetWidthPx))}px`,
                    minHeight: `${Math.min(180, boxHeightPx)}px`,
                    borderColor: sim.overflows
                      ? 'var(--app-danger-border)'
                      : 'var(--app-primary-border)',
                    fontSize: `${spec.baseSizePx}px`,
                    lineHeight: `${lineHeightPx}px`,
                    letterSpacing: `${spec.letterSpacingPx ?? 0}px`,
                  }}
                >
                  {sim.text}
                </div>
                <div className="flex flex-wrap gap-2 font-mono text-[10px] text-[var(--app-fg-muted)]">
                  <span>
                    {sim.estimatedWidthPx.toFixed(0)} / {spec.boxBudgetWidthPx}px
                  </span>
                  <span>
                    {sim.estimatedLines} / {spec.boxBudgetLines}L
                  </span>
                  <span>×{sim.expansionFactor.toFixed(2)}</span>
                </div>
              </div>
            ))}
          </div>
        </AppCardContent>
      </AppCard>

      <AppCard>
        <AppCardHeader className="flex-wrap">
          <AppCardTitle>{t.p2.typography.coverageTitle}</AppCardTitle>
          <AppBadge
            tone={audit.glyphCoveragePct >= 100 ? 'success' : 'danger'}
            className="font-mono"
          >
            {audit.glyphCoveragePct.toFixed(1)}% ({audit.coveredGlyphCount}/
            {audit.requiredGlyphCount})
          </AppBadge>
        </AppCardHeader>
        <AppCardContent className="space-y-2.5 text-xs">
          <div className="grid gap-2 sm:grid-cols-3">
            {audit.charsetBreakdown.map((cs) => (
              <div
                key={cs.charset}
                className="space-y-1.5 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5"
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="font-mono font-semibold text-[var(--app-fg)]">{cs.charset}</span>
                  <span className="font-mono text-[11px] text-[var(--app-fg-muted)]">
                    {cs.coveragePct.toFixed(0)}%
                  </span>
                </div>
                <div className="h-2 w-full overflow-hidden rounded-full bg-[var(--app-surface)]">
                  <div
                    className="h-full rounded-full"
                    style={{
                      width: `${Math.min(100, Math.max(0, cs.coveragePct))}%`,
                      backgroundColor:
                        cs.coveragePct >= 100 ? 'var(--app-success)' : 'var(--app-warning)',
                    }}
                  />
                </div>
                <div className="font-mono text-[10px] text-[var(--app-fg-faint)]">
                  {cs.covered}/{cs.required} glyphs
                </div>
              </div>
            ))}
          </div>
          {audit.missingGlyphs.length > 0 ? (
            <div className="rounded-lg border border-[var(--app-danger-border)] bg-[var(--app-danger-soft)] p-2 font-mono text-[11px] text-[var(--app-danger)]">
              {t.p2.typography.missingGlyphsLabel}: {audit.missingGlyphs.slice(0, 24).join(' ')}
            </div>
          ) : null}
        </AppCardContent>
      </AppCard>
    </div>
  )
}
