import { Slot } from '@radix-ui/react-slot'
import { cva, type VariantProps } from 'class-variance-authority'
import type { ButtonHTMLAttributes } from 'react'
import { cn } from './cn'

const buttonVariants = cva(
  'inline-flex cursor-pointer items-center justify-center gap-1.5 whitespace-nowrap rounded-[var(--app-radius-control)] font-medium transition-colors disabled:pointer-events-none disabled:opacity-50',
  {
    variants: {
      variant: {
        primary:
          'bg-[var(--app-primary)] text-[var(--app-on-primary)] hover:bg-[var(--app-primary-hover)]',
        secondary:
          'border border-[var(--app-border-control)] bg-[var(--app-surface)] text-[var(--app-fg)] hover:bg-[var(--app-surface-hover)]',
        ghost:
          'text-[var(--app-fg-muted)] hover:bg-[var(--app-surface-hover)] hover:text-[var(--app-fg)]',
        danger: 'bg-[var(--app-danger)] text-[var(--app-on-danger)] hover:opacity-90',
        soft: 'border border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)] hover:bg-[var(--app-primary-soft-strong)]',
      },
      size: {
        sm: 'h-7 px-2.5 text-xs',
        md: 'h-9 px-3.5 text-sm',
        lg: 'h-10 px-4 text-sm',
        icon: 'h-9 w-9 p-0 sm:h-8 sm:w-8',
      },
    },
    defaultVariants: {
      variant: 'secondary',
      size: 'md',
    },
  },
)

export interface AppButtonProps
  extends ButtonHTMLAttributes<HTMLButtonElement>, VariantProps<typeof buttonVariants> {
  asChild?: boolean
}

export function AppButton({
  className,
  variant,
  size,
  asChild = false,
  type = 'button',
  ...props
}: AppButtonProps) {
  const Comp = asChild ? Slot : 'button'
  return (
    <Comp
      type={asChild ? undefined : type}
      className={cn(buttonVariants({ variant, size }), className)}
      {...props}
    />
  )
}
