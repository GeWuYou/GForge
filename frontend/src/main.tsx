import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { AppErrorBoundary } from '@gewuyou/gkit-ui'
import { AppRouter } from './app/router'
import { detectInitialLocale, ensureLocaleLoaded, getLoadedMessages } from './locales'
import './index.css'

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 10_000,
      refetchOnWindowFocus: false,
      retry: 1,
    },
  },
})

function mountApp() {
  const initialMessages = getLoadedMessages(detectInitialLocale())
  const rootEl = document.getElementById('root')
  if (!rootEl) return
  createRoot(rootEl).render(
    <StrictMode>
      <AppErrorBoundary
        title={initialMessages.errorBoundary.title}
        retryLabel={initialMessages.errorBoundary.retry}
      >
        <QueryClientProvider client={queryClient}>
          <BrowserRouter>
            <AppRouter />
          </BrowserRouter>
        </QueryClientProvider>
      </AppErrorBoundary>
    </StrictMode>,
  )
}

const initialLocale = detectInitialLocale()
if (initialLocale !== 'en') {
  void ensureLocaleLoaded(initialLocale).finally(mountApp)
} else {
  mountApp()
}
