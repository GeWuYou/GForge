import { Component, type ErrorInfo, type ReactNode } from 'react'
import { AlertTriangle, RefreshCw } from 'lucide-react'
import { AppButton } from './AppButton'

interface ErrorBoundaryProps {
  children: ReactNode
  title: string
  retryLabel: string
  resetKey?: string
}

interface ErrorBoundaryState {
  error: Error | null
}

export class ErrorBoundary extends Component<ErrorBoundaryProps, ErrorBoundaryState> {
  state: ErrorBoundaryState = { error: null }

  static getDerivedStateFromError(error: Error): ErrorBoundaryState {
    return { error }
  }

  componentDidCatch(_error: Error, _info: ErrorInfo): void {
    // Error is surfaced inline via recovery UI.
  }

  componentDidUpdate(prevProps: ErrorBoundaryProps): void {
    if (prevProps.resetKey !== this.props.resetKey && this.state.error) {
      this.setState({ error: null })
    }
  }

  render(): ReactNode {
    if (!this.state.error) return this.props.children
    return (
      <div className="flex h-full w-full items-center justify-center p-6">
        <div className="max-w-md space-y-3 rounded-[var(--app-radius-surface)] border border-[var(--app-danger-border)] bg-[var(--app-surface)] p-5 text-center shadow-[var(--app-shadow-card)]">
          <AlertTriangle className="mx-auto h-7 w-7 text-[var(--app-danger)]" />
          <h2 className="text-sm font-semibold text-[var(--app-fg)]">{this.props.title}</h2>
          <p className="font-mono text-xs text-[var(--app-fg-muted)]">{this.state.error.message}</p>
          <AppButton size="sm" variant="soft" onClick={() => this.setState({ error: null })}>
            <RefreshCw className="h-3.5 w-3.5" />
            {this.props.retryLabel}
          </AppButton>
        </div>
      </div>
    )
  }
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
    <div
      role="alert"
      className="flex flex-wrap items-center justify-between gap-3 rounded-[var(--app-radius-surface)] border border-[var(--app-danger-border)] bg-[var(--app-danger-soft)] px-3.5 py-2.5 text-xs text-[var(--app-danger)]"
    >
      <div className="flex min-w-0 items-center gap-2">
        <AlertTriangle className="h-4 w-4 shrink-0" />
        <div className="min-w-0">
          <span className="font-semibold">{title}</span>
          {message ? <span className="ml-2 font-mono opacity-85">{message}</span> : null}
        </div>
      </div>
      {onRetry ? (
        <AppButton size="sm" variant="secondary" onClick={onRetry}>
          <RefreshCw className="h-3.5 w-3.5" />
          {retryLabel}
        </AppButton>
      ) : null}
    </div>
  )
}
