import { useEffect, useRef, useState } from 'react'
import type { SpriteDetailResponse } from '@/api/client'
import type { SpriteSandboxMode } from './spriteCanvasDraw'

export function useSpriteSandboxPlayback({
  detail,
  pngSrc,
  activeRow,
  rowFrameCount,
  excluded,
  sandboxMode,
}: {
  detail: SpriteDetailResponse
  pngSrc: string
  activeRow: number
  rowFrameCount: number
  excluded: readonly string[]
  sandboxMode: SpriteSandboxMode
}) {
  const imageRef = useRef<HTMLImageElement | null>(null)
  const [imageReady, setImageReady] = useState(0)
  const [playing, setPlaying] = useState(() =>
    typeof window === 'undefined' || typeof window.matchMedia !== 'function'
      ? true
      : !window.matchMedia('(prefers-reduced-motion: reduce)').matches,
  )
  const [activeFrame, setActiveFrame] = useState(0)
  const [fps, setFps] = useState<number>(() => Math.max(1, Math.min(60, detail.meta.fps ?? 9)))

  const scrollOffsetRef = useRef(0)
  const playerRef = useRef({ x: 0, y: 0, facing: 1, moving: false })
  const keysRef = useRef<Set<string>>(new Set())

  useEffect(() => {
    setFps(Math.max(1, Math.min(60, detail.meta.fps ?? 9)))
    setActiveFrame(0)
    playerRef.current = { x: 0, y: 0, facing: 1, moving: false }
  }, [detail.id, detail.meta.fps])

  useEffect(() => {
    setActiveFrame((prev) => (prev < rowFrameCount ? prev : 0))
  }, [activeRow, rowFrameCount])

  useEffect(() => {
    let cancelled = false
    const img = new Image()
    img.onload = () => {
      if (cancelled) return
      imageRef.current = img
      setImageReady((v) => v + 1)
    }
    img.onerror = () => {
      if (cancelled) return
      imageRef.current = null
      setImageReady((v) => v + 1)
    }
    img.src = pngSrc
    return () => {
      cancelled = true
      img.onload = null
      img.onerror = null
    }
  }, [pngSrc])

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (
        e.ctrlKey ||
        e.metaKey ||
        e.altKey ||
        Boolean(document.querySelector('[role="dialog"]'))
      ) {
        return
      }
      const target = e.target as HTMLElement | null
      const tag = target?.tagName
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target?.isContentEditable) {
        return
      }
      const key = e.key.toLowerCase()
      if (sandboxMode === 'wasd_side' || sandboxMode === 'wasd_top') {
        if (['w', 'a', 's', 'd', 'arrowup', 'arrowdown', 'arrowleft', 'arrowright'].includes(key)) {
          e.preventDefault()
          keysRef.current.add(key)
        }
        return
      }
      if (e.key === 'ArrowLeft') {
        e.preventDefault()
        setPlaying(false)
        setActiveFrame((prev) => (prev - 1 + rowFrameCount) % rowFrameCount)
      } else if (e.key === 'ArrowRight') {
        e.preventDefault()
        setPlaying(false)
        setActiveFrame((prev) => (prev + 1) % rowFrameCount)
      }
    }
    const onKeyUp = (e: KeyboardEvent) => keysRef.current.delete(e.key.toLowerCase())
    const onBlur = () => keysRef.current.clear()
    window.addEventListener('keydown', onKeyDown)
    window.addEventListener('keyup', onKeyUp)
    window.addEventListener('blur', onBlur)
    return () => {
      window.removeEventListener('keydown', onKeyDown)
      window.removeEventListener('keyup', onKeyUp)
      window.removeEventListener('blur', onBlur)
    }
  }, [sandboxMode, rowFrameCount])

  useEffect(() => {
    if (!playing || rowFrameCount <= 1) return
    const ms = Math.max(16, Math.round(1000 / Math.max(1, fps)))
    const timer = setInterval(() => {
      if ((sandboxMode === 'wasd_side' || sandboxMode === 'wasd_top') && !playerRef.current.moving)
        return
      setActiveFrame((prev) => {
        for (let step = 1; step <= rowFrameCount; step++) {
          const candidate = (prev + step) % rowFrameCount
          if (!excluded.includes(`${activeRow}:${candidate}`)) return candidate
        }
        return (prev + 1) % rowFrameCount
      })
    }, ms)
    return () => clearInterval(timer)
  }, [playing, fps, rowFrameCount, excluded, activeRow, sandboxMode])

  return {
    imageRef,
    imageReady,
    playing,
    setPlaying,
    activeFrame,
    setActiveFrame,
    fps,
    setFps,
    scrollOffsetRef,
    playerRef,
    keysRef,
  }
}
