import { useMemo } from 'react'
import type { DataTableColumn } from '@gewuyou/gkit-ui'
import type { FeedbackStatus } from '@/api/client'
import { useI18n } from '@/locales'
import {
  AssetActionsCell,
  AssetDomainCell,
  AssetGateCell,
  AssetKindCell,
  AssetNameCell,
  AssetPreviewCell,
  AssetStatusCell,
} from './AssetTableRowItem'
import { InlineNoteInput } from './InlineNoteInput'
import type { AssetTableRow } from './tableUtils'

export interface UseAssetTableColumnsOptions {
  showDomainColumn: boolean
  playingKey: string | null
  onTogglePlay: (row: AssetTableRow) => void
  onOpenCompare: (row: AssetTableRow) => void
  onOpenRow?: (row: AssetTableRow) => void
  onStatusChange: (row: AssetTableRow, status: FeedbackStatus) => void
  onNoteCommit: (row: AssetTableRow, nextNote: string) => void
}

export function useAssetTableColumns({
  showDomainColumn,
  playingKey,
  onTogglePlay,
  onOpenCompare,
  onOpenRow,
  onStatusChange,
  onNoteCommit,
}: UseAssetTableColumnsOptions): DataTableColumn<AssetTableRow>[] {
  const { t } = useI18n()

  return useMemo<DataTableColumn<AssetTableRow>[]>(() => {
    const cols: DataTableColumn<AssetTableRow>[] = [
      {
        key: 'preview',
        label: t.table.colPreview,
        headerClassName: 'w-16',
        cellClassName: 'w-16 py-1.5',
        render: (row) => (
          <AssetPreviewCell
            row={row}
            isPlaying={playingKey === row.rowKey}
            onTogglePlay={onTogglePlay}
            onOpenCompare={onOpenCompare}
          />
        ),
      },
      {
        key: 'asset',
        label: t.table.colAsset,
        required: true,
        pinned: true,
        sortable: true,
        headerClassName: 'min-w-[200px]',
        cellClassName: 'py-2',
        render: (row) => <AssetNameCell row={row} />,
      },
    ]

    if (showDomainColumn) {
      cols.push({
        key: 'domain',
        label: t.table.colDomainOnly,
        sortable: true,
        headerClassName: 'w-28',
        cellClassName: 'py-2',
        render: (row) => <AssetDomainCell row={row} />,
      })
    }

    cols.push(
      {
        key: 'kind',
        label: t.table.colKind,
        sortable: true,
        headerClassName: 'w-28',
        cellClassName: 'py-2',
        render: (row) => <AssetKindCell row={row} />,
      },
      {
        key: 'gate',
        label: t.table.colGate,
        sortable: true,
        headerClassName: 'w-28',
        cellClassName: 'py-2',
        render: (row) => <AssetGateCell row={row} />,
      },
      {
        key: 'status',
        label: t.table.colStatus,
        sortable: true,
        headerClassName: 'w-36',
        cellClassName: 'py-2',
        render: (row) => <AssetStatusCell row={row} onStatusChange={onStatusChange} />,
      },
      {
        key: 'notes',
        label: t.table.colNotes,
        headerClassName: 'min-w-[180px]',
        cellClassName: 'py-2',
        render: (row) => (
          <div
            role="group"
            tabIndex={0}
            onClick={(e) => e.stopPropagation()}
            onKeyDown={(e) => e.stopPropagation()}
          >
            <InlineNoteInput
              value={row.notes}
              placeholder={t.table.notesPlaceholder}
              ariaLabel={`${t.table.colNotes} ${row.name}`}
              onCommit={(nextNote) => onNoteCommit(row, nextNote)}
            />
          </div>
        ),
      },
      {
        key: 'actions',
        label: t.table.colActions,
        required: true,
        pinned: true,
        align: 'right',
        headerClassName: 'w-24',
        cellClassName: 'py-2',
        render: (row) => (
          <AssetActionsCell row={row} onOpenCompare={onOpenCompare} onOpenRow={onOpenRow} />
        ),
      },
    )

    return cols
  }, [
    showDomainColumn,
    t.table,
    playingKey,
    onTogglePlay,
    onOpenCompare,
    onOpenRow,
    onStatusChange,
    onNoteCommit,
  ])
}
