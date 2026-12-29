import {
  connectEventStream as connectGKitEventStream,
  type RealtimeConnectionStatus as GKitRealtimeStatus,
  type RealtimeEvent,
} from '@gewuyou/gkit-ui/realtime'

export type RealtimeTopic =
  | 'workspace'
  | 'palette'
  | 'uichrome'
  | 'sprite'
  | 'audio'
  | 'portrait'
  | 'mediaqa'
  | 'tileset'
  | 'typography'
  | 'snapshot'
  | 'delivery'
  | 'doctor'
  | 'plugins'
  | 'update'
  | 'job'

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
  'tileset',
  'typography',
  'snapshot',
  'delivery',
  'doctor',
  'plugins',
  'update',
  'job',
])

function mapStatus(status: GKitRealtimeStatus): RealtimeConnectionStatus {
  if (status === 'connected') return 'connected'
  if (status === 'reconnecting') return 'reconnecting'
  if (status === 'unavailable' || status === 'unauthorized') return 'unavailable'
  return 'connecting'
}

function parseTopicsFromPayload(payload: Record<string, unknown>): RealtimeTopic[] {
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

function parseScopesFromPayload(payload: Record<string, unknown>): RealtimeScope[] {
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

function extractRecord(event: RealtimeEvent): Record<string, unknown> {
  if (event.parsed && typeof event.parsed === 'object' && !Array.isArray(event.parsed)) {
    return event.parsed as Record<string, unknown>
  }
  return {}
}

export function connectEventStream(options: ConnectEventStreamOptions): () => void {
  const client = connectGKitEventStream({
    url: options.url ?? '/api/v1/stream',
    baseReconnectDelayMs: options.initialRetryMs ?? 2_000,
    maxReconnectDelayMs: options.maxRetryMs ?? 45_000,
    watchdogMs: options.watchdogMs ?? 45_000,
    debounceMs: 0,
    onStatusChange: (status) => {
      options.onStatus(mapStatus(status))
    },
    onEvent: (event) => {
      const payload = extractRecord(event)
      if (event.event === 'connected') {
        options.onStatus('connected')
        options.onConnected?.(parseTopicsFromPayload(payload))
        return
      }
      if (event.event === 'invalidate' || event.event === 'message') {
        const topics = parseTopicsFromPayload(payload)
        const scopes = parseScopesFromPayload(payload)
        if (topics.length > 0 || scopes.length > 0) {
          options.onInvalidate(topics, scopes)
        }
      }
    },
  })

  return () => {
    client.destroy()
  }
}
