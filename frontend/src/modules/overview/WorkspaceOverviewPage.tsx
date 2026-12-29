import { formatApiError } from '@/api/formatError'
import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery } from '@tanstack/react-query'
import {
  AppErrorFeedback,
  AppResponsivePage,
  AppStatCard,
  Badge,
  Button,
  Card,
  CardContent,
  CardGalleryGrid,
  CardHeader,
  CardTitle,
  EmptyState,
  PageHeader,
  type ViewMode,
  ViewModeToggle,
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
  Package,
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
import { StorageStatusCard } from '@/components/StorageStatusCard'
import { ReviewPackModal } from '@/components/review/ReviewPackModal'
import { buildLabHrefForRow } from '@/components/table/tableUtils'
import { useI18n } from '@/locales'
import { WorkspaceHealthCards } from './WorkspaceHealthCards'
import { WorkspaceWave3Cards } from './WorkspaceWave3Cards'

export function WorkspaceOverviewPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const { slug = '' } = useParams<{ slug: string }>()
  const showToast = useAppStore((s) => s.showToast)
  const setContextDrawer = useAppStore((s) => s.setContextDrawer)

  const [ciReport, setCiReport] = useState<WorkspaceCiReport | null>(null)
  const [gcResult, setGcResult] = useState<WorkspaceGcResult | null>(null)
  const [packModalOpen, setPackModalOpen] = useState(false)
  const [galleryMode, setGalleryMode] = useState<ViewMode>('grid')
  const [tileWidth, setTileWidth] = useState(220)

  useEffect(() => {
    setCiReport(null)
    setGcResult(null)
    setPackModalOpen(false)
  }, [slug])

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
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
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
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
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
          <Button size="sm" variant="secondary" onClick={() => setPackModalOpen(true)}>
            <Package className="h-3.5 w-3.5" />
            {t.p2.packButton}
          </Button>
          <Button size="sm" variant="secondary" onClick={() => setContextDrawer('styleBible')}>
            <BookOpen className="h-3.5 w-3.5" />
            {t.p1.contextStyleBible}
          </Button>
          <Button size="sm" variant="secondary" onClick={() => setContextDrawer('provenance')}>
            <FileCheck2 className="h-3.5 w-3.5" />
            {t.p1.contextProvenance}
          </Button>
          {(ctx?.warnings?.length ?? 0) > 0 ? (
            <Button size="sm" variant="secondary" onClick={() => setContextDrawer('warnings')}>
              <AlertTriangle className="h-3.5 w-3.5 text-[var(--app-warning)]" />
              {t.p1.contextWarnings} ({ctx?.warnings?.length})
            </Button>
          ) : null}
          <Button
            size="sm"
            variant="default"
            disabled={ciMutation.isPending}
            onClick={() => ciMutation.mutate()}
          >
            <Play className="h-3.5 w-3.5" />
            {ciMutation.isPending ? t.p1.ciRunning : t.p1.ciRun}
          </Button>
        </div>
      }
    >
      {contextQuery.isError ? (
        <AppErrorFeedback
          tone="error"
          title={t.errorBoundary.queryFailed}
          message={formatApiError(contextQuery.error, t.errorBoundary.queryFailed)}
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
      <Card>
        <CardHeader>
          <CardTitle as="h2">{t.p1.quickLabsTitle}</CardTitle>
          {ctx?.branch ? (
            <Badge variant="info" className="font-mono">
              {ctx.engine} · {ctx.branch}
            </Badge>
          ) : null}
        </CardHeader>
        <CardContent>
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
                    <Badge variant="neutral" className="font-mono">
                      {lab.count}
                    </Badge>
                  </div>
                  <span className="truncate text-xs font-semibold text-[var(--app-fg)]">
                    {lab.label}
                  </span>
                </Link>
              )
            })}
          </div>
        </CardContent>
      </Card>

      <StorageStatusCard
        reviewStoreUri={ctx?.reviewStoreUri}
        previewStoreUri={ctx?.previewStoreUri}
      />

      <WorkspaceHealthCards
        workspaceSlug={slug}
        onNavigate={(href) => navigate(href)}
        ciReport={ciReport}
        ciPending={ciMutation.isPending}
        onRunCi={() => ciMutation.mutate()}
        graph={graph}
        graphError={graphQuery.isError ? graphQuery.error : undefined}
        graphFetching={graphQuery.isFetching}
        onRefreshGraph={() => void graphQuery.refetch()}
        gcResult={gcResult}
        gcPending={gcMutation.isPending}
        onRunGc={(dryRun) => gcMutation.mutate(dryRun)}
      />

      <WorkspaceWave3Cards workspaceSlug={slug} />

      {/* Contact-Sheet Asset Gallery */}
      <Card>
        <CardHeader className="flex-wrap">
          <CardTitle as="h2">{t.p1.galleryTitle}</CardTitle>
          <ViewModeToggle
            value={galleryMode}
            onValueChange={setGalleryMode}
            modes={['grid', 'table']}
            labels={{ grid: t.p1.viewGrid, table: t.p1.viewTable }}
          />
        </CardHeader>
        <CardContent>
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
                        <Badge variant="info">
                          {t.reviews.domains[item.domain] ?? item.domain}
                        </Badge>
                        <Badge variant={item.auditPassed ? 'success' : 'danger'}>
                          {item.auditPassed ? t.p1.statusPass : t.p1.statusFail}
                        </Badge>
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
                      {item.previewUrl &&
                      !item.mimeType?.startsWith('audio/') &&
                      !item.mimeType?.startsWith('video/') &&
                      !/\.(?:mp4|webm|mov)(?:$|\?)/i.test(item.previewUrl) ? (
                        <img
                          src={item.previewUrl}
                          alt={item.name}
                          loading="lazy"
                          className="max-h-full max-w-full object-contain [image-rendering:pixelated]"
                        />
                      ) : item.mimeType?.startsWith('video/') ||
                        /\.(?:mp4|webm|mov)(?:$|\?)/i.test(item.previewUrl ?? '') ? (
                        <div className="flex flex-col items-center gap-1 text-[var(--app-primary-text)]">
                          <Film className="h-6 w-6" />
                          <span className="font-mono text-[10px]">{t.p1.videoBadge}</span>
                        </div>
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
                        <Badge variant="neutral">
                          {t.reviews.domains[item.domain] ?? item.domain}
                        </Badge>
                        <Badge variant={item.auditPassed ? 'success' : 'danger'}>
                          {item.auditPassed ? t.p1.statusPass : t.p1.statusFail}
                        </Badge>
                      </div>
                    </div>
                  </button>
                )
              }}
            />
          )}
        </CardContent>
      </Card>

      <ReviewPackModal workspaceSlug={slug} open={packModalOpen} onOpenChange={setPackModalOpen} />
    </AppResponsivePage>
  )
}
