import { cn } from '@/components/cn'
import { useI18n } from '@/locales'

export interface ObservedModeSwitchProps {
  effectiveView: 'observed' | 'managed'
  observedCount: number
  managedCount: number
  onChange: (next: 'observed' | 'managed') => void
}

export function ObservedModeSwitch({
  effectiveView,
  observedCount,
  managedCount,
  onChange,
}: ObservedModeSwitchProps) {
  const { t } = useI18n()
  if (observedCount === 0) return null
  return (
    <div className="mb-3 flex flex-wrap items-center justify-between gap-2 rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface)] px-3 py-2">
      <div className="inline-flex rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-0.5">
        {(['observed', 'managed'] as const).map((m) => (
          <button
            key={m}
            type="button"
            onClick={() => onChange(m)}
            className={cn(
              'cursor-pointer rounded-md px-2.5 py-1 text-xs font-medium',
              effectiveView === m
                ? 'bg-[var(--app-primary)] text-[var(--app-on-primary)]'
                : 'text-[var(--app-fg-muted)] hover:text-[var(--app-fg)]',
            )}
          >
            {m === 'observed'
              ? `${t.observed.modeObserved} (${observedCount})`
              : `${t.observed.modeManaged} (${managedCount})`}
          </button>
        ))}
      </div>
    </div>
  )
}
