import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AppErrorFeedback,
  AppMeter,
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from '@gewuyou/gkit-ui'
import {
  CheckCircle2,
  Cpu,
  Download,
  ExternalLink,
  FileText,
  Gauge,
  Play,
  RefreshCw,
  XCircle,
} from 'lucide-react'
import {
  getWorkspaceBudgets,
  getWorkspaceBuildPlan,
  getWorkspaceSbom,
  runWorkspaceBuild,
  type BuildRunResponse,
  type SbomFormat,
} from '@/api/client'
import { formatApiError } from '@/api/formatError'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'

function triggerJsonDownload(filename: string, payload: unknown): void {
  if (typeof document === 'undefined' || typeof URL.createObjectURL !== 'function') return
  const blob = new Blob([JSON.stringify(payload, null, 2)], { type: 'application/json' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}

export interface WorkspaceWave3CardsProps {
  workspaceSlug: string
}

export function WorkspaceWave3Cards({ workspaceSlug }: WorkspaceWave3CardsProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [lastBuild, setLastBuild] = useState<BuildRunResponse | null>(null)
  const [exportingFormat, setExportingFormat] = useState<SbomFormat | null>(null)

  useEffect(() => {
    setLastBuild(null)
    setExportingFormat(null)
  }, [workspaceSlug])

  const budgetsQuery = useQuery({
    queryKey: ['workspace-budgets', workspaceSlug],
    queryFn: ({ signal }) => getWorkspaceBudgets(workspaceSlug, signal),
    enabled: Boolean(workspaceSlug),
    retry: false,
  })

  const buildPlanQuery = useQuery({
    queryKey: ['workspace-build-plan', workspaceSlug],
    queryFn: ({ signal }) => getWorkspaceBuildPlan(workspaceSlug, undefined, signal),
    enabled: Boolean(workspaceSlug),
    retry: false,
  })

  const sbomQuery = useQuery({
    queryKey: ['workspace-sbom', workspaceSlug],
    queryFn: ({ signal }) => getWorkspaceSbom(workspaceSlug, 'json', signal),
    enabled: Boolean(workspaceSlug),
    retry: false,
  })

  const runBuildMutation = useMutation({
    mutationFn: () => runWorkspaceBuild(workspaceSlug, {}),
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
      void queryClient.invalidateQueries({ queryKey: ['workspace-budgets', workspaceSlug] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const exportSbomMutation = useMutation({
    mutationFn: async (format: 'cyclonedx' | 'spdx') => {
      setExportingFormat(format)
      const res = await getWorkspaceSbom(workspaceSlug, format)
      triggerJsonDownload(`${workspaceSlug}-sbom-${format}.json`, res.document)
      return { format, assetCount: res.assetCount }
    },
    onSuccess: ({ format, assetCount }) => {
      showToast(
        'success',
        t.wave3.sbomExportedToast
          .replace('{format}', format === 'cyclonedx' ? 'CycloneDX' : 'SPDX')
          .replace('{count}', String(assetCount)),
      )
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
    onSettled: () => setExportingFormat(null),
  })

  const budgets = budgetsQuery.data
  const plan = buildPlanQuery.data
  const sbom = sbomQuery.data

  const orderedSteps = plan ? [...plan.steps].sort((a, b) => a.order - b.order) : []
  const cachedStepsCount = orderedSteps.filter((s) => s.cached).length
  const cacheHitPct =
    orderedSteps.length > 0 ? Math.round((cachedStepsCount / orderedSteps.length) * 100) : 0
  const failedBudgetFindings = (budgets?.findings ?? []).filter((f) => !f.passed)
  const licenseEntries = Object.entries(sbom?.licenseBreakdown ?? {}).slice(0, 5)

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
      {/* 1. Runtime Budgets Card */}
      <Card data-testid="workspace-budgets-card">
        <CardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <Gauge className="h-4 w-4 text-[var(--app-primary)]" />
            <CardTitle as="h2">{t.wave3.budgetsTitle}</CardTitle>
          </div>
          <div className="flex items-center gap-1.5">
            {budgets ? (
              <>
                <Badge variant="info" className="font-mono text-[10px]">
                  {budgets.vramFormat}
                </Badge>
                <Badge variant={budgets.passed ? 'success' : 'danger'}>
                  {budgets.passed ? (
                    <CheckCircle2 className="h-3 w-3" />
                  ) : (
                    <XCircle className="h-3 w-3" />
                  )}
                  <span>
                    {budgets.passed
                      ? t.wave3.budgetsPassed
                      : t.wave3.budgetsFailed.replace('{count}', String(budgets.failCount))}
                  </span>
                </Badge>
              </>
            ) : null}
            <Button
              size="iconSm"
              variant="ghost"
              aria-label={t.wave3.budgetsRefresh}
              disabled={budgetsQuery.isFetching}
              onClick={() => void budgetsQuery.refetch()}
            >
              <RefreshCw className="h-3.5 w-3.5" />
            </Button>
          </div>
        </CardHeader>
        <CardContent className="space-y-3 text-xs">
          {budgets ? (
            <>
              <AppMeter
                label={t.wave3.budgetsVramLabel}
                value={budgets.totalVramMb}
                max={Math.max(1, budgets.maxTotalVramMb)}
                thresholds={{
                  warn: budgets.maxTotalVramMb * 0.75,
                  danger: budgets.maxTotalVramMb * 0.95,
                }}
                formatValue={(val, max) =>
                  `${val.toFixed(1)} / ${max.toFixed(0)} MB (${budgets.vramUtilizationPct.toFixed(0)}%)`
                }
              />
              <AppMeter
                label={t.wave3.budgetsAudioLabel}
                value={budgets.totalAudioMb}
                max={Math.max(1, budgets.maxAudioBankMb)}
                thresholds={{
                  warn: budgets.maxAudioBankMb * 0.75,
                  danger: budgets.maxAudioBankMb * 0.95,
                }}
                formatValue={(val, max) =>
                  `${val.toFixed(1)} / ${max.toFixed(0)} MB (${budgets.audioUtilizationPct.toFixed(0)}%)`
                }
              />
              <div className="flex flex-wrap items-center gap-1.5 font-mono text-[10px]">
                <Badge variant="neutral">
                  {t.wave3.budgetsTextures.replace('{count}', String(budgets.textureCount))}
                </Badge>
                <Badge variant="neutral">
                  {t.wave3.budgetsAudioFiles.replace('{count}', String(budgets.audioCount))}
                </Badge>
              </div>
              {failedBudgetFindings.length > 0 ? (
                <div className="space-y-1 border-t border-[var(--app-border)] pt-2">
                  {failedBudgetFindings.slice(0, 3).map((finding, idx) => (
                    <div
                      key={`${finding.gate}-${idx}`}
                      className="rounded border border-[var(--app-danger-border)] bg-[var(--app-danger-soft)] px-2 py-1 text-[11px] text-[var(--app-danger)]"
                    >
                      <span className="mr-1.5 font-mono font-semibold">{finding.gate}</span>
                      <span>{finding.message}</span>
                    </div>
                  ))}
                </div>
              ) : null}
            </>
          ) : budgetsQuery.isError ? (
            <AppErrorFeedback
              message={formatApiError(budgetsQuery.error, t.errorBoundary.queryFailed)}
              retryLabel={t.app.retry}
              onRetry={() => void budgetsQuery.refetch()}
            />
          ) : (
            <p className="text-[var(--app-fg-muted)]">
              {budgetsQuery.isLoading ? t.app.loading : t.wave3.budgetsEmpty}
            </p>
          )}
        </CardContent>
      </Card>

      {/* 2. Build Pipeline DAG Card */}
      <Card data-testid="workspace-build-dag-card">
        <CardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <Cpu className="h-4 w-4 text-[var(--app-primary)]" />
            <CardTitle as="h2">{t.wave3.buildTitle}</CardTitle>
          </div>
          <div className="flex items-center gap-1.5">
            {workspaceSlug ? (
              <Link
                to={`/w/${encodeURIComponent(workspaceSlug)}/pipeline?tab=build`}
                className="inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs font-medium text-[var(--app-primary-text)] no-underline hover:bg-[var(--app-surface-muted)]"
              >
                <ExternalLink className="h-3 w-3" />
                <span>{t.wave4.openVisualInspector}</span>
              </Link>
            ) : null}
            <Button
              size="sm"
              variant="default"
              disabled={runBuildMutation.isPending}
              onClick={() => runBuildMutation.mutate()}
            >
              <Play className="h-3 w-3" />
              {runBuildMutation.isPending ? t.wave3.buildRunning : t.wave3.buildRun}
            </Button>
          </div>
        </CardHeader>
        <CardContent className="space-y-3 text-xs">
          {plan ? (
            <>
              <div className="flex flex-wrap items-center gap-1.5 font-mono text-[10px]">
                <Badge variant="neutral">
                  {t.wave3.buildStepsCount.replace('{count}', String(orderedSteps.length))}
                </Badge>
                <Badge variant={cacheHitPct === 100 ? 'success' : 'info'}>
                  {t.wave3.buildCacheHitRate.replace('{pct}', String(cacheHitPct))}
                </Badge>
              </div>
              {orderedSteps.length === 0 ? (
                <p className="text-[var(--app-fg-muted)]">{t.wave3.buildNoSteps}</p>
              ) : (
                <div className="space-y-1.5">
                  {orderedSteps.slice(0, 6).map((item) => (
                    <div
                      key={item.step.id}
                      className="flex items-center justify-between gap-2 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-2.5 py-1.5"
                    >
                      <div className="min-w-0 flex-1">
                        <div className="truncate font-mono text-[11px] font-medium text-[var(--app-fg)]">
                          {item.order + 1}. {item.step.id}
                        </div>
                        <div className="truncate font-mono text-[10px] text-[var(--app-fg-faint)]">
                          {item.step.domain}:{item.step.action}
                        </div>
                      </div>
                      <Badge
                        variant={item.cached ? 'success' : 'warning'}
                        className="shrink-0 font-mono text-[10px]"
                      >
                        {item.cached ? t.wave3.buildCachedBadge : t.wave3.buildPendingBadge}
                      </Badge>
                    </div>
                  ))}
                </div>
              )}
            </>
          ) : buildPlanQuery.isError ? (
            <AppErrorFeedback
              message={formatApiError(buildPlanQuery.error, t.errorBoundary.queryFailed)}
              retryLabel={t.app.retry}
              onRetry={() => void buildPlanQuery.refetch()}
            />
          ) : (
            <p className="text-[var(--app-fg-muted)]">
              {buildPlanQuery.isLoading ? t.app.loading : t.wave3.buildNoSteps}
            </p>
          )}

          {lastBuild ? (
            <div className="space-y-1 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5">
              <div className="flex items-center justify-between gap-2">
                <Badge variant={lastBuild.passed ? 'success' : 'danger'}>
                  {lastBuild.passed ? t.wave3.buildLastRunPassed : t.wave3.buildLastRunFailed}
                </Badge>
                <span className="font-mono text-[10px] text-[var(--app-fg-faint)]">
                  {lastBuild.durationMs} ms
                </span>
              </div>
              <p className="font-mono text-[10px] text-[var(--app-fg-muted)]">
                {t.wave3.buildSummary
                  .replace('{steps}', String(lastBuild.stepsTotal))
                  .replace('{hits}', String(lastBuild.cacheHits))
                  .replace('{executed}', String(lastBuild.executed))
                  .replace('{ms}', String(lastBuild.durationMs))}
              </p>
            </div>
          ) : null}
        </CardContent>
      </Card>

      {/* 3. SBOM & License Summary Card */}
      <Card data-testid="workspace-sbom-card">
        <CardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <FileText className="h-4 w-4 text-[var(--app-primary)]" />
            <CardTitle as="h2">{t.wave3.sbomTitle}</CardTitle>
          </div>
          {sbom ? (
            <Badge variant="neutral" className="font-mono text-[10px]">
              {sbom.assetCount} {t.wave3.sbomAssets}
            </Badge>
          ) : null}
        </CardHeader>
        <CardContent className="space-y-3 text-xs">
          {sbom ? (
            <>
              <div className="grid grid-cols-3 gap-1.5 text-center font-mono">
                <div className="rounded bg-[var(--app-surface-muted)] p-2">
                  <div className="text-[10px] text-[var(--app-fg-faint)]">
                    {t.wave3.sbomLicensed}
                  </div>
                  <div className="text-sm font-semibold text-[var(--app-success)]">
                    {sbom.licensedCount}
                  </div>
                </div>
                <div className="rounded bg-[var(--app-surface-muted)] p-2">
                  <div className="text-[10px] text-[var(--app-fg-faint)]">
                    {t.wave3.sbomUnlicensed}
                  </div>
                  <div className="text-sm font-semibold text-[var(--app-warning)]">
                    {sbom.unlicensedCount}
                  </div>
                </div>
                <div className="rounded bg-[var(--app-surface-muted)] p-2">
                  <div className="text-[10px] text-[var(--app-fg-faint)]">
                    {t.wave3.sbomAiDisclosed}
                  </div>
                  <div className="text-sm font-semibold text-[var(--app-fg)]">
                    {sbom.aiDisclosedCount}
                  </div>
                </div>
              </div>

              {sbom.missingAiDisclosureCount > 0 ? (
                <Badge variant="warning" className="font-mono text-[10px]">
                  {t.wave3.sbomMissingAi.replace('{count}', String(sbom.missingAiDisclosureCount))}
                </Badge>
              ) : null}

              {licenseEntries.length > 0 ? (
                <div className="flex flex-wrap gap-1">
                  {licenseEntries.map(([spdx, count]) => (
                    <Badge key={spdx} variant="info" className="font-mono text-[10px]">
                      {spdx}: {count}
                    </Badge>
                  ))}
                </div>
              ) : null}

              <div className="flex flex-wrap items-center gap-1.5 pt-1">
                <Button
                  size="sm"
                  variant="secondary"
                  disabled={exportSbomMutation.isPending}
                  onClick={() => exportSbomMutation.mutate('cyclonedx')}
                >
                  <Download className="h-3.5 w-3.5" />
                  {exportingFormat === 'cyclonedx'
                    ? t.wave3.sbomExporting
                    : t.wave3.sbomExportCycloneDx}
                </Button>
                <Button
                  size="sm"
                  variant="secondary"
                  disabled={exportSbomMutation.isPending}
                  onClick={() => exportSbomMutation.mutate('spdx')}
                >
                  <Download className="h-3.5 w-3.5" />
                  {exportingFormat === 'spdx' ? t.wave3.sbomExporting : t.wave3.sbomExportSpdx}
                </Button>
              </div>
            </>
          ) : sbomQuery.isError ? (
            <AppErrorFeedback
              message={formatApiError(sbomQuery.error, t.errorBoundary.queryFailed)}
              retryLabel={t.app.retry}
              onRetry={() => void sbomQuery.refetch()}
            />
          ) : (
            <p className="text-[var(--app-fg-muted)]">
              {sbomQuery.isLoading ? t.app.loading : t.wave3.sbomEmpty}
            </p>
          )}
        </CardContent>
      </Card>
    </div>
  )
}
