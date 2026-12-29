import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import type { AssetTableRow } from './tableUtils'

export function useAssetTableSelection(
  enrichedRows: readonly AssetTableRow[],
  selectionSourceRows: readonly AssetTableRow[],
) {
  const [selectedKeys, setSelectedKeys] = useState<Set<string>>(() => new Set())
  const snapshotMapRef = useRef<Map<string, AssetTableRow>>(new Map())
  const lastClickedIdxRef = useRef<number | null>(null)

  // Keep cached snapshots fresh for any currently visible selected rows.
  useEffect(() => {
    const map = snapshotMapRef.current
    for (const row of enrichedRows) {
      if (selectedKeys.has(row.rowKey)) {
        map.set(row.rowKey, row)
      }
    }
    for (const key of Array.from(map.keys())) {
      if (!selectedKeys.has(key)) {
        map.delete(key)
      }
    }
  }, [enrichedRows, selectedKeys])

  const replaceSelection = useCallback(
    (keys: readonly (string | number)[], resolvedRows?: readonly AssetTableRow[]) => {
      const next = new Set(keys.map(String))
      const map = snapshotMapRef.current
      if (resolvedRows) {
        for (const row of resolvedRows) {
          if (next.has(row.rowKey)) map.set(row.rowKey, row)
        }
      }
      for (const row of enrichedRows) {
        if (next.has(row.rowKey)) map.set(row.rowKey, row)
      }
      for (const key of Array.from(map.keys())) {
        if (!next.has(key)) map.delete(key)
      }
      setSelectedKeys(next)
    },
    [enrichedRows],
  )

  const toggleRowCheck = useCallback(
    (idx: number, rowKey: string, shiftKey: boolean) => {
      setSelectedKeys((prev) => {
        const next = new Set(prev)
        const map = snapshotMapRef.current
        if (shiftKey && lastClickedIdxRef.current !== null) {
          const [start, end] = [
            Math.min(lastClickedIdxRef.current, idx),
            Math.max(lastClickedIdxRef.current, idx),
          ]
          for (let i = start; i <= end; i++) {
            const item = selectionSourceRows[i]
            if (item) {
              next.add(item.rowKey)
              map.set(item.rowKey, item)
            }
          }
        } else if (next.has(rowKey)) {
          next.delete(rowKey)
          map.delete(rowKey)
        } else {
          next.add(rowKey)
          const item = selectionSourceRows[idx]
          if (item && item.rowKey === rowKey) map.set(rowKey, item)
        }
        return next
      })
      lastClickedIdxRef.current = idx
    },
    [selectionSourceRows],
  )

  const clearSelection = useCallback(() => {
    snapshotMapRef.current.clear()
    setSelectedKeys(new Set())
  }, [])

  const selectedRows = useMemo(() => {
    const out: AssetTableRow[] = []
    const visibleByKey = new Map(enrichedRows.map((row) => [row.rowKey, row]))
    for (const key of selectedKeys) {
      const row = visibleByKey.get(key) ?? snapshotMapRef.current.get(key)
      if (row) out.push(row)
    }
    return out
  }, [enrichedRows, selectedKeys])

  return {
    selectedKeys,
    selectedRows,
    replaceSelection,
    toggleRowCheck,
    clearSelection,
  }
}
