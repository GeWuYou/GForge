import type { HTMLAttributes } from 'react'
import { cn } from './cn'

export function AppCard({ className, ...props }: HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn(
        'rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface)] shadow-[var(--app-shadow-card)]',
        className,
      )}
      {...props}
    />
  )
}

export function AppCardHeader({ className, ...props }: HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn(
        'flex items-center justify-between gap-2 border-b border-[var(--app-border)] px-4 py-3',
        className,
      )}
      {...props}
    />
  )
}

export function AppCardTitle({ className, ...props }: HTMLAttributes<HTMLHeadingElement>) {
  return <h2 className={cn('text-sm font-semibold text-[var(--app-fg)]', className)} {...props} />
}

export function AppCardDescription({ className, ...props }: HTMLAttributes<HTMLParagraphElement>) {
  return <p className={cn('text-xs text-[var(--app-fg-muted)]', className)} {...props} />
}

export function AppCardContent({ className, ...props }: HTMLAttributes<HTMLDivElement>) {
  return <div className={cn('p-4', className)} {...props} />
}
