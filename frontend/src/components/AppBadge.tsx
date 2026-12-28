import { Badge, type BadgeProps } from '@gewuyou/gkit-ui'

export type AppBadgeTone = NonNullable<BadgeProps['variant']>

export interface AppBadgeProps extends Omit<BadgeProps, 'variant'> {
  tone?: AppBadgeTone
}

export function AppBadge({ tone = 'neutral', ...props }: AppBadgeProps) {
  return <Badge variant={tone} {...props} />
}
