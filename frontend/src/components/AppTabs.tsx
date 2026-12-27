import * as TabsPrimitive from '@radix-ui/react-tabs'
import type { ComponentPropsWithoutRef } from 'react'
import { cn } from './cn'

export const AppTabs = TabsPrimitive.Root

export function AppTabsList({
  className,
  ...props
}: ComponentPropsWithoutRef<typeof TabsPrimitive.List>) {
  return (
    <TabsPrimitive.List
      className={cn(
        'inline-flex items-center gap-1 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-1',
        className,
      )}
      {...props}
    />
  )
}

export function AppTabsTrigger({
  className,
  ...props
}: ComponentPropsWithoutRef<typeof TabsPrimitive.Trigger>) {
  return (
    <TabsPrimitive.Trigger
      className={cn(
        'inline-flex items-center justify-center gap-1.5 rounded-[calc(var(--app-radius-control)-2px)] px-2.5 py-1 text-xs font-medium text-[var(--app-fg-muted)] transition-colors hover:text-[var(--app-fg)] data-[state=active]:bg-[var(--app-surface)] data-[state=active]:text-[var(--app-fg)] data-[state=active]:shadow-[var(--app-shadow-card)]',
        className,
      )}
      {...props}
    />
  )
}

export function AppTabsContent({
  className,
  ...props
}: ComponentPropsWithoutRef<typeof TabsPrimitive.Content>) {
  return <TabsPrimitive.Content className={cn('outline-none', className)} {...props} />
}
