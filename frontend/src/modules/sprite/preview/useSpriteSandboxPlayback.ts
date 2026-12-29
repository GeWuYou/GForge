import { useEffect, useMemo, useRef, useState } from 'react'
import { useCommandBindings, type CommandDefinition, type ShortcutBinding } from '@gewuyou/gkit-ui'
import type { SpriteDetailResponse } from '@/api/client'
import { useI18n } from '@/locales'
import type { SpriteSandboxMode } from './spriteCanvasDraw'

export type SpritePlaybackMode = 'loop' | 'once' | 'pingpong'

const SPRITE_SHORTCUT_SCOPE = { id: 'sprite-sandbox-playback', kind: 'page' as const }

export function useSpriteSandboxPlayback({
  detail,
  pngSrc,
  activeRow,
  rowFrameCount,
  excluded,
  sandboxMode,
  fpsOverride,
}: {
  detail: SpriteDetailResponse
  pngSrc: string
  activeRow: number
  rowFrameCount: number
  excluded: readonly string[]
  sandboxMode: SpriteSandboxMode
  fpsOverride?: number
}) {
  const { t } = useI18n()
  const imageRef = useRef<HTMLImageElement | null>(null)
  const [imageReady, setImageReady] = useState(0)
  const [playing, setPlaying] = useState(() =>
    typeof window === 'undefined' || typeof window.matchMedia !== 'function'
      ? true
      : !window.matchMedia('(prefers-reduced-motion: reduce)').matches,
  )
  const [playbackMode, setPlaybackMode] = useState<SpritePlaybackMode>('loop')
  const [activeFrame, setActiveFrame] = useState(0)
  const [fps, setFps] = useState<number>(() =>
    Math.max(1, Math.min(60, fpsOverride ?? detail.meta.fps ?? 9)),
  )

  const pingPongDirRef = useRef<1 | -1>(1)
  const scrollOffsetRef = useRef(0)
  const playerRef = useRef({ x: 0, y: 0, facing: 1, moving: false })
  const keysRef = useRef<Set<string>>(new Set())

  useEffect(() => {
    setFps(Math.max(1, Math.min(60, fpsOverride ?? detail.meta.fps ?? 9)))
    setActiveFrame(0)
    pingPongDirRef.current = 1
    playerRef.current = { x: 0, y: 0, facing: 1, moving: false }
  }, [detail.id, detail.meta.fps, fpsOverride])

  useEffect(() => {
    setActiveFrame((prev) => (prev < rowFrameCount ? prev : 0))
    pingPongDirRef.current = 1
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

  const stepPrev = () => {
    setPlaying(false)
    setActiveFrame((prev) => (prev - 1 + rowFrameCount) % Math.max(1, rowFrameCount))
  }

  const stepNext = () => {
    setPlaying(false)
    setActiveFrame((prev) => (prev + 1) % Math.max(1, rowFrameCount))
  }

  const togglePlay = () => {
    setPlaying((wasPlaying) => {
      if (!wasPlaying && playbackMode === 'once' && activeFrame >= rowFrameCount - 1) {
        setActiveFrame(0)
      }
      return !wasPlaying
    })
  }

  const isWasd = sandboxMode === 'wasd_side' || sandboxMode === 'wasd_top'

  const scope = useMemo(
    () => ({
      ...SPRITE_SHORTCUT_SCOPE,
      active: () =>
        !isWasd && !(typeof document !== 'undefined' && document.querySelector('[role="dialog"]')),
    }),
    [isWasd],
  )

  const commands = useMemo<readonly CommandDefinition[]>(
    () => [
      {
        id: 'sprite.toggle-play',
        label: t.wave3.shortcutSpritePlayPause,
        group: t.nav.sprites,
        execute: togglePlay,
      },
      {
        id: 'sprite.prev-frame',
        label: t.sprite.prevFrame,
        group: t.nav.sprites,
        execute: stepPrev,
      },
      {
        id: 'sprite.next-frame',
        label: t.sprite.nextFrame,
        group: t.nav.sprites,
        execute: stepNext,
      },
    ],
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [
      t.wave3.shortcutSpritePlayPause,
      t.sprite.prevFrame,
      t.sprite.nextFrame,
      t.nav.sprites,
      rowFrameCount,
      playbackMode,
      activeFrame,
    ],
  )

  const bindings = useMemo<readonly ShortcutBinding[]>(
    () => [
      { command: 'sprite.toggle-play', keys: ['Space'], category: 'action' },
      { command: 'sprite.prev-frame', keys: ['[', 'ArrowLeft'], category: 'navigation' },
      { command: 'sprite.next-frame', keys: [']', 'ArrowRight'], category: 'navigation' },
    ],
    [],
  )

  useCommandBindings(scope, commands, bindings)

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
      if (isWasd) {
        if (['w', 'a', 's', 'd', 'arrowup', 'arrowdown', 'arrowleft', 'arrowright'].includes(key)) {
          e.preventDefault()
          keysRef.current.add(key)
        }
        return
      }
      if (e.defaultPrevented) return
      if (e.key === ' ') {
        e.preventDefault()
        togglePlay()
      } else if (e.key === 'ArrowLeft' || e.key === '[') {
        e.preventDefault()
        stepPrev()
      } else if (e.key === 'ArrowRight' || e.key === ']') {
        e.preventDefault()
        stepNext()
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
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isWasd, rowFrameCount, playbackMode, activeFrame])

  useEffect(() => {
    if (!playing || rowFrameCount <= 1) return
    const ms = Math.max(16, Math.round(1000 / Math.max(1, fps)))
    const timer = setInterval(() => {
      if (isWasd && !playerRef.current.moving) return
      setActiveFrame((prev) => {
        if (playbackMode === 'once') {
          for (let candidate = prev + 1; candidate < rowFrameCount; candidate++) {
            if (!excluded.includes(`${activeRow}:${candidate}`)) return candidate
          }
          setPlaying(false)
          return prev
        }
        if (playbackMode === 'pingpong') {
          let dir = pingPongDirRef.current
          let next = prev + dir
          if (next >= rowFrameCount) {
            dir = -1
            pingPongDirRef.current = -1
            next = Math.max(0, rowFrameCount - 2)
          } else if (next < 0) {
            dir = 1
            pingPongDirRef.current = 1
            next = Math.min(rowFrameCount - 1, 1)
          }
          return next
        }
        for (let step = 1; step <= rowFrameCount; step++) {
          const candidate = (prev + step) % rowFrameCount
          if (!excluded.includes(`${activeRow}:${candidate}`)) return candidate
        }
        return (prev + 1) % rowFrameCount
      })
    }, ms)
    return () => clearInterval(timer)
  }, [playing, fps, rowFrameCount, excluded, activeRow, isWasd, playbackMode])

  return {
    imageRef,
    imageReady,
    playing,
    setPlaying,
    togglePlay,
    playbackMode,
    setPlaybackMode,
    activeFrame,
    setActiveFrame,
    fps,
    setFps,
    scrollOffsetRef,
    playerRef,
    keysRef,
  }
}
