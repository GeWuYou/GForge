import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { AppErrorBoundary, attemptChunkReload, installChunkErrorRecovery } from '@gewuyou/gkit-ui'
import { AppRouter } from './app/router'
import { detectInitialLocale, ensureLocaleLoaded, getLoadedMessages, type Locale } from './locales'
import './index.css'

const CHUNK_RELOAD_KEY = 'gforge_chunk_reload'
const LOCALE_BOOT_TIMEOUT_MS = 8_000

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

function loadLocaleWithTimeout(locale: Locale): Promise<unknown> {
  return new Promise((resolve, reject) => {
    const timer = window.setTimeout(() => {
      reject(new Error(`Timed out loading locale "${locale}"`))
    }, LOCALE_BOOT_TIMEOUT_MS)
    void ensureLocaleLoaded(locale).then(
      (messages) => {
        window.clearTimeout(timer)
        resolve(messages)
      },
      (err: unknown) => {
        window.clearTimeout(timer)
        reject(err)
      },
    )
  })
}

function renderBootFailureFallback(rootEl: HTMLElement): void {
  rootEl.textContent = ''
  const wrap = document.createElement('div')
  wrap.className =
    'flex min-h-dvh items-center justify-center bg-[var(--app-bg)] p-6 text-[var(--app-fg)]'
  const card = document.createElement('div')
  card.className =
    'w-full max-w-md space-y-4 rounded-2xl border border-[var(--app-border)] bg-[var(--app-surface)] p-6 text-center shadow-[var(--app-shadow-card)]'
  const title = document.createElement('h1')
  title.className = 'text-base font-semibold text-[var(--app-fg)]'
  title.textContent = 'Failed to load application resources'
  const btn = document.createElement('button')
  btn.type = 'button'
  btn.className =
    'inline-flex cursor-pointer items-center justify-center rounded-lg border border-[var(--app-border-control)] bg-[var(--app-surface-muted)] px-4 py-2 text-sm font-medium text-[var(--app-fg)]'
  btn.textContent = 'Reload'
  btn.addEventListener('click', () => window.location.reload())
  card.append(title, btn)
  wrap.append(card)
  rootEl.append(wrap)
}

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
        title={initialMessages?.errorBoundary.title}
        retryLabel={initialMessages?.errorBoundary.retry}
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
void loadLocaleWithTimeout(initialLocale)
  .catch(async () => {
    const fallbackLocale: Locale = initialLocale === 'en' ? 'zh-CN' : 'en'
    try {
      await loadLocaleWithTimeout(fallbackLocale)
      return true
    } catch {
      if (attemptChunkReload({ storageKey: CHUNK_RELOAD_KEY })) {
        return false
      }
      const rootEl = document.getElementById('root')
      if (rootEl) renderBootFailureFallback(rootEl)
      return false
    }
  })
  .then((ok) => {
    if (ok !== false) mountApp()
  })
