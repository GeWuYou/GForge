import type { HTMLAttributes } from 'react'
import { Card, CardContent, CardHeader, CardTitle } from '@gewuyou/gkit-ui'
import { cn } from './cn'

export const AppCard = Card
export const AppCardHeader = CardHeader
export const AppCardTitle = CardTitle
export const AppCardContent = CardContent

export function AppCardDescription({ className, ...props }: HTMLAttributes<HTMLParagraphElement>) {
  return <p className={cn('text-xs text-[var(--app-fg-muted)]', className)} {...props} />
}
