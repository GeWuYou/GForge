import { useCallback, useContext, useEffect, useMemo, useState } from 'react'
import { QueryClientContext } from '@tanstack/react-query'
import {
  AppDataTable,
  AppListPanel,
  Button,
  EmptyState,
  type ViewMode,
  useDeferredPending,
  usePageBounds,
  useTableColumnSettings,
} from '@gewuyou/gkit-ui'
import { Inbox } from 'lucide-react'
import type { FeedbackStatus } from '@/api/client'
import { CompareLightbox } from '@/components/compare/CompareLightbox'
import { useI18n } from '@/locales'
import { AssetBatchBar } from './AssetBatchBar'
import { AssetGalleryGridView, GALLERY_VIRTUALIZE_THRESHOLD } from './AssetGalleryCard'
import { AssetMobileCard } from './AssetTableRowItem'
import { AssetTableToolbar } from './AssetTableToolbar'
import { BatchTagDialog } from './BatchTagDialog'
import { buildBatchExportCliCommand, runBatchReAudit } from './batchExportHelpers'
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
import { useAssetCompareQueue } from './useAssetCompareQueue'
import { useAssetTableColumns } from './useAssetTableColumns'
import { useAssetTableKeyboard } from './useAssetTableKeyboard'
import { useAssetTableSelection } from './useAssetTableSelection'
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
  onUpdateRow: (
    row: AssetTableRow,
    status: FeedbackStatus,
    notes: string,
    opts?: { force?: boolean },
  ) => Promise<void> | void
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
  const queryClient = useContext(QueryClientContext)
  const [clientQuery, setClientQuery] = useState<AssetTableQueryState>(() =>
    createInitialTableQuery(initialPreset),
  )
  const [viewMode, setViewMode] = useState<ViewMode>('table')
  const [tileWidth, setTileWidth] = useState(230)
  const [batchTagOpen, setBatchTagOpen] = useState(false)
  const [batchAuditing, setBatchAuditing] = useState(false)
  const query = serverMode ? serverMode.query : clientQuery

  const updateQuery = useCallback(
    (patch: Partial<AssetTableQueryState>) => {
      if (serverMode) serverMode.onQueryChange(patch)
      else setClientQuery((prev) => mergeTableQuery(prev, patch))
    },
    [serverMode],
  )
  const [activeIndex, setActiveIndex] = useState(0)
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
  const useClientPagination = !serverMode || hasTagFilter
  const totalCount = useClientPagination ? filteredClientRows.length : serverMode.total
  const totalPages = Math.max(1, Math.ceil(totalCount / Math.max(1, query.pageSize)))
  const safePage = Math.min(Math.max(1, query.page), totalPages)
  const deferredLoading = useDeferredPending(loading)
  const pageRows = useMemo(() => {
    if (!useClientPagination) return filteredClientRows
    const start = (safePage - 1) * query.pageSize
    return filteredClientRows.slice(start, start + query.pageSize)
  }, [useClientPagination, filteredClientRows, safePage, query.pageSize])
  const isClientWindowedGallery =
    viewMode === 'grid' && !serverMode && filteredClientRows.length > GALLERY_VIRTUALIZE_THRESHOLD
  const galleryRows = isClientWindowedGallery ? filteredClientRows : pageRows
  const selectionSourceRows = isClientWindowedGallery ? galleryRows : pageRows
  const { selectedKeys, selectedRows, replaceSelection, toggleRowCheck, clearSelection } =
    useAssetTableSelection(enrichedRows, selectionSourceRows)
  const presetCounts = useMemo(
    () => serverMode?.presetCounts ?? computePresetCounts(enrichedRows, query.domainFilter),
    [serverMode?.presetCounts, enrichedRows, query.domainFilter],
  )
  useEffect(() => setActiveIndex(0), [safePage])
  const clampedIndex = pageRows.length > 0 ? Math.min(activeIndex, pageRows.length - 1) : 0
  const activeRow = pageRows[clampedIndex] ?? null

  const compareQueue = useAssetCompareQueue(workspaceSlug, pageRows, onUpdateRow)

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
    compareOpen: Boolean(compareQueue.compareTarget),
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
    openCompare: compareQueue.openCompare,
    onPageChange: handlePageChange,
  })

  const handleActivate = useCallback(
    (idx: number, row: AssetTableRow) => {
      setActiveIndex(idx)
      onSelectRow?.(row)
    },
    [onSelectRow],
  )
  const handleStatusChange = useCallback(
    (row: AssetTableRow, nextStatus: FeedbackStatus) => {
      void Promise.resolve(onUpdateRow(row, nextStatus, row.notes)).catch(() => {})
    },
    [onUpdateRow],
  )
  const handleNoteCommit = useCallback(
    (row: AssetTableRow, nextNote: string) => {
      void Promise.resolve(onUpdateRow(row, row.status, nextNote)).catch(() => {})
    },
    [onUpdateRow],
  )

  const applyBatch = useCallback(
    (status: FeedbackStatus) => {
      if (selectedRows.length === 0) return
      if (onBatchUpdate) onBatchUpdate(selectedRows, status)
      else {
        for (const row of selectedRows) {
          void Promise.resolve(onUpdateRow(row, status, row.notes)).catch(() => {})
        }
      }
      clearSelection()
    },
    [selectedRows, onBatchUpdate, onUpdateRow, clearSelection],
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

  const handleCopyExportCli = useCallback(async () => {
    try {
      await navigator.clipboard.writeText(buildBatchExportCliCommand(workspaceSlug, selectedRows))
      onCopySuccess?.(t.wave3.batchExportCliCopied)
    } catch {
      // Ignore clipboard failures.
    }
  }, [workspaceSlug, selectedRows, onCopySuccess, t.wave3.batchExportCliCopied])

  const handleBatchReAudit = useCallback(async () => {
    if (selectedRows.length === 0 || batchAuditing) return
    setBatchAuditing(true)
    try {
      const { succeeded, failed } = await runBatchReAudit(workspaceSlug, selectedRows)
      onCopySuccess?.(
        t.wave3.batchReAuditDoneToast
          .replace('{ok}', String(succeeded))
          .replace('{failed}', String(failed)),
      )
      void queryClient?.invalidateQueries({ queryKey: ['reviews', workspaceSlug] })
      void queryClient?.invalidateQueries({ queryKey: ['review-summary', workspaceSlug] })
    } finally {
      setBatchAuditing(false)
    }
  }, [
    selectedRows,
    batchAuditing,
    workspaceSlug,
    onCopySuccess,
    t.wave3.batchReAuditDoneToast,
    queryClient,
  ])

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
    onOpenCompare: compareQueue.openCompare,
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
        onOpenCompare={compareQueue.openCompare}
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
      compareQueue.openCompare,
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
            onOpenCompare={compareQueue.openCompare}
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
              onSelectionChange: (keys) => replaceSelection(keys),
              onSelectedRowsChange: (resolved) =>
                replaceSelection(
                  resolved.map((r) => r.rowKey),
                  resolved,
                ),
              rowSelectionLabel: (row) => `${t.table.selectRow} ${row.name}`,
              selectAllLabel: t.table.selectAll,
              preserveOffPage: true,
              enableShiftRange: true,
            }}
            sort={tableSort}
            onSortChange={handleSortChange}
            tableClassName="text-xs"
            pagination={{
              mode: useClientPagination ? 'client' : 'server',
              page: safePage,
              pageSize: query.pageSize,
              total: useClientPagination ? undefined : totalCount,
              pageSizes: TABLE_PAGE_SIZES,
              disabled: Boolean(serverMode?.fetching),
              onPageChange: handlePageChange,
              onPageSizeChange: handlePageSizeChange,
            }}
          />
        )}
      </AppListPanel>

      <AssetBatchBar
        selectedCount={selectedRows.length}
        batchAuditing={batchAuditing}
        onApplyBatch={applyBatch}
        onOpenBatchTag={() => setBatchTagOpen(true)}
        onBatchReAudit={() => void handleBatchReAudit()}
        onCopyExportCli={() => void handleCopyExportCli()}
        onCopyAiCommand={() => void handleCopyAiCmd()}
        onClear={clearSelection}
      />

      <BatchTagDialog
        workspaceSlug={workspaceSlug}
        rows={selectedRows}
        open={batchTagOpen}
        onOpenChange={setBatchTagOpen}
        onApplied={clearSelection}
      />

      <CompareLightbox
        open={Boolean(compareQueue.compareTarget)}
        onOpenChange={(open) => {
          if (!open) compareQueue.closeCompare()
        }}
        target={compareQueue.compareTarget}
        onPrevAsset={compareQueue.onPrevAsset}
        onNextAsset={compareQueue.onNextAsset}
        positionLabel={compareQueue.positionLabel}
        onVerdict={compareQueue.onVerdict}
      />
    </div>
  )
}
