import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { AppErrorBoundary, installChunkErrorRecovery } from '@gewuyou/gkit-ui'
import { AppRouter } from './app/router'
import { detectInitialLocale, ensureLocaleLoaded, getLoadedMessages } from './locales'
import './index.css'

const CHUNK_RELOAD_KEY = 'gforge_chunk_reload'
const LOCALE_BOOT_RACE_MS = 1_500

installChunkErrorRecovery({ storageKey: CHUNK_RELOAD_KEY })

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 10_000,
      refetchOnWindowFocus: false,
      retry: 1,
    },
  },
})

let mounted = false

function mountApp() {
  if (mounted) return
  mounted = true
  const initialMessages = getLoadedMessages(detectInitialLocale())
  const rootEl = document.getElementById('root')
  if (!rootEl) return
  createRoot(rootEl).render(
    <StrictMode>
      <AppErrorBoundary
        title={initialMessages.errorBoundary.title}
        retryLabel={initialMessages.errorBoundary.retry}
        onReset={() => window.location.reload()}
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
  const timer = window.setTimeout(mountApp, LOCALE_BOOT_RACE_MS)
  void ensureLocaleLoaded(initialLocale)
    .catch(() => {
      // Mount immediately in English fallback without leaving an unhandled rejection.
    })
    .finally(() => {
      window.clearTimeout(timer)
      mountApp()
    })
} else {
  mountApp()
}
