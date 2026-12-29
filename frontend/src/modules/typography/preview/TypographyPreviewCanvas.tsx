import { useMemo } from 'react'
import { Badge, Card, CardContent, CardHeader, CardTitle } from '@gewuyou/gkit-ui'
import type { TypographyAuditReport, TypographyLocaleStrings, TypographySpec } from '@/api/client'
import { useI18n } from '@/locales'

export interface TypographyPreviewCanvasProps {
  spec: TypographySpec
  audit: TypographyAuditReport
  activeLocale: string
}

interface LiveSimRow {
  locale: string
  key: string
  text: string
  rtl: boolean
  expansionFactor: number
  estimatedWidthPx: number
  estimatedLines: number
  overflows: boolean
}

function isWideRune(codePoint: number): boolean {
  return (
    (codePoint >= 0x2e80 && codePoint <= 0x9fff) ||
    (codePoint >= 0xac00 && codePoint <= 0xd7af) ||
    (codePoint >= 0xf900 && codePoint <= 0xfaff) ||
    (codePoint >= 0xff00 && codePoint <= 0xffef)
  )
}

function estimateStringLayout(
  spec: TypographySpec,
  localeObj: TypographyLocaleStrings,
  key: string,
  text: string,
): LiveSimRow {
  const basePx = Math.max(8, spec.baseSizePx || 16)
  const spacing = spec.letterSpacingPx ?? 0
  const exp =
    localeObj.expansionFactor && localeObj.expansionFactor > 0 ? localeObj.expansionFactor : 1
  let rawWidth = 0
  for (const ch of text) {
    const cp = ch.codePointAt(0) ?? 32
    const charRatio = ch === ' ' ? 0.34 : isWideRune(cp) ? 1.0 : 0.56
    rawWidth += basePx * charRatio + spacing
  }
  const estimatedWidthPx = rawWidth * exp
  const budgetW = Math.max(1, spec.boxBudgetWidthPx)
  const budgetLines = Math.max(1, spec.boxBudgetLines)
  const estimatedLines = Math.max(1, Math.ceil(estimatedWidthPx / budgetW))
  const overflows = estimatedLines > budgetLines
  return {
    locale: localeObj.locale,
    key,
    text,
    rtl: Boolean(localeObj.rtl),
    expansionFactor: exp,
    estimatedWidthPx,
    estimatedLines,
    overflows,
  }
}

export function TypographyPreviewCanvas({
  spec,
  audit,
  activeLocale,
}: TypographyPreviewCanvasProps) {
  const { t } = useI18n()
  const localeObj = spec.locales.find((l) => l.locale === activeLocale) ?? spec.locales[0]
  const lineHeightPx = Math.round(
    Math.max(12, spec.baseSizePx) * Math.max(1, spec.lineHeight) * (localeObj?.lineHeightMult || 1),
  )
  const boxHeightPx = lineHeightPx * Math.max(1, spec.boxBudgetLines) + 16

  const activeSims = useMemo<LiveSimRow[]>(() => {
    if (localeObj && Object.keys(localeObj.strings).length > 0) {
      return Object.entries(localeObj.strings).map(([key, text]) =>
        estimateStringLayout(spec, localeObj, key, text),
      )
    }
    return audit.overflows
      .filter((sim) => sim.locale === activeLocale)
      .map((sim) => ({
        locale: sim.locale,
        key: sim.key,
        text: sim.text,
        rtl: sim.rtl,
        expansionFactor: sim.expansionFactor,
        estimatedWidthPx: sim.estimatedWidthPx,
        estimatedLines: sim.estimatedLines,
        overflows: sim.overflows,
      }))
  }, [spec, localeObj, audit.overflows, activeLocale])

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader className="flex-wrap">
          <CardTitle>{t.p2.typography.previewTitle}</CardTitle>
          <div className="flex items-center gap-1.5">
            <Badge variant="primary" className="font-mono">
              {t.p2.typography.draftPreviewBadge}
            </Badge>
            <Badge variant="info" className="font-mono">
              {activeLocale}
            </Badge>
            <Badge variant={localeObj?.rtl ? 'warning' : 'neutral'} className="font-mono">
              {localeObj?.rtl ? t.p2.typography.rtlBadge : t.p2.typography.ltrBadge}
            </Badge>
          </div>
        </CardHeader>
        <CardContent className="space-y-3">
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
                  <Badge variant={sim.overflows ? 'danger' : 'success'} className="font-mono">
                    {sim.overflows ? t.p2.typography.overflowBadge : t.p2.typography.fitBadge}
                  </Badge>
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
        </CardContent>
      </Card>

      <Card>
        <CardHeader className="flex-wrap">
          <CardTitle>{t.p2.typography.coverageTitle}</CardTitle>
          <Badge
            variant={audit.glyphCoveragePct >= 100 ? 'success' : 'danger'}
            className="font-mono"
          >
            {audit.glyphCoveragePct.toFixed(1)}% ({audit.coveredGlyphCount}/
            {audit.requiredGlyphCount})
          </Badge>
        </CardHeader>
        <CardContent className="space-y-2.5 text-xs">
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
                  {cs.covered}/{cs.required} {t.p2.typography.glyphsUnit}
                </div>
              </div>
            ))}
          </div>
          {audit.missingGlyphs.length > 0 ? (
            <div className="rounded-lg border border-[var(--app-danger-border)] bg-[var(--app-danger-soft)] p-2 font-mono text-[11px] text-[var(--app-danger)]">
              {t.p2.typography.missingGlyphsLabel}: {audit.missingGlyphs.slice(0, 24).join(' ')}
            </div>
          ) : null}
        </CardContent>
      </Card>
    </div>
  )
}
