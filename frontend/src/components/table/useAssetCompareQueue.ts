import { useCallback, useMemo, useState } from 'react'
import type { FeedbackStatus } from '@/api/client'
import type { CompareTarget } from '@/components/compare/CompareLightbox'
import type { AssetTableRow } from './tableUtils'

function rowToCompareTarget(workspaceSlug: string, row: AssetTableRow): CompareTarget {
  return {
    id: row.targetId,
    workspaceSlug,
    domain: row.domain,
    name: row.name,
    relPath: row.relPath,
    mimeType: row.mimeType,
    previewUrl: row.previewUrl,
    headPreviewUrl: row.headPreviewUrl,
    status: row.status,
    annotations: row.annotations,
  }
}

export function useAssetCompareQueue(
  workspaceSlug: string,
  queueRows: readonly AssetTableRow[],
  onUpdateRow: (
    row: AssetTableRow,
    status: FeedbackStatus,
    notes: string,
    opts?: { force?: boolean },
  ) => Promise<void> | void,
) {
  const [compareRow, setCompareRow] = useState<AssetTableRow | null>(null)
  const [statusOverride, setStatusOverride] = useState<Record<string, FeedbackStatus>>({})

  const compareIndex = useMemo(() => {
    if (!compareRow) return -1
    return queueRows.findIndex((r) => r.rowKey === compareRow.rowKey)
  }, [compareRow, queueRows])

  const liveRow = useMemo(() => {
    if (!compareRow) return null
    const matched = compareIndex >= 0 ? queueRows[compareIndex] : null
    const base = matched ?? compareRow
    const overridden = statusOverride[base.rowKey]
    return overridden ? { ...base, status: overridden } : base
  }, [compareRow, compareIndex, queueRows, statusOverride])

  const compareTarget = useMemo<CompareTarget | null>(
    () => (liveRow ? rowToCompareTarget(workspaceSlug, liveRow) : null),
    [workspaceSlug, liveRow],
  )

  const openCompare = useCallback((row: AssetTableRow) => {
    setCompareRow(row)
  }, [])

  const closeCompare = useCallback(() => {
    setCompareRow(null)
    setStatusOverride({})
  }, [])

  const onPrevAsset = useMemo(() => {
    if (compareIndex <= 0) return undefined
    return () => {
      const prev = queueRows[compareIndex - 1]
      if (prev) setCompareRow(prev)
    }
  }, [compareIndex, queueRows])

  const onNextAsset = useMemo(() => {
    if (compareIndex < 0 || compareIndex >= queueRows.length - 1) return undefined
    return () => {
      const next = queueRows[compareIndex + 1]
      if (next) setCompareRow(next)
    }
  }, [compareIndex, queueRows])

  const positionLabel =
    compareIndex >= 0 && queueRows.length > 0
      ? `${compareIndex + 1} / ${queueRows.length}`
      : undefined

  const onVerdict = useCallback(
    async (status: FeedbackStatus, opts?: { force?: boolean }) => {
      if (!liveRow) return
      await onUpdateRow(liveRow, status, liveRow.notes, opts)
      setStatusOverride((prev) => ({ ...prev, [liveRow.rowKey]: status }))
    },
    [liveRow, onUpdateRow],
  )

  return {
    compareTarget,
    openCompare,
    closeCompare,
    onPrevAsset,
    onNextAsset,
    positionLabel,
    onVerdict,
  }
}
