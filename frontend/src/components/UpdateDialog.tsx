import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AppErrorFeedback,
  AppReleaseUpdateDialog,
  useVersionArrivalPoll,
  type AppStageProgressProps,
  type ReleaseUpdateCheckStatus,
} from '@gewuyou/gkit-ui'
import { RefreshCw } from 'lucide-react'
import { applyUpdate, checkUpdate, getHealth, type UpdateResult } from '@/api/client'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'
import { AppButton } from './AppButton'

export interface UpdateDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  currentVersion: string
  gitCommit?: string
}

export function UpdateDialog({ open, onOpenChange, currentVersion, gitCommit }: UpdateDialogProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [channel, setChannel] = useState<'stable' | 'beta'>('stable')
  const [appliedResult, setAppliedResult] = useState<UpdateResult | null>(null)
  const [watchingTarget, setWatchingTarget] = useState<string | null>(null)
  const [upgradedReady, setUpgradedReady] = useState(false)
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
      if (result.updated) {
        if (result.restarting) {
          setWatchingTarget(result.latestTag)
          setUpgradedReady(false)
          return
        }
        setUpgradedReady(true)
      }
      void queryClient.invalidateQueries({ queryKey: ['update'] })
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  useEffect(() => {
    if (open) return
    setAppliedResult(null)
    setUpgradedReady(false)
    setWatchingTarget(null)
    setRefreshError(null)
  }, [open])

  const poll = useVersionArrivalPoll({
    active: open && Boolean(watchingTarget),
    targetVersion: watchingTarget,
    intervalMs: 1_000,
    timeoutMs: 60_000,
    fetchVersion: async (signal) => {
      const health = await getHealth(signal)
      return { ok: health.status === 'ok', version: health.version }
    },
    onArrived: () => {
      setUpgradedReady(true)
      setWatchingTarget(null)
      void queryClient.invalidateQueries({ queryKey: ['health'] })
      void queryClient.invalidateQueries({ queryKey: ['daemon'] })
      void queryClient.invalidateQueries({ queryKey: ['update'] })
    },
    onTimeout: () => {
      setWatchingTarget(null)
    },
  })

  const info = appliedResult ?? checkQuery.data
  const displayCommit = (info?.gitCommit ?? gitCommit ?? '').trim()
  const shortCommit = displayCommit && displayCommit !== 'unknown' ? displayCommit.slice(0, 7) : '—'
  const isChecking = checkQuery.isFetching || isRefreshing
  const canOneClickApply = Boolean(info?.updateAvailable && info?.canApply !== false)

  const status: ReleaseUpdateCheckStatus = info?.updateAvailable
    ? 'available'
    : info?.fromCache
      ? 'cached'
      : info?.checkError
        ? 'check-failed'
        : info
          ? 'up-to-date'
          : 'unknown'

  const manualCommand =
    info?.canApply === false
      ? 'curl -fsSL https://raw.githubusercontent.com/GeWuYou/GForge/main/scripts/install.sh | sh -s -- --service'
      : `gforge update apply --channel ${channel}`

  const handleCheckNow = async () => {
    setAppliedResult(null)
    setUpgradedReady(false)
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

  let progress: AppStageProgressProps | null = null
  if (applyMutation.isPending || watchingTarget || upgradedReady || poll.timedOut) {
    const failed = poll.timedOut
    const succeeded = upgradedReady
    const completedStepKeys: string[] = []
    if (!applyMutation.isPending) completedStepKeys.push('applying')
    if (succeeded) {
      completedStepKeys.push('restarting', 'ready')
    }
    progress = {
      title: failed
        ? t.update.progressTitleFailed
        : succeeded
          ? t.update.progressTitleSucceeded
          : t.update.progressTitle,
      status: failed ? 'failed' : succeeded ? 'succeeded' : 'running',
      description: failed
        ? t.update.restartTimeoutMessage
        : succeeded
          ? t.update.succeededMessage
          : poll.reconnecting
            ? t.update.reconnectingMessage
            : (info?.message ?? t.update.applying),
      steps: [
        { key: 'applying', label: t.update.stageApplying },
        { key: 'restarting', label: t.update.stageRestarting },
        { key: 'ready', label: `${t.update.stageReady} ${info?.latestTag ?? currentVersion}` },
      ],
      activeStepKey: applyMutation.isPending
        ? 'applying'
        : watchingTarget && !failed && !succeeded
          ? 'restarting'
          : null,
      failedStepKey: failed ? 'restarting' : null,
      completedStepKeys,
      footer:
        succeeded || failed ? (
          <AppButton size="sm" variant="primary" onClick={() => window.location.reload()}>
            <RefreshCw className="h-3.5 w-3.5" />
            {t.update.reloadNow}
          </AppButton>
        ) : undefined,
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
    <AppReleaseUpdateDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t.update.title}
      description={t.update.description}
      currentVersion={info?.currentVersion ?? currentVersion}
      latestVersion={info?.latestTag ?? '—'}
      commit={shortCommit}
      channel={channel}
      channels={[
        { value: 'stable', label: t.update.channelStable },
        { value: 'beta', label: t.update.channelBeta },
      ]}
      onChannelChange={(val) => {
        setAppliedResult(null)
        setChannel(val === 'beta' ? 'beta' : 'stable')
      }}
      status={status}
      checking={isChecking}
      manifestVerified={info?.latestTag ? Boolean(info.manifestVerified) : null}
      checkError={info?.checkError ?? null}
      releaseNotes={info?.releaseNotes ?? info?.message ?? null}
      releaseUrl={info?.releaseUrl ?? null}
      assetSha256={info?.assetSha256 ?? null}
      manualCommand={manualCommand}
      showManualFallback={info?.canApply === false && !progress}
      canApply={canOneClickApply && !upgradedReady}
      applying={applyMutation.isPending}
      applyDisabled={applyMutation.isPending || Boolean(watchingTarget)}
      applyLabel={`${t.update.applyNow} ${info?.latestTag ?? ''}`.trim()}
      progress={progress}
      onCheckNow={() => void handleCheckNow()}
      onApplyNow={() => applyMutation.mutate()}
      extraContent={errorMsg ? <AppErrorFeedback tone="error" message={errorMsg} /> : undefined}
    />
  )
}
