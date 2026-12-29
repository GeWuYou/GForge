import { useCallback, useEffect, useRef, useState } from 'react'
import type { AudioCueSpec, RenderedVariantPreview } from '@/api/client'
import {
  playCueWithWebAudio,
  registerExclusiveAudition,
  stopExclusiveAudition,
} from './audioEngine'

export function useAudioAudition(cue: AudioCueSpec, variants: readonly RenderedVariantPreview[]) {
  const [playingFilename, setPlayingFilename] = useState<string | null>(null)
  const [synthPlaying, setSynthPlaying] = useState(false)
  const [loopingSeam, setLoopingSeam] = useState(false)
  const [playheadByFile, setPlayheadByFile] = useState<Record<string, number>>({})

  const lastShuffleIdxRef = useRef<number>(-1)
  const activeAudiosRef = useRef<Map<string, HTMLAudioElement>>(new Map())
  const rapidTimersRef = useRef<ReturnType<typeof setTimeout>[]>([])
  const listenerAbortRef = useRef<AbortController | null>(null)
  const rafRef = useRef<number | null>(null)

  const stopPlayheadLoop = useCallback(() => {
    if (rafRef.current !== null && typeof cancelAnimationFrame === 'function') {
      cancelAnimationFrame(rafRef.current)
      rafRef.current = null
    }
  }, [])

  const startPlayheadLoop = useCallback(() => {
    stopPlayheadLoop()
    if (typeof requestAnimationFrame !== 'function') return
    const tick = () => {
      if (activeAudiosRef.current.size === 0) {
        rafRef.current = null
        return
      }
      const nextPatch: Record<string, number> = {}
      let changed = false
      for (const [filename, el] of activeAudiosRef.current) {
        if (!el.paused && Number.isFinite(el.currentTime)) {
          nextPatch[filename] = Math.round(el.currentTime * 1000)
          changed = true
        }
      }
      if (changed) {
        setPlayheadByFile((prev) => ({ ...prev, ...nextPatch }))
      }
      rafRef.current = requestAnimationFrame(tick)
    }
    rafRef.current = requestAnimationFrame(tick)
  }, [stopPlayheadLoop])

  const stopLocal = useCallback(() => {
    stopPlayheadLoop()
    listenerAbortRef.current?.abort()
    listenerAbortRef.current = null
    for (const timer of rapidTimersRef.current) clearTimeout(timer)
    rapidTimersRef.current = []
    for (const audio of activeAudiosRef.current.values()) {
      audio.pause()
      audio.currentTime = 0
      audio.loop = false
    }
    activeAudiosRef.current.clear()
    setPlayingFilename(null)
    setSynthPlaying(false)
    setLoopingSeam(false)
  }, [stopPlayheadLoop])

  const stopAll = useCallback(() => {
    stopLocal()
    stopExclusiveAudition()
  }, [stopLocal])

  useEffect(() => {
    return () => stopAll()
  }, [cue.id, stopAll])

  const playVariant = useCallback(
    (
      variant: RenderedVariantPreview,
      opts?: { stopExisting?: boolean; loopSeam?: boolean; startAtMs?: number },
    ) => {
      if (opts?.stopExisting !== false) {
        stopLocal()
        registerExclusiveAudition(stopLocal)
      }
      const src = variant.previewUrl || variant.dataUrl
      if (typeof Audio === 'undefined' || !src) return

      if (!listenerAbortRef.current || listenerAbortRef.current.signal.aborted) {
        listenerAbortRef.current = new AbortController()
      }
      const { signal } = listenerAbortRef.current

      const el = new Audio(src)
      activeAudiosRef.current.set(variant.filename, el)
      setPlayingFilename(variant.filename)

      const startMs = Math.max(0, Math.min(variant.durationMs, opts?.startAtMs ?? 0))
      if (startMs > 0) {
        setPlayheadByFile((prev) => ({ ...prev, [variant.filename]: Math.round(startMs) }))
      }

      if (opts?.loopSeam) {
        el.loop = true
        setLoopingSeam(true)
        const startLoop = () => {
          if (signal.aborted) return
          const durSec =
            Number.isFinite(el.duration) && el.duration > 0
              ? el.duration
              : variant.durationMs / 1000
          el.currentTime = Math.max(0, durSec - 1.5)
          void el.play().catch(() => {})
          startPlayheadLoop()
        }
        if (el.readyState >= 1) startLoop()
        else {
          el.addEventListener('loadedmetadata', startLoop, { once: true, signal })
          void el.play().catch(() => {})
          startPlayheadLoop()
        }
      } else {
        if (cue.loop) {
          el.loop = true
        }
        const applyStartAndPlay = () => {
          if (signal.aborted) return
          if (startMs > 0) {
            el.currentTime = startMs / 1000
          }
          void el.play().catch(() => {})
          startPlayheadLoop()
        }
        el.addEventListener(
          'ended',
          () => {
            activeAudiosRef.current.delete(variant.filename)
            setPlayheadByFile((prev) => ({ ...prev, [variant.filename]: 0 }))
            if (activeAudiosRef.current.size === 0) {
              stopPlayheadLoop()
              setPlayingFilename(null)
            }
          },
          { once: true, signal },
        )
        if (startMs > 0 && el.readyState < 1) {
          el.addEventListener('loadedmetadata', applyStartAndPlay, { once: true, signal })
          void el.play().catch(() => {})
        } else {
          applyStartAndPlay()
        }
      }
    },
    [cue.loop, startPlayheadLoop, stopLocal, stopPlayheadLoop],
  )

  const seekVariant = useCallback((variant: RenderedVariantPreview, targetMs: number) => {
    const clamped = Math.max(0, Math.min(variant.durationMs, Math.round(targetMs)))
    setPlayheadByFile((prev) => ({ ...prev, [variant.filename]: clamped }))
    const activeEl = activeAudiosRef.current.get(variant.filename)
    if (activeEl) {
      activeEl.currentTime = clamped / 1000
    }
  }, [])

  const handleSynthPreview = useCallback(() => {
    stopLocal()
    const handle = playCueWithWebAudio(cue, () => setSynthPlaying(false))
    if (handle) setSynthPlaying(true)
  }, [cue, stopLocal])

  const handlePlayShuffle = useCallback(() => {
    if (variants.length === 0) return
    let idx = 0
    if (variants.length > 1) {
      const candidates = variants.map((_, i) => i).filter((i) => i !== lastShuffleIdxRef.current)
      idx = candidates[Math.floor(Math.random() * candidates.length)] ?? 0
    }
    lastShuffleIdxRef.current = idx
    const picked = variants[idx]
    if (picked) playVariant(picked, { stopExisting: true })
  }, [variants, playVariant])

  const handleRapidFour = useCallback(() => {
    if (variants.length === 0) return
    stopLocal()
    registerExclusiveAudition(stopLocal)
    for (let hit = 0; hit < 4; hit++) {
      const timer = setTimeout(() => {
        const picked = variants[hit % variants.length]
        if (picked) playVariant(picked, { stopExisting: false })
      }, hit * 120)
      rapidTimersRef.current.push(timer)
    }
  }, [variants, stopLocal, playVariant])

  const handleLoopSeam = useCallback(() => {
    const first = variants[0]
    if (!first) return
    if (loopingSeam) {
      stopAll()
      return
    }
    playVariant(first, { stopExisting: true, loopSeam: true })
  }, [variants, loopingSeam, stopAll, playVariant])

  return {
    playingFilename,
    synthPlaying,
    loopingSeam,
    playheadByFile,
    playVariant,
    seekVariant,
    stopAll,
    handleSynthPreview,
    handlePlayShuffle,
    handleRapidFour,
    handleLoopSeam,
  }
}
