import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  AppDataTable,
  AppFloatingBatchBar,
  AppListPanel,
  Button,
  EmptyState,
  type ViewMode,
  useDeferredPending,
  usePageBounds,
  useTableColumnSettings,
} from '@gewuyou/gkit-ui'
import { Check, Copy, Inbox, RotateCcw, X } from 'lucide-react'
import type { FeedbackStatus } from '@/api/client'
import { CompareLightbox, type CompareTarget } from '@/components/compare/CompareLightbox'
import { useI18n } from '@/locales'
import { AssetGalleryGridView, GALLERY_VIRTUALIZE_THRESHOLD } from './AssetGalleryCard'
import { AssetMobileCard } from './AssetTableRowItem'
import { AssetTableToolbar } from './AssetTableToolbar'
import {
  buildAiRevisionCommand,
  buildAssetQuickFilters,
  columnKeyToSortKey,
  computePresetCounts,
  createInitialTableQuery,
  filterAndSortRows,
  isAudioRow,
  mergeTableQuery,
  sortKeyToColumnKey,
  TABLE_PAGE_SIZES,
  type AssetTableQueryState,
  type AssetTableRow,
  type TablePreset,
} from './tableUtils'
import { useAssetAudioPreview } from './useAssetAudioPreview'
import { useAssetTableColumns } from './useAssetTableColumns'
import { useAssetTableKeyboard } from './useAssetTableKeyboard'
import { useWorkspaceRowTags } from './useWorkspaceRowTags'

const RESET_FILTER_PATCH: Partial<AssetTableQueryState> = {
  search: '',
  preset: 'all',
  domainFilter: 'all',
  kindFilter: 'all',
  tagFilter: 'all',
  page: 1,
}

export interface AssetTableServerMode {
  query: AssetTableQueryState
  total: number
  presetCounts?: Record<string, number>
  fetching?: boolean
  onQueryChange: (patch: Partial<AssetTableQueryState>) => void
}

export interface AssetDataTableProps {
  workspaceSlug: string
  rows: readonly AssetTableRow[]
  loading?: boolean
  error?: string
  onRetry?: () => void
  showDomainFilter?: boolean
  initialPreset?: TablePreset
  serverMode?: AssetTableServerMode
  tableId?: string
  onUpdateRow: (row: AssetTableRow, status: FeedbackStatus, notes: string) => void
  onBatchUpdate?: (rows: readonly AssetTableRow[], status: FeedbackStatus) => void
  onOpenRow?: (row: AssetTableRow) => void
  onSelectRow?: (row: AssetTableRow) => void
  onCopySuccess?: (msg: string) => void
}

