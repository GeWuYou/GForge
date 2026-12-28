import { useMemo, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  CheckCircle2,
  Clapperboard,
  Copy,
  ExternalLink,
  Film,
  Inbox,
  Layers,
  Link2,
  Palette,
  ScanFace,
  Volume2,
  XCircle,
} from 'lucide-react'
import {
  listDeliveries,
  listWorkspaceReviews,
  saveAssetFeedback,
  type AssetDomain,
  type FeedbackStatus,
  type ReviewItem,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AppScrollArea } from '@/components/AppScrollArea'
import { AppSelect } from '@/components/AppSelect'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'

const DOMAIN_FILTERS: readonly ('all' | AssetDomain)[] = [
  'all',
  'palette',
  'uichrome',
  'sprite',
  'audio',
  'portrait',
  'mediaqa',
]
const STATUS_FILTERS: readonly ('all' | FeedbackStatus)[] = [
  'all',
  'pending',
  'revise',
  'approved',
  'dropped',
]
const FEEDBACK_STATUSES: readonly FeedbackStatus[] = ['pending', 'approved', 'revise', 'dropped']

function buildLabHref(slug: string, item: ReviewItem): string {
  const s = encodeURIComponent(slug)
  const id = encodeURIComponent(item.targetId)
  if (item.domain === 'uichrome') return `/w/${s}/ui-chrome/${id}`
  if (item.domain === 'sprite') return `/w/${s}/sprites/${id}`
  if (item.domain === 'audio') return `/w/${s}/audio/${id}`
  if (item.domain === 'portrait') return `/w/${s}/portraits/${id}`
  if (item.domain === 'mediaqa') return `/w/${s}/media-qa/${id}`
  return `/w/${s}/palette/${id}`
}

function DomainIcon({ domain }: { domain: AssetDomain }) {
  if (domain === 'uichrome') return <Layers className="h-3.5 w-3.5" />
  if (domain === 'sprite') return <Film className="h-3.5 w-3.5" />
  if (domain === 'audio') return <Volume2 className="h-3.5 w-3.5" />
  if (domain === 'portrait') return <ScanFace className="h-3.5 w-3.5" />
  if (domain === 'mediaqa') return <Clapperboard className="h-3.5 w-3.5" />
  return <Palette className="h-3.5 w-3.5" />
}

