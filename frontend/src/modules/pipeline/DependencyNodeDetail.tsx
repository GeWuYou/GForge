import {
  AppScrollArea,
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  Input,
  Tooltip,
} from '@gewuyou/gkit-ui'
import {
  AlertTriangle,
  ArrowRight,
  ExternalLink,
  Maximize2,
  RefreshCw,
  ZoomIn,
  ZoomOut,
} from 'lucide-react'
import type { AssetGraphEdge, AssetGraphIssue, AssetGraphNode } from '@/api/client'
import { useI18n } from '@/locales'
import { resolveNodeHref } from '@/modules/overview/WorkspaceHealthCards'

export interface DependencyNodeDetailProps {
  workspaceSlug: string
  node: AssetGraphNode | null
  issues: readonly AssetGraphIssue[]
  incoming: readonly AssetGraphEdge[]
  outgoing: readonly AssetGraphEdge[]
  onSelectNode: (nodeId: string) => void
  onNavigate: (href: string) => void
}

export function DependencyNodeDetail({
  workspaceSlug,
  node,
  issues,
  incoming,
  outgoing,
  onSelectNode,
  onNavigate,
}: DependencyNodeDetailProps) {
  const { t } = useI18n()
  const labHref = node ? resolveNodeHref(workspaceSlug, node) : null

  return (
    <Card data-testid="dependency-node-detail">
      <CardHeader className="flex-wrap">
        <CardTitle as="h2">{t.wave4.graphDetailTitle}</CardTitle>
        {labHref ? (
          <Button size="sm" variant="default" onClick={() => onNavigate(labHref)}>
            <ExternalLink className="h-3.5 w-3.5" />
            {t.wave4.graphOpenInLab}
          </Button>
        ) : null}
      </CardHeader>
      <CardContent className="text-xs">
        {!node ? (
          <p className="text-[var(--app-fg-muted)]">{t.wave4.graphDetailEmpty}</p>
        ) : (
          <AppScrollArea className="max-h-[400px]" viewportClassName="space-y-3 pr-1">
            <div className="space-y-1">
              <div className="text-sm font-semibold text-[var(--app-fg)]">{node.name}</div>
              <div className="break-all font-mono text-[10px] text-[var(--app-fg-faint)]">
                {node.id}
              </div>
              <div className="flex flex-wrap gap-1 pt-1">
                <Badge variant="info" className="font-mono text-[10px]">
                  {node.domain}
                </Badge>
                <Badge variant="neutral" className="font-mono text-[10px]">
                  {node.kind}
                </Badge>
              </div>
              {node.path ? (
                <div className="truncate rounded border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-2 py-1 font-mono text-[10px] text-[var(--app-fg-muted)]">
                  {node.path}
                </div>
              ) : null}
            </div>

            {issues.length > 0 ? (
              <div className="space-y-1">
                <div className="font-semibold text-[var(--app-danger)]">
                  {t.wave4.graphIssuesTitle}
                </div>
                {issues.map((issue, idx) => (
                  <div
                    key={`${issue.code}-${idx}`}
                    className="rounded border border-[var(--app-danger-border)] bg-[var(--app-danger-soft)] p-2 text-[11px] text-[var(--app-danger)]"
                  >
                    <span className="mr-1 font-mono font-semibold">[{issue.code}]</span>
                    {issue.message}
                  </div>
                ))}
              </div>
            ) : null}

            <div className="space-y-1.5">
              <div className="font-semibold text-[var(--app-fg)]">
                {t.wave4.graphIncomingEdges} ({incoming.length})
              </div>
              {incoming.length === 0 ? (
                <p className="text-[11px] text-[var(--app-fg-muted)]">{t.app.none}</p>
              ) : (
                incoming.map((e, idx) => (
                  <button
                    key={`in-${e.from}-${idx}`}
                    type="button"
                    data-action-layout="block"
                    onClick={() => onSelectNode(e.from)}
                    className="flex w-full cursor-pointer items-center justify-between gap-2 rounded border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-2 py-1 text-left font-mono text-[10px] hover:border-[var(--app-primary-border)]"
                  >
                    <span className="truncate text-[var(--app-fg)]">{e.from}</span>
                    <Badge
                      variant={e.broken ? 'danger' : e.stale ? 'warning' : 'neutral'}
                      className="shrink-0 font-mono text-[9px]"
                    >
                      {e.relation}
                    </Badge>
                  </button>
                ))
              )}
            </div>

            <div className="space-y-1.5">
              <div className="font-semibold text-[var(--app-fg)]">
                {t.wave4.graphOutgoingEdges} ({outgoing.length})
              </div>
              {outgoing.length === 0 ? (
                <p className="text-[11px] text-[var(--app-fg-muted)]">{t.app.none}</p>
              ) : (
                outgoing.map((e, idx) => (
                  <button
                    key={`out-${e.to}-${idx}`}
                    type="button"
                    data-action-layout="block"
                    onClick={() => onSelectNode(e.to)}
                    className="flex w-full cursor-pointer items-center justify-between gap-2 rounded border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-2 py-1 text-left font-mono text-[10px] hover:border-[var(--app-primary-border)]"
                  >
                    <span className="flex min-w-0 items-center gap-1 truncate text-[var(--app-fg)]">
                      <ArrowRight className="h-3 w-3 shrink-0 text-[var(--app-fg-faint)]" />
                      <span className="truncate">{e.to}</span>
                    </span>
                    <Badge
                      variant={e.broken ? 'danger' : e.stale ? 'warning' : 'info'}
                      className="shrink-0 font-mono text-[9px]"
                    >
                      {e.relation}
                    </Badge>
                  </button>
                ))
              )}
            </div>

            {node.metadata && Object.keys(node.metadata).length > 0 ? (
              <div className="space-y-1 border-t border-[var(--app-border)] pt-2">
                <div className="font-semibold text-[var(--app-fg)]">
                  {t.wave4.graphMetadataTitle}
                </div>
                {Object.entries(node.metadata).map(([k, v]) => (
                  <div key={k} className="flex justify-between gap-2 font-mono text-[10px]">
                    <span className="text-[var(--app-fg-muted)]">{k}</span>
                    <span className="truncate text-[var(--app-fg)]">{String(v)}</span>
                  </div>
                ))}
              </div>
            ) : null}
          </AppScrollArea>
        )}
      </CardContent>
    </Card>
  )
}

