import { AppErrorBoundary, AppErrorFeedback } from '@gewuyou/gkit-ui'
import type { ReactNode } from 'react'

export interface ErrorBoundaryProps {
  children: ReactNode
  title: string
  retryLabel: string
  resetKey?: string
}

export function ErrorBoundary({ children, title, retryLabel, resetKey }: ErrorBoundaryProps) {
  return (
    <AppErrorBoundary title={title} retryLabel={retryLabel} resetKey={resetKey}>
      {children}
    </AppErrorBoundary>
  )
}

export interface QueryErrorBannerProps {
  error: unknown
  title: string
  retryLabel: string
  onRetry?: () => void
}

export function QueryErrorBanner({ error, title, retryLabel, onRetry }: QueryErrorBannerProps) {
  const message = error instanceof Error ? error.message : String(error ?? '')
  return (
    <AppErrorFeedback
      tone="error"
      title={title}
      message={message || title}
      onRetry={onRetry}
      retryLabel={retryLabel}
    />
  )
}
