import { formatApiError } from '@/api/formatError'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AppErrorFeedback,
  AppResponsivePage,
  AppSavedViewsBar,
  AppStatCard,
  Badge,
  Button,
  cn,
  PageHeader,
  Tooltip,
  usePageBounds,
  useSavedViews,
} from '@gewuyou/gkit-ui'
import { Package } from 'lucide-react'
import {
  batchSaveAssetFeedback,
  getWorkspaceReviewSummary,
  listDeliveries,
  listWorkspaceReviews,
  saveAssetFeedback,
  type FeedbackStatus,
  type WorkspaceContextResponse,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { useTabStore } from '@/app/tabStore'
import { ReviewPackModal } from '@/components/review/ReviewPackModal'
import { AssetDataTable, type AssetTableServerMode } from '@/components/table/AssetDataTable'
import {
  createInitialTableQuery,
  mergeTableQuery,
  reviewItemsToRows,
  type AssetTableQueryState,
  type AssetTableRow,
} from '@/components/table/tableUtils'
import { useI18n } from '@/locales'
import { ReviewDeliveriesCard } from './ReviewDeliveriesCard'
import {
  applyBuiltInReviewView,
  buildReviewBuiltInViews,
  parseReviewSavedViewFilter,
  type ReviewBuiltInViewId,
  type ReviewSavedViewFilter,
} from './reviewSavedViews'

export function ReviewInboxPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)
  const openTab = useTabStore((s) => s.openTab)
  const { slug = '' } = useParams<{ slug: string }>()
  const [query, setQuery] = useState<AssetTableQueryState>(() => createInitialTableQuery())
  const [statusFilter, setStatusFilter] = useState<FeedbackStatus | undefined>(undefined)
  const [packModalOpen, setPackModalOpen] = useState(false)

  const savedViews = useSavedViews<ReviewSavedViewFilter>({
    storageKey: `gforge.review-views.v1.${slug || 'default'}`,
    defaultActiveId: 'all',
    parseFilters: parseReviewSavedViewFilter,
    onSave: (view) =>
      showToast('success', t.wave3.savedViewCreatedToast.replace('{name}', view.name)),
    onDelete: (view) =>
      showToast('info', t.wave3.savedViewDeletedToast.replace('{name}', view.name)),
  })

  useEffect(() => {
    setQuery(createInitialTableQuery())
    setStatusFilter(undefined)
    savedViews.setActiveViewId('all')
    setPackModalOpen(false)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [slug])

  const summaryQuery = useQuery({
    queryKey: ['review-summary', slug],
    queryFn: ({ signal }) => getWorkspaceReviewSummary(slug, undefined, signal),
    enabled: Boolean(slug),
    initialData: () =>
      queryClient.getQueryData<WorkspaceContextResponse>(['workspace-context', slug])
        ?.reviewSummary,
    initialDataUpdatedAt: () =>
      queryClient.getQueryState(['workspace-context', slug])?.dataUpdatedAt,
  })

  const hasTagFilter = Boolean(query.tagFilter && query.tagFilter !== 'all')
  const reviewsQuery = useQuery({
    queryKey: [
      'reviews',
      slug,
      query.domainFilter,
      query.kindFilter,
      query.tagFilter,
      query.search,
      query.preset,
      statusFilter ?? 'any',
      query.sortKey,
      query.sortOrder,
      hasTagFilter ? 1 : query.page,
      hasTagFilter ? 500 : query.pageSize,
    ],
    queryFn: ({ signal }) =>
      listWorkspaceReviews(
        slug,
        {
          domain: query.domainFilter === 'all' ? undefined : query.domainFilter,
          kind: query.kindFilter && query.kindFilter !== 'all' ? query.kindFilter : undefined,
          tag: hasTagFilter ? query.tagFilter : undefined,
          status: statusFilter,
          q: query.search.trim() || undefined,
          preset: query.preset,
          sort: query.sortKey,
          order: query.sortOrder,
          page: hasTagFilter ? 1 : query.page,
          pageSize: hasTagFilter ? 500 : query.pageSize,
        },
        signal,
      ),
    enabled: Boolean(slug),
    placeholderData: keepPreviousData,
  })

  const deliveriesQuery = useQuery({
    queryKey: ['deliveries', slug],
    queryFn: ({ signal }) => listDeliveries({ workspace: slug, limit: 20 }, signal),
    enabled: Boolean(slug),
  })

  const invalidateAll = useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: ['reviews', slug] })
    void queryClient.invalidateQueries({ queryKey: ['review-summary', slug] })
    void queryClient.invalidateQueries({ queryKey: ['workspace-context', slug] })
    void queryClient.invalidateQueries({ queryKey: ['observed', slug] })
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
      invalidateAll()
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
      invalidateAll()
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  // Backend /reviews already aggregates managed + observed + staged reviews.
  const tableRows = useMemo(
    () => reviewItemsToRows(slug, reviewsQuery.data?.reviews ?? []),
    [slug, reviewsQuery.data?.reviews],
  )

  const handleQueryChange = useCallback((patch: Partial<AssetTableQueryState>) => {
    setQuery((prev) => mergeTableQuery(prev, patch))
    if ('preset' in patch) {
      setStatusFilter(undefined)
    }
  }, [])

  const serverPagination = useMemo(() => {
    const data = reviewsQuery.data
    if (reviewsQuery.isPlaceholderData || !data || typeof data.total !== 'number') {
      return undefined
    }
    return {
      page: data.page ?? query.page,
      pageSize: data.pageSize ?? query.pageSize,
      total: data.total,
    }
  }, [reviewsQuery.isPlaceholderData, reviewsQuery.data, query.page, query.pageSize])
  usePageBounds({
    page: query.page,
    pageSize: query.pageSize,
    pagination: serverPagination,
    onPageChange: (targetPage) => handleQueryChange({ page: targetPage }),
  })

  const serverMode = useMemo<AssetTableServerMode>(
    () => ({
      query,
      total: reviewsQuery.data?.total ?? tableRows.length,
      presetCounts: reviewsQuery.data?.presetCounts,
      fetching: reviewsQuery.isFetching,
      onQueryChange: handleQueryChange,
    }),
    [
      query,
      reviewsQuery.data?.total,
      reviewsQuery.data?.presetCounts,
      reviewsQuery.isFetching,
      tableRows.length,
      handleQueryChange,
    ],
  )

  const kpis = useMemo(() => {
    const sum = summaryQuery.data
    if (sum) {
      return {
        total: sum.total,
        pending: sum.pending,
        revise: sum.revise,
        approved: sum.approved,
        auditFail: sum.failedGates,
      }
    }
    let pending = 0
    let revise = 0
    let approved = 0
    let auditFail = 0
    for (const row of tableRows) {
      if (row.status === 'pending') pending++
      else if (row.status === 'revise') revise++
      else if (row.status === 'approved') approved++
      if (!row.auditPassed) auditFail++
    }
    return { total: tableRows.length, pending, revise, approved, auditFail }
  }, [summaryQuery.data, tableRows])

  const builtInViews = useMemo(
    () =>
      buildReviewBuiltInViews(
        {
          all: t.wave3.savedViewAll,
          pending: t.reviews.kpiPending,
          revise: t.reviews.kpiRevise,
          approved: t.reviews.kpiApproved,
          failed: t.wave3.savedViewGateBlocked,
        },
        kpis,
      ),
    [t.wave3.savedViewAll, t.wave3.savedViewGateBlocked, t.reviews, kpis],
  )

  const handleSelectBuiltInView = useCallback(
    (viewId: ReviewBuiltInViewId) => {
      savedViews.setActiveViewId(viewId)
      const next = applyBuiltInReviewView(viewId)
      setQuery(next.query)
      setStatusFilter(next.statusFilter)
    },
    [savedViews],
  )

  const handleSelectCustomView = useCallback(
    (view: { id: string; filters: ReviewSavedViewFilter }) => {
      savedViews.setActiveViewId(view.id)
      setQuery((prev) => ({
        ...prev,
        domainFilter: view.filters.domainFilter,
        kindFilter: view.filters.kindFilter,
        tagFilter: view.filters.tagFilter,
        search: view.filters.search,
        preset: view.filters.preset,
        page: 1,
      }))
      setStatusFilter(view.filters.statusFilter)
    },
    [savedViews],
  )

  const handleSaveCustomView = useCallback(
    (name: string) => {
      savedViews.saveView(name, {
        domainFilter: query.domainFilter,
        kindFilter: query.kindFilter ?? 'all',
        tagFilter: query.tagFilter ?? 'all',
        search: query.search,
        preset: query.preset,
        statusFilter,
      })
    },
    [savedViews, query, statusFilter],
  )

  const deliveries = deliveriesQuery.data?.deliveries ?? []

  const handleOpenRow = useCallback(
    (row: AssetTableRow) => {
      const href = row.labHref || `/w/${encodeURIComponent(slug)}/reviews`
      openTab({
        path: href,
        title: row.name,
        shortTitle: row.name,
        workspaceSlug: slug,
        domain: row.domain,
      })
      navigate(href)
    },
    [slug, openTab, navigate],
  )

  const handleUpdateRow = useCallback(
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

  const handleBatchUpdate = useCallback(
    (rows: readonly AssetTableRow[], status: FeedbackStatus) =>
      batchMutation.mutate({ rows, status }),
    [batchMutation],
  )

  const handleCopySuccess = useCallback((msg: string) => showToast('success', msg), [showToast])

  return (
    <AppResponsivePage
      measure="wide"
      header={<PageHeader title={t.reviews.title} description={t.reviews.subtitle} />}
      actions={
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          {summaryQuery.data?.storeUri ? (
            <Tooltip content={summaryQuery.data.storeUri}>
              <span className="inline-flex max-w-[260px] min-w-0">
                <Badge variant="neutral" truncate className="max-w-full font-mono text-[10px]">
                  {summaryQuery.data.storeUri}
                </Badge>
              </span>
            </Tooltip>
          ) : null}
          <Button size="sm" variant="secondary" onClick={() => setPackModalOpen(true)}>
            <Package className="h-3.5 w-3.5" />
            {t.p2.packButton}
          </Button>
        </div>
      }
    >
      {reviewsQuery.isError ? (
        <AppErrorFeedback
          tone="error"
          title={t.errorBoundary.queryFailed}
          message={formatApiError(reviewsQuery.error, t.errorBoundary.queryFailed)}
          retryLabel={t.errorBoundary.queryRetry}
          onRetry={() => void reviewsQuery.refetch()}
        />
      ) : null}

      {/* Summary KPI Strip (1 + 2 + 2 symmetrical on mobile, 5-up on >= sm) */}
      <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-5 sm:gap-3">
        {[
          { label: t.reviews.kpiTotal, value: kpis.total, tone: 'neutral' as const },
          { label: t.reviews.kpiPending, value: kpis.pending, tone: 'info' as const },
          { label: t.reviews.kpiRevise, value: kpis.revise, tone: 'warning' as const },
          { label: t.reviews.kpiApproved, value: kpis.approved, tone: 'success' as const },
          {
            label: t.reviews.kpiAuditFail,
            value: kpis.auditFail,
            tone: kpis.auditFail > 0 ? ('danger' as const) : ('neutral' as const),
          },
        ].map((kpi, idx) => (
          <AppStatCard
            key={kpi.label}
            layout="inline"
            surface="card"
            label={kpi.label}
            value={null}
            className={cn('px-3 py-2.5 sm:px-3.5 sm:py-3', idx === 0 && 'col-span-2 sm:col-span-1')}
            badge={
              <Badge variant={kpi.tone} className="font-mono text-sm">
                {kpi.value}
              </Badge>
            }
          />
        ))}
      </div>

      {/* Saved Filter Views Bar (GKit v0.10.0) */}
      <AppSavedViewsBar
        testId="review-saved-views-bar"
        barLabel={t.wave3.savedViewsBarLabel}
        builtInViews={builtInViews}
        activeViewId={savedViews.activeViewId}
        customViews={savedViews.customViews}
        onSelectBuiltIn={handleSelectBuiltInView}
        onSelectCustom={handleSelectCustomView}
        onSaveCustom={handleSaveCustomView}
        onDeleteCustom={(view) => savedViews.deleteView(view.id)}
        saveLabel={t.wave3.savedViewSave}
        savePlaceholder={t.wave3.savedViewPlaceholder}
      />

      {/* High-Density Paginated Batch Review Data Table */}
      <AssetDataTable
        workspaceSlug={slug}
        tableId="review-inbox-table"
        rows={tableRows}
        loading={reviewsQuery.isLoading}
        showDomainFilter
        serverMode={serverMode}
        onUpdateRow={handleUpdateRow}
        onBatchUpdate={handleBatchUpdate}
        onOpenRow={handleOpenRow}
        onCopySuccess={handleCopySuccess}
      />

      {/* Recent Delivery Links (Opens in Workbench Tab) */}
      <ReviewDeliveriesCard workspaceSlug={slug} deliveries={deliveries} />

      <ReviewPackModal workspaceSlug={slug} open={packModalOpen} onOpenChange={setPackModalOpen} />
    </AppResponsivePage>
  )
}
