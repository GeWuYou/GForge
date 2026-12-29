import { useState } from 'react'
import { AppSlider } from '@gewuyou/gkit-ui'
import {
  AppBackdropSwitcher,
  getMediaBackdropStyle,
  type MediaBackdropId,
} from '@gewuyou/gkit-ui/media'
import { Layers } from 'lucide-react'
import type { FeedbackStatus } from '@/api/client'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AssetDataTable, type AssetTableServerMode } from '@/components/table/AssetDataTable'
import type { AssetTableRow } from '@/components/table/tableUtils'
import { useI18n } from '@/locales'

export interface ObservedNineSlicePanelProps {
  workspaceSlug: string
  rows: readonly AssetTableRow[]
  loading?: boolean
  serverMode?: AssetTableServerMode
  onUpdateRow: (row: AssetTableRow, status: FeedbackStatus, notes: string) => void
  onBatchUpdate: (rows: readonly AssetTableRow[], status: FeedbackStatus) => void
  onCopySuccess: (msg: string) => void
}

export function ObservedNineSlicePanel({
  workspaceSlug,
  rows,
  loading,
  serverMode,
  onUpdateRow,
  onBatchUpdate,
  onCopySuccess,
}: ObservedNineSlicePanelProps) {
  const { t } = useI18n()
  const [selected, setSelected] = useState<AssetTableRow | null>(rows[0] ?? null)
  const [backdrop, setBackdrop] = useState<MediaBackdropId>('dark')
  const [widthPx, setWidthPx] = useState(260)
  const [heightPx, setHeightPx] = useState(96)
  const [slicePx, setSlicePx] = useState(12)

  const active = selected ?? rows[0] ?? null

  return (
    <div className="space-y-4">
      <AppCard>
        <AppCardHeader>
          <div className="flex items-center gap-2">
            <Layers className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle>{t.observed.nineSliceTitle}</AppCardTitle>
          </div>
          <AppBackdropSwitcher value={backdrop} onChange={setBackdrop} size="xs" />
        </AppCardHeader>
        <AppCardContent className="space-y-3">
          {active?.previewUrl ? (
            <>
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                <div className="space-y-1 text-xs text-[var(--app-fg-muted)]">
                  <div className="flex justify-between">
                    <span>{t.observed.nineSliceWidth}</span>
                    <span className="font-mono">{widthPx}px</span>
                  </div>
                  <AppSlider
                    min={64}
                    max={480}
                    step={1}
                    value={widthPx}
                    onValueChange={setWidthPx}
                    ariaLabel={t.observed.nineSliceWidth}
                  />
                </div>
                <div className="space-y-1 text-xs text-[var(--app-fg-muted)]">
                  <div className="flex justify-between">
                    <span>{t.observed.nineSliceHeight}</span>
                    <span className="font-mono">{heightPx}px</span>
                  </div>
                  <AppSlider
                    min={36}
                    max={260}
                    step={1}
                    value={heightPx}
                    onValueChange={setHeightPx}
                    ariaLabel={t.observed.nineSliceHeight}
                  />
                </div>
                <div className="space-y-1 text-xs text-[var(--app-fg-muted)]">
                  <div className="flex justify-between">
                    <span>{t.observed.nineSliceMargins}</span>
                    <span className="font-mono">{slicePx}px</span>
                  </div>
                  <AppSlider
                    min={2}
                    max={36}
                    step={1}
                    value={slicePx}
                    onValueChange={setSlicePx}
                    ariaLabel={t.observed.nineSliceMargins}
                  />
                </div>
              </div>
              <div
                className="flex min-h-[160px] flex-wrap items-center justify-center gap-6 rounded-lg border border-[var(--app-border)] p-6"
                style={getMediaBackdropStyle(backdrop)}
              >
                <div
                  style={{
                    width: `${widthPx}px`,
                    height: `${heightPx}px`,
                    borderStyle: 'solid',
                    borderWidth: `${slicePx}px`,
                    borderImageSource: `url("${active.previewUrl}")`,
                    borderImageSlice: `${slicePx} fill`,
                    borderImageRepeat: 'stretch',
                    imageRendering: 'pixelated',
                  }}
                  className="flex items-center justify-center text-xs font-medium text-[var(--app-fg)]"
                >
                  <span className="truncate rounded bg-[var(--app-surface)] px-2 py-0.5 font-mono text-[10px] opacity-85">
                    {active.name}
                  </span>
                </div>
                <img
                  src={active.previewUrl}
                  alt={active.name}
                  className="max-h-24 max-w-24 rounded border border-[var(--app-border)]"
                  style={{ imageRendering: 'pixelated' }}
                />
              </div>
            </>
          ) : (
            <p className="py-4 text-center text-xs text-[var(--app-fg-muted)]">
              {t.observed.nineSliceEmpty}
            </p>
          )}
        </AppCardContent>
      </AppCard>

      <AssetDataTable
        workspaceSlug={workspaceSlug}
        tableId="uichrome-observed-table"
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
