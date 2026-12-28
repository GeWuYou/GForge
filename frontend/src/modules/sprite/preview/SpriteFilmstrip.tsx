import { EyeOff, RotateCcw, Save } from 'lucide-react'
import type { SpriteSheetMeta } from '@/api/client'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AppHorizontalScroll } from '@/components/AppScrollArea'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'

export interface SpriteFilmstripProps {
  pngDataUrl: string
  meta: SpriteSheetMeta
  activeRow: number
  activeFrame: number
  rowFrameCount: number
  offsets: Record<string, [number, number]>
  excluded: readonly string[]
  hasPendingEdits: boolean
  saving: boolean
  onSelectFrame: (col: number) => void
  onNudge: (row: number, col: number, dx: number, dy: number) => void
  onToggleExclude: (row: number, col: number) => void
  onResetEdits: () => void
  onSaveAdjustments: () => void
}

export function SpriteFilmstrip({
  pngDataUrl,
  meta,
  activeRow,
  activeFrame,
  rowFrameCount,
  offsets,
  excluded,
  hasPendingEdits,
  saving,
  onSelectFrame,
  onNudge,
  onToggleExclude,
  onResetEdits,
  onSaveAdjustments,
}: SpriteFilmstripProps) {
  const { t } = useI18n()
  const activeKey = `${activeRow}:${activeFrame}`
  const activeOffset = offsets[activeKey] ?? [0, 0]
  const activeExcluded = excluded.includes(activeKey)

  const sheetW = meta.cols * meta.cellWidth
  const sheetH = meta.rows * meta.cellHeight
  const thumbMax = 56
  const scale = Math.min(
    thumbMax / Math.max(1, meta.cellWidth),
    thumbMax / Math.max(1, meta.cellHeight),
  )
  const thumbW = Math.max(16, Math.round(meta.cellWidth * scale))
  const thumbH = Math.max(16, Math.round(meta.cellHeight * scale))

  const nonExcludedCount = Array.from({ length: rowFrameCount }, (_, col) =>
    excluded.includes(`${activeRow}:${col}`),
  ).filter((isEx) => !isEx).length

  return (
    <AppCard>
      <AppCardHeader className="flex-wrap">
        <AppCardTitle>{t.sprite.filmstripTitle}</AppCardTitle>
        <div className="flex flex-wrap items-center gap-1.5">
          {hasPendingEdits ? (
            <AppButton size="sm" variant="ghost" onClick={onResetEdits}>
              <RotateCcw className="h-3.5 w-3.5" />
              {t.sprite.resetAdjustments}
            </AppButton>
          ) : null}
          <AppButton
            size="sm"
            variant="primary"
            disabled={!hasPendingEdits || saving}
            onClick={onSaveAdjustments}
          >
            <Save className="h-3.5 w-3.5" />
            {saving ? t.sprite.savingAdjustments : t.sprite.saveAdjustments}
          </AppButton>
        </div>
      </AppCardHeader>
      <AppCardContent className="space-y-3">
        {/* Scrollable Frame Strip */}
        <AppHorizontalScroll trackClassName="flex gap-2 pb-1">
          {Array.from({ length: rowFrameCount }, (_, col) => {
            const key = `${activeRow}:${col}`
            const isSelected = col === activeFrame
            const isExcl = excluded.includes(key)
            const [dx, dy] = offsets[key] ?? [0, 0]
            const hasOffset = dx !== 0 || dy !== 0
            return (
              <button
                key={key}
                type="button"
                onClick={() => onSelectFrame(col)}
                className={cn(
                  'flex shrink-0 cursor-pointer flex-col items-center gap-1 rounded-lg border p-1.5 transition-colors',
                  isSelected
                    ? 'border-[var(--app-primary)] bg-[var(--app-primary-soft)]'
                    : 'border-[var(--app-border)] bg-[var(--app-surface-muted)] hover:bg-[var(--app-surface-hover)]',
                  isExcl && 'opacity-45',
                )}
              >
                <div
                  className="flex h-16 w-16 items-center justify-center overflow-hidden rounded border border-[var(--app-border)]"
                  style={{ backgroundColor: '#1E222B' }}
                >
                  <div
                    style={{
                      width: thumbW,
                      height: thumbH,
                      backgroundImage: `url("${pngDataUrl}")`,
                      backgroundRepeat: 'no-repeat',
                      backgroundSize: `${sheetW * scale}px ${sheetH * scale}px`,
                      backgroundPosition: `${-(col * meta.cellWidth - dx) * scale}px ${-(activeRow * meta.cellHeight - dy) * scale}px`,
                      imageRendering: 'pixelated',
                    }}
                  />
                </div>
                <div className="flex items-center gap-1 font-mono text-[10px] text-[var(--app-fg-muted)]">
                  <span>#{col}</span>
                  {hasOffset ? (
                    <span className="text-[var(--app-primary-text)]">
                      ({dx},{dy})
                    </span>
                  ) : null}
                  {isExcl ? <EyeOff className="h-2.5 w-2.5 text-[var(--app-danger)]" /> : null}
                </div>
              </button>
            )
          })}
        </AppHorizontalScroll>

        {/* Selected Frame Nudge & Exclude Controls */}
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-3 py-2 text-xs">
          <div className="flex items-center gap-2">
            <span className="font-semibold text-[var(--app-fg)]">
              {t.sprite.frameLabel} #{activeFrame}
            </span>
            {activeExcluded ? <AppBadge tone="danger">{t.sprite.excludedBadge}</AppBadge> : null}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <div className="flex items-center gap-1">
              <span className="font-mono text-[11px] text-[var(--app-fg-muted)]">
                {t.sprite.nudgeDx}: {activeOffset[0]}
              </span>
              <AppButton
                size="sm"
                variant="secondary"
                aria-label={`${t.sprite.nudgeDx} -1`}
                onClick={() => onNudge(activeRow, activeFrame, -1, 0)}
              >
                -1
              </AppButton>
              <AppButton
                size="sm"
                variant="secondary"
                aria-label={`${t.sprite.nudgeDx} +1`}
                onClick={() => onNudge(activeRow, activeFrame, 1, 0)}
              >
                +1
              </AppButton>
            </div>

            <div className="flex items-center gap-1">
              <span className="font-mono text-[11px] text-[var(--app-fg-muted)]">
                {t.sprite.nudgeDy}: {activeOffset[1]}
              </span>
              <AppButton
                size="sm"
                variant="secondary"
                aria-label={`${t.sprite.nudgeDy} -1`}
                onClick={() => onNudge(activeRow, activeFrame, 0, -1)}
              >
                -1
              </AppButton>
              <AppButton
                size="sm"
                variant="secondary"
                aria-label={`${t.sprite.nudgeDy} +1`}
                onClick={() => onNudge(activeRow, activeFrame, 0, 1)}
              >
                +1
              </AppButton>
            </div>

            <AppButton
              size="sm"
              variant={activeExcluded ? 'danger' : 'secondary'}
              disabled={!activeExcluded && nonExcludedCount <= 1}
              onClick={() => onToggleExclude(activeRow, activeFrame)}
            >
              <EyeOff className="h-3.5 w-3.5" />
              {t.sprite.excludeFrame}
            </AppButton>
          </div>
        </div>
      </AppCardContent>
    </AppCard>
  )
}