export interface DependencyGraphToolbarProps {
  domains: readonly string[]
  domainFilter: string
  onDomainFilterChange: (domain: string) => void
  brokenStaleOnly: boolean
  onToggleBrokenStaleOnly: () => void
  searchQuery: string
  onSearchQueryChange: (q: string) => void
  zoom: number
  onZoomIn: () => void
  onZoomOut: () => void
  onZoomReset: () => void
  onFitView: () => void
  isFetching: boolean
  onRefresh: () => void
}

export function DependencyGraphToolbar({
  domains,
  domainFilter,
  onDomainFilterChange,
  brokenStaleOnly,
  onToggleBrokenStaleOnly,
  searchQuery,
  onSearchQueryChange,
  zoom,
  onZoomIn,
  onZoomOut,
  onZoomReset,
  onFitView,
  isFetching,
  onRefresh,
}: DependencyGraphToolbarProps) {
  const { t } = useI18n()
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface)] p-3">
      <div className="flex flex-wrap items-center gap-1.5">
        <Button
          size="sm"
          variant={domainFilter === 'all' ? 'default' : 'ghost'}
          onClick={() => onDomainFilterChange('all')}
        >
          {t.wave4.graphAllDomains}
        </Button>
        {domains.map((domain) => (
          <Button
            key={domain}
            size="sm"
            variant={domainFilter === domain ? 'default' : 'ghost'}
            onClick={() => onDomainFilterChange(domain)}
          >
            {(t.reviews.domains as Record<string, string | undefined>)[domain] ?? domain}
          </Button>
        ))}
        <Button
          size="sm"
          variant={brokenStaleOnly ? 'soft' : 'secondary'}
          onClick={onToggleBrokenStaleOnly}
          data-testid="graph-broken-only-toggle"
        >
          <AlertTriangle className="h-3.5 w-3.5 text-[var(--app-warning)]" />
          {t.wave4.graphBrokenStaleOnly}
        </Button>
      </div>

      <div className="flex flex-wrap items-center gap-1.5">
        <Input
          value={searchQuery}
          onChange={(e) => onSearchQueryChange(e.target.value)}
          placeholder={t.wave4.graphSearchPlaceholder}
          aria-label={t.wave4.graphSearchPlaceholder}
          className="h-8 w-52 text-xs"
        />
        <Tooltip content={t.wave4.graphZoomOut}>
          <Button
            size="iconSm"
            variant="secondary"
            aria-label={t.wave4.graphZoomOut}
            onClick={onZoomOut}
          >
            <ZoomOut className="h-3.5 w-3.5" />
          </Button>
        </Tooltip>
        <Tooltip content={t.wave4.graphZoomReset}>
          <Button size="sm" variant="ghost" className="font-mono text-xs" onClick={onZoomReset}>
            {Math.round(zoom * 100)}%
          </Button>
        </Tooltip>
        <Tooltip content={t.wave4.graphZoomIn}>
          <Button
            size="iconSm"
            variant="secondary"
            aria-label={t.wave4.graphZoomIn}
            onClick={onZoomIn}
          >
            <ZoomIn className="h-3.5 w-3.5" />
          </Button>
        </Tooltip>
        <Tooltip content={t.wave4.graphZoomFit}>
          <Button
            size="iconSm"
            variant="secondary"
            aria-label={t.wave4.graphZoomFit}
            onClick={onFitView}
          >
            <Maximize2 className="h-3.5 w-3.5" />
          </Button>
        </Tooltip>
        <Button size="sm" variant="secondary" disabled={isFetching} onClick={onRefresh}>
          <RefreshCw className="h-3.5 w-3.5" />
          {t.p1.graphRefresh}
        </Button>
      </div>
    </div>
  )
}
