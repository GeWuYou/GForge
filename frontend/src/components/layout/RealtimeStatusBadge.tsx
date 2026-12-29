import { AppConnectionStatusBadge } from '@gewuyou/gkit-ui'
import { triggerRealtimeReconnect } from '@/api/useRealtimeStream'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'

export function RealtimeStatusBadge() {
  const { t } = useI18n()
  const status = useAppStore((s) => s.realtimeStatus)
  const isConnected = status === 'connected'

  return (
    <AppConnectionStatusBadge
      status={status}
      label={t.stream[status]}
      tooltip={isConnected ? t.stream.tooltipConnected : t.stream.tooltipReconnect}
      reconnectAriaLabel={t.stream.reconnectAria}
      onReconnect={isConnected ? undefined : () => triggerRealtimeReconnect()}
    />
  )
}
