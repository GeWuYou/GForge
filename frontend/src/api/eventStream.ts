import {
  createEventStream,
  type EventStreamClient,
  type RawSseFrame,
  type RealtimeConnectionStatus,
  type RealtimeEvent,
} from '@gewuyou/gkit-ui/realtime'

export type { EventStreamClient, RealtimeConnectionStatus }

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
  | 'recipe'
  | 'snapshot'
  | 'delivery'
  | 'doctor'
  | 'plugins'
  | 'update'
  | 'job'

export interface CreateStudioEventStreamOptions {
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
  'recipe',
  'snapshot',
  'delivery',
  'doctor',
  'plugins',
  'update',
  'job',
])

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

function parseWorkspaceSlugsFromPayload(payload: Record<string, unknown>): string[] {
  const raw = payload.scopes
  if (!Array.isArray(raw)) return []
  const slugs = new Set<string>()
  for (const item of raw) {
    if (typeof item === 'string' && item.trim()) {
      slugs.add(item.trim())
      continue
    }
    if (!item || typeof item !== 'object' || Array.isArray(item)) continue
    const rec = item as Record<string, unknown>
    if (typeof rec.workspaceSlug === 'string' && rec.workspaceSlug.trim()) {
      slugs.add(rec.workspaceSlug.trim())
    }
  }
  return Array.from(slugs)
}

export function parseStudioSseFrame(raw: RawSseFrame): RealtimeEvent | null {
  let parsed: unknown
  try {
    parsed = raw.data ? JSON.parse(raw.data) : undefined
  } catch {
    parsed = undefined
  }
  const record =
    parsed && typeof parsed === 'object' && !Array.isArray(parsed)
      ? (parsed as Record<string, unknown>)
      : {}

  if (raw.event === 'invalidate' || raw.event === 'message') {
    const topics = parseTopicsFromPayload(record)
    const scopes = parseWorkspaceSlugsFromPayload(record)
    return {
      id: raw.id,
      event: raw.event,
      data: raw.data,
      parsed,
      topic: topics[0],
      scope: scopes[0],
      topics,
      scopes,
    }
  }

  return {
    id: raw.id,
    event: raw.event,
    data: raw.data,
    parsed,
    topics: [],
    scopes: [],
  }
}

export function createStudioEventStream(
  options: CreateStudioEventStreamOptions = {},
): EventStreamClient {
  return createEventStream({
    url: options.url ?? '/api/v1/stream',
    baseReconnectDelayMs: options.initialRetryMs ?? 2_000,
    maxReconnectDelayMs: options.maxRetryMs ?? 45_000,
    watchdogMs: options.watchdogMs ?? 45_000,
    debounceMs: 0,
    parseEvent: parseStudioSseFrame,
  })
}
