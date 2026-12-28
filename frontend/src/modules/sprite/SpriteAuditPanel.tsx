import { useEffect, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  Activity,
  CheckCircle2,
  FlipHorizontal2,
  Link2,
  MessageSquare,
  RefreshCw,
  ShieldCheck,
} from 'lucide-react'
import {
  auditSprite,
  createDelivery,
  mirrorSpriteRow,
  saveAssetFeedback,
  type FeedbackStatus,
  type SpriteDetailResponse,
  type SpriteFlipMode,
  type SpriteLayerAuditReport,
  type SpriteWalkGaitReport,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AppCheckbox } from '@/components/AppCheckbox'
import { AppSelect } from '@/components/AppSelect'
import { useI18n } from '@/locales'

const FEEDBACK_STATUSES: readonly FeedbackStatus[] = ['pending', 'approved', 'revise', 'dropped']
const FLIP_MODES: readonly SpriteFlipMode[] = ['horizontal', 'vertical']

export interface SpriteAuditPanelProps {
  workspaceSlug: string
  detail: SpriteDetailResponse
  activeRow: number
  onDetailUpdated: (next: SpriteDetailResponse) => void
  section?: 'all' | 'audit' | 'feedback'
}

export function SpriteAuditPanel({
  workspaceSlug,
  detail,
  activeRow,
  onDetailUpdated,
  section = 'all',
}: SpriteAuditPanelProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [layerAudit, setLayerAudit] = useState<SpriteLayerAuditReport>(detail.layerAudit)
  const [walkAudit, setWalkAudit] = useState<SpriteWalkGaitReport | undefined>(detail.walkAudit)
  const [strictS5, setStrictS5] = useState<boolean>(detail.layerAudit.s5Strict)

  const [sourceRow, setSourceRow] = useState<number>(activeRow)
  const [flipMode, setFlipMode] = useState<SpriteFlipMode>('horizontal')
  const [targetName, setTargetName] = useState('')

  const [fbStatus, setFbStatus] = useState<FeedbackStatus>(detail.feedback.status)
  const [fbNotes, setFbNotes] = useState(detail.feedback.notes ?? '')
  const [fbSavedTick, setFbSavedTick] = useState(false)

  useEffect(() => {
    setLayerAudit(detail.layerAudit)
    setWalkAudit(detail.walkAudit)
    setStrictS5(detail.layerAudit.s5Strict)
  }, [detail.id, detail.layerAudit, detail.walkAudit])

  useEffect(() => {
    setSourceRow(activeRow)
  }, [activeRow])

  useEffect(() => {
    setFbStatus(detail.feedback.status)
    setFbNotes(detail.feedback.notes ?? '')
  }, [detail.id, detail.feedback.status, detail.feedback.notes])

  const reAuditMutation = useMutation({
    mutationFn: () =>
      auditSprite(workspaceSlug, detail.id, {
        checkDarkHalo: strictS5,
        includeWalk: Boolean(walkAudit),
        walkRow: walkAudit?.rowIndex ?? activeRow,
      }),
    onSuccess: (res) => {
      setLayerAudit(res.layerAudit)
      if (res.walkAudit) setWalkAudit(res.walkAudit)
      void queryClient.invalidateQueries({ queryKey: ['sprites', workspaceSlug] })
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const mirrorMutation = useMutation({
    mutationFn: () =>
      mirrorSpriteRow(workspaceSlug, detail.id, {
        sourceRow,
        flipMode,
        targetName: targetName.trim() || undefined,
      }),
    onSuccess: (updated) => {
      setTargetName('')
      onDetailUpdated(updated)
      showToast('success', t.sprite.mirroredToast)
      void queryClient.invalidateQueries({ queryKey: ['sprites', workspaceSlug] })
      void queryClient.invalidateQueries({ queryKey: ['sprite', workspaceSlug, detail.id] })
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const deliveryMutation = useMutation({
    mutationFn: () =>
      createDelivery({
        workspaceSlug,
        domain: 'sprite',
        targetId: detail.id,
        title: `Sprite ${detail.id}`,
      }),
    onSuccess: () => {
      showToast('success', t.sprite.deliveryCreated)
      void queryClient.invalidateQueries({ queryKey: ['deliveries'] })
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const feedbackMutation = useMutation({
    mutationFn: () =>
      saveAssetFeedback(workspaceSlug, 'sprite', detail.id, {
        status: fbStatus,
        notes: fbNotes.trim() || undefined,
      }),
    onSuccess: () => {
      setFbSavedTick(true)
      setTimeout(() => setFbSavedTick(false), 2000)
      showToast('success', t.palette.feedbackSaved)
      void queryClient.invalidateQueries({ queryKey: ['sprite', workspaceSlug, detail.id] })
      void queryClient.invalidateQueries({ queryKey: ['sprites', workspaceSlug] })
      void queryClient.invalidateQueries({ queryKey: ['reviews', workspaceSlug] })
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const maxSpan = walkAudit ? Math.max(1, ...walkAudit.legSpansPx) : 1
  const showAudit = section === 'all' || section === 'audit'
  const showFeedback = section === 'all' || section === 'feedback'

  return (
    <div className="space-y-4">
      {showAudit ? (
        <>
          {/* S1-S5 Layer Integrity Audit */}
          <AppCard>
            <AppCardHeader className="flex-wrap">
              <div className="flex items-center gap-2">
                <ShieldCheck className="h-4 w-4 text-[var(--app-primary)]" />
                <AppCardTitle>{t.sprite.layerAuditTitle}</AppCardTitle>
              </div>
              <AppBadge tone={layerAudit.passed ? 'success' : 'danger'}>
                {layerAudit.passed ? t.sprite.auditPassed : t.sprite.auditFailed}
              </AppBadge>
            </AppCardHeader>
            <AppCardContent className="space-y-3 text-xs">
              <div className="grid grid-cols-2 gap-2">
                <div className="rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2">
                  <div className="text-[10px] text-[var(--app-fg-faint)]">
                    {t.sprite.s1BlackCore}
                  </div>
                  <div className="font-mono text-sm font-semibold text-[var(--app-fg)]">
                    {layerAudit.s1BlackCorePx} px
                  </div>
                </div>
                <div className="rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2">
                  <div className="text-[10px] text-[var(--app-fg-faint)]">{t.sprite.s2Orphans}</div>
                  <div className="font-mono text-sm font-semibold text-[var(--app-fg)]">
                    {layerAudit.s2OrphanPx} px / {layerAudit.s2OrphanComponents}
                  </div>
                </div>
                <div className="rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2">
                  <div className="text-[10px] text-[var(--app-fg-faint)]">{t.sprite.s3Cuts}</div>
                  <div className="font-mono text-sm font-semibold text-[var(--app-fg)]">
                    {layerAudit.s3StraightCutCount} ({layerAudit.s3MaxStraightCutPx}px)
                  </div>
                </div>
                <div className="rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2">
                  <div className="text-[10px] text-[var(--app-fg-faint)]">
                    {t.sprite.s5DarkHalo}
                  </div>
                  <div className="font-mono text-sm font-semibold text-[var(--app-fg)]">
                    {layerAudit.s5DarkHaloPx} px
                  </div>
                </div>
              </div>

              {layerAudit.failures.length > 0 ? (
                <div className="space-y-1 rounded-lg border border-[var(--app-danger-border)] bg-[var(--app-danger-soft)] p-2 text-[11px] text-[var(--app-danger)]">
                  {layerAudit.failures.map((msg) => (
                    <div key={msg}>• {msg}</div>
                  ))}
                </div>
              ) : null}

              <div className="flex items-center justify-between gap-2 border-t border-[var(--app-border)] pt-2">
                <label className="flex cursor-pointer items-center gap-2 text-xs text-[var(--app-fg-muted)]">
                  <AppCheckbox
                    checked={strictS5}
                    onCheckedChange={setStrictS5}
                    ariaLabel={t.sprite.strictS5}
                  />
                  <span>{t.sprite.strictS5}</span>
                </label>
                <AppButton
                  size="sm"
                  variant="secondary"
                  disabled={reAuditMutation.isPending}
                  onClick={() => reAuditMutation.mutate()}
                >
                  <RefreshCw className="h-3.5 w-3.5" />
                  {reAuditMutation.isPending ? t.sprite.auditing : t.sprite.reAudit}
                </AppButton>
              </div>
            </AppCardContent>
          </AppCard>

          {/* Walk Gait Audit */}
          {walkAudit ? (
            <AppCard>
              <AppCardHeader>
                <div className="flex items-center gap-2">
                  <Activity className="h-4 w-4 text-[var(--app-primary)]" />
                  <AppCardTitle>{t.sprite.walkAuditTitle}</AppCardTitle>
                </div>
                <AppBadge tone={walkAudit.passed ? 'success' : 'danger'}>
                  {walkAudit.passed ? t.sprite.auditPassed : t.sprite.auditFailed}
                </AppBadge>
              </AppCardHeader>
              <AppCardContent className="space-y-3 text-xs">
                <div className="grid grid-cols-2 gap-1.5 font-mono text-[11px]">
                  <div className="flex justify-between rounded bg-[var(--app-surface-muted)] px-2 py-1">
                    <span className="text-[var(--app-fg-muted)]">{t.sprite.torsoJitter}</span>
                    <span>{walkAudit.torsoJitterPx.toFixed(1)}px</span>
                  </div>
                  <div className="flex justify-between rounded bg-[var(--app-surface-muted)] px-2 py-1">
                    <span className="text-[var(--app-fg-muted)]">{t.sprite.headBob}</span>
                    <span>{walkAudit.headBobRangePx.toFixed(1)}px</span>
                  </div>
                  <div className="flex justify-between rounded bg-[var(--app-surface-muted)] px-2 py-1">
                    <span className="text-[var(--app-fg-muted)]">{t.sprite.legSpanRange}</span>
                    <span>{walkAudit.legSpanRangePx.toFixed(1)}px</span>
                  </div>
                  <div className="flex justify-between rounded bg-[var(--app-surface-muted)] px-2 py-1">
                    <span className="text-[var(--app-fg-muted)]">{t.sprite.adjLegDiff}</span>
                    <span>{walkAudit.meanAdjLegDiff.toFixed(2)}</span>
                  </div>
                  <div className="flex justify-between rounded bg-[var(--app-surface-muted)] px-2 py-1">
                    <span className="text-[var(--app-fg-muted)]">{t.sprite.lumFlips}</span>
                    <span>{walkAudit.legLumSignFlips}</span>
                  </div>
                  <div className="flex justify-between rounded bg-[var(--app-surface-muted)] px-2 py-1">
                    <span className="text-[var(--app-fg-muted)]">{t.sprite.strideAlt}</span>
                    <span>
                      {walkAudit.hasStrideAlternation ? t.sprite.strideYes : t.sprite.strideNo}
                    </span>
                  </div>
                </div>

                {/* Per-Frame Leg Span Sparkline Bar */}
                {walkAudit.legSpansPx.length > 0 ? (
                  <div className="space-y-1">
                    <div className="text-[11px] font-medium text-[var(--app-fg-muted)]">
                      {t.sprite.legSpanSparkline}
                    </div>
                    <div className="flex h-14 items-end gap-1 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2">
                      {walkAudit.legSpansPx.map((span, idx) => (
                        <div
                          key={idx}
                          className="flex flex-1 flex-col items-center justify-end gap-0.5"
                          title={`#${idx}: ${span}px`}
                        >
                          <div
                            className="w-full rounded-t bg-[var(--app-primary)]"
                            style={{
                              height: `${Math.max(12, Math.round((span / maxSpan) * 34))}px`,
                            }}
                          />
                          <span className="font-mono text-[9px] text-[var(--app-fg-faint)]">
                            {span}
                          </span>
                        </div>
                      ))}
                    </div>
                  </div>
                ) : null}
              </AppCardContent>
            </AppCard>
          ) : null}

          {/* Row Mirror + Delivery */}
          <AppCard>
            <AppCardHeader>
              <div className="flex items-center gap-2">
                <FlipHorizontal2 className="h-4 w-4 text-[var(--app-primary)]" />
                <AppCardTitle>{t.sprite.mirrorTitle}</AppCardTitle>
              </div>
            </AppCardHeader>
            <AppCardContent className="space-y-2.5 text-xs">
              <div className="grid grid-cols-2 gap-2">
                <AppSelect
                  value={String(sourceRow)}
                  onValueChange={(v) => setSourceRow(Number(v))}
                  ariaLabel={t.sprite.mirrorSourceRow}
                  className="w-full"
                  options={Array.from({ length: Math.max(1, detail.meta.rows) }, (_, r) => ({
                    value: String(r),
                    label: `Row ${r}`,
                  }))}
                />
                <AppSelect
                  value={flipMode}
                  onValueChange={(v) => setFlipMode(v as SpriteFlipMode)}
                  ariaLabel={t.sprite.mirrorFlipMode}
                  className="w-full"
                  options={FLIP_MODES.map((m) => ({ value: m, label: t.sprite.flipModes[m] }))}
                />
              </div>
              <input
                type="text"
                aria-label={t.sprite.mirrorTargetName}
                value={targetName}
                onChange={(e) => setTargetName(e.target.value)}
                placeholder={t.sprite.mirrorTargetPlaceholder}
                className="h-8 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] px-2.5 font-mono text-xs text-[var(--app-fg)]"
              />
              <div className="flex gap-2">
                <AppButton
                  variant="secondary"
                  className="flex-1"
                  disabled={mirrorMutation.isPending}
                  onClick={() => mirrorMutation.mutate()}
                >
                  <FlipHorizontal2 className="h-3.5 w-3.5" />
                  {mirrorMutation.isPending ? t.sprite.mirroring : t.sprite.mirrorRun}
                </AppButton>
                <AppButton
                  variant="soft"
                  disabled={deliveryMutation.isPending}
                  onClick={() => deliveryMutation.mutate()}
                >
                  <Link2 className="h-3.5 w-3.5" />
                  {deliveryMutation.isPending ? t.sprite.creatingDelivery : t.sprite.createDelivery}
                </AppButton>
              </div>
            </AppCardContent>
          </AppCard>
        </>
      ) : null}

      {/* Review Feedback */}
      {showFeedback ? (
        <AppCard>
          <AppCardHeader>
            <div className="flex items-center gap-2">
              <MessageSquare className="h-4 w-4 text-[var(--app-primary)]" />
              <AppCardTitle>{t.sprite.feedbackTitle}</AppCardTitle>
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
              placeholder={t.sprite.feedbackNotesPlaceholder}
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
      ) : null}
    </div>
  )
}
