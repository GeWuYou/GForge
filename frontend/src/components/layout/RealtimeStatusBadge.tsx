import { AppConnectionStatusBadge } from '@gewuyou/gkit-ui'
import { triggerRealtimeReconnect, triggerRealtimeResume } from '@/api/useRealtimeStream'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'

export function RealtimeStatusBadge() {
  const { t } = useI18n()
  const status = useAppStore((s) => s.realtimeStatus)
  const paused = useAppStore((s) => s.realtimePaused)
  const bufferedCount = useAppStore((s) => s.realtimeBufferedCount)
  const isConnected = status === 'connected'

  const tooltip = paused
    ? bufferedCount > 0
      ? t.wave3.streamPausedBufferedTooltip.replace('{count}', String(bufferedCount))
      : t.wave3.streamPausedTooltip
    : isConnected
      ? t.stream.tooltipConnected
      : t.stream.tooltipReconnect

  return (
    <AppConnectionStatusBadge
      status={status}
      label={t.stream[status]}
      tooltip={tooltip}
      reconnectAriaLabel={t.stream.reconnectAria}
      onReconnect={isConnected ? undefined : () => triggerRealtimeReconnect()}
      paused={paused}
      bufferedCount={bufferedCount}
      pausedLabel={t.wave3.streamPausedLabel}
      resumeAriaLabel={t.wave3.streamResumeAria}
      onResume={paused ? () => triggerRealtimeResume() : undefined}
    />
  )
}
