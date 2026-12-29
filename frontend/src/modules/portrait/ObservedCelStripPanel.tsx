import { useEffect, useState } from 'react'
import { AppSlider } from '@gewuyou/gkit-ui'
import {
  AppBackdropSwitcher,
  getMediaBackdropStyle,
  type MediaBackdropId,
} from '@gewuyou/gkit-ui/media'
import { Eye, Pause, Play, ScanFace } from 'lucide-react'
import type { FeedbackStatus } from '@/api/client'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AssetDataTable, type AssetTableServerMode } from '@/components/table/AssetDataTable'
import type { AssetTableRow } from '@/components/table/tableUtils'
import { useI18n } from '@/locales'

export interface ObservedCelStripPanelProps {
  workspaceSlug: string
  rows: readonly AssetTableRow[]
  loading?: boolean
  serverMode?: AssetTableServerMode
  onUpdateRow: (row: AssetTableRow, status: FeedbackStatus, notes: string) => void
  onBatchUpdate: (rows: readonly AssetTableRow[], status: FeedbackStatus) => void
  onCopySuccess: (msg: string) => void
}

function isEditableElement(el: EventTarget | null): boolean {
  if (!(el instanceof HTMLElement)) return false
  const tag = el.tagName
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || el.isContentEditable
}

export function ObservedCelStripPanel({
  workspaceSlug,
  rows,
  loading,
  serverMode,
  onUpdateRow,
  onBatchUpdate,
  onCopySuccess,
}: ObservedCelStripPanelProps) {
  const { t } = useI18n()
  const [selected, setSelected] = useState<AssetTableRow | null>(rows[0] ?? null)
  const [backdrop, setBackdrop] = useState<MediaBackdropId>('dark')
  const [playing, setPlaying] = useState(true)
  const [fps, setFps] = useState(6)
  const [frameIdx, setFrameIdx] = useState(0)
  const [holdMaster, setHoldMaster] = useState(false)

  const active = selected ?? rows[0] ?? null
  const frameCount =
    typeof active?.metadata?.frames === 'number' && active.metadata.frames > 1
      ? active.metadata.frames
      : 4
  const masterRefUrl =
    typeof active?.metadata?.masterRefUrl === 'string'
      ? active.metadata.masterRefUrl
      : active?.headPreviewUrl

  useEffect(() => {
    if (!playing || frameCount <= 1) return
    const timer = setInterval(
      () => {
        setFrameIdx((prev) => (prev + 1) % frameCount)
      },
      Math.max(50, Math.round(1000 / fps)),
    )
    return () => clearInterval(timer)
  }, [playing, fps, frameCount])

  useEffect(() => {
    const onDown = (e: KeyboardEvent) => {
      if (
        e.ctrlKey ||
        e.metaKey ||
        e.altKey ||
        isEditableElement(e.target) ||
        Boolean(document.querySelector('[role="dialog"]'))
      ) {
        return
      }
      if (e.key.toLowerCase() === 'm' && !e.repeat) setHoldMaster(true)
    }
    const onUp = (e: KeyboardEvent) => {
      if (e.key.toLowerCase() === 'm') setHoldMaster(false)
    }
    const onBlur = () => setHoldMaster(false)
    window.addEventListener('keydown', onDown)
    window.addEventListener('keyup', onUp)
    window.addEventListener('blur', onBlur)
    return () => {
      window.removeEventListener('keydown', onDown)
      window.removeEventListener('keyup', onUp)
      window.removeEventListener('blur', onBlur)
    }
  }, [])

  const pct = frameCount > 1 ? (frameIdx / (frameCount - 1)) * 100 : 0

  return (
    <div className="space-y-4">
      <AppCard>
        <AppCardHeader>
          <div className="flex items-center gap-2">
            <ScanFace className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle>{t.observed.celStripTitle}</AppCardTitle>
          </div>
          <AppBackdropSwitcher value={backdrop} onChange={setBackdrop} size="xs" />
        </AppCardHeader>
        <AppCardContent className="space-y-3">
          {active?.previewUrl ? (
            <>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <AppButton size="sm" variant="soft" onClick={() => setPlaying((prev) => !prev)}>
                    {playing ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
                    {playing ? t.observed.celStripPause : t.observed.celStripPlay}
                  </AppButton>
                  <div className="flex items-center gap-2 text-xs text-[var(--app-fg-muted)]">
                    <span>{t.observed.celStripFps}</span>
                    <AppSlider
                      min={1}
                      max={24}
                      step={1}
                      value={fps}
                      onValueChange={setFps}
                      ariaLabel={t.observed.celStripFps}
                      className="w-24"
                    />
                    <span className="font-mono">{fps}</span>
                  </div>
                </div>
                {masterRefUrl ? (
                  <AppButton
                    size="sm"
                    variant={holdMaster ? 'primary' : 'secondary'}
                    onMouseDown={() => setHoldMaster(true)}
                    onMouseUp={() => setHoldMaster(false)}
                    onMouseLeave={() => setHoldMaster(false)}
                  >
                    <Eye className="h-3.5 w-3.5" />
                    {t.observed.celStripHoldMaster}
                  </AppButton>
                ) : null}
              </div>

              <div
                className="flex min-h-[200px] items-center justify-center rounded-lg border border-[var(--app-border)] p-4"
                style={getMediaBackdropStyle(backdrop)}
              >
                {holdMaster && masterRefUrl ? (
                  <img
                    src={masterRefUrl}
                    alt={active.name}
                    className="max-h-48 object-contain"
                    style={{ imageRendering: 'pixelated' }}
                  />
                ) : active.kind === 'cel_strip' ? (
                  <div
                    className="h-44 w-44 rounded border border-[var(--app-border)]"
                    style={{
                      backgroundImage: `url("${active.previewUrl}")`,
                      backgroundRepeat: 'no-repeat',
                      backgroundSize: `${frameCount * 100}% 100%`,
                      backgroundPosition: `${pct}% 0%`,
                      imageRendering: 'pixelated',
                    }}
                  />
                ) : (
                  <img
                    src={active.previewUrl}
                    alt={active.name}
                    className="max-h-48 object-contain"
                    style={{ imageRendering: 'pixelated' }}
                  />
                )}
              </div>
            </>
          ) : (
            <p className="py-4 text-center text-xs text-[var(--app-fg-muted)]">
              {t.observed.celStripEmpty}
            </p>
          )}
        </AppCardContent>
      </AppCard>

      <AssetDataTable
        workspaceSlug={workspaceSlug}
        tableId="portrait-observed-table"
        rows={rows}
        loading={loading}
        serverMode={serverMode}
        onSelectRow={setSelected}
        onUpdateRow={onUpdateRow}
        onBatchUpdate={onBatchUpdate}
        onCopySuccess={onCopySuccess}
      />
    </div>
  )
}
