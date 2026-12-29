import { EmptyState } from '@gewuyou/gkit-ui'
import { CheckCircle2, GitFork, Play, RefreshCw, ShieldCheck, Trash2, XCircle } from 'lucide-react'
import type { AssetGraphReport, WorkspaceCiReport, WorkspaceGcResult } from '@/api/client'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { useI18n } from '@/locales'

export interface WorkspaceHealthCardsProps {
  ciReport: WorkspaceCiReport | null
  ciPending: boolean
  onRunCi: () => void
  graph?: AssetGraphReport
  graphFetching: boolean
  onRefreshGraph: () => void
  gcResult: WorkspaceGcResult | null
  gcPending: boolean
  onRunGc: (dryRun: boolean) => void
}

export function WorkspaceHealthCards({
  ciReport,
  ciPending,
  onRunCi,
  graph,
  graphFetching,
  onRefreshGraph,
  gcResult,
  gcPending,
  onRunGc,
}: WorkspaceHealthCardsProps) {
  const { t } = useI18n()

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
      <AppCard>
        <AppCardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <ShieldCheck className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle as="h2">{t.p1.ciTitle}</AppCardTitle>
          </div>
          <div className="flex items-center gap-1.5">
            {ciReport ? (
              <AppBadge tone={ciReport.passed ? 'success' : 'danger'}>
                {ciReport.passed ? t.p1.ciPassed : `${ciReport.errorCount} ERR`}
              </AppBadge>
            ) : null}
            <AppButton size="sm" variant="secondary" disabled={ciPending} onClick={onRunCi}>
              <Play className="h-3 w-3" />
              {ciPending ? t.p1.ciRunning : t.p1.ciRun}
            </AppButton>
          </div>
        </AppCardHeader>
        <AppCardContent className="space-y-2 text-xs">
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
                    <AppBadge
                      tone={f.severity === 'error' ? 'danger' : 'warning'}
                      className="font-mono text-[10px]"
                    >
                      {f.ruleId}
                    </AppBadge>
                    <span className="truncate font-mono text-[10px] text-[var(--app-fg-faint)]">
                      {f.domain} {f.targetId ? `· ${f.targetId}` : ''}
                    </span>
                  </div>
                  <p className="mt-1 text-[var(--app-fg)]">{f.message}</p>
                </div>
              ))}
            </div>
          )}
        </AppCardContent>
      </AppCard>

      <AppCard>
        <AppCardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <GitFork className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle as="h2">{t.p1.graphTitle}</AppCardTitle>
          </div>
          <div className="flex items-center gap-1.5">
            <AppButton
              size="sm"
              variant="secondary"
              onClick={onRefreshGraph}
              disabled={graphFetching}
            >
              <RefreshCw className="h-3 w-3" />
              {t.p1.graphRefresh}
            </AppButton>
            <AppButton size="sm" variant="ghost" disabled={gcPending} onClick={() => onRunGc(true)}>
              <Trash2 className="h-3 w-3" />
              {t.p1.gcDryRun}
            </AppButton>
          </div>
        </AppCardHeader>
        <AppCardContent className="space-y-3 text-xs">
          {graph ? (
            <>
              <div className="grid grid-cols-5 gap-1.5 text-center font-mono">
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
                <div className="rounded bg-[var(--app-surface-muted)] p-2">
                  <div className="text-[10px] text-[var(--app-fg-faint)]">{t.p1.graphOrphans}</div>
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
            </>
          ) : (
            <EmptyState minimal title={t.app.loading} />
          )}

          {gcResult ? (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-2.5 py-2">
              <span className="font-mono text-[11px] text-[var(--app-fg-muted)]">
                {t.p1.gcReclaimed}: {(gcResult.reclaimedBytes / 1024).toFixed(1)} KB ·{' '}
                {gcResult.orphanBlobs} blobs
              </span>
              {gcResult.dryRun && gcResult.orphanBlobs > 0 ? (
                <AppButton
                  size="sm"
                  variant="danger"
                  disabled={gcPending}
                  onClick={() => onRunGc(false)}
                >
                  {t.p1.gcPrune}
                </AppButton>
              ) : null}
            </div>
          ) : null}
        </AppCardContent>
      </AppCard>
    </div>
  )
}
