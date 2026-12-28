import { useCallback, useMemo, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { usePageBounds } from '@gewuyou/gkit-ui'
import { Copy, ExternalLink, Inbox, Link2 } from 'lucide-react'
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
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AppScrollArea } from '@/components/AppScrollArea'
import { QueryErrorBanner } from '@/components/ErrorBoundary'
import { AssetDataTable, type AssetTableServerMode } from '@/components/table/AssetDataTable'
import {
  createInitialTableQuery,
  mergeTableQuery,
  reviewItemsToRows,
  type AssetTableQueryState,
  type AssetTableRow,
} from '@/components/table/tableUtils'
import { useI18n } from '@/locales'

function extractRoutePath(studioUrl: string): string {
  try {
    const parsed = new URL(studioUrl)
    return parsed.pathname + parsed.search
  } catch {
    return studioUrl.startsWith('/') ? studioUrl : '/doctor'
  }
}

export function ReviewInboxPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)
  const openTab = useTabStore((s) => s.openTab)
  const { slug = '' } = useParams<{ slug: string }>()
  const [copiedId, setCopiedId] = useState<string | null>(null)
  const [query, setQuery] = useState<AssetTableQueryState>(() => createInitialTableQuery())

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

  const reviewsQuery = useQuery({
    queryKey: [
      'reviews',
      slug,
      query.domainFilter,
      query.search,
      query.preset,
      query.sortKey,
      query.page,
      query.pageSize,
    ],
    queryFn: ({ signal }) =>
      listWorkspaceReviews(
        slug,
        {
          domain: query.domainFilter === 'all' ? undefined : query.domainFilter,
          q: query.search.trim() || undefined,
          preset: query.preset,
          sort: query.sortKey,
          page: query.page,
          pageSize: query.pageSize,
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
      invalidateAll()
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
      invalidateAll()
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  // Backend /reviews already aggregates managed + observed + staged reviews.
  const tableRows = useMemo(
    () => reviewItemsToRows(slug, reviewsQuery.data?.reviews ?? []),
    [slug, reviewsQuery.data?.reviews],
  )

  const handleQueryChange = useCallback((patch: Partial<AssetTableQueryState>) => {
    setQuery((prev) => mergeTableQuery(prev, patch))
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

  const deliveries = deliveriesQuery.data?.deliveries ?? []

  const handleCopyUrl = async (id: string, url: string) => {
    try {
      await navigator.clipboard.writeText(url)
      setCopiedId(id)
      setTimeout(() => setCopiedId((prev) => (prev === id ? null : prev)), 1800)
    } catch {
      showToast('error', t.app.unknownError)
    }
  }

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
    (row: AssetTableRow, status: FeedbackStatus, notes: string) =>
      updateRowMutation.mutate({ row, status, notes }),
    [updateRowMutation],
  )

  const handleBatchUpdate = useCallback(
    (rows: readonly AssetTableRow[], status: FeedbackStatus) =>
      batchMutation.mutate({ rows, status }),
    [batchMutation],
  )

  const handleCopySuccess = useCallback((msg: string) => showToast('success', msg), [showToast])

  return (
    <AppScrollArea className="h-full w-full bg-[var(--app-bg)]">
      <div className="mx-auto max-w-7xl space-y-5 p-4 sm:p-6">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <Inbox className="h-5 w-5 text-[var(--app-primary)]" />
              <h1 className="text-lg font-semibold text-[var(--app-fg)]">{t.reviews.title}</h1>
            </div>
            {summaryQuery.data?.storeUri ? (
              <AppBadge tone="neutral" className="font-mono text-[10px]">
                {summaryQuery.data.storeUri}
              </AppBadge>
            ) : null}
          </div>
          <p className="text-xs text-[var(--app-fg-muted)]">{t.reviews.subtitle}</p>
        </div>

        {reviewsQuery.isError ? (
          <QueryErrorBanner
            error={reviewsQuery.error}
            title={t.errorBoundary.queryFailed}
            retryLabel={t.errorBoundary.queryRetry}
            onRetry={() => void reviewsQuery.refetch()}
          />
        ) : null}

        {/* Summary KPI Strip */}
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-5">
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
          ].map((kpi) => (
            <AppCard key={kpi.label}>
              <AppCardContent className="flex items-center justify-between p-3.5">
                <span className="text-xs text-[var(--app-fg-muted)]">{kpi.label}</span>
                <AppBadge tone={kpi.tone} className="font-mono text-sm">
                  {kpi.value}
                </AppBadge>
              </AppCardContent>
            </AppCard>
          ))}
        </div>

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
        <AppCard>
          <AppCardHeader>
            <div className="flex items-center gap-2">
              <Link2 className="h-4 w-4 text-[var(--app-primary)]" />
              <AppCardTitle>{t.reviews.recentDeliveriesTitle}</AppCardTitle>
            </div>
            <AppBadge tone="neutral">{deliveries.length}</AppBadge>
          </AppCardHeader>
          <AppCardContent className="space-y-2">
            {deliveries.length === 0 ? (
              <p className="py-4 text-center text-xs text-[var(--app-fg-muted)]">
                {t.reviews.noDeliveries}
              </p>
            ) : (
              deliveries.map((del) => (
                <div
                  key={del.id}
                  className="flex flex-col gap-2 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3 sm:flex-row sm:items-center sm:justify-between"
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-2">
                      <span className="truncate text-xs font-semibold text-[var(--app-fg)]">
                        {del.title}
                      </span>
                      <AppBadge tone="info">{del.domain}</AppBadge>
                    </div>
                    <div className="truncate font-mono text-[11px] text-[var(--app-fg-muted)]">
                      {del.studioUrl}
                    </div>
                  </div>
                  <div className="flex shrink-0 items-center gap-1.5">
                    <AppButton
                      size="sm"
                      variant="secondary"
                      onClick={() => void handleCopyUrl(del.id, del.studioUrl)}
                    >
                      <Copy className="h-3.5 w-3.5" />
                      {copiedId === del.id ? t.app.copied : t.doctor.deliveryCopy}
                    </AppButton>
                    <AppButton
                      size="sm"
                      variant="soft"
                      onClick={() => {
                        const targetPath = extractRoutePath(del.studioUrl)
                        openTab({
                          path: targetPath,
                          title: del.title,
                          shortTitle: del.title,
                          workspaceSlug: slug,
                        })
                        navigate(targetPath)
                      }}
                    >
                      <ExternalLink className="h-3.5 w-3.5" />
                      {t.doctor.deliveryOpen}
                    </AppButton>
                  </div>
                </div>
              ))
            )}
          </AppCardContent>
        </AppCard>
      </div>
    </AppScrollArea>
  )
}
