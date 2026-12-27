import * as ScrollAreaPrimitive from '@radix-ui/react-scroll-area'
import type { ReactNode } from 'react'
import { cn } from './cn'

export interface AppScrollAreaProps {
  children: ReactNode
  className?: string
  viewportClassName?: string
  orientation?: 'vertical' | 'horizontal' | 'both'
}

export function AppScrollArea({
  children,
  className,
  viewportClassName,
  orientation = 'vertical',
}: AppScrollAreaProps) {
  return (
    <ScrollAreaPrimitive.Root type="hover" className={cn('relative overflow-hidden', className)}>
      <ScrollAreaPrimitive.Viewport
        className={cn('h-full w-full rounded-[inherit]', viewportClassName)}
      >
        {children}
      </ScrollAreaPrimitive.Viewport>
      {(orientation === 'vertical' || orientation === 'both') && (
        <ScrollAreaPrimitive.Scrollbar orientation="vertical" className="app-scroll-area-scrollbar">
          <ScrollAreaPrimitive.Thumb className="app-scroll-area-thumb" />
        </ScrollAreaPrimitive.Scrollbar>
      )}
      {(orientation === 'horizontal' || orientation === 'both') && (
        <ScrollAreaPrimitive.Scrollbar
          orientation="horizontal"
          className="app-scroll-area-scrollbar"
        >
          <ScrollAreaPrimitive.Thumb className="app-scroll-area-thumb" />
        </ScrollAreaPrimitive.Scrollbar>
      )}
      <ScrollAreaPrimitive.Corner />
    </ScrollAreaPrimitive.Root>
  )
}
