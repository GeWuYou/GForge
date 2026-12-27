import { cva, type VariantProps } from 'class-variance-authority'
import type { HTMLAttributes } from 'react'
import { cn } from './cn'

const badgeVariants = cva(
  'inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-xs font-medium',
  {
    variants: {
      tone: {
        neutral:
          'border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[var(--app-fg-muted)]',
        primary:
          'border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]',
        success:
          'border-[var(--app-success-border)] bg-[var(--app-success-soft)] text-[var(--app-success)]',
        warning:
          'border-[var(--app-warning-border)] bg-[var(--app-warning-soft)] text-[var(--app-warning)]',
        danger:
          'border-[var(--app-danger-border)] bg-[var(--app-danger-soft)] text-[var(--app-danger)]',
        info: 'border-[var(--app-info-border)] bg-[var(--app-info-soft)] text-[var(--app-info)]',
      },
    },
    defaultVariants: {
      tone: 'neutral',
    },
  },
)

export interface AppBadgeProps
  extends HTMLAttributes<HTMLSpanElement>, VariantProps<typeof badgeVariants> {}

export function AppBadge({ className, tone, ...props }: AppBadgeProps) {
  return <span className={cn(badgeVariants({ tone }), className)} {...props} />
}
