import { useEffect, useMemo, useRef, useState } from 'react'
import {
  ChevronLeft,
  ChevronRight,
  Crosshair,
  Film,
  Gamepad2,
  Layers,
  Pause,
  Play,
} from 'lucide-react'
import type { SpriteDetailResponse } from '@/api/client'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AppSelect } from '@/components/AppSelect'
import { AppSlider } from '@/components/AppSlider'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'
import {
  renderSpriteCanvasFrame,
  type SpriteBackdropId,
  type SpriteSandboxMode,
} from './spriteCanvasDraw'
import { SpriteFilmstrip } from './SpriteFilmstrip'

const BACKDROP_IDS: readonly SpriteBackdropId[] = ['dark', 'mid', 'light', 'white', 'checker']
const SANDBOX_MODES: readonly SpriteSandboxMode[] = ['inspect', 'scroll', 'wasd_side', 'wasd_top']
const ZOOM_LEVELS = [1, 2, 4] as const

export interface SpriteSandboxCanvasProps {
  detail: SpriteDetailResponse
  activeRow: number
  onActiveRowChange: (row: number) => void
  offsets: Record<string, [number, number]>
  excluded: readonly string[]
  hasPendingEdits: boolean
  savingAdjustments: boolean
  onNudge: (row: number, col: number, dx: number, dy: number) => void
  onToggleExclude: (row: number, col: number) => void
  onResetEdits: () => void
  onSaveAdjustments: () => void
}

function getRowFrameCount(detail: SpriteDetailResponse, row: number): number {
  const rf = detail.meta.rowFrames
  if (rf && rf[row] && rf[row] > 0) return rf[row]
  return Math.max(1, detail.meta.cols)
}

