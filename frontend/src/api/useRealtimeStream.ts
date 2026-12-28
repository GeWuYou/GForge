import { useEffect, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useAppStore } from '@/app/store'
import {
  connectEventStream,
  type RealtimeConnectionStatus,
  type RealtimeTopic,
} from './eventStream'

const TOPIC_QUERY_KEYS: Record<RealtimeTopic, readonly (readonly string[])[]> = {
  workspace: [['workspaces'], ['daemon']],
  palette: [['palettes'], ['palette'], ['palette-feedback'], ['reviews']],
  uichrome: [['ui-chromes'], ['ui-chrome'], ['reviews']],
  sprite: [['sprites'], ['sprite'], ['reviews']],
  audio: [['audio-packs'], ['audio-pack'], ['reviews']],
  portrait: [['portraits'], ['portrait'], ['reviews']],
  mediaqa: [['media-qa'], ['vfx-manifest'], ['trailer-manifest'], ['reviews']],
  delivery: [['deliveries'], ['reviews']],
  doctor: [['doctor'], ['daemon']],
  plugins: [['plugins'], ['doctor']],
  update: [['update']],
}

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

  useEffect(() => {
    const bump = () => {
      setEpoch((prev) => prev + 1)
      void queryClient.invalidateQueries({ queryKey: ['health'] })
      void queryClient.invalidateQueries({ queryKey: ['daemon'] })
      void queryClient.invalidateQueries({ queryKey: ['workspaces'] })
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
      onInvalidate: (topics) => {
        for (const topic of topics) {
          const keys = TOPIC_QUERY_KEYS[topic]
          for (const queryKey of keys) {
            void queryClient.invalidateQueries({ queryKey: [...queryKey] })
          }
        }
      },
    })
  }, [enabled, epoch, queryClient, setRealtimeStatus])

  return status
}
