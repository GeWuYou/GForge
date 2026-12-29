import { useMemo, useState } from 'react'
import {
  AppErrorFeedback,
  AppScrollArea,
  AppSegmentedControl,
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  ConfirmDialog,
  EmptyState,
  Input,
} from '@gewuyou/gkit-ui'
import {
  ArrowRight,
  CheckCircle2,
  ExternalLink,
  GitFork,
  Play,
  RefreshCw,
  ShieldCheck,
  Trash2,
  XCircle,
} from 'lucide-react'
import type {
  AssetDomain,
  AssetGraphNode,
  AssetGraphReport,
  WorkspaceCiReport,
  WorkspaceGcResult,
} from '@/api/client'
import { formatApiError } from '@/api/formatError'
import { buildLabHrefForRow } from '@/components/table/tableUtils'
import { useI18n } from '@/locales'

const VALID_DOMAINS = new Set<AssetDomain>([
  'palette',
  'uichrome',
  'sprite',
  'audio',
  'portrait',
  'mediaqa',
  'tileset',
  'typography',
])

const NON_LAB_KINDS = new Set(['export', 'sample', 'media', 'aseprite', 'provenance'])

export function resolveNodeHref(workspaceSlug: string, node: AssetGraphNode): string | null {
  if (!workspaceSlug || !node.id) return null
  if (NON_LAB_KINDS.has(node.kind)) return null

  const colonIdx = node.id.indexOf(':')
  if (colonIdx <= 0) return null
  const prefix = node.id.slice(0, colonIdx)
  const rest = node.id.slice(colonIdx + 1)
  if (!rest) return null

  const encodedSlug = encodeURIComponent(workspaceSlug)

  if (prefix === 'vfx' || prefix === 'trailer') {
    return `/w/${encodedSlug}/media-qa/${prefix}/${encodeURIComponent(rest)}`
  }

  if (prefix === 'recipe') {
    return `/w/${encodedSlug}/pipeline/${encodeURIComponent(rest)}`
  }

  if (prefix === 'audio_cue') {
    const slashIdx = rest.indexOf('/')
    const packId = slashIdx > 0 ? rest.slice(0, slashIdx) : rest
    return packId ? buildLabHrefForRow(workspaceSlug, 'audio', packId) : null
  }

  if (prefix === 'observed') {
    const domColon = rest.indexOf(':')
    if (domColon <= 0) return null
    const obsDomain = rest.slice(0, domColon)
    const canonicalId = rest.slice(domColon + 1)
    if (!canonicalId || !VALID_DOMAINS.has(obsDomain as AssetDomain)) return null
    return buildLabHrefForRow(workspaceSlug, obsDomain as AssetDomain, canonicalId)
  }

  if (VALID_DOMAINS.has(prefix as AssetDomain)) {
    return buildLabHrefForRow(workspaceSlug, prefix as AssetDomain, rest)
  }

  return null
}

type GraphTab = 'nodes' | 'edges' | 'orphans'

export interface WorkspaceHealthCardsProps {
  workspaceSlug?: string
  onNavigate?: (href: string) => void
  ciReport: WorkspaceCiReport | null
  ciPending: boolean
  onRunCi: () => void
  graph?: AssetGraphReport
  graphError?: unknown
  graphFetching: boolean
  onRefreshGraph: () => void
  gcResult: WorkspaceGcResult | null
  gcPending: boolean
  onRunGc: (dryRun: boolean) => void
}

