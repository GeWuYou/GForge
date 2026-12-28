import { useMemo } from 'react'
import type { DataTableColumn } from '@gewuyou/gkit-ui'
import type { FeedbackStatus } from '@/api/client'
import { useI18n } from '@/locales'
import {
  AssetActionsCell,
  AssetDomainCell,
  AssetGateCell,
  AssetNameCell,
  AssetPreviewCell,
  AssetSelectCell,
  AssetStatusCell,
} from './AssetTableRowItem'
import { InlineNoteInput } from './InlineNoteInput'
import type { AssetTableRow } from './tableUtils'

export interface UseAssetTableColumnsOptions {
  selectedKeys: ReadonlySet<string>
  playingKey: string | null
  onToggleCheck: (idx: number, rowKey: string, shiftKey: boolean) => void
  onTogglePlay: (row: AssetTableRow) => void
  onOpenCompare: (row: AssetTableRow) => void
  onOpenRow?: (row: AssetTableRow) => void
  onStatusChange: (row: AssetTableRow, status: FeedbackStatus) => void
  onNoteCommit: (row: AssetTableRow, nextNote: string) => void
}

export function useAssetTableColumns({
  selectedKeys,
  playingKey,
  onToggleCheck,
  onTogglePlay,
  onOpenCompare,
  onOpenRow,
  onStatusChange,
  onNoteCommit,
}: UseAssetTableColumnsOptions): DataTableColumn<AssetTableRow>[] {
  const { t } = useI18n()

  return useMemo<DataTableColumn<AssetTableRow>[]>(
    () => [
      {
        key: 'select',
        label: t.table.selectRow,
        required: true,
        pinned: true,
        headerClassName: 'w-10',
        cellClassName: 'w-10 py-2',
        render: (row, idx) => (
          <AssetSelectCell
            row={row}
            index={idx}
            isSelected={selectedKeys.has(row.rowKey)}
            onToggleCheck={onToggleCheck}
          />
        ),
      },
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
        headerClassName: 'min-w-[200px]',
        cellClassName: 'py-2',
        render: (row) => <AssetNameCell row={row} />,
      },
      {
        key: 'domain',
        label: t.table.colDomain,
        headerClassName: 'w-32',
        cellClassName: 'py-2',
        render: (row) => <AssetDomainCell row={row} />,
      },
      {
        key: 'gate',
        label: t.table.colGate,
        headerClassName: 'w-28',
        cellClassName: 'py-2',
        render: (row) => <AssetGateCell row={row} />,
      },
      {
        key: 'status',
        label: t.table.colStatus,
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
            role="presentation"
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
    ],
    [
      t.table,
      selectedKeys,
      playingKey,
      onToggleCheck,
      onTogglePlay,
      onOpenCompare,
      onOpenRow,
      onStatusChange,
      onNoteCommit,
    ],
  )
}
