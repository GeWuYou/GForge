export type RealtimeTopic =
  | 'workspace'
  | 'palette'
  | 'uichrome'
  | 'sprite'
  | 'audio'
  | 'portrait'
  | 'mediaqa'
  | 'delivery'
  | 'doctor'
  | 'plugins'
  | 'update'

export type RealtimeConnectionStatus = 'connecting' | 'connected' | 'reconnecting' | 'unavailable'

export interface RealtimeScope {
  workspaceSlug?: string
  projectId?: string
  checkoutId?: string
  domain?: string
  targetId?: string
}

export interface ConnectEventStreamOptions {
  onStatus: (status: RealtimeConnectionStatus) => void
  onInvalidate: (topics: RealtimeTopic[], scopes?: RealtimeScope[]) => void
  onConnected?: (topics: RealtimeTopic[]) => void
  url?: string
  initialRetryMs?: number
  maxRetryMs?: number
  watchdogMs?: number
}

const VALID_TOPICS = new Set<RealtimeTopic>([
  'workspace',
  'palette',
  'uichrome',
  'sprite',
  'audio',
  'portrait',
  'mediaqa',
  'delivery',
  'doctor',
  'plugins',
  'update',
])

const DEFAULT_INITIAL_RETRY_MS = 2_000
const DEFAULT_MAX_RETRY_MS = 45_000
const DEFAULT_WATCHDOG_MS = 45_000

function parseTopics(payload: Record<string, unknown>): RealtimeTopic[] {
  const out: RealtimeTopic[] = []
  const rawTopics = payload.topics
  if (Array.isArray(rawTopics)) {
    for (const item of rawTopics) {
      if (typeof item === 'string' && VALID_TOPICS.has(item as RealtimeTopic)) {
        out.push(item as RealtimeTopic)
      }
    }
  } else if (
    typeof payload.topic === 'string' &&
    VALID_TOPICS.has(payload.topic as RealtimeTopic)
  ) {
    out.push(payload.topic as RealtimeTopic)
  }
  return out
}

function parseScopes(payload: Record<string, unknown>): RealtimeScope[] {
  const raw = payload.scopes
  if (!Array.isArray(raw)) return []
  const out: RealtimeScope[] = []
  for (const item of raw) {
    if (!item || typeof item !== 'object' || Array.isArray(item)) continue
    const rec = item as Record<string, unknown>
    out.push({
      workspaceSlug: typeof rec.workspaceSlug === 'string' ? rec.workspaceSlug : undefined,
      projectId: typeof rec.projectId === 'string' ? rec.projectId : undefined,
      checkoutId: typeof rec.checkoutId === 'string' ? rec.checkoutId : undefined,
      domain: typeof rec.domain === 'string' ? rec.domain : undefined,
      targetId: typeof rec.targetId === 'string' ? rec.targetId : undefined,
    })
  }
  return out
}

function dispatchSSEFrame(
  eventName: string,
  dataLines: string[],
  onFrame: (event: string, data: Record<string, unknown>) => void,
): void {
  if (!eventName && dataLines.length === 0) return
  const raw = dataLines.join('\n').trim()
  if (!raw) {
    onFrame(eventName || 'message', {})
    return
  }
  try {
    const parsed = JSON.parse(raw) as unknown
    if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
      onFrame(eventName || 'message', parsed as Record<string, unknown>)
    }
  } catch {
    // Ignore malformed SSE JSON frames without dropping the stream.
  }
}

