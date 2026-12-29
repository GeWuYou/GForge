import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Badge, Button, Card, CardContent, CardHeader, CardTitle } from '@gewuyou/gkit-ui'
import { AppBackdropSwitcher, type MediaBackdropId } from '@gewuyou/gkit-ui/media'
import { Film, Gamepad2 } from 'lucide-react'
import type { SpriteDetailResponse } from '@/api/client'
import { useI18n } from '@/locales'
import { SpriteFilmstrip } from './SpriteFilmstrip'
import { SpriteMetaEditorPanel } from './SpriteMetaEditorPanel'
import {
  SPRITE_ZOOM_LEVELS,
  SpriteTransportToolbar,
  type SpriteZoomLevel,
} from './SpriteTransportToolbar'
import {
  extractSpriteMetaDraft,
  type SpriteCanvasTool,
  type SpriteMetaDraft,
} from './spriteBoxGeometry'
import {
  collectFrameBoxRegions,
  renderSpriteCanvasFrame,
  type SpriteSandboxMode,
} from './spriteCanvasDraw'
import { useSpriteCanvasPointer } from './useSpriteCanvasPointer'
import { useSpriteSandboxPlayback } from './useSpriteSandboxPlayback'

const SANDBOX_MODES: readonly SpriteSandboxMode[] = ['inspect', 'scroll', 'wasd_side', 'wasd_top']
const DEFAULT_CANVAS_W = 640
const DEFAULT_CANVAS_H = 340

export interface SpriteSandboxCanvasProps {
  detail: SpriteDetailResponse
  metaDraft?: SpriteMetaDraft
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
  onMutateMeta?: (
    updater: (prev: SpriteMetaDraft) => SpriteMetaDraft,
    opts?: { label?: string; immediate?: boolean },
  ) => void
}

function getRowFrameCount(detail: SpriteDetailResponse, row: number): number {
  const rf = detail.meta.rowFrames
  return rf && rf[row] && rf[row] > 0 ? rf[row] : Math.max(1, detail.meta.cols)
}

