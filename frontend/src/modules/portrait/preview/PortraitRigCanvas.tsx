import { useCallback, useEffect, useRef, useState } from 'react'
import {
  AppCheckbox,
  AppSlider,
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from '@gewuyou/gkit-ui'
import { Pause, Play, ScanFace } from 'lucide-react'
import type { PortraitPinSpec, PortraitRigSpec } from '@/api/client'
import { useI18n } from '@/locales'
import {
  buildFallbackLayerCanvas,
  PORTRAIT_LAYER_TINTS,
  renderPortraitRigFrame,
} from './portraitCanvasDraw'

export interface PortraitRigCanvasProps {
  rig: PortraitRigSpec
  activeLayerId: string
  layerTextures?: Readonly<Record<string, string>>
  onDragStart?: () => void
  onDragEnd?: () => void
  onUpdateLayerPin?: (layerId: string, pin: PortraitPinSpec) => void
  onUpdateProtectedPoint?: (index: number, x: number, y: number) => void
}

function prefersReducedMotion(): boolean {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return false
  return window.matchMedia('(prefers-reduced-motion: reduce)').matches
}

type DragTarget =
  | { kind: 'pin0'; layerId: string }
  | { kind: 'pin1'; layerId: string }
  | { kind: 'protected'; index: number }

export function PortraitRigCanvas({
  rig,
  activeLayerId,
  layerTextures,
  onDragStart,
  onDragEnd,
  onUpdateLayerPin,
  onUpdateProtectedPoint,
}: PortraitRigCanvasProps) {
  const { t } = useI18n()
  const canvasRef = useRef<HTMLCanvasElement | null>(null)
  const phaseReadoutRef = useRef<HTMLSpanElement | null>(null)
  const phaseRef = useRef(0)
  const rigRef = useRef(rig)
  rigRef.current = rig
  const activeLayerRef = useRef(activeLayerId)
  activeLayerRef.current = activeLayerId

  const [playing, setPlaying] = useState(() => !prefersReducedMotion())
  const [scrubPhase, setScrubPhase] = useState(0)
  const [showMesh, setShowMesh] = useState(true)
  const [showUnderlap, setShowUnderlap] = useState(true)
  const [showMarkers, setShowMarkers] = useState(true)
  const [textureVersion, setTextureVersion] = useState(0)

  const flagsRef = useRef({ showMesh, showUnderlap, showMarkers })
  flagsRef.current = { showMesh, showUnderlap, showMarkers }

  const loadedTexturesRef = useRef<Map<string, CanvasImageSource>>(new Map())
  const dragRef = useRef<DragTarget | null>(null)

  const rigW = rig.canvasWidth > 0 ? rig.canvasWidth : 1024
  const rigH = rig.canvasHeight > 0 ? rig.canvasHeight : 1024
  const maxDim = 540
  const aspect = rigW / rigH
  const viewW = aspect >= 1 ? maxDim : Math.max(240, Math.round(maxDim * aspect))
  const viewH = aspect >= 1 ? Math.max(240, Math.round(maxDim / aspect)) : maxDim

  useEffect(() => {
    let cancelled = false
    const map = loadedTexturesRef.current
    const fallbackByLayer = new Map<string, HTMLCanvasElement>()
    rig.layers.forEach((layer, idx) => {
      const tint =
        PORTRAIT_LAYER_TINTS[idx % PORTRAIT_LAYER_TINTS.length] ?? PORTRAIT_LAYER_TINTS[0]
      const fallback = buildFallbackLayerCanvas(layer.role ?? 'part', tint)
      fallbackByLayer.set(layer.id, fallback)
      const url = layerTextures?.[layer.id] || layer.previewUrl
      if (!url) {
        map.set(layer.id, fallback)
        return
      }
      if (!map.has(layer.id)) {
        map.set(layer.id, fallback)
      }
      const img = new Image()
      img.crossOrigin = 'anonymous'
      img.onload = () => {
        if (cancelled) return
        map.set(layer.id, img)
        setTextureVersion((v) => v + 1)
      }
      img.onerror = () => {
        if (cancelled) return
        map.set(layer.id, fallbackByLayer.get(layer.id) ?? fallback)
        setTextureVersion((v) => v + 1)
      }
      img.src = url
    })
    setTextureVersion((v) => v + 1)
    return () => {
      cancelled = true
    }
  }, [rig.layers, layerTextures])

  const drawFrame = useCallback(
    (phase: number) => {
      const canvas = canvasRef.current
      if (!canvas) return
      const ctx = canvas.getContext('2d')
      if (!ctx) return
      const {
        showMesh: meshOn,
        showUnderlap: underlapOn,
        showMarkers: markersOn,
      } = flagsRef.current
      renderPortraitRigFrame(ctx, {
        rig: rigRef.current,
        activeLayerId: activeLayerRef.current,
        phase,
        viewW,
        viewH,
        showMesh: meshOn,
        showUnderlap: underlapOn,
        showMarkers: markersOn,
        textures: loadedTexturesRef.current,
      })
      if (phaseReadoutRef.current) {
        phaseReadoutRef.current.textContent = phase.toFixed(2)
      }
    },
    [viewW, viewH],
  )

  useEffect(() => {
    drawFrame(phaseRef.current)
    if (!playing) return
    let rafId = 0
    let lastTs = performance.now()
    const tick = (now: number) => {
      const dtSec = Math.min(0.1, (now - lastTs) / 1000)
      lastTs = now
      phaseRef.current = (phaseRef.current + dtSec / 3.2) % 1
      drawFrame(phaseRef.current)
      rafId = requestAnimationFrame(tick)
    }
    rafId = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(rafId)
  }, [playing, drawFrame])

  useEffect(() => {
    drawFrame(phaseRef.current)
  }, [rig, activeLayerId, showMesh, showUnderlap, showMarkers, textureVersion, drawFrame])

  const canvasCoordsNorm = (clientX: number, clientY: number): [number, number] | null => {
    const canvas = canvasRef.current
    if (!canvas) return null
    const rect = canvas.getBoundingClientRect()
    if (rect.width <= 0 || rect.height <= 0) return null
    return [
      Math.max(0, Math.min(1, (clientX - rect.left) / rect.width)),
      Math.max(0, Math.min(1, (clientY - rect.top) / rect.height)),
    ]
  }

  const handlePointerDown = (e: React.PointerEvent<HTMLCanvasElement>) => {
    const pos = canvasCoordsNorm(e.clientX, e.clientY)
    if (!pos) return
    const [nx, ny] = pos
    const hitTol = 0.045

    const activeLayer = rig.layers.find((l) => l.id === activeLayerId)
    if (activeLayer?.pin && onUpdateLayerPin) {
      if (Math.hypot(nx - activeLayer.pin.x0, ny - activeLayer.pin.y0) < hitTol) {
        dragRef.current = { kind: 'pin0', layerId: activeLayer.id }
        onDragStart?.()
        e.currentTarget.setPointerCapture?.(e.pointerId)
        return
      }
      if (Math.hypot(nx - activeLayer.pin.x1, ny - activeLayer.pin.y1) < hitTol) {
        dragRef.current = { kind: 'pin1', layerId: activeLayer.id }
        onDragStart?.()
        e.currentTarget.setPointerCapture?.(e.pointerId)
        return
      }
    }

    if (onUpdateProtectedPoint && rig.qa?.protectedPoints) {
      for (let i = 0; i < rig.qa.protectedPoints.length; i++) {
        const pp = rig.qa.protectedPoints[i]!
        if (Math.hypot(nx - pp.x, ny - pp.y) < hitTol) {
          dragRef.current = { kind: 'protected', index: i }
          onDragStart?.()
          e.currentTarget.setPointerCapture?.(e.pointerId)
          return
        }
      }
    }
  }

  const handlePointerMove = (e: React.PointerEvent<HTMLCanvasElement>) => {
    const target = dragRef.current
    if (!target) return
    const pos = canvasCoordsNorm(e.clientX, e.clientY)
    if (!pos) return
    const rx = Number(pos[0].toFixed(3))
    const ry = Number(pos[1].toFixed(3))

    if (target.kind === 'protected' && onUpdateProtectedPoint) {
      onUpdateProtectedPoint(target.index, rx, ry)
    } else if ((target.kind === 'pin0' || target.kind === 'pin1') && onUpdateLayerPin) {
      const layer = rig.layers.find((l) => l.id === target.layerId)
      if (!layer?.pin) return
      if (target.kind === 'pin0') {
        onUpdateLayerPin(layer.id, { ...layer.pin, x0: rx, y0: ry })
      } else {
        onUpdateLayerPin(layer.id, { ...layer.pin, x1: rx, y1: ry })
      }
    }
  }

  const handlePointerUp = (e: React.PointerEvent<HTMLCanvasElement>) => {
    if (dragRef.current) {
      dragRef.current = null
      onDragEnd?.()
    }
    e.currentTarget.releasePointerCapture?.(e.pointerId)
  }

  return (
    <Card>
      <CardHeader className="flex-wrap">
        <div className="flex items-center gap-2">
          <ScanFace className="h-4 w-4 text-[var(--app-primary)]" />
          <CardTitle>{t.portrait.canvasTitle}</CardTitle>
        </div>
        <div className="flex items-center gap-2">
          <Badge variant="neutral" className="font-mono">
            {rigW}×{rigH} · {t.p1.portraitNativeAspect}
          </Badge>
          <Button
            size="sm"
            variant={playing ? 'soft' : 'default'}
            onClick={() => {
              setScrubPhase(phaseRef.current)
              setPlaying((p) => !p)
            }}
          >
            {playing ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
            {playing ? t.portrait.pause : t.portrait.play}
          </Button>
        </div>
      </CardHeader>

      <CardContent className="space-y-3">
        <div className="flex justify-center">
          <canvas
            ref={canvasRef}
            width={viewW}
            height={viewH}
            aria-label={`Portrait rig canvas ${rig.id ?? 'rig'}`}
            onPointerDown={handlePointerDown}
            onPointerMove={handlePointerMove}
            onPointerUp={handlePointerUp}
            onPointerCancel={handlePointerUp}
            style={{ aspectRatio: `${rigW} / ${rigH}` }}
            className="w-full max-w-[540px] cursor-crosshair rounded-xl border border-[var(--app-border)]"
          />
        </div>

        <p className="text-center text-[11px] text-[var(--app-fg-muted)]">
          {t.p1.portraitGizmoHint}
        </p>

        <div className="space-y-2 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3">
          <div className="flex items-center justify-between text-xs">
            <span className="font-medium text-[var(--app-fg-muted)]">{t.portrait.phaseLabel}</span>
            <span ref={phaseReadoutRef} className="font-mono text-[var(--app-fg)]">
              {scrubPhase.toFixed(2)}
            </span>
          </div>
          <AppSlider
            value={scrubPhase}
            min={0}
            max={1}
            step={0.01}
            ariaLabel={t.portrait.phaseLabel}
            onValueChange={(v) => {
              setPlaying(false)
              phaseRef.current = v
              setScrubPhase(v)
              drawFrame(v)
            }}
          />

          <div className="flex flex-wrap items-center gap-4 pt-1 text-xs text-[var(--app-fg)]">
            <label className="flex cursor-pointer items-center gap-2">
              <AppCheckbox
                checked={showMesh}
                onCheckedChange={setShowMesh}
                ariaLabel={t.portrait.showMesh}
              />
              <span>{t.portrait.showMesh}</span>
            </label>
            <label className="flex cursor-pointer items-center gap-2">
              <AppCheckbox
                checked={showUnderlap}
                onCheckedChange={setShowUnderlap}
                ariaLabel={t.portrait.showUnderlap}
              />
              <span>{t.portrait.showUnderlap}</span>
            </label>
            <label className="flex cursor-pointer items-center gap-2">
              <AppCheckbox
                checked={showMarkers}
                onCheckedChange={setShowMarkers}
                ariaLabel={t.portrait.showMarkers}
              />
              <span>{t.portrait.showMarkers}</span>
            </label>
          </div>
        </div>
      </CardContent>
    </Card>
  )
}