export function connectEventStream(options: ConnectEventStreamOptions): () => void {
  const url = options.url ?? '/api/v1/stream'
  const initialRetryMs = options.initialRetryMs ?? DEFAULT_INITIAL_RETRY_MS
  const maxRetryMs = options.maxRetryMs ?? DEFAULT_MAX_RETRY_MS
  const watchdogMs = options.watchdogMs ?? DEFAULT_WATCHDOG_MS

  let disposed = false
  let stoppedUnavailable = false
  let controller: AbortController | null = null
  let retryTimer: ReturnType<typeof setTimeout> | null = null
  let watchdogTimer: ReturnType<typeof setTimeout> | null = null
  let retryDelayMs = initialRetryMs
  let hasConnectedOnce = false

  const clearTimers = () => {
    if (retryTimer !== null) {
      clearTimeout(retryTimer)
      retryTimer = null
    }
    if (watchdogTimer !== null) {
      clearTimeout(watchdogTimer)
      watchdogTimer = null
    }
  }

  const abortActive = () => {
    clearTimers()
    if (controller) {
      controller.abort()
      controller = null
    }
  }

  const resetWatchdog = (activeController: AbortController) => {
    if (watchdogTimer !== null) clearTimeout(watchdogTimer)
    watchdogTimer = setTimeout(() => {
      if (disposed || controller !== activeController) return
      activeController.abort()
    }, watchdogMs)
  }

  const scheduleReconnect = () => {
    if (disposed || stoppedUnavailable) return
    if (typeof document !== 'undefined' && document.hidden) return
    clearTimers()
    options.onStatus('reconnecting')
    const jitter = Math.round(retryDelayMs * (0.85 + Math.random() * 0.3))
    const waitMs = Math.min(maxRetryMs, Math.max(250, jitter))
    retryDelayMs = Math.min(maxRetryMs, retryDelayMs * 2)
    retryTimer = setTimeout(() => {
      retryTimer = null
      void openStream()
    }, waitMs)
  }

  const openStream = async () => {
    if (disposed || stoppedUnavailable) return
    if (typeof document !== 'undefined' && document.hidden) return

    abortActive()
    const activeController = new AbortController()
    controller = activeController
    options.onStatus(hasConnectedOnce ? 'reconnecting' : 'connecting')

    try {
      const resp = await fetch(url, {
        method: 'GET',
        headers: { Accept: 'text/event-stream' },
        cache: 'no-store',
        signal: activeController.signal,
      })

      if (disposed || controller !== activeController) return

      if (resp.status === 404 || resp.status === 405) {
        stoppedUnavailable = true
        options.onStatus('unavailable')
        return
      }

      if (!resp.ok || !resp.body) {
        scheduleReconnect()
        return
      }

      const reader = resp.body.getReader()
      const decoder = new TextDecoder()
      let buffer = ''
      let currentEvent = ''
      let dataLines: string[] = []

      resetWatchdog(activeController)

      const handleFrame = (eventName: string, payload: Record<string, unknown>) => {
        resetWatchdog(activeController)
        if (eventName === 'connected') {
          hasConnectedOnce = true
          retryDelayMs = initialRetryMs
          options.onStatus('connected')
          options.onConnected?.(parseTopics(payload))
          return
        }
        if (eventName === 'invalidate' || eventName === 'message') {
          const topics = parseTopics(payload)
          const scopes = parseScopes(payload)
          if (topics.length > 0 || scopes.length > 0) {
            options.onInvalidate(topics, scopes)
          }
        }
      }

      while (!disposed && controller === activeController) {
        const { value, done } = await reader.read()
        if (done) break
        resetWatchdog(activeController)
        buffer += decoder.decode(value, { stream: true })

        let newlineIdx = buffer.indexOf('\n')
        while (newlineIdx !== -1) {
          const rawLine = buffer.slice(0, newlineIdx)
          buffer = buffer.slice(newlineIdx + 1)
          const line = rawLine.endsWith('\r') ? rawLine.slice(0, -1) : rawLine

          if (line === '') {
            dispatchSSEFrame(currentEvent, dataLines, handleFrame)
            currentEvent = ''
            dataLines = []
          } else if (line.startsWith(':')) {
            // Keep-alive SSE comment
          } else if (line.startsWith('event:')) {
            currentEvent = line.slice(6).trim()
          } else if (line.startsWith('data:')) {
            const val = line.slice(5)
            dataLines.push(val.startsWith(' ') ? val.slice(1) : val)
          }

          newlineIdx = buffer.indexOf('\n')
        }
      }

      if (!disposed && controller === activeController) {
        scheduleReconnect()
      }
    } catch {
      if (disposed || controller !== activeController) return
      scheduleReconnect()
    }
  }

  const onVisibilityChange = () => {
    if (disposed || stoppedUnavailable) return
    if (document.hidden) {
      abortActive()
    } else {
      retryDelayMs = initialRetryMs
      void openStream()
    }
  }

  if (typeof document !== 'undefined') {
    document.addEventListener('visibilitychange', onVisibilityChange)
  }

  void openStream()

  return () => {
    disposed = true
    if (typeof document !== 'undefined') {
      document.removeEventListener('visibilitychange', onVisibilityChange)
    }
    abortActive()
  }
}
