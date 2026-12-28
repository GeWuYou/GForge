import { forwardRef } from 'react'
import { Button, type ButtonProps } from '@gewuyou/gkit-ui'

export type AppButtonVariant =
  'primary' | 'secondary' | 'ghost' | 'danger' | 'dangerSolid' | 'soft' | 'outline'

export type AppButtonSize = 'sm' | 'md' | 'lg' | 'icon' | 'iconSm'

export interface AppButtonProps extends Omit<ButtonProps, 'variant' | 'size'> {
  variant?: AppButtonVariant
  size?: AppButtonSize
}

function mapVariant(variant: AppButtonVariant): ButtonProps['variant'] {
  if (variant === 'primary') return 'default'
  return variant
}

function mapSize(size: AppButtonSize): ButtonProps['size'] {
  if (size === 'md') return 'default'
  return size
}

export const AppButton = forwardRef<HTMLButtonElement, AppButtonProps>(
  ({ variant = 'secondary', size = 'md', asChild = false, type = 'button', ...props }, ref) => (
    <Button
      ref={ref}
      variant={mapVariant(variant)}
      size={mapSize(size)}
      asChild={asChild}
      type={asChild ? undefined : type}
      {...props}
    />
  ),
)

AppButton.displayName = 'AppButton'
