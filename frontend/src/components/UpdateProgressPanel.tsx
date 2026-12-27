import { Check, CheckCircle2, Loader2, RefreshCw } from 'lucide-react'
import { AppButton } from '@/components/AppButton'
import { useI18n } from '@/locales'

export type UpdateStage = 'applying' | 'restarting' | 'succeeded'

export interface UpdateProgressPanelProps {
  stage: UpdateStage
  reconnecting: boolean
  targetVersion: string
  message?: string
}

const STAGE_ORDER: readonly UpdateStage[] = ['applying', 'restarting', 'succeeded']

export function UpdateProgressPanel({
  stage,
  reconnecting,
  targetVersion,
  message,
}: UpdateProgressPanelProps) {
  const { t } = useI18n()
  const activeIdx = STAGE_ORDER.indexOf(stage)
  const isSucceeded = stage === 'succeeded'

  const steps: { key: UpdateStage; label: string }[] = [
    { key: 'applying', label: t.update.stageApplying },
    { key: 'restarting', label: t.update.stageRestarting },
    { key: 'succeeded', label: t.update.stageReady },
  ]

  return (
    <div className="space-y-3 rounded-xl border border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] p-4">
      <div className="flex items-center justify-between gap-2">
        <span className="flex items-center gap-2 text-sm font-semibold text-[var(--app-fg)]">
          {isSucceeded ? (
            <CheckCircle2 className="h-4 w-4 text-[var(--app-success)]" />
          ) : (
            <Loader2 className="h-4 w-4 animate-spin text-[var(--app-primary)]" />
          )}
          <span>{t.update.progressTitle}</span>
        </span>
        <span className="font-mono text-xs text-[var(--app-fg-muted)]">{targetVersion}</span>
      </div>

      <div className="grid grid-cols-3 gap-2">
        {steps.map((step, idx) => {
          const done = isSucceeded || idx < activeIdx
          const active = !isSucceeded && idx === activeIdx
          return (
            <div
              key={step.key}
              className={`flex items-center gap-1.5 rounded-lg border px-2.5 py-2 text-xs font-medium ${
                done
                  ? 'border-[var(--app-success-border)] bg-[var(--app-success-soft)] text-[var(--app-success)]'
                  : active
                    ? 'border-[var(--app-primary-border)] bg-[var(--app-surface)] text-[var(--app-primary-text)]'
                    : 'border-[var(--app-border)] bg-[var(--app-surface)] text-[var(--app-fg-faint)]'
              }`}
            >
              {done ? (
                <Check className="h-3.5 w-3.5 shrink-0" />
              ) : (
                <span className="h-1.5 w-1.5 shrink-0 rounded-full bg-current" />
              )}
              <span className="truncate">{step.label}</span>
            </div>
          )
        })}
      </div>

      <p className="text-xs text-[var(--app-fg-muted)]">
        {isSucceeded
          ? t.update.succeededMessage
          : reconnecting
            ? t.update.reconnectingMessage
            : (message ?? t.update.applying)}
      </p>

      {isSucceeded ? (
        <AppButton size="sm" variant="primary" onClick={() => window.location.reload()}>
          <RefreshCw className="h-3.5 w-3.5" />
          <span>{t.update.reloadNow}</span>
        </AppButton>
      ) : null}
    </div>
  )
}
