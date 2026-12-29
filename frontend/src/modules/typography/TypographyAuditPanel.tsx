import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { AppCheckbox } from '@gewuyou/gkit-ui'
import { CheckCircle2, Download, ShieldCheck, XCircle } from 'lucide-react'
import {
  exportTypography,
  type AssetFeedback,
  type ExportTypographyResponse,
  type TypographyAuditReport,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { SnapshotHistoryPanel } from '@/components/SnapshotHistoryPanel'
import { AssetReviewPanel } from '@/components/review/AssetReviewPanel'
import { useI18n } from '@/locales'

const EXPORT_TARGETS = ['bmfont', 'godot', 'unity', 'css'] as const
type ExportTargetKey = (typeof EXPORT_TARGETS)[number]

export interface TypographyAuditPanelProps {
  workspaceSlug: string
  typographyId: string
  audit: TypographyAuditReport
  feedback: AssetFeedback
}

export function TypographyAuditPanel({
  workspaceSlug,
  typographyId,
  audit,
  feedback,
}: TypographyAuditPanelProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [targets, setTargets] = useState<ExportTargetKey[]>(['bmfont', 'godot', 'css'])
  const [exportRes, setExportRes] = useState<ExportTypographyResponse | null>(null)

  const exportMutation = useMutation({
    mutationFn: () =>
      exportTypography(workspaceSlug, typographyId, { targets, createDelivery: true }),
    onSuccess: (res) => {
      setExportRes(res)
      showToast('success', `${t.p2.typography.exportedToast} (${res.artifacts.length})`)
      void queryClient.invalidateQueries({ queryKey: ['deliveries'] })
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const toggleTarget = (target: ExportTargetKey) => {
    setTargets((prev) =>
      prev.includes(target) ? prev.filter((item) => item !== target) : [...prev, target],
    )
  }

  const labelForTarget = (target: ExportTargetKey): string => {
    if (target === 'bmfont') return t.p2.exportEngineBmfont
    if (target === 'godot') return `${t.p2.exportEngineGodot} SDF Metrics (.json)`
    if (target === 'unity') return `${t.p2.exportEngineUnity} TMP Metrics (.json)`
    return t.p2.exportEngineCss
  }

  const missingKeyEntries = Object.entries(audit.missingKeys)

  return (
    <div className="space-y-4">
      <AppCard>
        <AppCardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <ShieldCheck className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle>{t.p2.typography.gatesTitle}</AppCardTitle>
          </div>
          <AppBadge tone={audit.passed ? 'success' : 'danger'}>
            {audit.passed ? 'PASS' : `${audit.failCount} FAIL`}
          </AppBadge>
        </AppCardHeader>
        <AppCardContent className="space-y-2 text-xs">
          {audit.findings.map((f) => (
            <div
              key={f.gate}
              className="rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2"
            >
              <div className="flex items-center justify-between gap-2">
                <AppBadge tone={f.passed ? 'success' : 'danger'} className="font-mono">
                  {f.passed ? (
                    <CheckCircle2 className="h-3 w-3" />
                  ) : (
                    <XCircle className="h-3 w-3" />
                  )}
                  <span>{f.gate}</span>
                </AppBadge>
                <span className="font-mono text-[10px] text-[var(--app-fg-muted)]">
                  {f.metric.toFixed(1)} / {f.threshold.toFixed(1)}
                </span>
              </div>
              <p className="mt-1 text-[var(--app-fg)]">{f.message}</p>
            </div>
          ))}
        </AppCardContent>
      </AppCard>

      <AppCard>
        <AppCardHeader>
          <AppCardTitle>{t.p2.typography.placeholderTitle}</AppCardTitle>
        </AppCardHeader>
        <AppCardContent className="space-y-2 text-xs">
          {missingKeyEntries.length === 0 && audit.placeholderMismatches.length === 0 ? (
            <p className="text-[11px] text-[var(--app-fg-muted)]">
              {t.p2.typography.noParityIssues}
            </p>
          ) : (
            <>
              {missingKeyEntries.length > 0 ? (
                <div className="space-y-1">
                  <div className="font-semibold text-[var(--app-danger)]">
                    {t.p2.typography.missingKeysHeading}
                  </div>
                  {missingKeyEntries.map(([loc, keys]) => (
                    <div key={loc} className="font-mono text-[11px]">
                      {loc}: {keys.join(', ')}
                    </div>
                  ))}
                </div>
              ) : null}
              {audit.placeholderMismatches.length > 0 ? (
                <div className="space-y-1">
                  <div className="font-semibold text-[var(--app-danger)]">
                    {t.p2.typography.placeholderHeading}
                  </div>
                  {audit.placeholderMismatches.map((m) => (
                    <div key={`${m.locale}-${m.key}`} className="font-mono text-[11px]">
                      {m.locale}/{m.key}: expected [{m.expected.join(', ')}] got [
                      {m.actual.join(', ')}]
                    </div>
                  ))}
                </div>
              ) : null}
            </>
          )}
        </AppCardContent>
      </AppCard>

      <AppCard>
        <AppCardHeader>
          <div className="flex items-center gap-2">
            <Download className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle>{t.p2.typography.exportTitle}</AppCardTitle>
          </div>
        </AppCardHeader>
        <AppCardContent className="space-y-3 text-xs">
          <div className="space-y-1.5">
            {EXPORT_TARGETS.map((target) => (
              <label key={target} className="flex cursor-pointer items-center gap-2">
                <AppCheckbox
                  checked={targets.includes(target)}
                  onCheckedChange={() => toggleTarget(target)}
                  ariaLabel={labelForTarget(target)}
                />
                <span>{labelForTarget(target)}</span>
              </label>
            ))}
          </div>
          <AppButton
            variant="primary"
            data-action-layout="block"
            className="w-full"
            disabled={targets.length === 0 || exportMutation.isPending}
            onClick={() => exportMutation.mutate()}
          >
            <Download className="h-3.5 w-3.5" />
            {exportMutation.isPending ? t.p2.typography.exporting : t.p2.typography.exportRun}
          </AppButton>
          {exportRes ? (
            <div className="space-y-1 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2 font-mono text-[10px]">
              {exportRes.artifacts.map((art) => (
                <div key={art.path} className="truncate text-[var(--app-fg)]">
                  [{art.target}] {art.path}
                </div>
              ))}
            </div>
          ) : null}
        </AppCardContent>
      </AppCard>

      <SnapshotHistoryPanel
        workspaceSlug={workspaceSlug}
        domain="typography"
        targetId={typographyId}
        invalidateKeys={[
          ['typography', workspaceSlug, typographyId],
          ['typography-list', workspaceSlug],
        ]}
      />

      <AssetReviewPanel
        workspaceSlug={workspaceSlug}
        domain="typography"
        targetId={typographyId}
        title={t.p2.typography.feedbackTitle}
        notesPlaceholder={t.p2.typography.feedbackPlaceholder}
        feedback={feedback}
        invalidateKeys={[
          ['typography', workspaceSlug, typographyId],
          ['typography-list', workspaceSlug],
        ]}
      />
    </div>
  )
}
