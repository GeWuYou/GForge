import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AppErrorFeedback,
  AppScrollArea,
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  EmptyState,
  Switch,
} from '@gewuyou/gkit-ui'
import { Cpu, Play, RefreshCw } from 'lucide-react'
import { getWorkspaceBuildPlan, runWorkspaceBuild, type BuildRunResponse } from '@/api/client'
import { formatApiError } from '@/api/formatError'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'
import { BuildCachePanel } from './BuildCachePanel'
import { layoutBuildDag } from './graphLayout'

export interface BuildDagInspectorProps {
  workspaceSlug: string
}

export function BuildDagInspector({ workspaceSlug }: BuildDagInspectorProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [selectedStepId, setSelectedStepId] = useState<string | null>(null)
  const [noCache, setNoCache] = useState(false)
  const [lastBuild, setLastBuild] = useState<BuildRunResponse | null>(null)

  const planQuery = useQuery({
    queryKey: ['workspace-build-plan', workspaceSlug],
    queryFn: ({ signal }) => getWorkspaceBuildPlan(workspaceSlug, undefined, signal),
    enabled: Boolean(workspaceSlug),
    retry: false,
  })

  const buildMutation = useMutation({
    mutationFn: (target?: string) =>
      runWorkspaceBuild(workspaceSlug, { target: target || undefined, noCache }),
    onSuccess: (res) => {
      setLastBuild(res)
      showToast(
        res.passed ? 'success' : 'warning',
        res.passed
          ? t.wave3.buildSuccessToast
              .replace('{executed}', String(res.executed))
              .replace('{hits}', String(res.cacheHits))
          : t.wave3.buildFailedToast,
      )
      void queryClient.invalidateQueries({ queryKey: ['workspace-build-plan', workspaceSlug] })
      void queryClient.invalidateQueries({ queryKey: ['build-cache-status', workspaceSlug] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const steps = useMemo(() => planQuery.data?.steps ?? [], [planQuery.data?.steps])
  const layout = useMemo(() => layoutBuildDag(steps), [steps])
  const selectedStep = useMemo(
    () => steps.find((s) => s.step.id === selectedStepId) ?? steps[0] ?? null,
    [steps, selectedStepId],
  )
  const resultById = useMemo(
    () => new Map((lastBuild?.steps ?? []).map((r) => [r.stepId, r])),
    [lastBuild],
  )
  const maxDurationMs = useMemo(
    () => Math.max(1, ...(lastBuild?.steps ?? []).map((r) => r.durationMs)),
    [lastBuild],
  )

  return (
    <div className="space-y-4" data-testid="build-dag-panel">
      <Card>
        <CardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <Cpu className="h-4 w-4 text-[var(--app-primary)]" />
            <CardTitle as="h2">{t.wave4.buildDagTitle}</CardTitle>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <label className="flex cursor-pointer items-center gap-1.5 text-xs text-[var(--app-fg-muted)]">
              <Switch
                checked={noCache}
                onCheckedChange={setNoCache}
                aria-label={t.wave4.buildNoCacheLabel}
              />
              <span>{t.wave4.buildNoCacheLabel}</span>
            </label>
            <Button
              size="sm"
              variant="secondary"
              disabled={planQuery.isFetching}
              onClick={() => {
                void planQuery.refetch()
                void queryClient.invalidateQueries({
                  queryKey: ['build-cache-status', workspaceSlug],
                })
              }}
            >
              <RefreshCw className="h-3.5 w-3.5" />
              {t.wave3.budgetsRefresh}
            </Button>
            <Button
              size="sm"
              variant="default"
              disabled={buildMutation.isPending || steps.length === 0}
              onClick={() => buildMutation.mutate(undefined)}
            >
              <Play className="h-3.5 w-3.5" />
              {buildMutation.isPending ? t.wave3.buildRunning : t.wave4.buildRunAll}
            </Button>
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          {planQuery.isError ? (
            <AppErrorFeedback
              tone="error"
              message={formatApiError(planQuery.error, t.errorBoundary.queryFailed)}
              retryLabel={t.app.retry}
              onRetry={() => void planQuery.refetch()}
            />
          ) : steps.length === 0 ? (
            <EmptyState
              minimal
              title={planQuery.isLoading ? t.app.loading : t.wave3.buildNoSteps}
            />
          ) : (
            <div className="grid grid-cols-1 gap-4 xl:grid-cols-[minmax(0,1fr)_320px]">
              <AppScrollArea className="h-72 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)]">
                <svg
                  data-testid="build-dag-svg"
                  role="group"
                  aria-label={t.wave4.buildDagTitle}
                  width={layout.width}
                  height={layout.height}
                  className="block min-w-full"
                >
                  {layout.edges.map((edge) => (
                    <path
                      key={`${edge.from}->${edge.to}-${edge.index}`}
                      d={edge.path}
                      fill="none"
                      stroke="var(--app-border)"
                      strokeWidth={1.6}
                    />
                  ))}
                  {layout.nodes.map((node) => {
                    const step = node.meta
                    const isSelected = selectedStep?.step.id === step.step.id
                    const res = resultById.get(step.step.id)
                    const failed = res?.status === 'failed' || Boolean(res?.error)
                    const stroke = isSelected
                      ? 'var(--app-primary)'
                      : failed
                        ? 'var(--app-danger)'
                        : step.cached
                          ? 'var(--app-success)'
                          : 'var(--app-warning)'
                    return (
                      <g
                        key={step.step.id}
                        role="button"
                        tabIndex={0}
                        transform={`translate(${node.x} ${node.y})`}
                        className="cursor-pointer focus:outline-none"
                        onClick={() => setSelectedStepId(step.step.id)}
                        onKeyDown={(e) => {
                          if (e.key === 'Enter' || e.key === ' ') {
                            e.preventDefault()
                            setSelectedStepId(step.step.id)
                          }
                        }}
                      >
                        <rect
                          width={node.width}
                          height={node.height}
                          rx={10}
                          fill="var(--app-surface)"
                          stroke={stroke}
                          strokeWidth={isSelected ? 2.4 : 1.5}
                        />
                        <text x={12} y={22} fill="var(--app-fg)" fontSize={12} fontWeight={600}>
                          {step.order + 1}. {step.step.id}
                        </text>
                        <text
                          x={12}
                          y={40}
                          fill="var(--app-fg-muted)"
                          fontSize={10}
                          fontFamily="monospace"
                        >
                          {step.step.domain}:{step.step.action} ·{' '}
                          {step.cached ? t.wave3.buildCachedBadge : t.wave3.buildPendingBadge}
                        </text>
                      </g>
                    )
                  })}
                </svg>
              </AppScrollArea>

              <div className="space-y-3 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3 text-xs">
                {selectedStep ? (
                  <>
                    <div className="flex items-center justify-between gap-2">
                      <span className="truncate font-mono font-semibold text-[var(--app-fg)]">
                        {selectedStep.step.id}
                      </span>
                      <Badge variant={selectedStep.cached ? 'success' : 'warning'}>
                        {selectedStep.cached ? t.wave3.buildCachedBadge : t.wave3.buildPendingBadge}
                      </Badge>
                    </div>
                    <div className="font-mono text-[11px] text-[var(--app-fg-muted)]">
                      {selectedStep.step.domain}:{selectedStep.step.action}
                    </div>
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-[var(--app-fg-muted)]">
                        {t.wave4.buildCacheKeyLabel}
                      </span>
                      <code className="max-w-44 truncate font-mono text-[11px] text-[var(--app-fg)]">
                        {selectedStep.cacheKey}
                      </code>
                    </div>
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-[var(--app-fg-muted)]">{t.wave4.buildInputsLabel}</span>
                      <span className="font-mono text-[var(--app-fg)]">
                        {selectedStep.inputCount}
                      </span>
                    </div>
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-[var(--app-fg-muted)]">
                        {t.wave4.buildDependsOnLabel}
                      </span>
                      <span className="truncate font-mono text-[var(--app-fg)]">
                        {(selectedStep.step.dependsOn ?? []).join(', ') || t.app.none}
                      </span>
                    </div>
                    <Button
                      size="sm"
                      variant="default"
                      data-action-layout="block"
                      className="w-full"
                      disabled={buildMutation.isPending}
                      onClick={() => buildMutation.mutate(selectedStep.step.id)}
                    >
                      <Play className="h-3.5 w-3.5" />
                      {buildMutation.isPending
                        ? t.wave4.buildTargetRunning
                        : t.wave4.buildRunTarget}
                    </Button>
                  </>
                ) : (
                  <p className="text-[var(--app-fg-muted)]">{t.wave4.buildSelectStepHint}</p>
                )}
              </div>
            </div>
          )}

          {lastBuild ? (
            <div className="space-y-2 border-t border-[var(--app-border)] pt-3 text-xs">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="font-semibold text-[var(--app-fg)]">
                  {t.wave4.buildWaterfallTitle}
                </span>
                <span className="font-mono text-[11px] text-[var(--app-fg-muted)]">
                  {t.wave3.buildSummary
                    .replace('{steps}', String(lastBuild.stepsTotal))
                    .replace('{hits}', String(lastBuild.cacheHits))
                    .replace('{executed}', String(lastBuild.executed))
                    .replace('{ms}', String(lastBuild.durationMs))}
                </span>
              </div>
              <div className="space-y-1.5">
                {lastBuild.steps.map((item) => {
                  const pct = Math.max(4, Math.round((item.durationMs / maxDurationMs) * 100))
                  const failed = item.status === 'failed' || Boolean(item.error)
                  return (
                    <div key={item.stepId} className="space-y-0.5">
                      <div className="flex items-center justify-between gap-2 font-mono text-[11px]">
                        <span className="truncate text-[var(--app-fg)]">{item.stepId}</span>
                        <div className="flex items-center gap-1.5">
                          <Badge
                            variant={failed ? 'danger' : item.cached ? 'success' : 'info'}
                            className="text-[10px]"
                          >
                            {failed
                              ? t.wave4.buildWaterfallFailed
                              : item.cached
                                ? t.wave4.buildWaterfallHit
                                : t.wave4.buildWaterfallRan}
                          </Badge>
                          <span className="text-[var(--app-fg-muted)]">{item.durationMs} ms</span>
                        </div>
                      </div>
                      <div className="h-2 w-full overflow-hidden rounded-full bg-[var(--app-surface-muted)]">
                        <div
                          className="h-full rounded-full"
                          style={{
                            width: `${pct}%`,
                            backgroundColor: failed
                              ? 'var(--app-danger)'
                              : item.cached
                                ? 'var(--app-success)'
                                : 'var(--app-primary)',
                          }}
                        />
                      </div>
                    </div>
                  )
                })}
              </div>
            </div>
          ) : null}
        </CardContent>
      </Card>

      <BuildCachePanel workspaceSlug={workspaceSlug} selectedStepId={selectedStep?.step.id} />
    </div>
  )
}
