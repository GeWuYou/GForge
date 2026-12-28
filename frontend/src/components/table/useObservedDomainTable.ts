import { useCallback, useMemo, useState } from 'react'
import {
  keepPreviousData,
  skipToken,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import {
  batchSaveAssetFeedback,
  listObservedAssets,
  listStagedBatches,
  saveAssetFeedback,
  type AssetDomain,
  type FeedbackStatus,
  type WorkspaceContextResponse,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'
import type { AssetTableServerMode } from './AssetDataTable'
import {
  createInitialTableQuery,
  mergeTableQuery,
  observedAssetsToRows,
  stagedBatchesToRows,
  type AssetTableQueryState,
  type AssetTableRow,
} from './tableUtils'

export interface UseObservedDomainTableOptions {
  enabled?: boolean
}

export function useObservedDomainTable(
  slug: string,
  domain: AssetDomain,
  options: UseObservedDomainTableOptions = {},
) {
  const { enabled = true } = options
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)
  const [query, setQuery] = useState<AssetTableQueryState>(() =>
    createInitialTableQuery('all', domain),
  )

  const contextQuery = useQuery<WorkspaceContextResponse | undefined>({
    queryKey: ['workspace-context', slug],
    queryFn: skipToken,
  })
  const contextObservedCount = contextQuery.data?.countsByDomain?.[domain] ?? 0

  const isStagedPreset = query.preset === 'staged'

  const observedQuery = useQuery({
    queryKey: [
      'observed',
      slug,
      domain,
      query.kindFilter,
      query.search,
      query.preset,
      query.sortKey,
      query.sortOrder,
      query.page,
      query.pageSize,
    ],
    queryFn: ({ signal }) =>
      listObservedAssets(
        slug,
        {
          domain,
          kind: query.kindFilter && query.kindFilter !== 'all' ? query.kindFilter : undefined,
          q: query.search.trim() || undefined,
          preset: query.preset,
          sort: query.sortKey,
          order: query.sortOrder,
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      ),
    enabled: Boolean(slug) && enabled && !isStagedPreset,
    placeholderData: keepPreviousData,
  })

  const stagedQuery = useQuery({
    queryKey: ['staged', slug, domain],
    queryFn: ({ signal }) => listStagedBatches(slug, { domain, limit: 50 }, signal),
    enabled: Boolean(slug) && enabled && isStagedPreset,
    placeholderData: keepPreviousData,
  })

  const invalidate = useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: ['observed', slug] })
    void queryClient.invalidateQueries({ queryKey: ['reviews', slug] })
    void queryClient.invalidateQueries({ queryKey: ['review-summary', slug] })
    void queryClient.invalidateQueries({ queryKey: ['workspace-context', slug] })
    void queryClient.invalidateQueries({ queryKey: ['staged', slug] })
  }, [queryClient, slug])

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

  const handleQueryChange = useCallback((patch: Partial<AssetTableQueryState>) => {
    setQuery((prev) => mergeTableQuery(prev, patch))
  }, [])

  const rows = useMemo(() => {
    if (isStagedPreset) {
      return stagedBatchesToRows(slug, stagedQuery.data?.batches ?? [])
    }
    return observedAssetsToRows(slug, observedQuery.data?.assets ?? [])
  }, [slug, isStagedPreset, observedQuery.data?.assets, stagedQuery.data?.batches])

  const total = isStagedPreset
    ? rows.length
    : (observedQuery.data?.total ?? observedQuery.data?.assets.length ?? contextObservedCount)

  const observedCount =
    observedQuery.data?.presetCounts?.all ??
    observedQuery.data?.total ??
    (contextObservedCount || rows.length)

  const serverMode = useMemo<AssetTableServerMode>(
    () => ({
      query,
      total,
      presetCounts: observedQuery.data?.presetCounts,
      fetching: observedQuery.isFetching || stagedQuery.isFetching,
      onQueryChange: handleQueryChange,
    }),
    [
      query,
      total,
      observedQuery.data?.presetCounts,
      observedQuery.isFetching,
      stagedQuery.isFetching,
      handleQueryChange,
    ],
  )

  const onUpdateRow = useCallback(
    (row: AssetTableRow, status: FeedbackStatus, notes: string) =>
      updateRowMutation.mutate({ row, status, notes }),
    [updateRowMutation],
  )

  const onBatchUpdate = useCallback(
    (batchRows: readonly AssetTableRow[], status: FeedbackStatus) =>
      batchMutation.mutate({ rows: batchRows, status }),
    [batchMutation],
  )

  const onCopySuccess = useCallback((msg: string) => showToast('success', msg), [showToast])

  return {
    rows,
    total,
    observedCount,
    contextObservedCount,
    serverMode,
    stagedBatches: stagedQuery.data?.batches ?? [],
    isLoading: isStagedPreset ? stagedQuery.isLoading : observedQuery.isLoading,
    isError: isStagedPreset ? stagedQuery.isError : observedQuery.isError,
    error: isStagedPreset ? stagedQuery.error : observedQuery.error,
    refetch: () => {
      void observedQuery.refetch()
      if (isStagedPreset) void stagedQuery.refetch()
    },
    onUpdateRow,
    onBatchUpdate,
    onCopySuccess,
  }
}
