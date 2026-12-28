import type { CSSProperties } from 'react'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'

export type PreviewBackdrop = 'dark' | 'mid' | 'light' | 'checker'

export function getBackdropStyle(backdrop: PreviewBackdrop): CSSProperties {
  if (backdrop === 'dark') {
    return { backgroundColor: 'var(--app-backdrop-dark)' }
  }
  if (backdrop === 'mid') {
    return { backgroundColor: 'var(--app-backdrop-mid)' }
  }
  if (backdrop === 'light') {
    return { backgroundColor: 'var(--app-backdrop-light)' }
  }
  return {
    backgroundColor: 'var(--app-backdrop-checker-a)',
    backgroundImage:
      'linear-gradient(45deg, var(--app-backdrop-checker-b) 25%, transparent 25%), ' +
      'linear-gradient(-45deg, var(--app-backdrop-checker-b) 25%, transparent 25%), ' +
      'linear-gradient(45deg, transparent 75%, var(--app-backdrop-checker-b) 75%), ' +
      'linear-gradient(-45deg, transparent 75%, var(--app-backdrop-checker-b) 75%)',
    backgroundSize: '16px 16px',
    backgroundPosition: '0 0, 0 8px, 8px -8px, -8px 0px',
  }
}

export interface BackdropSwitcherProps {
  value: PreviewBackdrop
  onChange: (next: PreviewBackdrop) => void
  className?: string
}

export function BackdropSwitcher({ value, onChange, className }: BackdropSwitcherProps) {
  const { t } = useI18n()
  const items: readonly { id: PreviewBackdrop; label: string }[] = [
    { id: 'dark', label: t.compare.backdropDark },
    { id: 'mid', label: t.compare.backdropMid },
    { id: 'light', label: t.compare.backdropLight },
    { id: 'checker', label: t.compare.backdropChecker },
  ]

  return (
    <div
      className={cn(
        'inline-flex items-center gap-0.5 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-0.5',
        className,
      )}
    >
      {items.map((item) => (
        <button
          key={item.id}
          type="button"
          aria-pressed={value === item.id}
          onClick={() => onChange(item.id)}
          className={cn(
            'inline-flex cursor-pointer items-center gap-1 rounded-md px-2 py-1 text-[11px] font-medium transition-colors',
            value === item.id
              ? 'bg-[var(--app-surface)] text-[var(--app-fg)] shadow-[var(--app-shadow-header)]'
              : 'text-[var(--app-fg-muted)] hover:text-[var(--app-fg)]',
          )}
        >
          <span
            className="h-3 w-3 rounded-xs border border-[var(--app-border-strong)]"
            style={getBackdropStyle(item.id)}
          />
          <span>{item.label}</span>
        </button>
      ))}
    </div>
  )
}
