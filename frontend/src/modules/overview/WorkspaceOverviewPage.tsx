import { useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery } from '@tanstack/react-query'
import {
  AppResponsivePage,
  AppStatCard,
  CardGalleryGrid,
  EmptyState,
  PageHeader,
  ViewModeToggle,
  type ViewMode,
} from '@gewuyou/gkit-ui'
import { getMediaBackdropStyle } from '@gewuyou/gkit-ui/media'
import {
  AlertTriangle,
  BookOpen,
  Clapperboard,
  FileCheck2,
  Film,
  Grid3x3,
  Inbox,
  Layers,
  Palette,
  Play,
  ScanFace,
  Type,
  Volume2,
} from 'lucide-react'
import {
  getWorkspaceContext,
  getWorkspaceGraph,
  listWorkspaceReviews,
  runWorkspaceCi,
  runWorkspaceGc,
  type WorkspaceCiReport,
  type WorkspaceGcResult,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { QueryErrorBanner } from '@/components/ErrorBoundary'
import { buildLabHrefForRow } from '@/components/table/tableUtils'
import { useI18n } from '@/locales'
import { WorkspaceHealthCards } from './WorkspaceHealthCards'

export function WorkspaceOverviewPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const { slug = '' } = useParams<{ slug: string }>()
  const showToast = useAppStore((s) => s.showToast)
  const setContextDrawer = useAppStore((s) => s.setContextDrawer)

  const [ciReport, setCiReport] = useState<WorkspaceCiReport | null>(null)
  const [gcResult, setGcResult] = useState<WorkspaceGcResult | null>(null)
  const [galleryMode, setGalleryMode] = useState<ViewMode>('grid')
  const [tileWidth, setTileWidth] = useState(220)

  const contextQuery = useQuery({
    queryKey: ['workspace-context', slug],
    queryFn: ({ signal }) => getWorkspaceContext(slug, undefined, signal),
    enabled: Boolean(slug),
  })

  const graphQuery = useQuery({
    queryKey: ['workspace-graph', slug],
    queryFn: ({ signal }) => getWorkspaceGraph(slug, signal),
    enabled: Boolean(slug),
    retry: false,
  })

  const galleryQuery = useQuery({
    queryKey: ['reviews', slug, 'overview-gallery'],
    queryFn: ({ signal }) => listWorkspaceReviews(slug, { pageSize: 36 }, signal),
    enabled: Boolean(slug),
  })

  const ciMutation = useMutation({
    mutationFn: () => runWorkspaceCi(slug, { checkProvenance: true, checkCrossDomain: true }),
    onSuccess: (report) => {
      setCiReport(report)
      showToast(
        report.passed ? 'success' : 'warning',
        report.passed ? t.p1.ciPassed : t.p1.ciFailed,
      )
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const gcMutation = useMutation({
    mutationFn: (dryRun: boolean) => runWorkspaceGc(slug, { dryRun }),
    onSuccess: (res) => {
      setGcResult(res)
      showToast(
        'info',
        `${t.p1.gcReclaimed}: ${(res.reclaimedBytes / 1024).toFixed(1)} KB (${res.orphanBlobs})`,
      )
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const ctx = contextQuery.data
  const graph = graphQuery.data
  const galleryItems = galleryQuery.data?.reviews ?? []
  const encoded = encodeURIComponent(slug)

  const labCards = [
    {
      id: 'palette',
      label: t.nav.palette,
      icon: Palette,
      to: `/w/${encoded}/palette`,
      count: ctx?.countsByDomain?.palette ?? 0,
    },
    {
      id: 'uichrome',
      label: t.nav.uiChrome,
      icon: Layers,
      to: `/w/${encoded}/ui-chrome`,
      count: ctx?.countsByDomain?.uichrome ?? 0,
    },
    {
      id: 'sprites',
      label: t.nav.sprites,
      icon: Film,
      to: `/w/${encoded}/sprites`,
      count: ctx?.countsByDomain?.sprite ?? 0,
    },
    {
      id: 'audio',
      label: t.nav.audio,
      icon: Volume2,
      to: `/w/${encoded}/audio`,
      count: ctx?.countsByDomain?.audio ?? 0,
    },
    {
      id: 'portraits',
      label: t.nav.portraits,
      icon: ScanFace,
      to: `/w/${encoded}/portraits`,
      count: ctx?.countsByDomain?.portrait ?? 0,
    },
    {
      id: 'mediaqa',
      label: t.nav.mediaQa,
      icon: Clapperboard,
      to: `/w/${encoded}/media-qa`,
      count: ctx?.countsByDomain?.mediaqa ?? 0,
    },
    {
      id: 'tilesets',
      label: t.p2.navTilesets,
      icon: Grid3x3,
      to: `/w/${encoded}/tilesets`,
      count: ctx?.countsByDomain?.tileset ?? 0,
    },
    {
      id: 'typography',
      label: t.p2.navTypography,
      icon: Type,
      to: `/w/${encoded}/typography`,
      count: ctx?.countsByDomain?.typography ?? 0,
    },
    {
      id: 'reviews',
      label: t.nav.reviews,
      icon: Inbox,
      to: `/w/${encoded}/reviews`,
      count: ctx?.reviewSummary?.total ?? 0,
    },
  ]

  return (
    <AppResponsivePage
      measure="wide"
      header={
        <PageHeader
          title={ctx ? `${ctx.name} · ${t.p1.overviewTitle}` : t.p1.overviewTitle}
          description={t.p1.overviewSubtitle}
        />
      }
      actions={
        <div className="flex flex-wrap items-center gap-2">
          <AppButton size="sm" variant="secondary" onClick={() => setContextDrawer('styleBible')}>
            <BookOpen className="h-3.5 w-3.5" />
            {t.p1.contextStyleBible}
          </AppButton>
          <AppButton size="sm" variant="secondary" onClick={() => setContextDrawer('provenance')}>
            <FileCheck2 className="h-3.5 w-3.5" />
            {t.p1.contextProvenance}
          </AppButton>
          {(ctx?.warnings?.length ?? 0) > 0 ? (
            <AppButton size="sm" variant="secondary" onClick={() => setContextDrawer('warnings')}>
              <AlertTriangle className="h-3.5 w-3.5 text-[var(--app-warning)]" />
              {t.p1.contextWarnings} ({ctx?.warnings?.length})
            </AppButton>
          ) : null}
          <AppButton
            size="sm"
            variant="primary"
            disabled={ciMutation.isPending}
            onClick={() => ciMutation.mutate()}
          >
            <Play className="h-3.5 w-3.5" />
            {ciMutation.isPending ? t.p1.ciRunning : t.p1.ciRun}
          </AppButton>
        </div>
      }
    >
      {contextQuery.isError ? (
        <QueryErrorBanner
          error={contextQuery.error}
          title={t.errorBoundary.queryFailed}
          retryLabel={t.errorBoundary.queryRetry}
          onRetry={() => void contextQuery.refetch()}
        />
      ) : null}

      {/* Summary KPIs */}
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        <AppStatCard label={t.reviews.kpiTotal} value={ctx?.reviewSummary?.total ?? 0} mono />
        <AppStatCard
          label={t.reviews.kpiPending}
          value={(ctx?.reviewSummary?.pending ?? 0) + (ctx?.reviewSummary?.revise ?? 0)}
          mono
        />
        <AppStatCard
          label={t.reviews.kpiAuditFail}
          value={ctx?.reviewSummary?.failedGates ?? 0}
          mono
        />
        <AppStatCard label={t.p1.graphBroken} value={graph?.stats.brokenCount ?? 0} mono />
      </div>

      {/* Quick Studio Lab Cards */}
      <AppCard>
        <AppCardHeader>
          <AppCardTitle as="h2">{t.p1.quickLabsTitle}</AppCardTitle>
          {ctx?.branch ? (
            <AppBadge tone="info" className="font-mono">
              {ctx.engine} · {ctx.branch}
            </AppBadge>
          ) : null}
        </AppCardHeader>
        <AppCardContent>
          <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-7">
            {labCards.map((lab) => {
              const Icon = lab.icon
              return (
                <Link
                  key={lab.id}
                  to={lab.to}
                  className="flex flex-col justify-between gap-2 rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3 no-underline transition-colors hover:border-[var(--app-primary-border)] hover:bg-[var(--app-surface-hover)]"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]">
                      <Icon className="h-4 w-4" />
                    </span>
                    <AppBadge tone="neutral" className="font-mono">
                      {lab.count}
                    </AppBadge>
                  </div>
                  <span className="truncate text-xs font-semibold text-[var(--app-fg)]">
                    {lab.label}
                  </span>
                </Link>
              )
            })}
          </div>
        </AppCardContent>
      </AppCard>

      <WorkspaceHealthCards
        ciReport={ciReport}
        ciPending={ciMutation.isPending}
        onRunCi={() => ciMutation.mutate()}
        graph={graph}
        graphFetching={graphQuery.isFetching}
        onRefreshGraph={() => void graphQuery.refetch()}
        gcResult={gcResult}
        gcPending={gcMutation.isPending}
        onRunGc={(dryRun) => gcMutation.mutate(dryRun)}
      />

      {/* Contact-Sheet Asset Gallery */}
      <AppCard>
        <AppCardHeader className="flex-wrap">
          <AppCardTitle as="h2">{t.p1.galleryTitle}</AppCardTitle>
          <ViewModeToggle
            value={galleryMode}
            onValueChange={setGalleryMode}
            modes={['grid', 'table']}
            labels={{ grid: t.p1.viewGrid, table: t.p1.viewTable }}
          />
        </AppCardHeader>
        <AppCardContent>
          {galleryMode === 'table' ? (
            <div className="divide-y divide-[var(--app-border)] rounded-lg border border-[var(--app-border)]">
              {galleryItems.length === 0 ? (
                <div className="p-6">
                  <EmptyState minimal title={t.table.emptyFiltered} />
                </div>
              ) : (
                galleryItems.map((item) => {
                  const href =
                    item.studioPath || buildLabHrefForRow(slug, item.domain, item.targetId)
                  return (
                    <button
                      key={`${item.domain}:${item.targetId}`}
                      type="button"
                      data-action-layout="block"
                      onClick={() => navigate(href)}
                      className="flex w-full cursor-pointer items-center justify-between gap-3 px-3 py-2 text-left text-xs hover:bg-[var(--app-surface-hover)]"
                    >
                      <span className="min-w-0 flex-1 truncate font-medium text-[var(--app-fg)]">
                        {item.name}
                      </span>
                      <div className="flex shrink-0 items-center gap-1.5">
                        <AppBadge tone="info">{item.domain}</AppBadge>
                        <AppBadge tone={item.auditPassed ? 'success' : 'danger'}>
                          {item.auditPassed ? 'PASS' : 'FAIL'}
                        </AppBadge>
                      </div>
                    </button>
                  )
                })
              )}
            </div>
          ) : (
            <CardGalleryGrid
              items={galleryItems}
              getItemKey={(item) => `${item.domain}:${item.targetId}`}
              loading={galleryQuery.isLoading}
              tileWidth={tileWidth}
              onTileWidthChange={setTileWidth}
              showSizeSlider
              emptyTitle={t.table.emptyFiltered}
              renderItem={(item) => {
                const href = item.studioPath || buildLabHrefForRow(slug, item.domain, item.targetId)
                return (
                  <button
                    type="button"
                    data-action-layout="tile"
                    onClick={() => navigate(href)}
                    className="group flex w-full cursor-pointer flex-col overflow-hidden rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)] text-left transition-colors hover:border-[var(--app-primary-border)]"
                  >
                    <div
                      className="flex h-32 w-full items-center justify-center overflow-hidden p-2"
                      style={getMediaBackdropStyle('checker')}
                    >
                      {item.previewUrl && !item.mimeType?.startsWith('audio/') ? (
                        <img
                          src={item.previewUrl}
                          alt={item.name}
                          className="max-h-full max-w-full object-contain [image-rendering:pixelated]"
                        />
                      ) : (
                        <span className="font-mono text-[11px] uppercase text-[var(--app-fg-muted)]">
                          {item.domain}
                        </span>
                      )}
                    </div>
                    <div className="space-y-1 p-2.5">
                      <div className="truncate text-xs font-semibold text-[var(--app-fg)]">
                        {item.name}
                      </div>
                      <div className="flex items-center justify-between gap-1.5">
                        <AppBadge tone="neutral">{item.domain}</AppBadge>
                        <AppBadge tone={item.auditPassed ? 'success' : 'danger'}>
                          {item.auditPassed ? 'PASS' : 'FAIL'}
                        </AppBadge>
                      </div>
                    </div>
                  </button>
                )
              }}
            />
          )}
        </AppCardContent>
      </AppCard>
    </AppResponsivePage>
  )
}