export function AssetDataTable({
  workspaceSlug,
  rows,
  loading = false,
  error,
  onRetry,
  showDomainFilter = false,
  initialPreset = 'all',
  serverMode,
  tableId = 'asset-data-table',
  onUpdateRow,
  onBatchUpdate,
  onOpenRow,
  onSelectRow,
  onCopySuccess,
}: AssetDataTableProps) {
  const { t } = useI18n()
  const [clientQuery, setClientQuery] = useState<AssetTableQueryState>(() =>
    createInitialTableQuery(initialPreset),
  )
  const [viewMode, setViewMode] = useState<ViewMode>('table')
  const [tileWidth, setTileWidth] = useState(230)
  const query = serverMode ? serverMode.query : clientQuery

  const updateQuery = useCallback(
    (patch: Partial<AssetTableQueryState>) => {
      if (serverMode) serverMode.onQueryChange(patch)
      else setClientQuery((prev) => mergeTableQuery(prev, patch))
    },
    [serverMode],
  )
  const [selectedKeys, setSelectedKeys] = useState<Set<string>>(() => new Set())
  const [activeIndex, setActiveIndex] = useState(0)
  const [compareTarget, setCompareTarget] = useState<CompareTarget | null>(null)
  const [compareRow, setCompareRow] = useState<AssetTableRow | null>(null)
  const lastClickedIdxRef = useRef<number | null>(null)
  const { playingKey, loopAudio, setLoopAudio, stopAudio, togglePlayAudio } = useAssetAudioPreview()
  const { enrichedRows, availableKinds, availableTags } = useWorkspaceRowTags(workspaceSlug, rows)
  const hasTagFilter = Boolean(query.tagFilter && query.tagFilter !== 'all')
  const filteredClientRows = useMemo(() => {
    if (!serverMode) return filterAndSortRows(enrichedRows, query)
    if (!hasTagFilter) return enrichedRows
    return enrichedRows.filter(
      (r) => (r.tags ?? []).includes(query.tagFilter!) || r.collection === query.tagFilter,
    )
  }, [serverMode, enrichedRows, query, hasTagFilter])
  const totalCount = serverMode && !hasTagFilter ? serverMode.total : filteredClientRows.length
  const totalPages = Math.max(1, Math.ceil(totalCount / Math.max(1, query.pageSize)))
  const safePage = Math.min(Math.max(1, query.page), totalPages)
  const deferredLoading = useDeferredPending(loading)
  const pageRows = useMemo(() => {
    if (serverMode) return filteredClientRows
    const start = (safePage - 1) * query.pageSize
    return filteredClientRows.slice(start, start + query.pageSize)
  }, [serverMode, filteredClientRows, safePage, query.pageSize])
  const isClientWindowedGallery =
    viewMode === 'grid' && !serverMode && filteredClientRows.length > GALLERY_VIRTUALIZE_THRESHOLD
  const galleryRows = isClientWindowedGallery ? filteredClientRows : pageRows
  const selectionSourceRows = isClientWindowedGallery ? galleryRows : pageRows
  const presetCounts = useMemo(
    () => serverMode?.presetCounts ?? computePresetCounts(enrichedRows, query.domainFilter),
    [serverMode?.presetCounts, enrichedRows, query.domainFilter],
  )
  useEffect(() => setActiveIndex(0), [safePage])
  const clampedIndex = pageRows.length > 0 ? Math.min(activeIndex, pageRows.length - 1) : 0
  const activeRow = pageRows[clampedIndex] ?? null
  const openCompare = useCallback(
    (row: AssetTableRow) => {
      setCompareRow(row)
      setCompareTarget({
        id: row.targetId,
        workspaceSlug,
        domain: row.domain,
        name: row.name,
        relPath: row.relPath,
        mimeType: row.mimeType,
        previewUrl: row.previewUrl,
        headPreviewUrl: row.headPreviewUrl,
        status: row.status,
      })
    },
    [workspaceSlug],
  )
  const handlePageChange = useCallback(
    (page: number) => {
      setActiveIndex(0)
      updateQuery({ page })
    },
    [updateQuery],
  )
  const handlePageSizeChange = useCallback(
    (pageSize: number) => {
      setActiveIndex(0)
      updateQuery({ pageSize, page: 1 })
    },
    [updateQuery],
  )

  usePageBounds({
    page: query.page,
    pageSize: query.pageSize,
    pagination: serverMode
      ? undefined
      : { page: query.page, pageSize: query.pageSize, total: filteredClientRows.length },
    onPageChange: handlePageChange,
  })

  useAssetTableKeyboard({
    compareOpen: Boolean(compareTarget),
    pageRows,
    activeRow,
    safePage,
    totalPages,
    setActiveIndex,
    setLoopAudio,
    onSelectRow,
    onUpdateRow,
    togglePlayAudio,
    stopAudio,
    openCompare,
    onPageChange: handlePageChange,
  })

  const toggleRowCheck = useCallback(
    (idx: number, rowKey: string, shiftKey: boolean) => {
      setSelectedKeys((prev) => {
        const next = new Set(prev)
        if (shiftKey && lastClickedIdxRef.current !== null) {
          const [start, end] = [
            Math.min(lastClickedIdxRef.current, idx),
            Math.max(lastClickedIdxRef.current, idx),
          ]
          for (let i = start; i <= end; i++) {
            const item = selectionSourceRows[i]
            if (item) next.add(item.rowKey)
          }
        } else if (next.has(rowKey)) next.delete(rowKey)
        else next.add(rowKey)
        return next
      })
      lastClickedIdxRef.current = idx
    },
    [selectionSourceRows],
  )

  const handleActivate = useCallback(
    (idx: number, row: AssetTableRow) => {
      setActiveIndex(idx)
      onSelectRow?.(row)
    },
    [onSelectRow],
  )
  const handleStatusChange = useCallback(
    (row: AssetTableRow, nextStatus: FeedbackStatus) => onUpdateRow(row, nextStatus, row.notes),
    [onUpdateRow],
  )
  const handleNoteCommit = useCallback(
    (row: AssetTableRow, nextNote: string) => onUpdateRow(row, row.status, nextNote),
    [onUpdateRow],
  )
  const selectedRows = useMemo(
    () => enrichedRows.filter((r) => selectedKeys.has(r.rowKey)),
    [enrichedRows, selectedKeys],
  )

  const applyBatch = useCallback(
    (status: FeedbackStatus) => {
      if (selectedRows.length === 0) return
      if (onBatchUpdate) onBatchUpdate(selectedRows, status)
      else for (const row of selectedRows) onUpdateRow(row, status, row.notes)
      setSelectedKeys(new Set())
    },
    [selectedRows, onBatchUpdate, onUpdateRow],
  )

  const handleCopyAiCmd = useCallback(async () => {
    const targets =
      selectedRows.length > 0 ? selectedRows : pageRows.filter((r) => r.status === 'revise')
    try {
      await navigator.clipboard.writeText(buildAiRevisionCommand(workspaceSlug, targets))
      onCopySuccess?.(t.table.aiCommandCopied)
    } catch {
      // Ignore clipboard failures.
    }
  }, [selectedRows, pageRows, workspaceSlug, onCopySuccess, t.table.aiCommandCopied])

  const quickFilters = useMemo(
    () =>
      buildAssetQuickFilters(presetCounts, {
        all: t.table.presetAll,
        changed: t.table.presetChanged,
        unreviewed: t.table.presetUnreviewed,
        revise: t.table.presetRevise,
        failed: t.table.presetFailed,
        staged: t.table.presetStaged,
      }),
    [presetCounts, t.table],
  )
  const columns = useAssetTableColumns({
    showDomainColumn: showDomainFilter,
    playingKey,
    onTogglePlay: togglePlayAudio,
    onOpenCompare: openCompare,
    onOpenRow,
    onStatusChange: handleStatusChange,
    onNoteCommit: handleNoteCommit,
  })
  const columnSettings = useTableColumnSettings(tableId, columns, {
    storagePrefix: 'gforge.table-columns.v1.',
  })
  const tableSort = useMemo(
    () => ({ key: sortKeyToColumnKey(query.sortKey), direction: query.sortOrder ?? 'asc' }),
    [query.sortKey, query.sortOrder],
  )
  const handleSortChange = useCallback(
    (colKey: string, direction: 'asc' | 'desc') =>
      updateQuery({ sortKey: columnKeyToSortKey(colKey), sortOrder: direction }),
    [updateQuery],
  )
  const renderMobileCard = useCallback(
    (row: AssetTableRow, idx: number) => (
      <AssetMobileCard
        row={row}
        index={idx}
        isSelected={selectedKeys.has(row.rowKey)}
        isActive={idx === clampedIndex}
        isPlaying={playingKey === row.rowKey}
        showDomainColumn={showDomainFilter}
        onActivate={handleActivate}
        onToggleCheck={toggleRowCheck}
        onTogglePlay={togglePlayAudio}
        onOpenCompare={openCompare}
        onOpenRow={onOpenRow}
        onStatusChange={handleStatusChange}
        onNoteCommit={handleNoteCommit}
      />
    ),
    [
      selectedKeys,
      clampedIndex,
      playingKey,
      showDomainFilter,
      handleActivate,
      toggleRowCheck,
      togglePlayAudio,
      openCompare,
      onOpenRow,
      handleStatusChange,
      handleNoteCommit,
    ],
  )
  const showAudioLoopToggle = useMemo(
    () => showDomainFilter || rows.some((r) => isAudioRow(r)),
    [showDomainFilter, rows],
  )
  const handleResetFilters = useCallback(() => updateQuery(RESET_FILTER_PATCH), [updateQuery])
  const hasFilters = Boolean(
    query.search.trim() ||
    query.preset !== 'all' ||
    (query.kindFilter && query.kindFilter !== 'all') ||
    (query.tagFilter && query.tagFilter !== 'all') ||
    (showDomainFilter && query.domainFilter !== 'all'),
  )

  return (
    <div className="min-w-0 space-y-2.5" data-testid="asset-data-table">
      <AppListPanel
        toolbar={
          <AssetTableToolbar
            query={query}
            quickFilters={quickFilters}
            showDomainFilter={showDomainFilter}
            availableKinds={availableKinds}
            availableTags={availableTags}
            showAudioLoopToggle={showAudioLoopToggle}
            selectedCount={selectedRows.length}
            loopAudio={loopAudio}
            viewMode={viewMode}
            onViewModeChange={setViewMode}
            columnSettings={columnSettings}
            onQueryChange={updateQuery}
            onToggleLoopAudio={() => setLoopAudio((prev) => !prev)}
            onCopyAiCommand={() => void handleCopyAiCmd()}
          />
        }
        footer={
          <div className="hidden px-4 py-2 text-[11px] text-[var(--app-fg-faint)] lg:block">
            {t.table.shortcutsHint}
          </div>
        }
      >
        {viewMode === 'grid' ? (
          <AssetGalleryGridView
            rows={galleryRows}
            loading={deferredLoading}
            tileWidth={tileWidth}
            hasFilters={hasFilters}
            selectedKeys={selectedKeys}
            page={safePage}
            pageSize={query.pageSize}
            total={totalCount}
            hidePagination={isClientWindowedGallery}
            disabled={Boolean(serverMode?.fetching)}
            onPageChange={handlePageChange}
            onPageSizeChange={handlePageSizeChange}
            onToggleCheck={toggleRowCheck}
            onTileWidthChange={setTileWidth}
            onResetFilters={handleResetFilters}
            onActivate={handleActivate}
            onOpenCompare={openCompare}
            onOpenRow={onOpenRow}
          />
        ) : (
          <AppDataTable
            columns={columns}
            columnSettings={columnSettings}
            rows={filteredClientRows}
            rowKey={(row) => row.rowKey}
            renderMobileCard={renderMobileCard}
            responsiveBreakpoint="md"
            mobileCardsTestId="asset-table-mobile-cards"
            loading={deferredLoading}
            pending={loading || Boolean(serverMode?.fetching && rows.length === 0)}
            fetching={Boolean(serverMode?.fetching)}
            error={error}
            onRetry={onRetry}
            empty={
              <EmptyState
                size="sm"
                icon={Inbox}
                title={t.table.emptyFiltered}
                action={
                  hasFilters ? (
                    <Button size="sm" variant="secondary" onClick={handleResetFilters}>
                      {t.table.resetFilters}
                    </Button>
                  ) : undefined
                }
              />
            }
            onRowClick={(row, idx) => handleActivate(idx, row)}
            isRowActive={(_row, idx) => idx === clampedIndex}
            getRowDataAttributes={(_row, idx) => ({ active: idx === clampedIndex })}
            selection={{
              selectedKeys,
              onSelectionChange: (keys) => setSelectedKeys(new Set(keys.map(String))),
              rowSelectionLabel: (row) => `${t.table.selectRow} ${row.name}`,
              selectAllLabel: t.table.selectAll,
              preserveOffPage: true,
              enableShiftRange: true,
            }}
            sort={tableSort}
            onSortChange={handleSortChange}
            tableClassName="text-xs"
            pagination={{
              mode: serverMode ? 'server' : 'client',
              page: safePage,
              pageSize: query.pageSize,
              total: serverMode ? totalCount : undefined,
              pageSizes: TABLE_PAGE_SIZES,
              disabled: Boolean(serverMode?.fetching),
              onPageChange: handlePageChange,
              onPageSizeChange: handlePageSizeChange,
            }}
          />
        )}
      </AppListPanel>

      <AppFloatingBatchBar
        visible={selectedRows.length > 0}
        selectionLabel={`${selectedRows.length} ${t.table.selectedCount}`}
        primaryAction={{
          label: t.table.batchApprove,
          onClick: () => applyBatch('approved'),
          icon: <Check className="h-3.5 w-3.5" />,
        }}
        secondaryActions={[
          {
            key: 'revise',
            label: t.table.batchRevise,
            onClick: () => applyBatch('revise'),
            variant: 'secondary',
            icon: <RotateCcw className="h-3.5 w-3.5" />,
          },
          {
            key: 'drop',
            label: t.table.batchDrop,
            onClick: () => applyBatch('dropped'),
            variant: 'ghost',
            icon: <X className="h-3.5 w-3.5" />,
          },
          {
            key: 'copy-ai',
            label: t.table.copyAiCommand,
            onClick: () => void handleCopyAiCmd(),
            variant: 'outline',
            icon: <Copy className="h-3.5 w-3.5" />,
          },
        ]}
        onClear={() => setSelectedKeys(new Set())}
        clearLabel={t.table.clearSelection}
      />

      <CompareLightbox
        open={Boolean(compareTarget)}
        onOpenChange={(open) => {
          if (!open) {
            setCompareTarget(null)
            setCompareRow(null)
          }
        }}
        target={compareTarget}
        onVerdict={(status) => {
          if (compareRow) onUpdateRow(compareRow, status, compareRow.notes)
          setCompareTarget(null)
          setCompareRow(null)
        }}
      />
    </div>
  )
}