export function WorkspaceHealthCards({
  workspaceSlug = '',
  onNavigate,
  ciReport,
  ciPending,
  onRunCi,
  graph,
  graphError,
  graphFetching,
  onRefreshGraph,
  gcResult,
  gcPending,
  onRunGc,
}: WorkspaceHealthCardsProps) {
  const { t } = useI18n()
  const [graphTab, setGraphTab] = useState<GraphTab>('nodes')
  const [graphFilter, setGraphFilter] = useState('')
  const [confirmGcOpen, setConfirmGcOpen] = useState(false)

  const nodeById = useMemo(
    () => new Map((graph?.nodes ?? []).map((n) => [n.id, n])),
    [graph?.nodes],
  )

  const q = graphFilter.trim().toLowerCase()

  const filteredNodes = useMemo(() => {
    const list = graph?.nodes ?? []
    if (!q) return list
    return list.filter(
      (n) =>
        n.name.toLowerCase().includes(q) ||
        n.id.toLowerCase().includes(q) ||
        n.domain.toLowerCase().includes(q) ||
        (n.path ?? '').toLowerCase().includes(q),
    )
  }, [graph?.nodes, q])

  const filteredEdges = useMemo(() => {
    const list = graph?.edges ?? []
    if (!q) return list
    return list.filter(
      (e) =>
        e.from.toLowerCase().includes(q) ||
        e.to.toLowerCase().includes(q) ||
        e.relation.toLowerCase().includes(q),
    )
  }, [graph?.edges, q])

  const filteredOrphans = useMemo(() => {
    const list = graph?.orphanFiles ?? []
    if (!q) return list
    return list.filter((path) => path.toLowerCase().includes(q))
  }, [graph?.orphanFiles, q])

  return (
    <>
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader className="flex-wrap">
            <div className="flex items-center gap-2">
              <ShieldCheck className="h-4 w-4 text-[var(--app-primary)]" />
              <CardTitle as="h2">{t.p1.ciTitle}</CardTitle>
            </div>
            <div className="flex items-center gap-1.5">
              {ciReport ? (
                <Badge variant={ciReport.passed ? 'success' : 'danger'}>
                  {ciReport.passed ? t.p1.ciPassed : `${ciReport.errorCount} ${t.p1.ciErrorsUnit}`}
                </Badge>
              ) : null}
              <Button size="sm" variant="secondary" disabled={ciPending} onClick={onRunCi}>
                <Play className="h-3 w-3" />
                {ciPending ? t.p1.ciRunning : t.p1.ciRun}
              </Button>
            </div>
          </CardHeader>
          <CardContent className="space-y-2 text-xs">
            {!ciReport ? (
              <p className="text-[var(--app-fg-muted)]">{t.p1.ciNoFindings}</p>
            ) : ciReport.findings.length === 0 ? (
              <div className="flex items-center gap-2 rounded-lg border border-[var(--app-success-border)] bg-[var(--app-success-soft)] p-2.5 text-[var(--app-success)]">
                <CheckCircle2 className="h-4 w-4" />
                <span>
                  {t.p1.ciNoFindings} ({ciReport.assetsChecked})
                </span>
              </div>
            ) : (
              <div className="space-y-1.5">
                {ciReport.findings.slice(0, 8).map((f, idx) => (
                  <div
                    key={`${f.ruleId}-${idx}`}
                    className="rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <Badge
                        variant={f.severity === 'error' ? 'danger' : 'warning'}
                        className="font-mono text-[10px]"
                      >
                        {f.ruleId}
                      </Badge>
                      <span className="truncate font-mono text-[10px] text-[var(--app-fg-faint)]">
                        {(t.reviews.domains as Record<string, string | undefined>)[f.domain] ??
                          f.domain}{' '}
                        {f.targetId ? `· ${f.targetId}` : ''}
                      </span>
                    </div>
                    <p className="mt-1 text-[var(--app-fg)]">{f.message}</p>
                  </div>
                ))}
              </div>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex-wrap">
            <div className="flex items-center gap-2">
              <GitFork className="h-4 w-4 text-[var(--app-primary)]" />
              <CardTitle as="h2">{t.p1.graphTitle}</CardTitle>
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
              {workspaceSlug && onNavigate ? (
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() =>
                    onNavigate(`/w/${encodeURIComponent(workspaceSlug)}/pipeline?tab=graph`)
                  }
                >
                  <ExternalLink className="h-3 w-3" />
                  {t.wave4.openVisualInspector}
                </Button>
              ) : null}
              <Button
                size="sm"
                variant="secondary"
                onClick={onRefreshGraph}
                disabled={graphFetching}
              >
                <RefreshCw className="h-3 w-3" />
                {t.p1.graphRefresh}
              </Button>
              <Button size="sm" variant="ghost" disabled={gcPending} onClick={() => onRunGc(true)}>
                <Trash2 className="h-3 w-3" />
                {t.p1.gcDryRun}
              </Button>
            </div>
          </CardHeader>
          <CardContent className="space-y-3 text-xs">
            {graph ? (
              <>
                <div className="grid grid-cols-2 gap-1.5 text-center font-mono sm:grid-cols-5">
                  <div className="rounded bg-[var(--app-surface-muted)] p-2">
                    <div className="text-[10px] text-[var(--app-fg-faint)]">{t.p1.graphNodes}</div>
                    <div className="text-sm font-semibold text-[var(--app-fg)]">
                      {graph.stats.nodeCount}
                    </div>
                  </div>
                  <div className="rounded bg-[var(--app-surface-muted)] p-2">
                    <div className="text-[10px] text-[var(--app-fg-faint)]">{t.p1.graphEdges}</div>
                    <div className="text-sm font-semibold text-[var(--app-fg)]">
                      {graph.stats.edgeCount}
                    </div>
                  </div>
                  <div className="rounded bg-[var(--app-surface-muted)] p-2">
                    <div className="text-[10px] text-[var(--app-fg-faint)]">{t.p1.graphBroken}</div>
                    <div className="text-sm font-semibold text-[var(--app-fg)]">
                      {graph.stats.brokenCount}
                    </div>
                  </div>
                  <div className="rounded bg-[var(--app-surface-muted)] p-2">
                    <div className="text-[10px] text-[var(--app-fg-faint)]">{t.p1.graphStale}</div>
                    <div className="text-sm font-semibold text-[var(--app-fg)]">
                      {graph.stats.staleCount}
                    </div>
                  </div>
                  <div className="col-span-2 rounded bg-[var(--app-surface-muted)] p-2 sm:col-span-1">
                    <div className="text-[10px] text-[var(--app-fg-faint)]">
                      {t.p1.graphOrphans}
                    </div>
                    <div className="text-sm font-semibold text-[var(--app-fg)]">
                      {graph.stats.orphanCount}
                    </div>
                  </div>
                </div>

                {graph.brokenRefs.length === 0 && graph.staleExports.length === 0 ? (
                  <p className="text-[var(--app-fg-muted)]">{t.p1.graphHealthy}</p>
                ) : (
                  <div className="space-y-1">
                    {[...graph.brokenRefs, ...graph.staleExports].slice(0, 6).map((issue, idx) => (
                      <div
                        key={`${issue.code}-${idx}`}
                        className="flex items-center gap-2 rounded border border-[var(--app-warning-border)] bg-[var(--app-warning-soft)] px-2 py-1 text-[11px] text-[var(--app-warning)]"
                      >
                        <XCircle className="h-3.5 w-3.5 shrink-0" />
                        <span className="truncate">{issue.message}</span>
                      </div>
                    ))}
                  </div>
                )}

                {/* Interactive Nodes / Edges / Orphans Explorer */}
                <div className="space-y-2 border-t border-[var(--app-border)] pt-2.5">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <AppSegmentedControl
                      size="xs"
                      value={graphTab}
                      onValueChange={(v) => setGraphTab(v as GraphTab)}
                      ariaLabel={t.p1.graphExplorerTitle}
                      options={[
                        { value: 'nodes', label: t.p1.graphNodes, count: graph.nodes.length },
                        { value: 'edges', label: t.p1.graphEdges, count: graph.edges.length },
                        {
                          value: 'orphans',
                          label: t.p1.graphOrphans,
                          count: graph.orphanFiles.length,
                        },
                      ]}
                    />
                    <Input
                      value={graphFilter}
                      onChange={(e) => setGraphFilter(e.target.value)}
                      placeholder={t.p1.graphFilterPlaceholder}
                      aria-label={t.p1.graphFilterPlaceholder}
                      className="h-7 w-full text-xs sm:w-44"
                    />
                  </div>

                  <AppScrollArea className="max-h-48" viewportClassName="space-y-1">
                    {graphTab === 'nodes' ? (
                      filteredNodes.length === 0 ? (
                        <p className="py-2 text-center text-[11px] text-[var(--app-fg-muted)]">
                          {t.p1.graphNoItems}
                        </p>
                      ) : (
                        filteredNodes.slice(0, 20).map((node) => {
                          const href = resolveNodeHref(workspaceSlug, node)
                          const clickable = Boolean(href && onNavigate)
                          return (
                            <button
                              key={node.id}
                              type="button"
                              data-action-layout="block"
                              disabled={!clickable}
                              onClick={() => href && onNavigate?.(href)}
                              className="flex w-full cursor-pointer items-center justify-between gap-2 rounded border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-2 py-1.5 text-left text-[11px] hover:border-[var(--app-primary-border)] disabled:cursor-default disabled:opacity-80"
                            >
                              <div className="min-w-0 flex-1">
                                <div className="truncate font-medium text-[var(--app-fg)]">
                                  {node.name}
                                </div>
                                <div className="truncate font-mono text-[10px] text-[var(--app-fg-faint)]">
                                  {node.path || node.id}
                                </div>
                              </div>
                              <div className="flex shrink-0 items-center gap-1">
                                <Badge variant="neutral" className="font-mono text-[10px]">
                                  {(t.reviews.domains as Record<string, string | undefined>)[
                                    node.domain
                                  ] ?? node.domain}
                                </Badge>
                                {clickable ? (
                                  <ExternalLink className="h-3 w-3 text-[var(--app-primary)]" />
                                ) : null}
                              </div>
                            </button>
                          )
                        })
                      )
                    ) : graphTab === 'edges' ? (
                      filteredEdges.length === 0 ? (
                        <p className="py-2 text-center text-[11px] text-[var(--app-fg-muted)]">
                          {t.p1.graphNoItems}
                        </p>
                      ) : (
                        filteredEdges.slice(0, 20).map((edge, idx) => {
                          const srcNode = nodeById.get(edge.from)
                          const href = srcNode ? resolveNodeHref(workspaceSlug, srcNode) : null
                          return (
                            <button
                              key={`${edge.from}-${edge.to}-${idx}`}
                              type="button"
                              data-action-layout="block"
                              disabled={!href || !onNavigate}
                              onClick={() => href && onNavigate?.(href)}
                              className="flex w-full cursor-pointer flex-wrap items-center justify-between gap-1 rounded border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-2 py-1.5 text-left font-mono text-[10px] hover:border-[var(--app-primary-border)] disabled:cursor-default"
                            >
                              <span className="flex min-w-0 flex-1 items-center gap-1 truncate text-[var(--app-fg)]">
                                <span className="truncate">{edge.from}</span>
                                <ArrowRight className="h-3 w-3 shrink-0 text-[var(--app-fg-faint)]" />
                                <span className="truncate">{edge.to}</span>
                              </span>
                              <Badge
                                variant={edge.broken ? 'danger' : edge.stale ? 'warning' : 'info'}
                                className="font-mono text-[10px]"
                              >
                                {edge.relation}
                              </Badge>
                            </button>
                          )
                        })
                      )
                    ) : filteredOrphans.length === 0 ? (
                      <p className="py-2 text-center text-[11px] text-[var(--app-fg-muted)]">
                        {t.p1.graphNoItems}
                      </p>
                    ) : (
                      filteredOrphans.slice(0, 20).map((path) => (
                        <div
                          key={path}
                          className="truncate rounded border border-[var(--app-warning-border)] bg-[var(--app-warning-soft)] px-2 py-1 font-mono text-[10px] text-[var(--app-warning)]"
                        >
                          {path}
                        </div>
                      ))
                    )}
                  </AppScrollArea>
                </div>
              </>
            ) : graphError ? (
              <AppErrorFeedback
                message={formatApiError(graphError, t.errorBoundary.queryFailed)}
                retryLabel={t.app.retry}
                onRetry={onRefreshGraph}
              />
            ) : (
              <EmptyState minimal title={t.app.loading} />
            )}

            {gcResult ? (
              <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-2.5 py-2">
                <span className="font-mono text-[11px] text-[var(--app-fg-muted)]">
                  {t.p1.gcReclaimed}: {(gcResult.reclaimedBytes / 1024).toFixed(1)} KB ·{' '}
                  {gcResult.orphanBlobs} {t.p1.gcBlobsUnit}
                </span>
                {gcResult.dryRun && gcResult.orphanBlobs > 0 ? (
                  <Button
                    size="sm"
                    variant="danger"
                    disabled={gcPending}
                    onClick={() => setConfirmGcOpen(true)}
                  >
                    {t.p1.gcPrune}
                  </Button>
                ) : null}
              </div>
            ) : null}
          </CardContent>
        </Card>
      </div>

      <ConfirmDialog
        open={confirmGcOpen}
        onOpenChange={setConfirmGcOpen}
        title={t.p1.gcConfirmTitle}
        description={t.p1.gcConfirmDesc}
        confirmLabel={t.p1.gcConfirmAction}
        cancelLabel={t.app.cancel}
        danger
        loading={gcPending}
        onConfirm={() => {
          setConfirmGcOpen(false)
          onRunGc(false)
        }}
      />
    </>
  )
}