export function SpriteSandboxCanvas({
  detail,
  activeRow,
  onActiveRowChange,
  offsets,
  excluded,
  hasPendingEdits,
  savingAdjustments,
  onNudge,
  onToggleExclude,
  onResetEdits,
  onSaveAdjustments,
}: SpriteSandboxCanvasProps) {
  const { t } = useI18n()
  const canvasRef = useRef<HTMLCanvasElement | null>(null)
  const imageRef = useRef<HTMLImageElement | null>(null)
  const [imageReady, setImageReady] = useState(0)

  const [playing, setPlaying] = useState(true)
  const [activeFrame, setActiveFrame] = useState(0)
  const [fps, setFps] = useState<number>(() => Math.max(1, Math.min(24, detail.meta.fps ?? 9)))
  const [zoom, setZoom] = useState<(typeof ZOOM_LEVELS)[number]>(2)
  const [onionSkin, setOnionSkin] = useState(false)
  const [showCrosshair, setShowCrosshair] = useState(true)
  const [backdrop, setBackdrop] = useState<SpriteBackdropId>('dark')
  const [sandboxMode, setSandboxMode] = useState<SpriteSandboxMode>('inspect')

  const scrollOffsetRef = useRef(0)
  const playerRef = useRef({ x: 0, y: 0, facing: 1, moving: false })
  const keysRef = useRef<Set<string>>(new Set())

  const rawPngSrc = detail.previewUrl || detail.pngDataUrl || ''
  const pngSrc =
    rawPngSrc.startsWith('data:') ||
    rawPngSrc.startsWith('/') ||
    rawPngSrc.startsWith('http://') ||
    rawPngSrc.startsWith('https://')
      ? rawPngSrc
      : `data:image/png;base64,${rawPngSrc}`

  const rowFrameCount = getRowFrameCount(detail, activeRow)

  const rowOptions = useMemo(() => {
    const byRow = new Map<number, string[]>()
    for (const [name, rowIdx] of Object.entries(detail.meta.animations ?? {})) {
      const list = byRow.get(rowIdx) ?? []
      list.push(name)
      byRow.set(rowIdx, list)
    }
    return Array.from({ length: Math.max(1, detail.meta.rows) }, (_, row) => {
      const names = byRow.get(row)
      const label = names && names.length > 0 ? `${names.join(', ')} (Row ${row})` : `Row ${row}`
      return { value: String(row), label }
    })
  }, [detail.meta.animations, detail.meta.rows])

  useEffect(() => {
    setFps(Math.max(1, Math.min(24, detail.meta.fps ?? 9)))
    setActiveFrame(0)
    playerRef.current = { x: 0, y: 0, facing: 1, moving: false }
  }, [detail.id, detail.meta.fps])

  useEffect(() => {
    setActiveFrame((prev) => (prev < rowFrameCount ? prev : 0))
  }, [activeRow, rowFrameCount])

  useEffect(() => {
    const img = new Image()
    img.onload = () => {
      imageRef.current = img
      setImageReady((v) => v + 1)
    }
    img.src = pngSrc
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
    const onKeyUp = (e: KeyboardEvent) => {
      keysRef.current.delete(e.key.toLowerCase())
    }
    const onBlur = () => {
      keysRef.current.clear()
    }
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
    const ms = Math.max(30, Math.round(1000 / Math.max(1, fps)))
    const timer = setInterval(() => {
      if (
        (sandboxMode === 'wasd_side' || sandboxMode === 'wasd_top') &&
        !playerRef.current.moving
      ) {
        return
      }
      setActiveFrame((prev) => {
        for (let step = 1; step <= rowFrameCount; step++) {
          const candidate = (prev + step) % rowFrameCount
          if (!excluded.includes(`${activeRow}:${candidate}`)) {
            return candidate
          }
        }
        return (prev + 1) % rowFrameCount
      })
    }, ms)
    return () => clearInterval(timer)
  }, [playing, fps, rowFrameCount, excluded, activeRow, sandboxMode])

  useEffect(() => {
    let rafId = 0
    let lastTs = performance.now()
    const canvas = canvasRef.current
    if (!canvas) return
    const ctx = canvas.getContext('2d')
    if (!ctx) return

    const draw = (ts: number) => {
      const dt = Math.min(0.1, (ts - lastTs) / 1000)
      lastTs = ts

      if (sandboxMode === 'scroll' && playing) {
        scrollOffsetRef.current = (scrollOffsetRef.current + dt * 92 * (fps / 9)) % 32
      } else if (sandboxMode === 'wasd_side' || sandboxMode === 'wasd_top') {
        const keys = keysRef.current
        const vx =
          (keys.has('d') || keys.has('arrowright') ? 1 : 0) -
          (keys.has('a') || keys.has('arrowleft') ? 1 : 0)
        const vy =
          sandboxMode === 'wasd_top'
            ? (keys.has('s') || keys.has('arrowdown') ? 1 : 0) -
              (keys.has('w') || keys.has('arrowup') ? 1 : 0)
            : 0
        playerRef.current.moving = vx !== 0 || vy !== 0
        if (vx !== 0) playerRef.current.facing = vx > 0 ? 1 : -1
        playerRef.current.x = Math.max(
          -canvas.width * 0.38,
          Math.min(canvas.width * 0.38, playerRef.current.x + vx * 135 * dt),
        )
        playerRef.current.y = Math.max(
          -canvas.height * 0.32,
          Math.min(canvas.height * 0.16, playerRef.current.y + vy * 135 * dt),
        )
      }

      renderSpriteCanvasFrame(ctx, canvas.width, canvas.height, {
        detail,
        img: imageRef.current,
        activeRow,
        activeFrame,
        rowFrameCount,
        zoom,
        onionSkin,
        showCrosshair,
        backdrop,
        sandboxMode,
        offsets,
        scrollOffset: scrollOffsetRef.current,
        playerX: playerRef.current.x,
        playerY: playerRef.current.y,
        facing: playerRef.current.facing,
      })

      if (sandboxMode !== 'inspect') {
        rafId = requestAnimationFrame(draw)
      }
    }

    rafId = requestAnimationFrame(draw)
    return () => cancelAnimationFrame(rafId)
  }, [
    detail,
    activeRow,
    activeFrame,
    zoom,
    onionSkin,
    showCrosshair,
    backdrop,
    sandboxMode,
    playing,
    fps,
    offsets,
    rowFrameCount,
    imageReady,
  ])

  return (
    <div className="space-y-4">
      <AppCard>
        <AppCardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <Film className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle>{detail.id}</AppCardTitle>
            <AppBadge tone="neutral" className="font-mono">
              {detail.meta.cols}×{detail.meta.rows} · {detail.meta.cellWidth}×
              {detail.meta.cellHeight}px
            </AppBadge>
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            {SANDBOX_MODES.map((mode) => (
              <AppButton
                key={mode}
                size="sm"
                variant={sandboxMode === mode ? 'primary' : 'secondary'}
                onClick={() => setSandboxMode(mode)}
              >
                {mode.startsWith('wasd') ? <Gamepad2 className="h-3.5 w-3.5" /> : null}
                {t.sprite.sandboxModes[mode]}
              </AppButton>
            ))}
          </div>
        </AppCardHeader>

        <AppCardContent className="space-y-3">
          <div className="flex flex-wrap items-center gap-2">
            <AppSelect
              layout="compact"
              value={String(activeRow)}
              onValueChange={(v) => onActiveRowChange(Number(v))}
              ariaLabel={t.sprite.rowLabel}
              options={rowOptions}
            />

            <div className="flex items-center gap-1">
              <AppButton
                size="sm"
                variant="secondary"
                aria-label={t.sprite.prevFrame}
                onClick={() => {
                  setPlaying(false)
                  setActiveFrame((prev) => (prev - 1 + rowFrameCount) % rowFrameCount)
                }}
              >
                <ChevronLeft className="h-3.5 w-3.5" />
              </AppButton>
              <AppButton
                size="sm"
                variant={playing ? 'soft' : 'primary'}
                onClick={() => setPlaying((p) => !p)}
              >
                {playing ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
                {playing ? t.sprite.pause : t.sprite.play}
              </AppButton>
              <AppButton
                size="sm"
                variant="secondary"
                aria-label={t.sprite.nextFrame}
                onClick={() => {
                  setPlaying(false)
                  setActiveFrame((prev) => (prev + 1) % rowFrameCount)
                }}
              >
                <ChevronRight className="h-3.5 w-3.5" />
              </AppButton>
            </div>

            <div className="flex items-center gap-2">
              <span className="font-mono text-xs text-[var(--app-fg-muted)]">
                {t.sprite.fpsLabel}: {fps}
              </span>
              <div className="w-24">
                <AppSlider
                  value={fps}
                  min={1}
                  max={24}
                  step={1}
                  ariaLabel={t.sprite.fpsLabel}
                  onValueChange={setFps}
                />
              </div>
            </div>

            <div className="flex items-center gap-1">
              {ZOOM_LEVELS.map((z) => (
                <AppButton
                  key={z}
                  size="sm"
                  variant={zoom === z ? 'primary' : 'secondary'}
                  onClick={() => setZoom(z)}
                >
                  {z}×
                </AppButton>
              ))}
            </div>

            <AppButton
              size="sm"
              variant={onionSkin ? 'soft' : 'secondary'}
              onClick={() => setOnionSkin((prev) => !prev)}
            >
              <Layers className="h-3.5 w-3.5" />
              {t.sprite.onionSkin}
            </AppButton>

            <AppButton
              size="sm"
              variant={showCrosshair ? 'soft' : 'secondary'}
              onClick={() => setShowCrosshair((prev) => !prev)}
            >
              <Crosshair className="h-3.5 w-3.5" />
              {t.sprite.crosshair}
            </AppButton>
          </div>

          <div className="flex flex-wrap items-center gap-1.5">
            {BACKDROP_IDS.map((id) => (
              <button
                key={id}
                type="button"
                aria-pressed={backdrop === id}
                onClick={() => setBackdrop(id)}
                className={cn(
                  'cursor-pointer rounded-md border px-2 py-1 text-xs font-medium transition-colors',
                  backdrop === id
                    ? 'border-[var(--app-primary)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                    : 'border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[var(--app-fg-muted)] hover:text-[var(--app-fg)]',
                )}
              >
                {t.sprite.backdrops[id]}
              </button>
            ))}
          </div>

          <div className="overflow-hidden rounded-[var(--app-radius-control)] border border-[var(--app-border)]">
            <canvas
              ref={canvasRef}
              width={640}
              height={320}
              aria-label={`Sprite sandbox canvas ${detail.id}`}
              className="block h-[320px] w-full object-contain"
              style={{ imageRendering: 'pixelated' }}
            />
          </div>

          {sandboxMode === 'wasd_side' || sandboxMode === 'wasd_top' ? (
            <p className="text-xs text-[var(--app-fg-muted)]">{t.sprite.wasdHint}</p>
          ) : null}
        </AppCardContent>
      </AppCard>

      <SpriteFilmstrip
        pngDataUrl={pngSrc}
        meta={detail.meta}
        activeRow={activeRow}
        activeFrame={activeFrame}
        rowFrameCount={rowFrameCount}
        offsets={offsets}
        excluded={excluded}
        hasPendingEdits={hasPendingEdits}
        saving={savingAdjustments}
        onSelectFrame={(col) => {
          setPlaying(false)
          setActiveFrame(col)
        }}
        onNudge={onNudge}
        onToggleExclude={onToggleExclude}
        onResetEdits={onResetEdits}
        onSaveAdjustments={onSaveAdjustments}
      />
    </div>
  )
}
