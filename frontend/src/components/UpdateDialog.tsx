import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AppCodeBlock, AppErrorFeedback, AppIdentifier, AppStatCard } from '@gewuyou/gkit-ui'
import {
  ArrowUpCircle,
  ExternalLink,
  Loader2,
  RefreshCw,
  ShieldAlert,
  ShieldCheck,
  Sparkles,
} from 'lucide-react'
import { applyUpdate, checkUpdate, getHealth, type UpdateResult } from '@/api/client'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'
import { AppBadge } from './AppBadge'
import { AppButton } from './AppButton'
import {
  AppDialog,
  AppDialogBody,
  AppDialogContent,
  AppDialogDescription,
  AppDialogFooter,
  AppDialogHeader,
  AppDialogTitle,
} from './AppDialog'
import { AppSelect } from './AppSelect'
import { UpdateProgressPanel, type UpdateStage } from './UpdateProgressPanel'

export interface UpdateDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  currentVersion: string
  gitCommit?: string
}

function normalizeVer(v?: string): string {
  return (v ?? '').trim().replace(/^v/, '')
}

export function UpdateDialog({ open, onOpenChange, currentVersion, gitCommit }: UpdateDialogProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [channel, setChannel] = useState<'stable' | 'beta'>('stable')
  const [appliedResult, setAppliedResult] = useState<UpdateResult | null>(null)
  const [watchingTarget, setWatchingTarget] = useState<string | null>(null)
  const [reconnecting, setReconnecting] = useState(false)
  const [upgradedReady, setUpgradedReady] = useState(false)
  const [restartTimedOut, setRestartTimedOut] = useState(false)
  const [isRefreshing, setIsRefreshing] = useState(false)
  const [refreshError, setRefreshError] = useState<string | null>(null)

  const checkQuery = useQuery({
    queryKey: ['update', channel],
    queryFn: ({ signal }) => checkUpdate(channel, signal),
    enabled: open,
    staleTime: 5 * 60_000,
    retry: false,
  })

  const applyMutation = useMutation({
    mutationFn: () => applyUpdate({ channel, restartDaemon: true }),
    onSuccess: (result) => {
      setAppliedResult(result)
      setRestartTimedOut(false)
      if (result.updated) {
        if (result.restarting) {
          setWatchingTarget(result.latestTag)
          setReconnecting(false)
          setUpgradedReady(false)
          return
        }
        setUpgradedReady(true)
      }
      void queryClient.invalidateQueries({ queryKey: ['update'] })
    },
    onError: (err: Error) => {
      showToast('error', err.message)
    },
  })

  // Reset transient state when the dialog closes.
  useEffect(() => {
    if (open) return
    setAppliedResult(null)
    setUpgradedReady(false)
    setWatchingTarget(null)
    setReconnecting(false)
    setRestartTimedOut(false)
    setRefreshError(null)
  }, [open])

  // Poll /api/v1/health while the daemon restarts with the swapped release binary (max 60s).
  useEffect(() => {
    if (!open || !watchingTarget) return
    let cancelled = false
    let activeController: AbortController | null = null
    const targetNorm = normalizeVer(watchingTarget)
    const deadline = Date.now() + 60_000

    const tick = async () => {
      if (cancelled) return
      if (Date.now() >= deadline) {
        setRestartTimedOut(true)
        setWatchingTarget(null)
        setReconnecting(false)
        return
      }
      activeController?.abort()
      const controller = new AbortController()
      activeController = controller
      try {
        const health = await getHealth(controller.signal)
        if (cancelled || controller.signal.aborted) return
        setReconnecting(false)
        if (health.status === 'ok' && normalizeVer(health.version) === targetNorm) {
          setUpgradedReady(true)
          setWatchingTarget(null)
          void queryClient.invalidateQueries({ queryKey: ['health'] })
          void queryClient.invalidateQueries({ queryKey: ['daemon'] })
          void queryClient.invalidateQueries({ queryKey: ['update'] })
        }
      } catch {
        if (!cancelled && !controller.signal.aborted) {
          setReconnecting(true)
        }
      }
    }

    const id = window.setInterval(() => void tick(), 1000)
    return () => {
      cancelled = true
      activeController?.abort()
      window.clearInterval(id)
    }
  }, [open, watchingTarget, queryClient])

  const info = appliedResult ?? checkQuery.data
  const displayCommit = (info?.gitCommit ?? gitCommit ?? '').trim()
  const shortCommit = displayCommit && displayCommit !== 'unknown' ? displayCommit.slice(0, 7) : '—'
  const hasCheckIssue = Boolean(info?.checkError || info?.fromCache)
  const canOneClickApply = Boolean(info?.updateAvailable && info?.canApply !== false)
  const isChecking = checkQuery.isFetching || isRefreshing

  const progressStage: UpdateStage | null = applyMutation.isPending
    ? 'applying'
    : restartTimedOut
      ? 'failed'
      : upgradedReady
        ? 'succeeded'
        : watchingTarget
          ? 'restarting'
          : null

  const noteLines = useMemo(() => {
    return (info?.releaseNotes ?? '')
      .split('\n')
      .map((line) => line.trim())
      .filter(Boolean)
      .slice(0, 28)
  }, [info?.releaseNotes])

  const manualCommand =
    info?.canApply === false
      ? 'curl -fsSL https://raw.githubusercontent.com/GeWuYou/GForge/main/scripts/install.sh | sh -s -- --service'
      : `gforge update apply --channel ${channel}`

  const handleCheckNow = async () => {
    setAppliedResult(null)
    setUpgradedReady(false)
    setRestartTimedOut(false)
    setRefreshError(null)
    setIsRefreshing(true)
    try {
      const res = await checkUpdate(channel, undefined, true)
      queryClient.setQueryData(['update', channel], res)
      if (res.checkError) {
        showToast('error', res.checkError)
        return
      }
      showToast(
        'info',
        res.updateAvailable
          ? `${t.update.statusAvailable}: ${res.latestTag}`
          : t.update.statusUpToDate,
      )
    } catch (err) {
      const msg = err instanceof Error ? err.message : t.app.unknownError
      setRefreshError(msg)
      showToast('error', msg)
    } finally {
      setIsRefreshing(false)
    }
  }

  const errorMsg =
    refreshError ??
    (applyMutation.error instanceof Error
      ? applyMutation.error.message
      : checkQuery.error instanceof Error
        ? checkQuery.error.message
        : null)

  return (
    <AppDialog open={open} onOpenChange={onOpenChange}>
      <AppDialogContent scrollable={false} closeLabel={t.app.close} size="2xl">
        <AppDialogHeader sticky>
          <div className="flex items-center gap-2.5">
            <span className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]">
              <Sparkles className="h-4 w-4" />
            </span>
            <div>
              <AppDialogTitle>{t.update.title}</AppDialogTitle>
              <AppDialogDescription>{t.update.description}</AppDialogDescription>
            </div>
          </div>
        </AppDialogHeader>

        <AppDialogBody>
          <div className="space-y-4">
            {/* 4-Card Version Summary Grid */}
            <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
              <AppStatCard
                label={t.update.currentVersion}
                value={info?.currentVersion ?? currentVersion}
                mono
              />
              <AppStatCard
                label={t.update.latestVersion}
                value={info?.latestTag ?? '—'}
                mono
                valueEmphasis={info?.updateAvailable ? 'gold-shimmer' : 'default'}
                valueTooltip={
                  info?.updateAvailable && info.latestTag
                    ? t.update.availableTooltip.replace('{version}', info.latestTag)
                    : undefined
                }
              />
              <AppStatCard label={t.update.commit} value={shortCommit} mono />
              <div className="rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)]/75 p-3">
                <div className="text-xs text-[var(--app-fg-muted)]">{t.update.channelLabel}</div>
                <div className="mt-1">
                  <AppSelect
                    layout="inline"
                    value={channel}
                    onValueChange={(val) => {
                      setAppliedResult(null)
                      setRestartTimedOut(false)
                      setChannel(val === 'beta' ? 'beta' : 'stable')
                    }}
                    ariaLabel={t.update.channelLabel}
                    className="h-7 px-2 text-xs"
                    options={[
                      { value: 'stable', label: t.update.channelStable },
                      { value: 'beta', label: t.update.channelBeta },
                    ]}
                  />
                </div>
              </div>
            </div>

            {/* Status & Manifest Verification Strip */}
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--app-border)] bg-[var(--app-surface)] px-3.5 py-2.5">
              <div className="flex flex-wrap items-center gap-2">
                {isChecking ? (
                  <AppBadge tone="neutral">{t.update.checking}</AppBadge>
                ) : info?.updateAvailable ? (
                  <>
                    <AppBadge tone="warning">
                      {t.update.statusAvailable}: {info.latestTag}
                    </AppBadge>
                    {hasCheckIssue ? (
                      <AppBadge tone="warning">
                        {info.fromCache ? t.update.statusCached : t.update.statusCheckFailed}
                      </AppBadge>
                    ) : null}
                  </>
                ) : hasCheckIssue ? (
                  <AppBadge tone="warning">
                    {info?.fromCache ? t.update.statusCached : t.update.statusCheckFailed}
                  </AppBadge>
                ) : info ? (
                  <AppBadge tone="success">{t.update.statusUpToDate}</AppBadge>
                ) : (
                  <AppBadge tone="neutral">{t.update.statusUnknown}</AppBadge>
                )}

                {info?.latestTag ? (
                  <AppBadge tone={info.manifestVerified ? 'success' : 'warning'}>
                    {info.manifestVerified ? (
                      <>
                        <ShieldCheck className="h-3 w-3" />
                        {t.update.manifestVerified}
                      </>
                    ) : (
                      <>
                        <ShieldAlert className="h-3 w-3" />
                        {t.update.manifestUnverified}
                      </>
                    )}
                  </AppBadge>
                ) : null}
              </div>

              <AppButton
                size="sm"
                variant="secondary"
                onClick={() => void handleCheckNow()}
                disabled={
                  isChecking ||
                  Boolean(
                    progressStage && progressStage !== 'succeeded' && progressStage !== 'failed',
                  )
                }
              >
                <RefreshCw className={`h-3.5 w-3.5 ${isChecking ? 'animate-spin' : ''}`} />
                <span>{t.update.checkNow}</span>
              </AppButton>
            </div>

            {/* Multi-Stage Live Progress Panel */}
            {progressStage ? (
              <UpdateProgressPanel
                stage={progressStage}
                reconnecting={reconnecting}
                targetVersion={info?.latestTag ?? currentVersion}
                message={info?.message}
              />
            ) : null}

            {/* Upstream Check Warning (independent of release notes visibility) */}
            {info?.checkError ? (
              <AppErrorFeedback
                tone="warning"
                title={t.update.checkFailedTitle}
                message={info.checkError}
                details={info.fromCache ? t.update.cachedNotice : undefined}
                onRetry={() => void handleCheckNow()}
                retryLabel={t.update.checkNow}
              />
            ) : null}

            {/* Release Notes */}
            {noteLines.length > 0 ? (
              <div className="space-y-1.5">
                <div className="flex items-center justify-between">
                  <span className="text-xs font-semibold text-[var(--app-fg-muted)]">
                    {t.update.releaseNotes}
                  </span>
                  {info?.releaseUrl ? (
                    <a
                      href={info.releaseUrl}
                      target="_blank"
                      rel="noreferrer"
                      className="inline-flex items-center gap-1 text-xs font-medium text-[var(--app-primary-text)] hover:underline"
                    >
                      {t.update.viewRelease}
                      <ExternalLink className="h-3 w-3" />
                    </a>
                  ) : null}
                </div>
                <div className="space-y-1 rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3 text-xs leading-relaxed">
                  {noteLines.map((line, i) => {
                    const isHeading = line.startsWith('#')
                    const clean = line.replace(/^#+\s*/, '').replace(/\*\*(.*?)\*\*/g, '$1')
                    return (
                      <div
                        key={i}
                        className={
                          isHeading
                            ? 'pt-1 font-semibold text-[var(--app-fg)]'
                            : 'break-words text-[var(--app-fg-muted)]'
                        }
                      >
                        {clean}
                      </div>
                    )
                  })}
                </div>
              </div>
            ) : info?.message ? (
              <div className="rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3 text-xs text-[var(--app-fg-muted)]">
                {info.message}
              </div>
            ) : null}

            {info?.assetSha256 ? (
              <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-3 py-2 text-xs text-[var(--app-fg-muted)]">
                <span className="font-medium">{t.update.assetSha256}</span>
                <AppIdentifier value={info.assetSha256} label={t.update.assetSha256} />
              </div>
            ) : null}

            {/* Manual CLI Fallback (shown for dev builds or when one-click apply is unavailable) */}
            {info?.canApply === false && !progressStage ? (
              <div className="space-y-2 rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3">
                <div className="text-xs font-semibold text-[var(--app-fg)]">
                  {t.update.manualTitle}
                </div>
                <p className="text-xs text-[var(--app-fg-muted)]">{t.update.manualDesc}</p>
                <AppCodeBlock
                  code={manualCommand}
                  scrollable
                  copyLabel={t.app.copy}
                  onCopied={() => showToast('success', t.app.copied)}
                />
              </div>
            ) : null}

            {errorMsg ? <AppErrorFeedback tone="error" message={errorMsg} /> : null}
          </div>
        </AppDialogBody>

        <AppDialogFooter sticky>
          <AppButton variant="secondary" onClick={() => onOpenChange(false)}>
            {t.app.close}
          </AppButton>
          {canOneClickApply && !upgradedReady ? (
            <AppButton
              variant="primary"
              onClick={() => applyMutation.mutate()}
              disabled={applyMutation.isPending || Boolean(watchingTarget)}
            >
              {applyMutation.isPending ? (
                <Loader2 className="h-4 w-4 animate-spin" />
              ) : (
                <ArrowUpCircle className="h-4 w-4" />
              )}
              <span>
                {applyMutation.isPending
                  ? t.update.applying
                  : `${t.update.applyNow} ${info?.latestTag ?? ''}`}
              </span>
            </AppButton>
          ) : null}
        </AppDialogFooter>
      </AppDialogContent>
    </AppDialog>
  )
}
