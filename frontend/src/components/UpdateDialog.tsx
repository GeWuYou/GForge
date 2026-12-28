import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AppErrorFeedback, AppIdentifier } from '@gewuyou/gkit-ui'
import {
  ArrowUpCircle,
  Check,
  Copy,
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
  AppDialogContent,
  AppDialogDescription,
  AppDialogFooter,
  AppDialogHeader,
  AppDialogTitle,
} from './AppDialog'
import { AppHorizontalScroll, AppScrollArea } from './AppScrollArea'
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
  const [copied, setCopied] = useState(false)

  const checkQuery = useQuery({
    queryKey: ['update', channel],
    queryFn: ({ signal }) => checkUpdate(channel, signal),
    enabled: open,
    retry: false,
  })

  const applyMutation = useMutation({
    mutationFn: () => applyUpdate({ channel, restartDaemon: true }),
    onSuccess: (result) => {
      setAppliedResult(result)
      if (result.updated) {
        if (result.restarting) {
          setWatchingTarget(result.latestTag)
          setReconnecting(false)
          setUpgradedReady(false)
        } else {
          setUpgradedReady(true)
        }
      }
      void queryClient.invalidateQueries({ queryKey: ['update'] })
    },
    onError: (err: Error) => {
      showToast('error', err.message)
    },
  })

  // Poll /api/v1/health while the daemon restarts with the swapped release binary.
  useEffect(() => {
    if (!open || !watchingTarget) return
    let cancelled = false
    const targetNorm = normalizeVer(watchingTarget)

    const tick = async () => {
      try {
        const health = await getHealth()
        if (cancelled) return
        setReconnecting(false)
        if (health.status === 'ok' && normalizeVer(health.version) === targetNorm) {
          setUpgradedReady(true)
          setWatchingTarget(null)
          void queryClient.invalidateQueries({ queryKey: ['health'] })
          void queryClient.invalidateQueries({ queryKey: ['daemon'] })
          void queryClient.invalidateQueries({ queryKey: ['update'] })
        }
      } catch {
        if (!cancelled) setReconnecting(true)
      }
    }

    const id = window.setInterval(() => void tick(), 1000)
    return () => {
      cancelled = true
      window.clearInterval(id)
    }
  }, [open, watchingTarget, queryClient])

  const info = appliedResult ?? checkQuery.data
  const displayCommit = (info?.gitCommit ?? gitCommit ?? '').trim()
  const shortCommit = displayCommit && displayCommit !== 'unknown' ? displayCommit.slice(0, 7) : '—'
  const hasCheckIssue = Boolean(info?.checkError || info?.fromCache)
  const canOneClickApply = Boolean(info?.updateAvailable && info?.canApply !== false)

  const progressStage: UpdateStage | null = applyMutation.isPending
    ? 'applying'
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

  const handleCopyManual = async () => {
    try {
      await navigator.clipboard.writeText(manualCommand)
      setCopied(true)
      showToast('success', t.app.copied)
      window.setTimeout(() => setCopied(false), 1800)
    } catch {
      showToast('error', t.app.unknownError)
    }
  }

  const handleCheckNow = async () => {
    setAppliedResult(null)
    setUpgradedReady(false)
    const res = await checkQuery.refetch()
    if (res.data?.checkError) {
      showToast('error', res.data.checkError)
      return
    }
    if (res.data) {
      showToast(
        'info',
        res.data.updateAvailable
          ? `${t.update.statusAvailable}: ${res.data.latestTag}`
          : t.update.statusUpToDate,
      )
    }
  }

  const errorMsg =
    applyMutation.error instanceof Error
      ? applyMutation.error.message
      : checkQuery.error instanceof Error
        ? checkQuery.error.message
        : null

  return (
    <AppDialog open={open} onOpenChange={onOpenChange}>
      <AppDialogContent closeLabel={t.app.close} className="sm:max-w-2xl">
        <AppDialogHeader>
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

        <div className="space-y-4 pt-3">
          {/* 4-Card Version Summary Grid (aligned with MergeRail) */}
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
            <div className="rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3">
              <div className="text-xs text-[var(--app-fg-muted)]">{t.update.currentVersion}</div>
              <div className="mt-1 truncate font-mono text-sm font-semibold text-[var(--app-fg)]">
                {info?.currentVersion ?? currentVersion}
              </div>
            </div>
            <div className="rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3">
              <div className="text-xs text-[var(--app-fg-muted)]">{t.update.latestVersion}</div>
              <div className="mt-1 flex items-center gap-1.5">
                <span className="truncate font-mono text-sm font-semibold text-[var(--app-fg)]">
                  {info?.latestTag ?? '—'}
                </span>
                {info?.updateAvailable ? (
                  <AppBadge tone="primary">{t.update.newBadge}</AppBadge>
                ) : null}
              </div>
            </div>
            <div className="rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3">
              <div className="text-xs text-[var(--app-fg-muted)]">{t.update.commit}</div>
              <div className="mt-1 font-mono text-sm text-[var(--app-fg)]">{shortCommit}</div>
            </div>
            <div className="rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3">
              <div className="text-xs text-[var(--app-fg-muted)]">{t.update.channelLabel}</div>
              <div className="mt-1">
                <AppSelect
                  layout="inline"
                  value={channel}
                  onValueChange={(val) => {
                    setAppliedResult(null)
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
              {checkQuery.isFetching ? (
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
                checkQuery.isFetching || Boolean(progressStage && progressStage !== 'succeeded')
              }
            >
              <RefreshCw className={`h-3.5 w-3.5 ${checkQuery.isFetching ? 'animate-spin' : ''}`} />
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
              <AppScrollArea className="max-h-40 rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)]">
                <div className="space-y-1 p-3 text-xs leading-relaxed">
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
              </AppScrollArea>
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
              <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
                <AppHorizontalScroll className="min-w-0 flex-1 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface)]">
                  <code className="block px-2.5 py-1.5 font-mono text-[11px] whitespace-nowrap text-[var(--app-fg)]">
                    {manualCommand}
                  </code>
                </AppHorizontalScroll>
                <AppButton size="sm" variant="secondary" onClick={() => void handleCopyManual()}>
                  {copied ? (
                    <Check className="h-3.5 w-3.5 text-[var(--app-success)]" />
                  ) : (
                    <Copy className="h-3.5 w-3.5" />
                  )}
                  <span>{copied ? t.app.copied : t.app.copy}</span>
                </AppButton>
              </div>
            </div>
          ) : null}

          {errorMsg ? <AppErrorFeedback tone="error" message={errorMsg} /> : null}
        </div>

        <AppDialogFooter>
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
