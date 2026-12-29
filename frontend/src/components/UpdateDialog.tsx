import { useEffect, useRef, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import {
  AppErrorFeedback,
  AppReleaseUpdateDialog,
  Button,
  useReleaseUpdateController,
  type AppStageProgressProps,
  type ReleaseCheckResult,
  type ReleaseUpdateCheckStatus,
} from '@gewuyou/gkit-ui'
import { RefreshCw } from 'lucide-react'
import { applyUpdate, checkUpdate, getHealth, type UpdateResult } from '@/api/client'
import { formatApiError } from '@/api/formatError'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'

export interface UpdateDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  currentVersion: string
  gitCommit?: string
}

function mapUpdateStatus(info: UpdateResult): ReleaseUpdateCheckStatus {
  if (info.updateAvailable) return 'available'
  if (info.fromCache) return 'cached'
  if (info.checkError) return 'check-failed'
  return 'up-to-date'
}

function buildManualCommand(info: UpdateResult | null, channel: 'stable' | 'beta'): string {
  if (info?.canApply === false) {
    return 'curl -fsSL https://raw.githubusercontent.com/GeWuYou/GForge/main/scripts/install.sh | sh -s -- --service'
  }
  return `gforge update apply --channel ${channel}`
}

export function UpdateDialog({ open, onOpenChange, currentVersion, gitCommit }: UpdateDialogProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [latestMeta, setLatestMeta] = useState<UpdateResult | null>(null)
  const [upgradedReady, setUpgradedReady] = useState(false)
  const forceRefreshRef = useRef(false)

  const controller = useReleaseUpdateController({
    initialChannel: 'stable',
    initialCurrentVersion: currentVersion,
    pollIntervalMs: 1_000,
    pollTimeoutMs: 60_000,
    formatError: (err) => formatApiError(err, t.app.unknownError),
    check: async (ch): Promise<ReleaseCheckResult> => {
      const activeChannel: 'stable' | 'beta' = ch === 'beta' ? 'beta' : 'stable'
      const forceRefresh = forceRefreshRef.current
      forceRefreshRef.current = false
      const res = forceRefresh
        ? await checkUpdate(activeChannel, undefined, true)
        : await checkUpdate(activeChannel)
      queryClient.setQueryData(['update', activeChannel], res)
      setLatestMeta(res)
      if (forceRefresh) {
        if (res.checkError) {
          showToast('error', formatApiError(res.checkError, t.app.unknownError))
        } else {
          showToast(
            'info',
            res.updateAvailable
              ? `${t.update.statusAvailable}: ${res.latestTag}`
              : t.update.statusUpToDate,
          )
        }
      }
      return {
        status: mapUpdateStatus(res),
        currentVersion: res.currentVersion,
        latestVersion: res.latestTag ?? '—',
        commit: res.gitCommit ?? gitCommit ?? null,
        manifestVerified: res.latestTag ? Boolean(res.manifestVerified) : null,
        releaseNotes: res.releaseNotes ?? res.message ?? null,
        releaseUrl: res.releaseUrl ?? null,
        assetSha256: res.assetSha256 ?? null,
        manualCommand: buildManualCommand(res, activeChannel),
        canApply: Boolean(res.updateAvailable && res.canApply !== false),
      }
    },
    apply: async () => {
      const activeChannel: 'stable' | 'beta' = controller.channel === 'beta' ? 'beta' : 'stable'
      try {
        const result = await applyUpdate({ channel: activeChannel, restartDaemon: true })
        setLatestMeta(result)
        if (result.updated) {
          if (result.restarting) {
            setUpgradedReady(false)
            return { targetVersion: result.latestTag, awaitArrival: true }
          }
          setUpgradedReady(true)
        }
        void queryClient.invalidateQueries({ queryKey: ['update'] })
        return { targetVersion: result.latestTag, awaitArrival: false }
      } catch (err) {
        showToast('error', formatApiError(err, t.app.unknownError))
        throw err
      }
    },
    pollVersion: async (signal) => {
      const health = await getHealth(signal)
      return { ok: health.status === 'ok', version: health.version }
    },
    onArrived: () => {
      setUpgradedReady(true)
      void queryClient.invalidateQueries({ queryKey: ['health'] })
      void queryClient.invalidateQueries({ queryKey: ['daemon'] })
      void queryClient.invalidateQueries({ queryKey: ['update'] })
    },
  })

  const { checkNow, reset, channel } = controller

  useEffect(() => {
    if (!open) {
      reset()
      setLatestMeta(null)
      setUpgradedReady(false)
      return
    }
    forceRefreshRef.current = false
    void checkNow(channel)
  }, [open, channel, checkNow, reset])

  const handleManualCheckNow = async () => {
    setUpgradedReady(false)
    forceRefreshRef.current = true
    const result = await controller.checkNow()
    if (!result && controller.checkError) {
      showToast('error', formatApiError(controller.checkError, t.app.unknownError))
    }
  }

  const activeChannel: 'stable' | 'beta' = controller.channel === 'beta' ? 'beta' : 'stable'
  const displayCommit = (controller.commit ?? gitCommit ?? '').trim()
  const shortCommit = displayCommit && displayCommit !== 'unknown' ? displayCommit.slice(0, 7) : '—'
  const pollingActive =
    controller.arrival.status === 'polling' || controller.arrival.status === 'reconnecting'
  const succeeded = upgradedReady || controller.arrival.arrived
  const failed = controller.arrival.timedOut

  let progress: AppStageProgressProps | null = null
  if (controller.applying || pollingActive || succeeded || failed) {
    const completedStepKeys: string[] = []
    if (!controller.applying) completedStepKeys.push('applying')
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
          : controller.arrival.reconnecting
            ? t.update.reconnectingMessage
            : (latestMeta?.message ?? t.update.applying),
      steps: [
        { key: 'applying', label: t.update.stageApplying },
        { key: 'restarting', label: t.update.stageRestarting },
        {
          key: 'ready',
          label: `${t.update.stageReady} ${controller.latestVersion ?? currentVersion}`,
        },
      ],
      activeStepKey: controller.applying
        ? 'applying'
        : pollingActive && !failed && !succeeded
          ? 'restarting'
          : null,
      failedStepKey: failed ? 'restarting' : null,
      completedStepKeys,
      footer:
        succeeded || failed ? (
          <Button size="sm" variant="default" onClick={controller.reload}>
            <RefreshCw className="h-3.5 w-3.5" />
            {t.update.reloadNow}
          </Button>
        ) : undefined,
    }
  }

  const inlineError = controller.applyError ?? null
  const checkErrorBanner = latestMeta?.checkError ?? controller.checkError ?? null

  return (
    <AppReleaseUpdateDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t.update.title}
      description={t.update.description}
      currentVersion={controller.currentVersion ?? currentVersion}
      latestVersion={controller.latestVersion ?? '—'}
      commit={shortCommit}
      channel={activeChannel}
      channels={[
        { value: 'stable', label: t.update.channelStable },
        { value: 'beta', label: t.update.channelBeta },
      ]}
      onChannelChange={(val) => {
        setUpgradedReady(false)
        controller.setChannel(val === 'beta' ? 'beta' : 'stable')
      }}
      status={controller.status}
      checking={controller.checking}
      manifestVerified={controller.manifestVerified}
      checkError={checkErrorBanner}
      releaseNotes={controller.releaseNotes}
      releaseUrl={controller.releaseUrl}
      assetSha256={controller.assetSha256}
      manualCommand={controller.manualCommand ?? buildManualCommand(latestMeta, activeChannel)}
      showManualFallback={latestMeta?.canApply === false && !progress}
      canApply={controller.canApply && !succeeded}
      applying={controller.applying}
      applyDisabled={controller.applying || pollingActive}
      applyLabel={`${t.update.applyNow} ${controller.latestVersion && controller.latestVersion !== '—' ? controller.latestVersion : ''}`.trim()}
      progress={progress}
      onCheckNow={() => void handleManualCheckNow()}
      onApplyNow={() => void controller.applyNow()}
      extraContent={
        inlineError ? <AppErrorFeedback tone="error" message={inlineError} /> : undefined
      }
    />
  )
}
