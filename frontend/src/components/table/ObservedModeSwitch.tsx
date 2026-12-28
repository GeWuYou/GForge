import { AppSegmentedControl } from '@gewuyou/gkit-ui'
import { useI18n } from '@/locales'

export interface ObservedModeSwitchProps {
  effectiveView: 'observed' | 'managed'
  observedCount: number
  managedCount: number
  onChange: (next: 'observed' | 'managed') => void
  /** Render inline inside a lab header bar (no outer card wrapper). */
  inline?: boolean
}

export function ObservedModeSwitch({
  effectiveView,
  observedCount,
  managedCount,
  onChange,
  inline = false,
}: ObservedModeSwitchProps) {
  const { t } = useI18n()
  if (observedCount === 0 && effectiveView === 'managed') return null

  const control = (
    <AppSegmentedControl
      size="xs"
      scrollable
      value={effectiveView}
      onValueChange={onChange}
      options={[
        { value: 'observed', label: t.observed.modeObserved, count: observedCount },
        { value: 'managed', label: t.observed.modeManaged, count: managedCount },
      ]}
    />
  )

  if (inline) return control

  return (
    <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface)] px-3 py-2">
      {control}
    </div>
  )
}
