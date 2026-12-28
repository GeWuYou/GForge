import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  AppDataTable,
  AppFloatingBatchBar,
  AppListPanel,
  EmptyState,
  useDeferredPending,
  usePageBounds,
  useTableColumnSettings,
  type AppliedFilterChip,
} from '@gewuyou/gkit-ui'
import { Check, Inbox, RotateCcw, X } from 'lucide-react'
import type { FeedbackStatus } from '@/api/client'
import { AppButton } from '@/components/AppButton'
import { CompareLightbox, type CompareTarget } from '@/components/compare/CompareLightbox'
import { useI18n } from '@/locales'
import { AssetMobileCard } from './AssetTableRowItem'
import { AssetTableToolbar } from './AssetTableToolbar'
import {
  buildAiRevisionCommand,
  computePresetCounts,
  createInitialTableQuery,
  filterAndSortRows,
  isAudioRow,
  mergeTableQuery,
  TABLE_PAGE_SIZES,
  type AssetTableQueryState,
  type AssetTableRow,
  type TablePreset,
} from './tableUtils'
import { useAssetAudioPreview } from './useAssetAudioPreview'
import { useAssetTableColumns } from './useAssetTableColumns'
import { useAssetTableKeyboard } from './useAssetTableKeyboard'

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
  const query = serverMode ? serverMode.query : clientQuery

  const updateQuery = useCallback(
    (patch: Partial<AssetTableQueryState>) => {
      if (serverMode) {
        serverMode.onQueryChange(patch)
      } else {
        setClientQuery((prev) => mergeTableQuery(prev, patch))
      }
    },
    [serverMode],
  )

  const [selectedKeys, setSelectedKeys] = useState<Set<string>>(() => new Set())
  const [activeIndex, setActiveIndex] = useState(0)
  const [compareTarget, setCompareTarget] = useState<CompareTarget | null>(null)
  const [compareRow, setCompareRow] = useState<AssetTableRow | null>(null)
  const lastClickedIdxRef = useRef<number | null>(null)
  const { playingKey, loopAudio, setLoopAudio, stopAudio, togglePlayAudio } = useAssetAudioPreview()

  const filteredClientRows = useMemo(
    () =>
      serverMode
        ? rows
        : filterAndSortRows(rows, {
            search: query.search,
            preset: query.preset,
            domainFilter: query.domainFilter,
            sortKey: query.sortKey,
          }),
    [serverMode, rows, query.search, query.preset, query.domainFilter, query.sortKey],
  )

  const totalCount = serverMode ? serverMode.total : filteredClientRows.length
  const totalPages = Math.max(1, Math.ceil(totalCount / Math.max(1, query.pageSize)))
  const safePage = Math.min(Math.max(1, query.page), totalPages)
  const deferredLoading = useDeferredPending(loading)

  const pageRows = useMemo(() => {
    if (serverMode) return rows
    const start = (safePage - 1) * query.pageSize
    return filteredClientRows.slice(start, start + query.pageSize)
  }, [serverMode, rows, filteredClientRows, safePage, query.pageSize])

  const presetCounts = useMemo(
    () => serverMode?.presetCounts ?? computePresetCounts(rows, query.domainFilter),
    [serverMode?.presetCounts, rows, query.domainFilter],
  )

  useEffect(() => {
    setActiveIndex(0)
  }, [safePage])

  const clampedIndex = pageRows.length > 0 ? Math.min(activeIndex, pageRows.length - 1) : 0
  const activeRow = pageRows[clampedIndex] ?? null

  const openCompare = useCallback((row: AssetTableRow) => {
    setCompareRow(row)
    setCompareTarget({
      id: row.targetId,
      name: row.name,
      relPath: row.relPath,
      mimeType: row.mimeType,
      previewUrl: row.previewUrl,
      headPreviewUrl: row.headPreviewUrl,
      status: row.status,
    })
  }, [])

  const handlePageChange = useCallback(
    (targetPage: number) => {
      setActiveIndex(0)
      updateQuery({ page: targetPage })
    },
    [updateQuery],
  )

  const handlePageSizeChange = useCallback(
    (targetSize: number) => {
      setActiveIndex(0)
      updateQuery({ pageSize: targetSize, page: 1 })
    },
    [updateQuery],
  )

  const clientPagination = useMemo(
    () =>
      serverMode
        ? undefined
        : { page: query.page, pageSize: query.pageSize, total: filteredClientRows.length },
    [serverMode, query.page, query.pageSize, filteredClientRows.length],
  )
  usePageBounds({
    page: query.page,
    pageSize: query.pageSize,
    pagination: clientPagination,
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
          const start = Math.min(lastClickedIdxRef.current, idx)
          const end = Math.max(lastClickedIdxRef.current, idx)
          for (let i = start; i <= end; i++) {
            const item = pageRows[i]
            if (item) next.add(item.rowKey)
          }
        } else if (next.has(rowKey)) {
          next.delete(rowKey)
        } else {
          next.add(rowKey)
        }
        return next
      })
      lastClickedIdxRef.current = idx
    },
    [pageRows],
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

  const allPageSelected = pageRows.length > 0 && pageRows.every((r) => selectedKeys.has(r.rowKey))
  const selectedRows = useMemo(
    () => pageRows.filter((r) => selectedKeys.has(r.rowKey)),
    [pageRows, selectedKeys],
  )

  const handleToggleSelectAll = useCallback(
    (checked: boolean) =>
      setSelectedKeys(checked ? new Set(pageRows.map((r) => r.rowKey)) : new Set()),
    [pageRows],
  )

  const applyBatch = useCallback(
    (status: FeedbackStatus) => {
      if (selectedRows.length === 0) return
      if (onBatchUpdate) {
        onBatchUpdate(selectedRows, status)
      } else {
        for (const row of selectedRows) onUpdateRow(row, status, row.notes)
      }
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

  const presetLabels: Record<TablePreset, string> = useMemo(
    () => ({
      all: t.table.presetAll,
      changed: t.table.presetChanged,
      unreviewed: t.table.presetUnreviewed,
      revise: t.table.presetRevise,
      failed: t.table.presetFailed,
      staged: t.table.presetStaged,
    }),
    [t.table],
  )

  const quickFilters = useMemo(
    () =>
      (['all', 'changed', 'unreviewed', 'revise', 'failed', 'staged'] as const).map((id) => {
        const count = presetCounts[id]
        return {
          id,
          label: typeof count === 'number' ? `${presetLabels[id]} (${count})` : presetLabels[id],
        }
      }),
    [presetCounts, presetLabels],
  )

  const appliedFilters = useMemo<AppliedFilterChip[]>(() => {
    const chips: AppliedFilterChip[] = []
    if (query.search.trim()) {
      chips.push({
        key: 'search',
        label: t.table.colAsset,
        value: query.search.trim(),
        onRemove: () => updateQuery({ search: '' }),
      })
    }
    if (query.preset !== 'all') {
      chips.push({
        key: 'preset',
        label: t.table.colStatus,
        value: presetLabels[query.preset],
        onRemove: () => updateQuery({ preset: 'all' }),
      })
    }
    if (showDomainFilter && query.domainFilter !== 'all') {
      chips.push({
        key: 'domain',
        label: t.table.domainFilterLabel,
        value: t.reviews.domains[query.domainFilter],
        onRemove: () => updateQuery({ domainFilter: 'all' }),
      })
    }
    return chips
  }, [query, showDomainFilter, presetLabels, t.table, t.reviews.domains, updateQuery])

  const columns = useAssetTableColumns({
    selectedKeys,
    playingKey,
    onToggleCheck: toggleRowCheck,
    onTogglePlay: togglePlayAudio,
    onOpenCompare: openCompare,
    onOpenRow,
    onStatusChange: handleStatusChange,
    onNoteCommit: handleNoteCommit,
  })

  const columnSettings = useTableColumnSettings(tableId, columns, {
    storagePrefix: 'gforge.table-columns.v1.',
  })

  const renderMobileCard = useCallback(
    (row: AssetTableRow, idx: number) => (
      <AssetMobileCard
        row={row}
        index={idx}
        isSelected={selectedKeys.has(row.rowKey)}
        isActive={idx === clampedIndex}
        isPlaying={playingKey === row.rowKey}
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

  const handleResetFilters = useCallback(
    () => updateQuery({ search: '', preset: 'all', domainFilter: 'all', page: 1 }),
    [updateQuery],
  )

  return (
    <div className="min-w-0 space-y-2.5" data-testid="asset-data-table">
      <AppListPanel
        toolbar={
          <AssetTableToolbar
            query={query}
            quickFilters={quickFilters}
            appliedFilters={appliedFilters}
            showDomainFilter={showDomainFilter}
            showAudioLoopToggle={showAudioLoopToggle}
            allPageSelected={allPageSelected}
            loopAudio={loopAudio}
            columnSettings={columnSettings}
            onQueryChange={updateQuery}
            onToggleSelectAll={handleToggleSelectAll}
            onToggleLoopAudio={() => setLoopAudio((prev) => !prev)}
            onCopyAiCommand={() => void handleCopyAiCmd()}
          />
        }
        footer={
          <div className="px-4 py-2 text-[11px] text-[var(--app-fg-faint)]">
            {t.table.shortcutsHint}
          </div>
        }
      >
        <AppDataTable
          columns={columns}
          columnSettings={columnSettings}
          rows={serverMode ? rows : filteredClientRows}
          rowKey={(row) => row.rowKey}
          renderMobileCard={renderMobileCard}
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
                appliedFilters.length > 0 ? (
                  <AppButton size="sm" variant="secondary" onClick={handleResetFilters}>
                    {t.table.resetFilters}
                  </AppButton>
                ) : undefined
              }
            />
          }
          onRowClick={(row, idx) => handleActivate(idx, row)}
          isRowSelected={(_row, idx) => idx === clampedIndex}
          getRowDataAttributes={(_row, idx) => ({ active: idx === clampedIndex })}
          tableClassName="text-xs"
          pagination={{
            mode: serverMode ? 'server' : 'client',
            page: safePage,
            pageSize: query.pageSize,
            total: serverMode ? serverMode.total : undefined,
            pageSizes: TABLE_PAGE_SIZES,
            disabled: Boolean(serverMode?.fetching),
            onPageChange: handlePageChange,
            onPageSizeChange: handlePageSizeChange,
          }}
        />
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
