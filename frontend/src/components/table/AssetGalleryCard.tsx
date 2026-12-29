import { CardGalleryGrid } from '@gewuyou/gkit-ui'
import { getMediaBackdropStyle } from '@gewuyou/gkit-ui/media'
import { Eye, Inbox } from 'lucide-react'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { useI18n } from '@/locales'
import { isAudioRow, type AssetTableRow } from './tableUtils'

export interface AssetGalleryCardProps {
  row: AssetTableRow
  index: number
  onActivate: (index: number, row: AssetTableRow) => void
  onOpenCompare: (row: AssetTableRow) => void
  onOpenRow?: (row: AssetTableRow) => void
}

export function AssetGalleryCard({
  row,
  index,
  onActivate,
  onOpenCompare,
  onOpenRow,
}: AssetGalleryCardProps) {
  const { t } = useI18n()

  return (
    <div className="flex flex-col overflow-hidden rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)]">
      <button
        type="button"
        data-action-layout="tile"
        aria-label={`${t.table.selectRow} ${row.name}`}
        className="relative flex h-36 w-full cursor-pointer items-center justify-center overflow-hidden border-0 p-2"
        style={getMediaBackdropStyle('checker')}
        onClick={() => onActivate(index, row)}
      >
        {row.previewUrl && !isAudioRow(row) ? (
          <img
            src={row.previewUrl}
            alt={row.name}
            className="max-h-full max-w-full object-contain [image-rendering:pixelated]"
          />
        ) : (
          <span className="font-mono text-xs uppercase text-[var(--app-fg-muted)]">
            {row.domain}
          </span>
        )}
      </button>
      <div className="space-y-1.5 p-2.5">
        <div className="truncate text-xs font-semibold text-[var(--app-fg)]">{row.name}</div>
        <div className="flex items-center justify-between gap-1">
          <AppBadge tone={row.auditPassed ? 'success' : 'danger'}>
            {row.auditPassed ? 'PASS' : 'FAIL'}
          </AppBadge>
          <div className="flex items-center gap-1">
            <AppButton
              size="sm"
              variant="ghost"
              aria-label={t.compare.title}
              onClick={() => onOpenCompare(row)}
            >
              <Eye className="h-3 w-3" />
            </AppButton>
            {onOpenRow ? (
              <AppButton size="sm" variant="soft" onClick={() => onOpenRow(row)}>
                {t.app.open}
              </AppButton>
            ) : null}
          </div>
        </div>
      </div>
    </div>
  )
}

export interface AssetGalleryGridViewProps {
  rows: readonly AssetTableRow[]
  loading: boolean
  tileWidth: number
  hasFilters: boolean
  onTileWidthChange: (width: number) => void
  onResetFilters: () => void
  onActivate: (index: number, row: AssetTableRow) => void
  onOpenCompare: (row: AssetTableRow) => void
  onOpenRow?: (row: AssetTableRow) => void
}

export function AssetGalleryGridView({
  rows,
  loading,
  tileWidth,
  hasFilters,
  onTileWidthChange,
  onResetFilters,
  onActivate,
  onOpenCompare,
  onOpenRow,
}: AssetGalleryGridViewProps) {
  const { t } = useI18n()

  return (
    <div className="p-3">
      <CardGalleryGrid
        items={rows}
        getItemKey={(row) => row.rowKey}
        loading={loading}
        tileWidth={tileWidth}
        onTileWidthChange={onTileWidthChange}
        showSizeSlider
        emptyIcon={Inbox}
        emptyTitle={t.table.emptyFiltered}
        emptyAction={
          hasFilters ? (
            <AppButton size="sm" variant="secondary" onClick={onResetFilters}>
              {t.table.resetFilters}
            </AppButton>
          ) : undefined
        }
        renderItem={(row, idx) => (
          <AssetGalleryCard
            row={row}
            index={idx}
            onActivate={onActivate}
            onOpenCompare={onOpenCompare}
            onOpenRow={onOpenRow}
          />
        )}
      />
    </div>
  )
}
