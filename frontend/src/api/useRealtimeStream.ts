import { useCallback, useEffect, useRef, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import {
  useEventStreamInvalidation,
  type EventStreamClient,
  type RealtimeConnectionStatus,
  type RealtimeInvalidation,
} from '@gewuyou/gkit-ui/realtime'
import { useAppStore } from '@/app/store'
import { createStudioEventStream, type RealtimeTopic } from './eventStream'

export const WORKSPACE_SCOPED_QUERY_PREFIXES = [
  'palettes',
  'palette',
  'palette-feedback',
  'ui-chromes',
  'ui-chrome',
  'sprites',
  'sprite',
  'audio-packs',
  'audio-pack',
  'portraits',
  'portrait',
  'media-qa',
  'vfx-manifest',
  'trailer-manifest',
  'tilesets',
  'tileset',
  'typography-list',
  'typography',
  'spec-snapshots',
  'observed',
  'staged',
  'reviews',
  'cmd-reviews',
  'review-summary',
  'workspace-context',
  'workspace-graph',
  'workspace-budgets',
  'workspace-build-plan',
  'workspace-sbom',
  'build-cache-status',
  'recipes',
  'recipe',
  'asset-tags',
  'checkouts',
] as const

const WORKSPACE_TOPIC_KEYS: readonly (readonly string[])[] = [
  ['workspaces'],
  ['daemon'],
  ...WORKSPACE_SCOPED_QUERY_PREFIXES.map((prefix) => [prefix] as const),
]

const TOPIC_QUERY_KEYS: Record<RealtimeTopic, readonly (readonly string[])[]> = {
  workspace: WORKSPACE_TOPIC_KEYS,
  palette: [
    ['palettes'],
    ['palette'],
    ['palette-feedback'],
    ['reviews'],
    ['cmd-reviews'],
    ['review-summary'],
    ['workspace-context'],
    ['workspace-graph'],
    ['workspaces'],
  ],
  uichrome: [
    ['ui-chromes'],
    ['ui-chrome'],
    ['observed'],
    ['reviews'],
    ['cmd-reviews'],
    ['review-summary'],
    ['workspace-context'],
    ['workspace-graph'],
  ],
  sprite: [
    ['sprites'],
    ['sprite'],
    ['observed'],
    ['reviews'],
    ['cmd-reviews'],
    ['review-summary'],
    ['workspace-context'],
    ['workspace-graph'],
  ],
  audio: [
    ['audio-packs'],
    ['audio-pack'],
    ['observed'],
    ['reviews'],
    ['cmd-reviews'],
    ['review-summary'],
    ['workspace-context'],
    ['workspace-graph'],
  ],
  portrait: [
    ['portraits'],
    ['portrait'],
    ['observed'],
    ['reviews'],
    ['cmd-reviews'],
    ['review-summary'],
    ['workspace-context'],
    ['workspace-graph'],
  ],
  mediaqa: [
    ['media-qa'],
    ['vfx-manifest'],
    ['trailer-manifest'],
    ['observed'],
    ['staged'],
    ['reviews'],
    ['cmd-reviews'],
    ['review-summary'],
    ['workspace-context'],
    ['workspace-graph'],
  ],
  tileset: [
    ['tilesets'],
    ['tileset'],
    ['observed'],
    ['reviews'],
    ['cmd-reviews'],
    ['review-summary'],
    ['workspace-context'],
    ['workspace-graph'],
    ['workspaces'],
  ],
  typography: [
    ['typography-list'],
    ['typography'],
    ['observed'],
    ['reviews'],
    ['cmd-reviews'],
    ['review-summary'],
    ['workspace-context'],
    ['workspace-graph'],
    ['workspaces'],
  ],
  recipe: [
    ['recipes'],
    ['recipe'],
    ['workspace-context'],
    ['workspace-graph'],
    ['workspace-build-plan'],
  ],
  snapshot: [['spec-snapshots']],
  delivery: [
    ['deliveries'],
    ['reviews'],
    ['cmd-reviews'],
    ['review-summary'],
    ['workspace-context'],
    ['staged'],
  ],
  doctor: [['doctor'], ['daemon']],
  plugins: [['plugins'], ['doctor']],
  update: [['update']],
  job: [
    ['jobs'],
    ['workspace-context'],
    ['workspace-budgets'],
    ['workspace-build-plan'],
    ['workspace-sbom'],
    ['reviews'],
    ['cmd-reviews'],
    ['review-summary'],
  ],
}

const WORKSPACE_SCOPED_PREFIXES = new Set<string>(WORKSPACE_SCOPED_QUERY_PREFIXES)

const reconnectListeners = new Set<() => void>()
const resumeListeners = new Set<() => void>()

export function triggerRealtimeReconnect(): void {
  for (const fn of reconnectListeners) {
    fn()
  }
}

export function triggerRealtimeResume(): void {
  useAppStore.getState().setRealtimePaused(false)
  for (const fn of resumeListeners) {
    fn()
  }
}

export function useRealtimeStream(enabled = true): RealtimeConnectionStatus {
  const queryClient = useQueryClient()
  const setRealtimeStatus = useAppStore((s) => s.setRealtimeStatus)
  const setRealtimeBufferedCount = useAppStore((s) => s.setRealtimeBufferedCount)
  const [client, setClient] = useState<EventStreamClient | null>(null)
  const pendingBufferRef = useRef<
    Array<{ topics: readonly string[]; invalidation: RealtimeInvalidation }>
  >([])

  const flushInvalidation = useCallback(
    (topics: readonly string[], invalidation: RealtimeInvalidation) => {
      const slugs = invalidation.scopes
      for (const topic of topics) {
        const keys = TOPIC_QUERY_KEYS[topic as RealtimeTopic]
        if (!keys) continue
        for (const queryKey of keys) {
          if (slugs.length > 0 && WORKSPACE_SCOPED_PREFIXES.has(queryKey[0])) {
            for (const slug of slugs) {
              void queryClient.invalidateQueries({ queryKey: [queryKey[0], slug] })
            }
          } else {
            void queryClient.invalidateQueries({ queryKey: [...queryKey] })
          }
        }
      }
    },
    [queryClient],
  )

  useEffect(() => {
    if (!enabled) {
      setClient(null)
      return
    }
    const stream = createStudioEventStream()
    setClient(stream)
    stream.start()
    const handleReconnect = () => {
      stream.reconnect()
      void queryClient.invalidateQueries({ queryKey: ['health'] })
      void queryClient.invalidateQueries({ queryKey: ['daemon'] })
      void queryClient.invalidateQueries({ queryKey: ['workspaces'] })
      void queryClient.invalidateQueries({ queryKey: ['jobs'] })
    }
    reconnectListeners.add(handleReconnect)
    return () => {
      reconnectListeners.delete(handleReconnect)
      stream.destroy()
      setClient(null)
    }
  }, [enabled, queryClient])

  useEffect(() => {
    const handleResume = () => {
      const queued = pendingBufferRef.current
      pendingBufferRef.current = []
      for (const entry of queued) {
        flushInvalidation(entry.topics, entry.invalidation)
      }
      setRealtimeBufferedCount(0)
    }
    resumeListeners.add(handleResume)
    return () => {
      resumeListeners.delete(handleResume)
    }
  }, [flushInvalidation, setRealtimeBufferedCount])

  const handleInvalidate = useCallback(
    (topics: readonly string[], invalidation: RealtimeInvalidation) => {
      if (useAppStore.getState().realtimePaused) {
        pendingBufferRef.current.push({ topics, invalidation })
        setRealtimeBufferedCount(pendingBufferRef.current.length)
        return
      }
      flushInvalidation(topics, invalidation)
    },
    [flushInvalidation, setRealtimeBufferedCount],
  )

  const handleReconnectRecovery = useCallback(() => {
    void queryClient.invalidateQueries({ refetchType: 'active' })
  }, [queryClient])

  const { status } = useEventStreamInvalidation({
    client,
    topics: ['*'],
    onInvalidate: handleInvalidate,
    onReconnect: handleReconnectRecovery,
  })

  useEffect(() => {
    setRealtimeStatus(status)
  }, [status, setRealtimeStatus])

  return status
}
