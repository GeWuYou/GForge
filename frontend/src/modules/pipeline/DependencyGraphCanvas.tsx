import { useMemo, useRef, useState } from 'react'
import {
  AppErrorFeedback,
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  EmptyState,
} from '@gewuyou/gkit-ui'
import { RotateCcw } from 'lucide-react'
import type { AssetGraphIssue, AssetGraphNode, AssetGraphReport } from '@/api/client'
import { formatApiError } from '@/api/formatError'
import { useI18n } from '@/locales'
import { DependencyGraphToolbar, DependencyNodeDetail } from './DependencyNodeDetail'
import { computeImpactCone, layoutDependencyGraph } from './graphLayout'

export interface DependencyGraphCanvasProps {
  workspaceSlug: string
  graph?: AssetGraphReport
  isLoading: boolean
  isFetching: boolean
  error?: unknown
  onRefresh: () => void
  onNavigate: (href: string) => void
}

const ARROW_MARKERS = [
  ['dep-arrow-default', 'var(--app-fg-faint)'],
  ['dep-arrow-primary', 'var(--app-primary)'],
  ['dep-arrow-danger', 'var(--app-danger)'],
] as const

function truncateLabel(text: string, maxLen: number): string {
  return text.length > maxLen ? `${text.slice(0, maxLen - 1)}…` : text
}

function issueMatchesNode(issue: AssetGraphIssue, node: AssetGraphNode): boolean {
  return (
    issue.sourceId === node.id ||
    issue.targetId === node.id ||
    (Boolean(issue.path) && issue.path === node.path)
  )
}

