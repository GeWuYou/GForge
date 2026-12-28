import { useMemo, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Copy, ExternalLink, Inbox, Link2 } from 'lucide-react'
import {
  batchSaveAssetFeedback,
  getWorkspaceReviewSummary,
  listDeliveries,
  listStagedBatches,
  listWorkspaceReviews,
  saveAssetFeedback,
  type FeedbackStatus,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { useTabStore } from '@/app/tabStore'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AppScrollArea } from '@/components/AppScrollArea'
import { QueryErrorBanner } from '@/components/ErrorBoundary'
import { AssetDataTable } from '@/components/table/AssetDataTable'
import {
  reviewItemsToRows,
  stagedBatchesToRows,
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

  const summaryQuery = useQuery({
    queryKey: ['review-summary', slug],
    queryFn: ({ signal }) => getWorkspaceReviewSummary(slug, undefined, signal),
    enabled: Boolean(slug),
  })

  const reviewsQuery = useQuery({
    queryKey: ['reviews', slug],
    queryFn: ({ signal }) => listWorkspaceReviews(slug, undefined, signal),
    enabled: Boolean(slug),
  })

  const stagedQuery = useQuery({
    queryKey: ['staged', slug],
    queryFn: ({ signal }) => listStagedBatches(slug, { limit: 30 }, signal),
    enabled: Boolean(slug),
  })

  const deliveriesQuery = useQuery({
    queryKey: ['deliveries', slug],
    queryFn: ({ signal }) => listDeliveries({ workspace: slug, limit: 20 }, signal),
    enabled: Boolean(slug),
  })

  const invalidateAll = () => {
    void queryClient.invalidateQueries({ queryKey: ['reviews', slug] })
    void queryClient.invalidateQueries({ queryKey: ['review-summary', slug] })
    void queryClient.invalidateQueries({ queryKey: ['observed', slug] })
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

  const tableRows = useMemo(() => {
    const revRows = reviewItemsToRows(slug, reviewsQuery.data?.reviews ?? [])
    const existing = new Set(revRows.map((r) => r.rowKey))
    const stagedRows = stagedBatchesToRows(slug, stagedQuery.data?.batches ?? []).filter(
      (r) => !existing.has(r.rowKey),
    )
    return [...revRows, ...stagedRows]
  }, [slug, reviewsQuery.data?.reviews, stagedQuery.data?.batches])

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

  const handleOpenRow = (row: AssetTableRow) => {
    const href = row.labHref || `/w/${encodeURIComponent(slug)}/reviews`
    openTab({ path: href, title: row.name, workspaceSlug: slug, domain: row.domain })
    navigate(href)
  }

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

        {/* High-Density Batch Review Data Table */}
        <AssetDataTable
          workspaceSlug={slug}
          rows={tableRows}
          loading={reviewsQuery.isLoading}
          showDomainFilter
          onUpdateRow={(row, status, notes) => updateRowMutation.mutate({ row, status, notes })}
          onBatchUpdate={(rows, status) => batchMutation.mutate({ rows, status })}
          onOpenRow={handleOpenRow}
          onCopySuccess={(msg) => showToast('success', msg)}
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