export function ReviewInboxPage() {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)
  const { slug = '' } = useParams<{ slug: string }>()

  const [domainFilter, setDomainFilter] = useState<'all' | AssetDomain>('all')
  const [statusFilter, setStatusFilter] = useState<'all' | FeedbackStatus>('all')
  const [copiedId, setCopiedId] = useState<string | null>(null)

  const allReviewsQuery = useQuery({
    queryKey: ['reviews', slug],
    queryFn: ({ signal }) => listWorkspaceReviews(slug, undefined, signal),
    enabled: Boolean(slug),
  })

  const filteredReviewsQuery = useQuery({
    queryKey: ['reviews', slug, domainFilter, statusFilter],
    queryFn: ({ signal }) =>
      listWorkspaceReviews(
        slug,
        {
          domain: domainFilter === 'all' ? undefined : domainFilter,
          status: statusFilter === 'all' ? undefined : statusFilter,
        },
        signal,
      ),
    enabled: Boolean(slug),
  })

  const deliveriesQuery = useQuery({
    queryKey: ['deliveries', slug],
    queryFn: ({ signal }) => listDeliveries({ workspace: slug, limit: 20 }, signal),
    enabled: Boolean(slug),
  })

  const updateStatusMutation = useMutation({
    mutationFn: ({ item, status }: { item: ReviewItem; status: FeedbackStatus }) =>
      saveAssetFeedback(slug, item.domain, item.targetId, {
        status,
        notes: item.notes,
      }),
    onSuccess: () => {
      showToast('success', t.reviews.statusUpdatedToast)
      void queryClient.invalidateQueries({ queryKey: ['reviews', slug] })
      void queryClient.invalidateQueries({ queryKey: ['palettes', slug] })
      void queryClient.invalidateQueries({ queryKey: ['ui-chromes', slug] })
      void queryClient.invalidateQueries({ queryKey: ['sprites', slug] })
      void queryClient.invalidateQueries({ queryKey: ['audio-packs', slug] })
      void queryClient.invalidateQueries({ queryKey: ['portraits', slug] })
      void queryClient.invalidateQueries({ queryKey: ['media-qa', slug] })
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const allReviews = useMemo(
    () => allReviewsQuery.data?.reviews ?? [],
    [allReviewsQuery.data?.reviews],
  )
  const visibleReviews = filteredReviewsQuery.data?.reviews ?? []
  const deliveries = deliveriesQuery.data?.deliveries ?? []

  const kpis = useMemo(() => {
    let pending = 0
    let revise = 0
    let approved = 0
    let auditFail = 0
    for (const item of allReviews) {
      if (item.status === 'pending') pending++
      else if (item.status === 'revise') revise++
      else if (item.status === 'approved') approved++
      if (!item.auditPassed) auditFail++
    }
    return { total: allReviews.length, pending, revise, approved, auditFail }
  }, [allReviews])

  const handleCopyUrl = async (id: string, url: string) => {
    try {
      await navigator.clipboard.writeText(url)
      setCopiedId(id)
      setTimeout(() => setCopiedId((prev) => (prev === id ? null : prev)), 1800)
    } catch {
      showToast('error', t.app.unknownError)
    }
  }

  return (
    <AppScrollArea className="h-full w-full bg-[var(--app-bg)]">
      <div className="mx-auto max-w-6xl space-y-5 p-4 sm:p-6">
        <div className="space-y-1">
          <div className="flex items-center gap-2">
            <Inbox className="h-5 w-5 text-[var(--app-primary)]" />
            <h1 className="text-lg font-semibold text-[var(--app-fg)]">{t.reviews.title}</h1>
          </div>
          <p className="text-xs text-[var(--app-fg-muted)]">{t.reviews.subtitle}</p>
        </div>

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

        {/* Filter Pills */}
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface)] p-3">
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="mr-1 text-xs font-medium text-[var(--app-fg-muted)]">
              {t.reviews.filterDomain}:
            </span>
            {DOMAIN_FILTERS.map((dom) => (
              <button
                key={dom}
                type="button"
                aria-pressed={domainFilter === dom}
                onClick={() => setDomainFilter(dom)}
                className={cn(
                  'cursor-pointer rounded-full border px-2.5 py-1 text-xs font-medium transition-colors',
                  domainFilter === dom
                    ? 'border-[var(--app-primary)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                    : 'border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[var(--app-fg-muted)] hover:text-[var(--app-fg)]',
                )}
              >
                {dom === 'all' ? t.reviews.allDomains : t.reviews.domains[dom]}
              </button>
            ))}
          </div>

          <div className="flex flex-wrap items-center gap-1.5">
            <span className="mr-1 text-xs font-medium text-[var(--app-fg-muted)]">
              {t.reviews.filterStatus}:
            </span>
            {STATUS_FILTERS.map((st) => (
              <button
                key={st}
                type="button"
                aria-pressed={statusFilter === st}
                onClick={() => setStatusFilter(st)}
                className={cn(
                  'cursor-pointer rounded-full border px-2.5 py-1 text-xs font-medium transition-colors',
                  statusFilter === st
                    ? 'border-[var(--app-primary)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                    : 'border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[var(--app-fg-muted)] hover:text-[var(--app-fg)]',
                )}
              >
                {st === 'all' ? t.reviews.allStatuses : t.palette.feedbackStatuses[st]}
              </button>
            ))}
          </div>
        </div>

        {/* Review Queue Rows */}
        <AppCard>
          <AppCardContent className="divide-y divide-[var(--app-border)] p-0">
            {filteredReviewsQuery.isLoading ? (
              <div className="py-10 text-center text-sm text-[var(--app-fg-muted)]">
                {t.app.loading}
              </div>
            ) : visibleReviews.length === 0 ? (
              <div className="py-10 text-center text-sm text-[var(--app-fg-muted)]">
                {t.reviews.noReviews}
              </div>
            ) : (
              visibleReviews.map((item) => (
                <div
                  key={`${item.domain}:${item.targetId}`}
                  className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between"
                >
                  <div className="min-w-0 flex-1 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="truncate text-sm font-semibold text-[var(--app-fg)]">
                        {item.name}
                      </span>
                      <AppBadge tone="primary">
                        <DomainIcon domain={item.domain} />
                        <span>{t.reviews.domains[item.domain]}</span>
                      </AppBadge>
                      <AppBadge tone={item.auditPassed ? 'success' : 'danger'}>
                        {item.auditPassed ? (
                          <CheckCircle2 className="h-3 w-3" />
                        ) : (
                          <XCircle className="h-3 w-3" />
                        )}
                        <span>
                          {item.auditPassed
                            ? t.reviews.auditPass
                            : `${item.failCount} ${t.reviews.auditFail}`}
                        </span>
                      </AppBadge>
                    </div>
                    <div className="truncate font-mono text-[11px] text-[var(--app-fg-faint)]">
                      {item.targetId}
                    </div>
                    {item.notes ? (
                      <p className="line-clamp-2 text-xs text-[var(--app-fg-muted)]">
                        {item.notes}
                      </p>
                    ) : null}
                  </div>

                  <div className="flex shrink-0 flex-wrap items-center gap-2">
                    <div className="w-32">
                      <AppSelect
                        value={item.status}
                        onValueChange={(next) =>
                          updateStatusMutation.mutate({
                            item,
                            status: next as FeedbackStatus,
                          })
                        }
                        ariaLabel={`${t.palette.feedbackStatus} ${item.name}`}
                        className="w-full"
                        options={FEEDBACK_STATUSES.map((status) => ({
                          value: status,
                          label: t.palette.feedbackStatuses[status],
                        }))}
                      />
                    </div>
                    <AppButton variant="soft" size="sm" asChild>
                      <Link to={buildLabHref(slug, item)}>
                        <ExternalLink className="h-3.5 w-3.5" />
                        {t.reviews.openInLab}
                      </Link>
                    </AppButton>
                  </div>
                </div>
              ))
            )}
          </AppCardContent>
        </AppCard>

        {/* Recent Delivery Links */}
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
                    <AppButton size="sm" variant="soft" asChild>
                      <a href={del.studioUrl} target="_blank" rel="noreferrer">
                        <ExternalLink className="h-3.5 w-3.5" />
                        {t.doctor.deliveryOpen}
                      </a>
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
