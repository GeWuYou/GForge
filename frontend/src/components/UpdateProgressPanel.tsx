import {
  AppStageProgress,
  type StageProgressStatus,
  type StageProgressStep,
} from '@gewuyou/gkit-ui'
import { RefreshCw } from 'lucide-react'
import { AppButton } from '@/components/AppButton'
import { useI18n } from '@/locales'

export type UpdateStage = 'applying' | 'restarting' | 'succeeded' | 'failed'

export interface UpdateProgressPanelProps {
  stage: UpdateStage
  reconnecting: boolean
  targetVersion: string
  message?: string
}

export function UpdateProgressPanel({
  stage,
  reconnecting,
  targetVersion,
  message,
}: UpdateProgressPanelProps) {
  const { t } = useI18n()
  const isSucceeded = stage === 'succeeded'
  const isFailed = stage === 'failed'

  const status: StageProgressStatus = isSucceeded ? 'succeeded' : isFailed ? 'failed' : 'running'

  const title = isSucceeded
    ? t.update.progressTitleSucceeded
    : isFailed
      ? t.update.progressTitleFailed
      : t.update.progressTitle

  const steps: StageProgressStep[] = [
    { key: 'applying', label: t.update.stageApplying },
    { key: 'restarting', label: t.update.stageRestarting },
    { key: 'succeeded', label: t.update.stageReady },
  ]

  return (
    <AppStageProgress
      title={title}
      badge={targetVersion}
      status={status}
      steps={steps}
      activeStepKey={isFailed ? 'restarting' : stage}
      failedStepKey={isFailed ? 'restarting' : undefined}
      description={
        isSucceeded
          ? t.update.succeededMessage
          : isFailed
            ? t.update.restartTimeoutMessage
            : reconnecting
              ? t.update.reconnectingMessage
              : (message ?? t.update.applying)
      }
      footer={
        isSucceeded || isFailed ? (
          <AppButton size="sm" variant="primary" onClick={() => window.location.reload()}>
            <RefreshCw className="h-3.5 w-3.5" />
            <span>{t.update.reloadNow}</span>
          </AppButton>
        ) : undefined
      }
    />
  )
}
