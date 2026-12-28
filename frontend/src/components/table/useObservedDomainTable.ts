import { useMemo } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  batchSaveAssetFeedback,
  listObservedAssets,
  listStagedBatches,
  saveAssetFeedback,
  type AssetDomain,
  type FeedbackStatus,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'
import { observedAssetsToRows, stagedBatchesToRows, type AssetTableRow } from './tableUtils'

export function useObservedDomainTable(slug: string, domain: AssetDomain) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const observedQuery = useQuery({
    queryKey: ['observed', slug, domain],
    queryFn: ({ signal }) => listObservedAssets(slug, { domain }, signal),
    enabled: Boolean(slug),
  })

  const stagedQuery = useQuery({
    queryKey: ['staged', slug, domain],
    queryFn: ({ signal }) => listStagedBatches(slug, { domain, limit: 30 }, signal),
    enabled: Boolean(slug),
  })

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['observed', slug] })
    void queryClient.invalidateQueries({ queryKey: ['reviews', slug] })
    void queryClient.invalidateQueries({ queryKey: ['review-summary', slug] })
    void queryClient.invalidateQueries({ queryKey: ['staged', slug] })
  }

  const updateRowMutation = useMutation({
    mutationFn: ({
      row,
      status,
      notes,
    }: {
      row: AssetTableRow
      status: FeedbackStatus
      notes: string
    }) =>
      saveAssetFeedback(slug, row.domain, row.targetId, {
        status,
        notes: notes.trim() || undefined,
        contentSha256: row.contentSha256,
        origin: row.origin,
      }),
    onSuccess: () => {
      showToast('success', t.reviews.statusUpdatedToast)
      invalidate()
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const batchMutation = useMutation({
    mutationFn: ({ rows, status }: { rows: readonly AssetTableRow[]; status: FeedbackStatus }) =>
      batchSaveAssetFeedback(slug, {
        items: rows.map((row) => ({
          domain: row.domain,
          targetId: row.targetId,
          status,
          notes: row.notes || undefined,
          contentSha256: row.contentSha256,
          origin: row.origin,
        })),
      }),
    onSuccess: () => {
      showToast('success', t.table.batchUpdatedToast)
      invalidate()
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const rows = useMemo(() => {
    const obsRows = observedAssetsToRows(slug, observedQuery.data?.assets ?? [])
    const stagedRows = stagedBatchesToRows(slug, stagedQuery.data?.batches ?? [])
    return [...obsRows, ...stagedRows]
  }, [slug, observedQuery.data?.assets, stagedQuery.data?.batches])

  return {
    rows,
    observedCount: observedQuery.data?.assets.length ?? 0,
    stagedBatches: stagedQuery.data?.batches ?? [],
    isLoading: observedQuery.isLoading,
    isError: observedQuery.isError,
    error: observedQuery.error,
    refetch: () => {
      void observedQuery.refetch()
      void stagedQuery.refetch()
    },
    onUpdateRow: (row: AssetTableRow, status: FeedbackStatus, notes: string) =>
      updateRowMutation.mutate({ row, status, notes }),
    onBatchUpdate: (batchRows: readonly AssetTableRow[], status: FeedbackStatus) =>
      batchMutation.mutate({ rows: batchRows, status }),
    onCopySuccess: (msg: string) => showToast('success', msg),
  }
}
