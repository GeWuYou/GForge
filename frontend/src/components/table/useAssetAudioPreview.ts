import { useCallback, useEffect, useRef, useState } from 'react'
import type { AssetTableRow } from './tableUtils'

export function useAssetAudioPreview() {
  const [playingKey, setPlayingKey] = useState<string | null>(null)
  const [loopAudio, setLoopAudio] = useState(false)
  const audioRef = useRef<HTMLAudioElement | null>(null)

  useEffect(() => {
    if (audioRef.current) audioRef.current.loop = loopAudio
  }, [loopAudio])

  useEffect(
    () => () => {
      audioRef.current?.pause()
      audioRef.current = null
    },
    [],
  )

  const stopAudio = useCallback(() => {
    if (audioRef.current) {
      audioRef.current.pause()
      audioRef.current.currentTime = 0
    }
    setPlayingKey(null)
  }, [])

  const togglePlayAudio = useCallback(
    (row: AssetTableRow) => {
      if (!row.previewUrl) return
      if (playingKey === row.rowKey && audioRef.current) {
        audioRef.current.pause()
        setPlayingKey(null)
        return
      }
      audioRef.current?.pause()
      const el = new Audio(row.previewUrl)
      el.loop = loopAudio
      el.onended = () => setPlayingKey((cur) => (cur === row.rowKey ? null : cur))
      audioRef.current = el
      setPlayingKey(row.rowKey)
      void el.play().catch(() => setPlayingKey(null))
    },
    [loopAudio, playingKey],
  )

  return { playingKey, loopAudio, setLoopAudio, stopAudio, togglePlayAudio }
}
