import { Check } from 'lucide-react'
import { cn } from './cn'

export interface AppCheckboxProps {
  id?: string
  checked: boolean
  onCheckedChange: (checked: boolean) => void
  ariaLabel?: string
  disabled?: boolean
  className?: string
}

export function AppCheckbox({
  id,
  checked,
  onCheckedChange,
  ariaLabel,
  disabled = false,
  className,
}: AppCheckboxProps) {
  return (
    <button
      id={id}
      type="button"
      role="checkbox"
      aria-checked={checked}
      aria-label={ariaLabel}
      disabled={disabled}
      data-state={checked ? 'checked' : 'unchecked'}
      onClick={() => onCheckedChange(!checked)}
      className={cn(
        'inline-flex h-4 w-4 shrink-0 cursor-pointer items-center justify-center rounded border transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--app-ring)] disabled:cursor-not-allowed disabled:opacity-50',
        checked
          ? 'border-[var(--app-primary)] bg-[var(--app-primary)] text-[var(--app-on-primary)]'
          : 'border-[var(--app-border-control)] bg-[var(--app-surface)] text-transparent hover:border-[var(--app-primary)]',
        className,
      )}
    >
      <Check className="h-3 w-3 stroke-[3]" />
    </button>
  )
}
