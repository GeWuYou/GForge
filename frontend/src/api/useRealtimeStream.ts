import { useEffect, useRef, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useAppStore } from '@/app/store'
import {
  connectEventStream,
  type RealtimeConnectionStatus,
  type RealtimeTopic,
} from './eventStream'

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
  'review-summary',
  'workspace-context',
  'workspace-graph',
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
    ['review-summary'],
    ['workspace-graph'],
  ],
  uichrome: [
    ['ui-chromes'],
    ['ui-chrome'],
    ['observed'],
    ['reviews'],
    ['review-summary'],
    ['workspace-graph'],
  ],
  sprite: [
    ['sprites'],
    ['sprite'],
    ['observed'],
    ['reviews'],
    ['review-summary'],
    ['workspace-graph'],
  ],
  audio: [
    ['audio-packs'],
    ['audio-pack'],
    ['observed'],
    ['reviews'],
    ['review-summary'],
    ['workspace-graph'],
  ],
  portrait: [
    ['portraits'],
    ['portrait'],
    ['observed'],
    ['reviews'],
    ['review-summary'],
    ['workspace-graph'],
  ],
  mediaqa: [
    ['media-qa'],
    ['vfx-manifest'],
    ['trailer-manifest'],
    ['observed'],
    ['staged'],
    ['reviews'],
    ['review-summary'],
    ['workspace-graph'],
  ],
  tileset: [['tilesets'], ['tileset'], ['reviews'], ['review-summary'], ['workspace-context']],
  typography: [
    ['typography-list'],
    ['typography'],
    ['reviews'],
    ['review-summary'],
    ['workspace-context'],
  ],
  snapshot: [['spec-snapshots']],
  delivery: [['deliveries'], ['reviews'], ['review-summary'], ['staged']],
  doctor: [['doctor'], ['daemon']],
  plugins: [['plugins'], ['doctor']],
  update: [['update']],
  job: [['jobs'], ['workspace-context'], ['reviews'], ['review-summary']],
}

const WORKSPACE_SCOPED_PREFIXES = new Set<string>(WORKSPACE_SCOPED_QUERY_PREFIXES)

const reconnectListeners = new Set<() => void>()

export function triggerRealtimeReconnect(): void {
  for (const fn of reconnectListeners) {
    fn()
  }
}

export function useRealtimeStream(enabled = true): RealtimeConnectionStatus {
  const queryClient = useQueryClient()
  const setRealtimeStatus = useAppStore((s) => s.setRealtimeStatus)
  const [status, setStatus] = useState<RealtimeConnectionStatus>('connecting')
  const [epoch, setEpoch] = useState(0)
  const hasConnectedOnceRef = useRef(false)

  useEffect(() => {
    const bump = () => {
      setEpoch((prev) => prev + 1)
      void queryClient.invalidateQueries({ queryKey: ['health'] })
      void queryClient.invalidateQueries({ queryKey: ['daemon'] })
      void queryClient.invalidateQueries({ queryKey: ['workspaces'] })
      void queryClient.invalidateQueries({ queryKey: ['jobs'] })
    }
    reconnectListeners.add(bump)
    return () => {
      reconnectListeners.delete(bump)
    }
  }, [queryClient])

  useEffect(() => {
    if (!enabled) return
    return connectEventStream({
      onStatus: (next) => {
        setStatus(next)
        setRealtimeStatus(next)
      },
      onConnected: () => {
        if (hasConnectedOnceRef.current) {
          void queryClient.invalidateQueries({ refetchType: 'active' })
        } else {
          hasConnectedOnceRef.current = true
        }
      },
      onInvalidate: (topics, scopes) => {
        const slugs = new Set<string>()
        for (const sc of scopes ?? []) {
          if (sc.workspaceSlug) slugs.add(sc.workspaceSlug)
        }
        for (const topic of topics) {
          const keys = TOPIC_QUERY_KEYS[topic]
          for (const queryKey of keys) {
            if (slugs.size > 0 && WORKSPACE_SCOPED_PREFIXES.has(queryKey[0])) {
              for (const slug of slugs) {
                void queryClient.invalidateQueries({ queryKey: [queryKey[0], slug] })
              }
            } else {
              void queryClient.invalidateQueries({ queryKey: [...queryKey] })
            }
          }
        }
      },
    })
  }, [enabled, epoch, queryClient, setRealtimeStatus])

  return status
}