export function SpriteSandboxCanvas({
  detail,
  metaDraft: controlledMetaDraft,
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
  onMutateMeta: controlledMutateMeta,
}: SpriteSandboxCanvasProps) {
  const { t } = useI18n()
  const containerRef = useRef<HTMLDivElement | null>(null)
  const canvasRef = useRef<HTMLCanvasElement | null>(null)

  const [fallbackDraft, setFallbackDraft] = useState<SpriteMetaDraft>(() =>
    extractSpriteMetaDraft(detail.meta),
  )
  useEffect(() => {
    setFallbackDraft(extractSpriteMetaDraft(detail.meta))
  }, [detail.id, detail.meta])

  const metaDraft = controlledMetaDraft ?? fallbackDraft
  const onMutateMeta = useCallback(
    (
      updater: (prev: SpriteMetaDraft) => SpriteMetaDraft,
      opts?: { label?: string; immediate?: boolean },
    ) => {
      if (controlledMutateMeta) controlledMutateMeta(updater, opts)
      else setFallbackDraft(updater)
    },
    [controlledMutateMeta],
  )

  const [canvasSize, setCanvasSize] = useState({ w: DEFAULT_CANVAS_W, h: DEFAULT_CANVAS_H })
  const [zoom, setZoom] = useState<SpriteZoomLevel>(2)
  const [onionSkin, setOnionSkin] = useState(false)
  const [showCrosshair, setShowCrosshair] = useState(true)
  const [showHitbox, setShowHitbox] = useState(true)
  const [backdrop, setBackdrop] = useState<MediaBackdropId>('dark')
  const [sandboxMode, setSandboxMode] = useState<SpriteSandboxMode>('inspect')
  const [activeTool, setActiveTool] = useState<SpriteCanvasTool>('nudge')
  const [selectedBoxKey, setSelectedBoxKey] = useState<string | null>(null)

  const rawPngSrc = detail.previewUrl || detail.pngDataUrl || ''
  const pngSrc = /^(?:data:|\/|https?:\/\/)/.test(rawPngSrc)
    ? rawPngSrc
    : `data:image/png;base64,${rawPngSrc}`
  const rowFrameCount = getRowFrameCount(detail, activeRow)

  const {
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
  } = useSpriteSandboxPlayback({
    detail,
    pngSrc,
    activeRow,
    rowFrameCount,
    excluded,
    sandboxMode,
    fpsOverride: metaDraft.fps,
  })

  const pointer = useSpriteCanvasPointer({
    canvasSize,
    cw: detail.meta.cellWidth,
    ch: detail.meta.cellHeight,
    zoom,
    sandboxMode,
    activeTool,
    activeRow,
    activeFrame,
    offsets,
    metaDraft,
    selectedBoxKey,
    onSelectBoxKey: setSelectedBoxKey,
    onPausePlayback: () => setPlaying(false),
    onNudge,
    onMutateMeta,
  })

  const frameBoxCounts = useMemo(() => {
    const boxes = collectFrameBoxRegions(metaDraft, activeRow, activeFrame)
    return {
      total: boxes.length,
      hitboxes: boxes.filter((b) => b.kind === 'hitbox').length,
      hurtboxes: boxes.filter((b) => b.kind === 'hurtbox').length,
      colliders: boxes.filter((b) => b.kind === 'collider').length,
    }
  }, [metaDraft, activeRow, activeFrame])

  const rowOptions = useMemo(() => {
    const byRow = new Map<number, string[]>()
    for (const [name, rowIdx] of Object.entries(metaDraft.animations ?? {})) {
      const list = byRow.get(rowIdx) ?? []
      list.push(name)
      byRow.set(rowIdx, list)
    }
    return Array.from({ length: Math.max(1, detail.meta.rows) }, (_, row) => {
      const names = byRow.get(row)
      const label = names && names.length > 0 ? `${names.join(', ')} (Row ${row})` : `Row ${row}`
      return { value: String(row), label }
    })
  }, [metaDraft.animations, detail.meta.rows])

  useEffect(() => {
    const container = containerRef.current
    if (!container) return
    const updateSize = () => {
      const nextW = Math.max(240, Math.round(container.clientWidth || DEFAULT_CANVAS_W))
      const nextH = Math.max(220, Math.round(container.clientHeight || DEFAULT_CANVAS_H))
      setCanvasSize((prev) =>
        prev.w === nextW && prev.h === nextH ? prev : { w: nextW, h: nextH },
      )
    }
    updateSize()
    if (typeof ResizeObserver === 'undefined') return
    const observer = new ResizeObserver(updateSize)
    observer.observe(container)
    return () => observer.disconnect()
  }, [])

  useEffect(() => {
    const canvas = canvasRef.current
    if (!canvas) return
    const onWheel = (e: WheelEvent) => {
      e.preventDefault()
      setZoom((prev) => {
        const idx = SPRITE_ZOOM_LEVELS.indexOf(prev)
        if (e.deltaY < 0 && idx < SPRITE_ZOOM_LEVELS.length - 1) return SPRITE_ZOOM_LEVELS[idx + 1]!
        if (e.deltaY > 0 && idx > 0) return SPRITE_ZOOM_LEVELS[idx - 1]!
        return prev
      })
    }
    canvas.addEventListener('wheel', onWheel, { passive: false })
    return () => canvas.removeEventListener('wheel', onWheel)
  }, [])

  useEffect(() => {
    let rafId = 0
    let lastTs = performance.now()
    const canvas = canvasRef.current
    if (!canvas) return
    const ctx = canvas.getContext('2d')
    if (!ctx) return

    const cssW = canvasSize.w
    const cssH = canvasSize.h
    const dpr = Math.max(1, Math.round(window.devicePixelRatio || 1))
    const backingW = Math.round(cssW * dpr)
    const backingH = Math.round(cssH * dpr)
    if (canvas.width !== backingW || canvas.height !== backingH) {
      canvas.width = backingW
      canvas.height = backingH
    }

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
          -cssW * 0.38,
          Math.min(cssW * 0.38, playerRef.current.x + vx * 135 * dt),
        )
        playerRef.current.y = Math.max(
          -cssH * 0.32,
          Math.min(cssH * 0.16, playerRef.current.y + vy * 135 * dt),
        )
      }

      ctx.save()
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
      ctx.imageSmoothingEnabled = false
      renderSpriteCanvasFrame(ctx, cssW, cssH, {
        detail,
        metaDraft,
        img: imageRef.current,
        activeRow,
        activeFrame,
        rowFrameCount,
        zoom,
        onionSkin,
        showCrosshair,
        showHitbox,
        backdrop,
        sandboxMode,
        offsets,
        scrollOffset: scrollOffsetRef.current,
        playerX: playerRef.current.x,
        playerY: playerRef.current.y,
        facing: playerRef.current.facing,
        selectedBoxKey,
        draftRect: pointer.draftRect,
        canvasTool: activeTool,
      })
      ctx.restore()

      if (sandboxMode !== 'inspect') rafId = requestAnimationFrame(draw)
    }

    rafId = requestAnimationFrame(draw)
    return () => cancelAnimationFrame(rafId)
  }, [
    detail,
    metaDraft,
    activeRow,
    activeFrame,
    canvasSize.w,
    canvasSize.h,
    zoom,
    onionSkin,
    showCrosshair,
    showHitbox,
    backdrop,
    sandboxMode,
    playing,
    fps,
    offsets,
    rowFrameCount,
    imageReady,
    imageRef,
    keysRef,
    playerRef,
    scrollOffsetRef,
    selectedBoxKey,
    pointer.draftRect,
    activeTool,
  ])

  const canvasCursorClass =
    activeTool === 'nudge' ? 'cursor-grab active:cursor-grabbing' : 'cursor-crosshair'

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <Film className="h-4 w-4 text-[var(--app-primary)]" />
            <CardTitle>{detail.id}</CardTitle>
            <Badge variant="neutral" className="font-mono">
              {detail.meta.cols}×{detail.meta.rows} · {detail.meta.cellWidth}×
              {detail.meta.cellHeight}px
            </Badge>
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            {SANDBOX_MODES.map((mode) => (
              <Button
                key={mode}
                size="sm"
                variant={sandboxMode === mode ? 'default' : 'secondary'}
                onClick={() => setSandboxMode(mode)}
              >
                {mode.startsWith('wasd') ? <Gamepad2 className="h-3.5 w-3.5" /> : null}
                {t.sprite.sandboxModes[mode]}
              </Button>
            ))}
          </div>
        </CardHeader>

        <CardContent className="space-y-3">
          <SpriteTransportToolbar
            activeRow={activeRow}
            rowOptions={rowOptions}
            playing={playing}
            playbackMode={playbackMode}
            fps={fps}
            zoom={zoom}
            onionSkin={onionSkin}
            showCrosshair={showCrosshair}
            showHitbox={showHitbox}
            onActiveRowChange={onActiveRowChange}
            onPrevFrame={() => {
              setPlaying(false)
              setActiveFrame((prev) => (prev - 1 + rowFrameCount) % rowFrameCount)
            }}
            onTogglePlay={togglePlay}
            onNextFrame={() => {
              setPlaying(false)
              setActiveFrame((prev) => (prev + 1) % rowFrameCount)
            }}
            onPlaybackModeChange={setPlaybackMode}
            onFpsChange={(nextFps) => {
              setFps(nextFps)
              onMutateMeta((prev) => ({ ...prev, fps: nextFps }), { label: 'FPS' })
            }}
            onZoomChange={setZoom}
            onToggleOnionSkin={() => setOnionSkin((prev) => !prev)}
            onToggleCrosshair={() => setShowCrosshair((prev) => !prev)}
            onToggleHitbox={() => setShowHitbox((prev) => !prev)}
          />

          <div className="flex flex-wrap items-center justify-between gap-2">
            <AppBackdropSwitcher value={backdrop} onChange={setBackdrop} size="xs" />
            <div className="flex flex-wrap items-center gap-1.5">
              {showHitbox && frameBoxCounts.total > 0 ? (
                <>
                  {frameBoxCounts.hitboxes > 0 ? (
                    <Badge variant="danger" className="font-mono text-[10px]">
                      {t.wave3.spriteBoxHitbox}: {frameBoxCounts.hitboxes}
                    </Badge>
                  ) : null}
                  {frameBoxCounts.hurtboxes > 0 ? (
                    <Badge variant="success" className="font-mono text-[10px]">
                      {t.wave3.spriteBoxHurtbox}: {frameBoxCounts.hurtboxes}
                    </Badge>
                  ) : null}
                  {frameBoxCounts.colliders > 0 ? (
                    <Badge variant="info" className="font-mono text-[10px]">
                      {t.wave3.spriteBoxCollider}: {frameBoxCounts.colliders}
                    </Badge>
                  ) : null}
                </>
              ) : null}
              <span className="text-[11px] text-[var(--app-fg-muted)]">
                {onionSkin ? t.p1.spriteOnionHint : t.p1.spriteDragNudgeHint}
              </span>
            </div>
          </div>

          <div
            ref={containerRef}
            className="h-[340px] w-full overflow-hidden rounded-[var(--app-radius-control)] border border-[var(--app-border)]"
          >
            <canvas
              ref={canvasRef}
              width={canvasSize.w}
              height={canvasSize.h}
              data-testid="sprite-sandbox-canvas"
              data-integer-zoom={zoom}
              data-hitbox-overlay={showHitbox ? 'on' : 'off'}
              data-canvas-tool={activeTool}
              aria-label={`Sprite sandbox canvas ${detail.id}`}
              onPointerDown={pointer.onPointerDown}
              onPointerMove={pointer.onPointerMove}
              onPointerUp={pointer.onPointerUp}
              onPointerCancel={pointer.onPointerCancel}
              className={`block h-full w-full ${canvasCursorClass}`}
              style={{ imageRendering: 'pixelated' }}
            />
          </div>

          {sandboxMode === 'wasd_side' || sandboxMode === 'wasd_top' ? (
            <p className="text-xs text-[var(--app-fg-muted)]">{t.sprite.wasdHint}</p>
          ) : null}
        </CardContent>
      </Card>

      <SpriteMetaEditorPanel
        metaDraft={metaDraft}
        cellWidth={detail.meta.cellWidth}
        cellHeight={detail.meta.cellHeight}
        activeRow={activeRow}
        activeFrame={activeFrame}
        activeTool={activeTool}
        selectedBoxKey={selectedBoxKey}
        onActiveToolChange={(tool) => {
          setActiveTool(tool)
          if (tool === 'hitbox' || tool === 'hurtbox' || tool === 'collider') {
            setPlaying(false)
            setShowHitbox(true)
          } else if (tool === 'pivot') {
            setPlaying(false)
            setShowCrosshair(true)
          }
        }}
        onSelectBoxKey={setSelectedBoxKey}
        onMutateMeta={onMutateMeta}
      />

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
