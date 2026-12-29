import { useEffect, useState } from 'react'
import { formatApiError } from '@/api/formatError'
import {
  AppCheckbox,
  AppSelect,
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  Input,
  Tooltip,
} from '@gewuyou/gkit-ui'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Activity, Download, FlipHorizontal2, Link2, RefreshCw, ShieldCheck } from 'lucide-react'
import {
  auditSprite,
  createDelivery,
  exportSprite,
  mirrorSpriteRow,
  type SpriteDetailResponse,
  type SpriteFlipMode,
  type SpriteLayerAuditReport,
  type SpriteWalkGaitReport,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { SnapshotHistoryPanel } from '@/components/SnapshotHistoryPanel'
import { AssetReviewPanel } from '@/components/review/AssetReviewPanel'
import { useI18n } from '@/locales'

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
  const [walkRow, setWalkRow] = useState<number>(detail.walkAudit?.rowIndex ?? activeRow)

  const [sourceRow, setSourceRow] = useState<number>(activeRow)
  const [flipMode, setFlipMode] = useState<SpriteFlipMode>('horizontal')
  const [targetName, setTargetName] = useState('')
  const [exportTarget, setExportTarget] = useState<'godot' | 'unity' | 'texturepacker'>('godot')

  useEffect(() => {
    setLayerAudit(detail.layerAudit)
    setWalkAudit(detail.walkAudit)
    setStrictS5(detail.layerAudit.s5Strict)
    setWalkRow(detail.walkAudit?.rowIndex ?? activeRow)
  }, [detail.id, detail.layerAudit, detail.walkAudit, activeRow])

  useEffect(() => {
    setSourceRow(activeRow)
  }, [activeRow])

  const rowOptions = Array.from({ length: Math.max(1, detail.meta.rows) }, (_, r) => ({
    value: String(r),
    label: `Row ${r}`,
  }))

  const reAuditMutation = useMutation({
    mutationFn: (overrideWalkRow?: number) =>
      auditSprite(workspaceSlug, detail.id, {
        checkDarkHalo: strictS5,
        includeWalk: true,
        walkRow: overrideWalkRow ?? walkRow,
      }),
    onSuccess: (res) => {
      setLayerAudit(res.layerAudit)
      if (res.walkAudit) setWalkAudit(res.walkAudit)
      void queryClient.invalidateQueries({ queryKey: ['sprites', workspaceSlug] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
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
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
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
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const exportMutation = useMutation({
    mutationFn: () => exportSprite(workspaceSlug, detail.id, { targets: [exportTarget] }),
    onSuccess: (res) => {
      showToast('success', `${t.palette.exportArtifactsTitle}: ${res.artifacts.length}`)
      void queryClient.invalidateQueries({ queryKey: ['deliveries'] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const maxSpan = walkAudit ? Math.max(1, ...walkAudit.legSpansPx) : 1
  const showAudit = section === 'all' || section === 'audit'
  const showFeedback = section === 'all' || section === 'feedback'

  return (
    <div className="space-y-4">
      {showAudit ? (
        <>
          <Card>
            <CardHeader className="flex-wrap">
              <div className="flex items-center gap-2">
                <ShieldCheck className="h-4 w-4 text-[var(--app-primary)]" />
                <CardTitle>{t.sprite.layerAuditTitle}</CardTitle>
              </div>
              <Badge variant={layerAudit.passed ? 'success' : 'danger'}>
                {layerAudit.passed ? t.sprite.auditPassed : t.sprite.auditFailed}
              </Badge>
            </CardHeader>
            <CardContent className="space-y-3 text-xs">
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
                <Button
                  size="sm"
                  variant="secondary"
                  disabled={reAuditMutation.isPending}
                  onClick={() => reAuditMutation.mutate(undefined)}
                >
                  <RefreshCw className="h-3.5 w-3.5" />
                  {reAuditMutation.isPending ? t.sprite.auditing : t.sprite.reAudit}
                </Button>
              </div>
            </CardContent>
          </Card>

          {/* Walk Gait Audit with Row Picker */}
          <Card>
            <CardHeader className="flex-wrap">
              <div className="flex items-center gap-2">
                <Activity className="h-4 w-4 text-[var(--app-primary)]" />
                <CardTitle>{t.sprite.walkAuditTitle}</CardTitle>
              </div>
              <div className="flex items-center gap-1.5">
                <AppSelect
                  layout="compact"
                  value={String(walkRow)}
                  onValueChange={(v) => {
                    const next = Number(v)
                    setWalkRow(next)
                    reAuditMutation.mutate(next)
                  }}
                  ariaLabel={t.p1.spriteWalkRowPicker}
                  className="h-7 text-xs"
                  options={rowOptions}
                />
                {walkAudit ? (
                  <Badge variant={walkAudit.passed ? 'success' : 'danger'}>
                    {walkAudit.passed ? t.sprite.auditPassed : t.sprite.auditFailed}
                  </Badge>
                ) : null}
              </div>
            </CardHeader>
            {walkAudit ? (
              <CardContent className="space-y-3 text-xs">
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

                {walkAudit.legSpansPx.length > 0 ? (
                  <div className="space-y-1">
                    <div className="text-[11px] font-medium text-[var(--app-fg-muted)]">
                      {t.sprite.legSpanSparkline}
                    </div>
                    <div className="flex h-14 items-end gap-1 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2">
                      {walkAudit.legSpansPx.map((span, idx) => (
                        <Tooltip key={idx} content={`#${idx}: ${span}px`}>
                          <div className="flex flex-1 flex-col items-center justify-end gap-0.5">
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
                        </Tooltip>
                      ))}
                    </div>
                  </div>
                ) : null}
              </CardContent>
            ) : null}
          </Card>

          <Card>
            <CardHeader>
              <div className="flex items-center gap-2">
                <FlipHorizontal2 className="h-4 w-4 text-[var(--app-primary)]" />
                <CardTitle>{t.sprite.mirrorTitle}</CardTitle>
              </div>
            </CardHeader>
            <CardContent className="space-y-2.5 text-xs">
              <div className="grid grid-cols-2 gap-2">
                <AppSelect
                  layout="field"
                  value={String(sourceRow)}
                  onValueChange={(v) => setSourceRow(Number(v))}
                  ariaLabel={t.sprite.mirrorSourceRow}
                  options={rowOptions}
                />
                <AppSelect
                  layout="field"
                  value={flipMode}
                  onValueChange={(v) => setFlipMode(v as SpriteFlipMode)}
                  ariaLabel={t.sprite.mirrorFlipMode}
                  options={FLIP_MODES.map((m) => ({ value: m, label: t.sprite.flipModes[m] }))}
                />
              </div>
              <Input
                type="text"
                aria-label={t.sprite.mirrorTargetName}
                value={targetName}
                onChange={(e) => setTargetName(e.target.value)}
                placeholder={t.sprite.mirrorTargetPlaceholder}
                className="h-8 font-mono text-xs"
              />
              <div className="flex gap-2">
                <Button
                  variant="secondary"
                  data-action-layout="block"
                  className="flex-1"
                  disabled={mirrorMutation.isPending}
                  onClick={() => mirrorMutation.mutate()}
                >
                  <FlipHorizontal2 className="h-3.5 w-3.5" />
                  {mirrorMutation.isPending ? t.sprite.mirroring : t.sprite.mirrorRun}
                </Button>
                <Button
                  variant="soft"
                  disabled={deliveryMutation.isPending}
                  onClick={() => deliveryMutation.mutate()}
                >
                  <Link2 className="h-3.5 w-3.5" />
                  {deliveryMutation.isPending ? t.sprite.creatingDelivery : t.sprite.createDelivery}
                </Button>
              </div>
              <div className="flex items-center gap-2 border-t border-[var(--app-border)] pt-2.5">
                <div className="flex-1">
                  <AppSelect
                    layout="field"
                    value={exportTarget}
                    onValueChange={(v) => setExportTarget(v as 'godot' | 'unity' | 'texturepacker')}
                    ariaLabel={t.p2.exportEngineLabel}
                    options={[
                      { value: 'godot', label: t.p2.exportEngineGodot },
                      { value: 'unity', label: t.p2.exportEngineUnity },
                      { value: 'texturepacker', label: t.p2.exportEngineTexturePacker },
                    ]}
                  />
                </div>
                <Button
                  variant="default"
                  size="sm"
                  disabled={exportMutation.isPending}
                  onClick={() => exportMutation.mutate()}
                >
                  <Download className="h-3.5 w-3.5" />
                  {exportMutation.isPending ? t.palette.exporting : t.palette.exportRun}
                </Button>
              </div>
            </CardContent>
          </Card>
        </>
      ) : null}

      {showAudit ? (
        <SnapshotHistoryPanel
          workspaceSlug={workspaceSlug}
          domain="sprite"
          targetId={detail.id}
          invalidateKeys={[
            ['sprite', workspaceSlug, detail.id],
            ['sprites', workspaceSlug],
          ]}
        />
      ) : null}

      {showFeedback ? (
        <AssetReviewPanel
          workspaceSlug={workspaceSlug}
          domain="sprite"
          targetId={detail.id}
          title={t.sprite.feedbackTitle}
          notesPlaceholder={t.sprite.feedbackNotesPlaceholder}
          feedback={detail.feedback}
          invalidateKeys={[
            ['sprite', workspaceSlug, detail.id],
            ['sprites', workspaceSlug],
          ]}
        />
      ) : null}
    </div>
  )
}
