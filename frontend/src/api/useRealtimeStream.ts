import { useEffect, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import {
  connectEventStream,
  type RealtimeConnectionStatus,
  type RealtimeTopic,
} from './eventStream'

const TOPIC_QUERY_KEYS: Record<RealtimeTopic, readonly (readonly string[])[]> = {
  workspace: [['workspaces'], ['daemon']],
  palette: [['palettes'], ['palette'], ['palette-feedback']],
  delivery: [['deliveries']],
  doctor: [['doctor'], ['daemon']],
  plugins: [['plugins'], ['doctor']],
  update: [['update']],
}

export function useRealtimeStream(enabled = true): RealtimeConnectionStatus {
  const queryClient = useQueryClient()
  const [status, setStatus] = useState<RealtimeConnectionStatus>('connecting')

  useEffect(() => {
    if (!enabled) return
    return connectEventStream({
      onStatus: setStatus,
      onInvalidate: (topics) => {
        for (const topic of topics) {
          const keys = TOPIC_QUERY_KEYS[topic]
          for (const queryKey of keys) {
            void queryClient.invalidateQueries({ queryKey: [...queryKey] })
          }
        }
      },
    })
  }, [enabled, queryClient])

  return status
}
