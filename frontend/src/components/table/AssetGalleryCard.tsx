import { useRef, type MouseEvent } from 'react'
import { AppCheckbox, AppPagination, Badge, Button, CardGalleryGrid, cn } from '@gewuyou/gkit-ui'
import { getMediaBackdropStyle } from '@gewuyou/gkit-ui/media'
import { Eye, Film, Inbox, Volume2 } from 'lucide-react'
import { useI18n } from '@/locales'
import { isAudioRow, isVideoRow, TABLE_PAGE_SIZES, type AssetTableRow } from './tableUtils'

export interface AssetGalleryCardProps {
  row: AssetTableRow
  index: number
  isSelected: boolean
  onToggleCheck: (idx: number, rowKey: string, shiftKey: boolean) => void
  onActivate: (index: number, row: AssetTableRow) => void
  onOpenCompare: (row: AssetTableRow) => void
  onOpenRow?: (row: AssetTableRow) => void
}

export function AssetGalleryCard({
  row,
  index,
  isSelected,
  onToggleCheck,
  onActivate,
  onOpenCompare,
  onOpenRow,
}: AssetGalleryCardProps) {
  const { t } = useI18n()
  const shiftPressedRef = useRef(false)
  const videoRow = isVideoRow(row)
  const audioRow = isAudioRow(row)

  return (
    <div
      className={cn(
        'relative flex flex-col overflow-hidden rounded-xl border bg-[var(--app-surface-muted)] transition-colors',
        isSelected
          ? 'border-[var(--app-primary)] ring-1 ring-[var(--app-primary-border)]'
          : 'border-[var(--app-border)]',
      )}
    >
      <div
        onClickCapture={(e: MouseEvent) => {
          shiftPressedRef.current = e.shiftKey
        }}
        className="absolute top-2 left-2 z-10 rounded bg-[var(--app-surface)]/85 p-1 backdrop-blur-xs"
      >
        <AppCheckbox
          checked={isSelected}
          ariaLabel={`${t.table.selectRow} ${row.name}`}
          onCheckedChange={() => {
            onToggleCheck(index, row.rowKey, shiftPressedRef.current)
            shiftPressedRef.current = false
          }}
        />
      </div>

      <button
        type="button"
        data-action-layout="tile"
        aria-label={`${t.table.selectRow} ${row.name}`}
        className="relative flex h-36 w-full cursor-pointer items-center justify-center overflow-hidden border-0 p-2"
        style={getMediaBackdropStyle('checker')}
        onClick={() => onActivate(index, row)}
      >
        {row.previewUrl && !audioRow && !videoRow ? (
          <img
            src={row.previewUrl}
            alt={row.name}
            loading="lazy"
            className="max-h-full max-w-full object-contain [image-rendering:pixelated]"
          />
        ) : videoRow ? (
          <div className="flex flex-col items-center gap-1 text-[var(--app-primary-text)]">
            <Film className="h-7 w-7" aria-hidden="true" />
            <span className="font-mono text-[10px] font-semibold">{t.p1.videoBadge}</span>
          </div>
        ) : audioRow ? (
          <div className="flex flex-col items-center gap-1 text-[var(--app-fg-muted)]">
            <Volume2 className="h-7 w-7" aria-hidden="true" />
            <span className="font-mono text-[10px] uppercase">{row.domain}</span>
          </div>
        ) : (
          <span className="font-mono text-xs uppercase text-[var(--app-fg-muted)]">
            {row.domain}
          </span>
        )}
      </button>

      <div className="space-y-1.5 p-2.5">
        <div className="truncate text-xs font-semibold text-[var(--app-fg)]">{row.name}</div>
        {row.collection || (row.tags && row.tags.length > 0) ? (
          <div className="flex flex-wrap gap-1">
            {row.collection ? (
              <Badge variant="info" className="font-mono text-[10px]">
                {row.collection}
              </Badge>
            ) : null}
            {(row.tags ?? []).slice(0, 3).map((tag) => (
              <Badge key={tag} variant="neutral" className="font-mono text-[10px]">
                #{tag}
              </Badge>
            ))}
          </div>
        ) : null}
        <div className="flex items-center justify-between gap-1">
          <Badge variant={row.auditPassed ? 'success' : 'danger'}>
            {row.auditPassed ? t.p1.statusPass : t.p1.statusFail}
          </Badge>
          <div className="flex items-center gap-1">
            <Button
              size="sm"
              variant="ghost"
              aria-label={t.compare.title}
              onClick={() => onOpenCompare(row)}
            >
              <Eye className="h-3 w-3" />
            </Button>
            {onOpenRow ? (
              <Button size="sm" variant="soft" onClick={() => onOpenRow(row)}>
                {t.app.open}
              </Button>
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
  selectedKeys: ReadonlySet<string>
  page: number
  pageSize: number
  total: number
  disabled?: boolean
  onPageChange: (page: number) => void
  onPageSizeChange: (pageSize: number) => void
  onToggleCheck: (idx: number, rowKey: string, shiftKey: boolean) => void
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
  selectedKeys,
  page,
  pageSize,
  total,
  disabled,
  onPageChange,
  onPageSizeChange,
  onToggleCheck,
  onTileWidthChange,
  onResetFilters,
  onActivate,
  onOpenCompare,
  onOpenRow,
}: AssetGalleryGridViewProps) {
  const { t } = useI18n()

  return (
    <>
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
              <Button size="sm" variant="secondary" onClick={onResetFilters}>
                {t.table.resetFilters}
              </Button>
            ) : undefined
          }
          renderItem={(row, idx) => (
            <AssetGalleryCard
              row={row}
              index={idx}
              isSelected={selectedKeys.has(row.rowKey)}
              onToggleCheck={onToggleCheck}
              onActivate={onActivate}
              onOpenCompare={onOpenCompare}
              onOpenRow={onOpenRow}
            />
          )}
        />
      </div>
      {total > 0 ? (
        <AppPagination
          page={page}
          pageSize={pageSize}
          total={total}
          pageSizes={TABLE_PAGE_SIZES}
          disabled={disabled}
          onPageChange={onPageChange}
          onPageSizeChange={onPageSizeChange}
        />
      ) : null}
    </>
  )
}
