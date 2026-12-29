import { useEffect, useMemo, useRef, useState, type MouseEvent } from 'react'
import {
  AppCheckbox,
  AppPagination,
  AppScrollArea,
  AppSlider,
  Badge,
  Button,
  CardGalleryGrid,
  cn,
} from '@gewuyou/gkit-ui'
import { getMediaBackdropStyle } from '@gewuyou/gkit-ui/media'
import { Eye, Film, Inbox, Volume2 } from 'lucide-react'
import { useI18n } from '@/locales'
import { isAudioRow, isVideoRow, TABLE_PAGE_SIZES, type AssetTableRow } from './tableUtils'

export const GALLERY_VIRTUALIZE_THRESHOLD = 60
const WINDOWED_ROW_HEIGHT_PX = 264
const WINDOWED_GAP_PX = 12
const WINDOWED_OVERSCAN_ROWS = 2
const DEFAULT_VIEWPORT_WIDTH = 960
const DEFAULT_VIEWPORT_HEIGHT = 560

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
      data-testid="asset-gallery-card"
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

      <div className="min-w-0 space-y-1.5 p-2.5">
        <div className="truncate text-xs font-semibold text-[var(--app-fg)]">{row.name}</div>
        {row.collection || (row.tags && row.tags.length > 0) ? (
          <div className="flex min-w-0 flex-wrap gap-1">
            {row.collection ? (
              <Badge variant="info" truncate className="max-w-full font-mono text-[10px]">
                {row.collection}
              </Badge>
            ) : null}
            {(row.tags ?? []).slice(0, 3).map((tag) => (
              <Badge
                key={tag}
                variant="neutral"
                truncate
                className="max-w-full font-mono text-[10px]"
              >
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
  hidePagination?: boolean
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

function WindowedAssetGallery({
  rows,
  tileWidth,
  selectedKeys,
  onToggleCheck,
  onTileWidthChange,
  onActivate,
  onOpenCompare,
  onOpenRow,
}: Pick<
  AssetGalleryGridViewProps,
  | 'rows'
  | 'tileWidth'
  | 'selectedKeys'
  | 'onToggleCheck'
  | 'onTileWidthChange'
  | 'onActivate'
  | 'onOpenCompare'
  | 'onOpenRow'
>) {
  const { t } = useI18n()
  const viewportRef = useRef<HTMLDivElement | null>(null)
  const [scrollTop, setScrollTop] = useState(0)
  const [viewportSize, setViewportSize] = useState({
    width: DEFAULT_VIEWPORT_WIDTH,
    height: DEFAULT_VIEWPORT_HEIGHT,
  })

  useEffect(() => {
    const el = viewportRef.current
    if (!el) return

    const syncMetrics = () => {
      const nextW = el.clientWidth > 0 ? el.clientWidth : DEFAULT_VIEWPORT_WIDTH
      const nextH = el.clientHeight > 0 ? el.clientHeight : DEFAULT_VIEWPORT_HEIGHT
      setViewportSize((prev) =>
        prev.width === nextW && prev.height === nextH ? prev : { width: nextW, height: nextH },
      )
    }

    const handleScroll = () => {
      setScrollTop(el.scrollTop)
    }

    syncMetrics()
    el.addEventListener('scroll', handleScroll, { passive: true })

    let observer: ResizeObserver | null = null
    if (typeof ResizeObserver !== 'undefined') {
      observer = new ResizeObserver(syncMetrics)
      observer.observe(el)
    }

    return () => {
      el.removeEventListener('scroll', handleScroll)
      observer?.disconnect()
    }
  }, [])

  const { columns, startIndex, visibleRows, topSpacerPx, bottomSpacerPx } = useMemo(() => {
    const safeTile = Math.max(140, tileWidth)
    const cols = Math.max(
      1,
      Math.floor((viewportSize.width + WINDOWED_GAP_PX) / (safeTile + WINDOWED_GAP_PX)),
    )
    const totalRows = Math.ceil(rows.length / cols)
    const firstVisibleRow = Math.max(
      0,
      Math.floor(scrollTop / WINDOWED_ROW_HEIGHT_PX) - WINDOWED_OVERSCAN_ROWS,
    )
    const lastVisibleRow = Math.min(
      totalRows,
      Math.ceil((scrollTop + viewportSize.height) / WINDOWED_ROW_HEIGHT_PX) +
        WINDOWED_OVERSCAN_ROWS,
    )
    const sliceStart = firstVisibleRow * cols
    const sliceEnd = Math.min(rows.length, lastVisibleRow * cols)
    return {
      columns: cols,
      startIndex: sliceStart,
      visibleRows: rows.slice(sliceStart, sliceEnd),
      topSpacerPx: firstVisibleRow * WINDOWED_ROW_HEIGHT_PX,
      bottomSpacerPx: Math.max(0, (totalRows - lastVisibleRow) * WINDOWED_ROW_HEIGHT_PX),
    }
  }, [rows, scrollTop, tileWidth, viewportSize.height, viewportSize.width])

  return (
    <div className="space-y-3" data-testid="windowed-gallery-grid" data-virtualized="true">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <Badge variant="info" className="font-mono text-[10px]">
          {t.wave3.galleryWindowedCount
            .replace('{shown}', String(visibleRows.length))
            .replace('{total}', String(rows.length))}
        </Badge>
        <div className="flex items-center gap-2">
          <span className="font-mono text-[10px] text-[var(--app-fg-muted)]">{tileWidth}px</span>
          <div className="w-28">
            <AppSlider
              min={150}
              max={340}
              step={10}
              value={tileWidth}
              onValueChange={onTileWidthChange}
              ariaLabel={t.p1.viewGrid}
            />
          </div>
        </div>
      </div>

      <AppScrollArea
        viewportRef={viewportRef}
        className="h-[560px] rounded-xl border border-[var(--app-border)]"
        viewportClassName="p-2"
      >
        {topSpacerPx > 0 ? (
          <div
            data-testid="gallery-top-spacer"
            style={{ height: `${topSpacerPx}px` }}
            aria-hidden="true"
          />
        ) : null}
        <div
          className="grid gap-3"
          style={{ gridTemplateColumns: `repeat(${columns}, minmax(0, 1fr))` }}
        >
          {visibleRows.map((row, localIdx) => {
            const absoluteIndex = startIndex + localIdx
            return (
              <AssetGalleryCard
                key={row.rowKey}
                row={row}
                index={absoluteIndex}
                isSelected={selectedKeys.has(row.rowKey)}
                onToggleCheck={onToggleCheck}
                onActivate={onActivate}
                onOpenCompare={onOpenCompare}
                onOpenRow={onOpenRow}
              />
            )
          })}
        </div>
        {bottomSpacerPx > 0 ? (
          <div
            data-testid="gallery-bottom-spacer"
            style={{ height: `${bottomSpacerPx}px` }}
            aria-hidden="true"
          />
        ) : null}
      </AppScrollArea>
    </div>
  )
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
  hidePagination = false,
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
  const useWindowed = !loading && rows.length > GALLERY_VIRTUALIZE_THRESHOLD

  return (
    <>
      <div className="p-3">
        {useWindowed ? (
          <WindowedAssetGallery
            rows={rows}
            tileWidth={tileWidth}
            selectedKeys={selectedKeys}
            onToggleCheck={onToggleCheck}
            onTileWidthChange={onTileWidthChange}
            onActivate={onActivate}
            onOpenCompare={onOpenCompare}
            onOpenRow={onOpenRow}
          />
        ) : (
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
        )}
      </div>
      {!hidePagination && total > 0 ? (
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
