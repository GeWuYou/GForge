import { formatApiError } from '@/api/formatError'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AppErrorFeedback,
  AppResponsivePage,
  AppStatCard,
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  cn,
  EmptyState,
  PageHeader,
  Tooltip,
  useCopyWithFeedback,
  usePageBounds,
} from '@gewuyou/gkit-ui'
import { Check, Copy, ExternalLink, Link2, Package } from 'lucide-react'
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
  const { copiedKey, copy } = useCopyWithFeedback()
  const [query, setQuery] = useState<AssetTableQueryState>(() => createInitialTableQuery())
  const [packModalOpen, setPackModalOpen] = useState(false)

  useEffect(() => {
    setQuery(createInitialTableQuery())
    setPackModalOpen(false)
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
    const ok = await copy(url, id)
    if (ok) showToast('success', t.app.copied)
    else showToast('error', t.app.unknownError)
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
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Link2 className="h-4 w-4 text-[var(--app-primary)]" />
            <CardTitle as="h2">{t.reviews.recentDeliveriesTitle}</CardTitle>
          </div>
          <Badge variant="neutral">{deliveries.length}</Badge>
        </CardHeader>
        <CardContent className="space-y-2">
          {deliveries.length === 0 ? (
            <EmptyState minimal title={t.reviews.noDeliveries} />
          ) : (
            deliveries.map((del) => (
              <div
                key={del.id}
                className="flex flex-col gap-2 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3 sm:flex-row sm:items-center sm:justify-between"
              >
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="truncate text-xs font-semibold text-[var(--app-fg)]">
                      {del.title}
                    </span>
                    <Badge variant="info">
                      {(t.reviews.domains as Record<string, string | undefined>)[del.domain] ??
                        del.domain}
                    </Badge>
                  </div>
                  <div className="truncate font-mono text-[11px] text-[var(--app-fg-muted)]">
                    {del.studioUrl}
                  </div>
                </div>
                <div className="flex shrink-0 items-center gap-1.5">
                  <Button
                    size="sm"
                    variant="secondary"
                    onClick={() => void handleCopyUrl(del.id, del.studioUrl)}
                  >
                    {copiedKey === del.id ? (
                      <Check className="h-3.5 w-3.5 text-[var(--app-success)]" />
                    ) : (
                      <Copy className="h-3.5 w-3.5" />
                    )}
                    {copiedKey === del.id ? t.app.copied : t.doctor.deliveryCopy}
                  </Button>
                  <Button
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
                  </Button>
                </div>
              </div>
            ))
          )}
        </CardContent>
      </Card>

      <ReviewPackModal workspaceSlug={slug} open={packModalOpen} onOpenChange={setPackModalOpen} />
    </AppResponsivePage>
  )
}
