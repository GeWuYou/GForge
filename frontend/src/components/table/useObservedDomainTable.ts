import { useCallback, useMemo, useState } from 'react'
import { formatApiError } from '@/api/formatError'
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
  listWorkspaceReviews,
  saveAssetFeedback,
  type AssetDomain,
  type FeedbackStatus,
  type ReviewItem,
  type WorkspaceContextResponse,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'
import type { AssetTableServerMode } from './AssetDataTable'
import {
  createInitialTableQuery,
  filterAndSortRows,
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
  const hasTagFilter = Boolean(query.tagFilter && query.tagFilter !== 'all')

  const observedQuery = useQuery({
    queryKey: [
      'observed',
      slug,
      domain,
      query.kindFilter,
      query.tagFilter,
      query.search,
      query.preset,
      query.sortKey,
      query.sortOrder,
      hasTagFilter ? 1 : query.page,
      hasTagFilter ? 500 : query.pageSize,
    ],
    queryFn: ({ signal }) =>
      listObservedAssets(
        slug,
        {
          domain,
          kind: query.kindFilter && query.kindFilter !== 'all' ? query.kindFilter : undefined,
          tag: hasTagFilter ? query.tagFilter : undefined,
          q: query.search.trim() || undefined,
          preset: query.preset,
          sort: query.sortKey,
          order: query.sortOrder,
          page: hasTagFilter ? 1 : query.page,
          pageSize: hasTagFilter ? 500 : query.pageSize,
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

  const stagedReviewsQuery = useQuery({
    queryKey: ['reviews', slug, domain, 'staged'],
    queryFn: ({ signal }) =>
      listWorkspaceReviews(slug, { domain, preset: 'staged', pageSize: 500 }, signal),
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
      force,
    }: {
      row: AssetTableRow
      status: FeedbackStatus
      notes: string
      force?: boolean
    }) =>
      saveAssetFeedback(slug, row.domain, row.targetId, {
        status,
        notes: notes.trim() || undefined,
        contentSha256: row.contentSha256,
        origin: row.origin,
        blockApproveOnGateFail: status === 'approved' && !force,
        force,
      }),
    onSuccess: () => {
      showToast('success', t.reviews.statusUpdatedToast)
      invalidate()
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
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
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const handleQueryChange = useCallback((patch: Partial<AssetTableQueryState>) => {
    setQuery((prev) => mergeTableQuery(prev, patch))
  }, [])

  const stagedFilteredRows = useMemo(() => {
    if (!isStagedPreset) return []
    const reviewMap = new Map<string, ReviewItem>()
    for (const item of stagedReviewsQuery.data?.reviews ?? []) {
      reviewMap.set(item.targetId, item)
    }
    const allStaged = stagedBatchesToRows(slug, stagedQuery.data?.batches ?? [], reviewMap)
    return filterAndSortRows(allStaged, {
      search: query.search,
      preset: 'all',
      domainFilter: domain,
      kindFilter: query.kindFilter,
      sortKey: query.sortKey,
      sortOrder: query.sortOrder,
    })
  }, [
    slug,
    domain,
    isStagedPreset,
    stagedQuery.data?.batches,
    stagedReviewsQuery.data?.reviews,
    query.search,
    query.kindFilter,
    query.sortKey,
    query.sortOrder,
  ])

  const rows = useMemo(() => {
    if (isStagedPreset) {
      const pageSize = Math.max(1, query.pageSize)
      const totalPages = Math.max(1, Math.ceil(stagedFilteredRows.length / pageSize))
      const safePage = Math.min(Math.max(1, query.page), totalPages)
      const start = (safePage - 1) * pageSize
      return stagedFilteredRows.slice(start, start + pageSize)
    }
    return observedAssetsToRows(slug, observedQuery.data?.assets ?? [])
  }, [
    slug,
    isStagedPreset,
    stagedFilteredRows,
    query.page,
    query.pageSize,
    observedQuery.data?.assets,
  ])

  const total = isStagedPreset
    ? stagedFilteredRows.length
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
      fetching: observedQuery.isFetching || stagedQuery.isFetching || stagedReviewsQuery.isFetching,
      onQueryChange: handleQueryChange,
    }),
    [
      query,
      total,
      observedQuery.data?.presetCounts,
      observedQuery.isFetching,
      stagedQuery.isFetching,
      stagedReviewsQuery.isFetching,
      handleQueryChange,
    ],
  )

  const onUpdateRow = useCallback(
    async (
      row: AssetTableRow,
      status: FeedbackStatus,
      notes: string,
      opts?: { force?: boolean },
    ) => {
      await updateRowMutation.mutateAsync({ row, status, notes, force: opts?.force })
    },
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
      if (isStagedPreset) {
        void stagedQuery.refetch()
        void stagedReviewsQuery.refetch()
      }
    },
    onUpdateRow,
    onBatchUpdate,
    onCopySuccess,
  }
}
