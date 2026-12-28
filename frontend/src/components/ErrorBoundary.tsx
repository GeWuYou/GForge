import { Component, type ErrorInfo, type ReactNode } from 'react'
import { AppErrorFeedback, StatusPage } from '@gewuyou/gkit-ui'
import { RefreshCw } from 'lucide-react'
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
      <StatusPage
        tone="error"
        title={this.props.title}
        description={this.state.error.message}
        primaryAction={
          <AppButton size="sm" variant="soft" onClick={() => this.setState({ error: null })}>
            <RefreshCw className="h-3.5 w-3.5" />
            {this.props.retryLabel}
          </AppButton>
        }
      />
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
    <AppErrorFeedback
      tone="error"
      title={title}
      message={message || title}
      onRetry={onRetry}
      retryLabel={retryLabel}
    />
  )
}