export function DependencyGraphCanvas({
  workspaceSlug,
  graph,
  isLoading,
  isFetching,
  error,
  onRefresh,
  onNavigate,
}: DependencyGraphCanvasProps) {
  const { t } = useI18n()
  const [domainFilter, setDomainFilter] = useState<string>('all')
  const [brokenStaleOnly, setBrokenStaleOnly] = useState(false)
  const [searchQuery, setSearchQuery] = useState('')
  const [selectedNodeId, setSelectedNodeId] = useState<string | null>(null)
  const [zoom, setZoom] = useState(1)
  const [pan, setPan] = useState({ x: 0, y: 0 })
  const dragRef = useRef<{ startX: number; startY: number; origX: number; origY: number } | null>(
    null,
  )

  const issueNodeIds = useMemo(() => {
    const set = new Set<string>()
    const allIssues = [...(graph?.brokenRefs ?? []), ...(graph?.staleExports ?? [])]
    for (const issue of allIssues) {
      if (issue.sourceId) set.add(issue.sourceId)
      if (issue.targetId) set.add(issue.targetId)
    }
    for (const node of graph?.nodes ?? []) {
      if (allIssues.some((issue) => issueMatchesNode(issue, node))) set.add(node.id)
    }
    for (const edge of graph?.edges ?? []) {
      if (edge.broken || edge.stale) {
        set.add(edge.from)
        set.add(edge.to)
      }
    }
    return set
  }, [graph])

  const domains = useMemo(() => {
    const set = new Set<string>()
    for (const node of graph?.nodes ?? []) {
      if (node.domain) set.add(node.domain)
    }
    return Array.from(set).sort((a, b) => a.localeCompare(b))
  }, [graph?.nodes])

  const filteredData = useMemo(() => {
    const q = searchQuery.trim().toLowerCase()
    const nodes = (graph?.nodes ?? []).filter((node) => {
      if (domainFilter !== 'all' && node.domain !== domainFilter) return false
      if (brokenStaleOnly && !issueNodeIds.has(node.id)) return false
      if (!q) return true
      return (
        node.id.toLowerCase().includes(q) ||
        node.name.toLowerCase().includes(q) ||
        node.domain.toLowerCase().includes(q) ||
        (node.path ?? '').toLowerCase().includes(q)
      )
    })
    const visibleIds = new Set(nodes.map((n) => n.id))
    const edges = (graph?.edges ?? []).filter((e) => visibleIds.has(e.from) && visibleIds.has(e.to))
    return { nodes, edges }
  }, [graph, domainFilter, brokenStaleOnly, searchQuery, issueNodeIds])

  const layout = useMemo(
    () => layoutDependencyGraph(filteredData.nodes, filteredData.edges),
    [filteredData],
  )

  const activeSelectedId = useMemo(
    () =>
      selectedNodeId && filteredData.nodes.some((n) => n.id === selectedNodeId)
        ? selectedNodeId
        : null,
    [selectedNodeId, filteredData.nodes],
  )

  const impactCone = useMemo(
    () => (activeSelectedId ? computeImpactCone(activeSelectedId, filteredData.edges) : null),
    [activeSelectedId, filteredData.edges],
  )

  const selectedNode = useMemo(
    () => filteredData.nodes.find((n) => n.id === activeSelectedId) ?? null,
    [filteredData.nodes, activeSelectedId],
  )

  const selectedNodeIssues = useMemo(() => {
    if (!selectedNode || !graph) return []
    return [...graph.brokenRefs, ...graph.staleExports].filter((issue) =>
      issueMatchesNode(issue, selectedNode),
    )
  }, [selectedNode, graph])

  const selectedIncoming = useMemo(
    () => (selectedNode ? filteredData.edges.filter((e) => e.to === selectedNode.id) : []),
    [selectedNode, filteredData.edges],
  )
  const selectedOutgoing = useMemo(
    () => (selectedNode ? filteredData.edges.filter((e) => e.from === selectedNode.id) : []),
    [selectedNode, filteredData.edges],
  )

  const handleFitView = () => {
    const fitScale = Math.min(
      1,
      Math.max(0.45, Number((820 / Math.max(480, layout.width)).toFixed(2))),
    )
    setZoom(fitScale)
    setPan({ x: 0, y: 0 })
  }

  const handleWheel: React.WheelEventHandler<HTMLDivElement> = (event) => {
    if (!event.ctrlKey && !event.metaKey) return
    event.preventDefault()
    const delta = event.deltaY < 0 ? 0.15 : -0.15
    setZoom((prev) => Number(Math.min(2.2, Math.max(0.4, prev + delta)).toFixed(2)))
  }

  const handlePointerDown: React.PointerEventHandler<HTMLDivElement> = (event) => {
    if ((event.target as HTMLElement).closest('[data-graph-node="true"]')) return
    dragRef.current = {
      startX: event.clientX,
      startY: event.clientY,
      origX: pan.x,
      origY: pan.y,
    }
  }

  const handlePointerMove: React.PointerEventHandler<HTMLDivElement> = (event) => {
    if (!dragRef.current) return
    setPan({
      x: dragRef.current.origX + (event.clientX - dragRef.current.startX),
      y: dragRef.current.origY + (event.clientY - dragRef.current.startY),
    })
  }

  if (error) {
    return (
      <AppErrorFeedback
        tone="error"
        title={t.errorBoundary.queryFailed}
        message={formatApiError(error, t.errorBoundary.queryFailed)}
        retryLabel={t.app.retry}
        onRetry={onRefresh}
      />
    )
  }

  return (
    <div className="space-y-4" data-testid="dependency-graph-panel">
      <DependencyGraphToolbar
        domains={domains}
        domainFilter={domainFilter}
        onDomainFilterChange={setDomainFilter}
        brokenStaleOnly={brokenStaleOnly}
        onToggleBrokenStaleOnly={() => setBrokenStaleOnly((v) => !v)}
        searchQuery={searchQuery}
        onSearchQueryChange={setSearchQuery}
        zoom={zoom}
        onZoomIn={() => setZoom((z) => Number(Math.min(2.2, z + 0.15).toFixed(2)))}
        onZoomOut={() => setZoom((z) => Number(Math.max(0.4, z - 0.15).toFixed(2)))}
        onZoomReset={() => {
          setZoom(1)
          setPan({ x: 0, y: 0 })
        }}
        onFitView={handleFitView}
        isFetching={isFetching}
        onRefresh={onRefresh}
      />

      <div className="grid grid-cols-1 gap-4 xl:grid-cols-[minmax(0,1fr)_340px]">
        <Card className="overflow-hidden">
          <CardHeader className="flex-wrap py-2.5">
            <div className="flex flex-wrap items-center gap-2 text-xs">
              <Badge variant="neutral" className="font-mono">
                {t.p1.graphNodes}: {filteredData.nodes.length}
              </Badge>
              <Badge variant="neutral" className="font-mono">
                {t.p1.graphEdges}: {filteredData.edges.length}
              </Badge>
              {impactCone ? (
                <>
                  <Badge variant="info" className="font-mono">
                    {t.wave4.graphUpstream}: {impactCone.upstreamIds.size}
                  </Badge>
                  <Badge variant="success" className="font-mono">
                    {t.wave4.graphDownstream}: {impactCone.downstreamIds.size}
                  </Badge>
                </>
              ) : null}
            </div>
            <div className="flex flex-wrap items-center gap-2 text-[10px] text-[var(--app-fg-muted)]">
              {(
                [
                  ['bg-[var(--app-primary)]', t.wave4.graphLegendSelected],
                  ['bg-[var(--app-success)]', t.wave4.graphLegendDownstream],
                  ['bg-[var(--app-danger)]', t.wave4.graphLegendIssue],
                ] as const
              ).map(([dotCls, label]) => (
                <span key={label} className="inline-flex items-center gap-1">
                  <span className={`h-2 w-2 rounded-full ${dotCls}`} />
                  {label}
                </span>
              ))}
            </div>
          </CardHeader>
          <CardContent className="p-0">
            {isLoading ? (
              <div className="flex h-80 items-center justify-center text-xs text-[var(--app-fg-muted)]">
                {t.app.loading}
              </div>
            ) : layout.nodes.length === 0 ? (
              <div className="p-8">
                <EmptyState
                  minimal
                  title={t.wave4.graphEmptyTitle}
                  description={t.wave4.graphEmptyDesc}
                  action={
                    <Button
                      size="sm"
                      variant="secondary"
                      onClick={() => {
                        setDomainFilter('all')
                        setBrokenStaleOnly(false)
                        setSearchQuery('')
                      }}
                    >
                      <RotateCcw className="h-3.5 w-3.5" />
                      {t.palette.resetDraft}
                    </Button>
                  }
                />
              </div>
            ) : (
              <div
                className="relative h-[460px] w-full cursor-grab overflow-hidden bg-[var(--app-surface-muted)] active:cursor-grabbing"
                onWheel={handleWheel}
                onPointerDown={handlePointerDown}
                onPointerMove={handlePointerMove}
                onPointerUp={() => {
                  dragRef.current = null
                }}
                onPointerLeave={() => {
                  dragRef.current = null
                }}
              >
                <svg
                  data-testid="dependency-graph-svg"
                  role="group"
                  aria-label={t.wave4.tabGraph}
                  className="h-full w-full select-none"
                  viewBox={`0 0 ${layout.width} ${layout.height}`}
                >
                  <defs>
                    {ARROW_MARKERS.map(([id, fill]) => (
                      <marker
                        key={id}
                        id={id}
                        viewBox="0 0 10 10"
                        refX="8"
                        refY="5"
                        markerWidth="6"
                        markerHeight="6"
                        orient="auto-start-reverse"
                      >
                        <path d="M 0 1 L 10 5 L 0 9 z" fill={fill} />
                      </marker>
                    ))}
                  </defs>
                  <g transform={`translate(${pan.x} ${pan.y}) scale(${zoom})`}>
                    {layout.edges.map((edge) => {
                      const inCone = impactCone
                        ? impactCone.connectedEdgeIndices.has(edge.index)
                        : true
                      const stroke = edge.broken
                        ? 'var(--app-danger)'
                        : edge.stale
                          ? 'var(--app-warning)'
                          : impactCone && inCone
                            ? 'var(--app-primary)'
                            : 'var(--app-border)'
                      const marker = edge.broken
                        ? 'url(#dep-arrow-danger)'
                        : impactCone && inCone
                          ? 'url(#dep-arrow-primary)'
                          : 'url(#dep-arrow-default)'
                      return (
                        <path
                          key={`${edge.from}->${edge.to}-${edge.index}`}
                          d={edge.path}
                          fill="none"
                          stroke={stroke}
                          strokeWidth={impactCone && inCone ? 2.2 : 1.4}
                          strokeDasharray={edge.broken ? '5 4' : undefined}
                          opacity={inCone ? 0.95 : 0.22}
                          markerEnd={marker}
                        />
                      )
                    })}

                    {layout.nodes.map((node) => {
                      const isSelected = activeSelectedId === node.id
                      const isUpstream = impactCone?.upstreamIds.has(node.id) ?? false
                      const isDownstream = impactCone?.downstreamIds.has(node.id) ?? false
                      const hasIssue = issueNodeIds.has(node.id)
                      const dimmed =
                        Boolean(impactCone) && !isSelected && !isUpstream && !isDownstream
                      const strokeColor = isSelected
                        ? 'var(--app-primary)'
                        : hasIssue
                          ? 'var(--app-danger)'
                          : isDownstream
                            ? 'var(--app-success)'
                            : isUpstream
                              ? 'var(--app-primary)'
                              : 'var(--app-border)'
                      return (
                        <g
                          key={node.id}
                          data-graph-node="true"
                          data-node-id={node.id}
                          data-impact-role={
                            isSelected
                              ? 'selected'
                              : isUpstream
                                ? 'upstream'
                                : isDownstream
                                  ? 'downstream'
                                  : 'neutral'
                          }
                          role="button"
                          tabIndex={0}
                          aria-pressed={isSelected}
                          transform={`translate(${node.x} ${node.y})`}
                          opacity={dimmed ? 0.28 : 1}
                          className="cursor-pointer focus:outline-none"
                          onClick={() =>
                            setSelectedNodeId((prev) => (prev === node.id ? null : node.id))
                          }
                          onKeyDown={(e) => {
                            if (e.key === 'Enter' || e.key === ' ') {
                              e.preventDefault()
                              setSelectedNodeId((prev) => (prev === node.id ? null : node.id))
                            }
                          }}
                        >
                          <rect
                            width={node.width}
                            height={node.height}
                            rx={10}
                            fill="var(--app-surface)"
                            stroke={strokeColor}
                            strokeWidth={isSelected ? 2.5 : hasIssue ? 2 : 1.25}
                          />
                          <circle
                            cx={14}
                            cy={18}
                            r={4}
                            fill={
                              hasIssue
                                ? 'var(--app-danger)'
                                : isDownstream
                                  ? 'var(--app-success)'
                                  : 'var(--app-primary)'
                            }
                          />
                          <text x={26} y={22} fill="var(--app-fg)" fontSize={12} fontWeight={600}>
                            {truncateLabel(node.label, 21)}
                          </text>
                          <text
                            x={12}
                            y={42}
                            fill="var(--app-fg-muted)"
                            fontSize={10}
                            fontFamily="monospace"
                          >
                            {truncateLabel(node.subtitle, 26)}
                          </text>
                        </g>
                      )
                    })}
                  </g>
                </svg>
              </div>
            )}
          </CardContent>
        </Card>

        <DependencyNodeDetail
          workspaceSlug={workspaceSlug}
          node={selectedNode}
          issues={selectedNodeIssues}
          incoming={selectedIncoming}
          outgoing={selectedOutgoing}
          onSelectNode={setSelectedNodeId}
          onNavigate={onNavigate}
        />
      </div>
    </div>
  )
}
