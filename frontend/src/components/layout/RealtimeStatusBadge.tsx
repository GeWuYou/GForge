import * as Tooltip from '@radix-ui/react-tooltip'
import { triggerRealtimeReconnect } from '@/api/useRealtimeStream'
import { useAppStore } from '@/app/store'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'

export function RealtimeStatusBadge() {
  const { t } = useI18n()
  const status = useAppStore((s) => s.realtimeStatus)

  const isConnected = status === 'connected'
  const isReconnecting = status === 'reconnecting' || status === 'connecting'

  const label = t.stream[status]
  const tooltip = isConnected ? t.stream.tooltipConnected : t.stream.tooltipReconnect

  const toneClass = isConnected
    ? 'bg-[var(--app-success-soft)] text-[var(--app-success)] border-[var(--app-success-border)]'
    : isReconnecting
      ? 'bg-[var(--app-warning-soft)] text-[var(--app-warning)] border-[var(--app-warning-border)]'
      : 'bg-[var(--app-danger-soft)] text-[var(--app-danger)] border-[var(--app-danger-border)]'

  const content = (
    <>
      <span className="relative flex h-2 w-2 shrink-0" aria-hidden="true">
        {isConnected || isReconnecting ? (
          <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-current opacity-65" />
        ) : null}
        <span className="relative inline-flex h-2 w-2 rounded-full bg-current" />
      </span>
      <span className="hidden sm:inline">{label}</span>
    </>
  )

  const pillClass = cn(
    'inline-flex h-8 min-w-8 select-none items-center justify-center gap-1.5 whitespace-nowrap rounded-full border px-2.5 text-xs font-medium transition-colors',
    toneClass,
  )

  return (
    <Tooltip.Provider delayDuration={200}>
      <Tooltip.Root>
        <Tooltip.Trigger asChild>
          {isConnected ? (
            <span
              role="status"
              data-testid="realtime-status-badge"
              data-status={status}
              aria-label={label}
              className={pillClass}
            >
              {content}
            </span>
          ) : (
            <button
              type="button"
              data-testid="realtime-status-badge"
              data-status={status}
              aria-label={`${label} — ${t.stream.reconnectAria}`}
              onClick={() => triggerRealtimeReconnect()}
              className={cn(
                pillClass,
                'cursor-pointer hover:opacity-85 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--app-ring)]',
              )}
            >
              {content}
            </button>
          )}
        </Tooltip.Trigger>
        <Tooltip.Portal>
          <Tooltip.Content
            side="bottom"
            sideOffset={6}
            className="z-50 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-raised)] px-2.5 py-1.5 text-xs text-[var(--app-fg)] shadow-[var(--app-shadow-floating)]"
          >
            {tooltip}
          </Tooltip.Content>
        </Tooltip.Portal>
      </Tooltip.Root>
    </Tooltip.Provider>
  )
}
