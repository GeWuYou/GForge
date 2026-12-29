import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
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
import {
  AppBackdropSwitcher,
  getMediaBackdropStyle,
  type MediaBackdropId,
} from '@gewuyou/gkit-ui/media'
import { Pause, Play, ScanFace } from 'lucide-react'
import type { PortraitPinSpec, PortraitRigSpec } from '@/api/client'
import { useI18n } from '@/locales'
import {
  buildFallbackLayerCanvas,
  PORTRAIT_LAYER_TINTS,
  renderPortraitRigFrame,
} from './portraitCanvasDraw'
import { evalPortraitVertex } from './portraitMath'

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
  | { kind: 'protected'; index: number; offsetX: number; offsetY: number }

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
  const [showBackground, setShowBackground] = useState(true)
  const [backdrop, setBackdrop] = useState<MediaBackdropId>('dark')
  const [textureVersion, setTextureVersion] = useState(0)

  const flagsRef = useRef({ showMesh, showUnderlap, showMarkers, showBackground })
  flagsRef.current = { showMesh, showUnderlap, showMarkers, showBackground }

  const loadedTexturesRef = useRef<Map<string, CanvasImageSource>>(new Map())
  const loadedUrlsRef = useRef<Map<string, string>>(new Map())
  const dragRef = useRef<DragTarget | null>(null)

  const rigW = rig.canvasWidth > 0 ? rig.canvasWidth : 1024
  const rigH = rig.canvasHeight > 0 ? rig.canvasHeight : 1024
  const maxDim = 540
  const aspect = rigW / rigH
  const viewW = aspect >= 1 ? maxDim : Math.max(240, Math.round(maxDim * aspect))
  const viewH = aspect >= 1 ? Math.max(240, Math.round(maxDim / aspect)) : maxDim

  const textureSignature = useMemo(
    () =>
      rig.layers
        .map(
          (layer) =>
            `${layer.id}\u0000${layer.role ?? 'part'}\u0000${layerTextures?.[layer.id] || layer.previewUrl || ''}`,
        )
        .join('\u0001'),
    [rig.layers, layerTextures],
  )

  useEffect(() => {
    let cancelled = false
    const map = loadedTexturesRef.current
    const urlMap = loadedUrlsRef.current
    const entries = textureSignature
      ? textureSignature.split('\u0001').map((entry) => {
          const [id = '', role = 'part', url = ''] = entry.split('\u0000')
          return { id, role, url }
        })
      : []

    // Prune removed layer IDs on portrait switch or layer deletion.
    const activeIds = new Set(entries.map((e) => e.id))
    for (const key of Array.from(map.keys())) {
      if (!activeIds.has(key)) {
        map.delete(key)
        urlMap.delete(key)
      }
    }

    entries.forEach(({ id, role, url }, idx) => {
      const tint =
        PORTRAIT_LAYER_TINTS[idx % PORTRAIT_LAYER_TINTS.length] ?? PORTRAIT_LAYER_TINTS[0]
      if (!url) {
        if (urlMap.get(id) !== '' || !map.has(id)) {
          map.set(id, buildFallbackLayerCanvas(role, tint))
          urlMap.set(id, '')
        }
        return
      }
      if (urlMap.get(id) === url && map.has(id)) {
        return
      }
      const fallback = buildFallbackLayerCanvas(role, tint)
      if (!map.has(id)) {
        map.set(id, fallback)
      }
      urlMap.set(id, url)
      const img = new Image()
      img.crossOrigin = 'anonymous'
      img.onload = () => {
        if (cancelled) return
        map.set(id, img)
        setTextureVersion((v) => v + 1)
      }
      img.onerror = () => {
        if (cancelled) return
        map.set(id, fallback)
        setTextureVersion((v) => v + 1)
      }
      img.src = url
    })
    setTextureVersion((v) => v + 1)
    return () => {
      cancelled = true
    }
  }, [textureSignature])

  const drawFrame = useCallback(
    (phase: number) => {
      const canvas = canvasRef.current
      if (!canvas) return
      const ctx = canvas.getContext('2d')
      if (!ctx) return
      const dpr = Math.max(1, Math.min(3, window.devicePixelRatio || 1))
      const backingW = Math.round(viewW * dpr)
      const backingH = Math.round(viewH * dpr)
      if (canvas.width !== backingW || canvas.height !== backingH) {
        canvas.width = backingW
        canvas.height = backingH
      }
      const {
        showMesh: meshOn,
        showUnderlap: underlapOn,
        showMarkers: markersOn,
        showBackground: bgOn,
      } = flagsRef.current
      ctx.save()
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
      renderPortraitRigFrame(ctx, {
        rig: rigRef.current,
        activeLayerId: activeLayerRef.current,
        phase,
        viewW,
        viewH,
        showMesh: meshOn,
        showUnderlap: underlapOn,
        showMarkers: markersOn,
        showBackground: bgOn,
        textures: loadedTexturesRef.current,
      })
      ctx.restore()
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
    let lastSliderSyncTs = lastTs
    const tick = (now: number) => {
      const dtSec = Math.min(0.1, (now - lastTs) / 1000)
      lastTs = now
      phaseRef.current = (phaseRef.current + dtSec / 3.2) % 1
      drawFrame(phaseRef.current)
      if (now - lastSliderSyncTs >= 66) {
        lastSliderSyncTs = now
        setScrubPhase(Number(phaseRef.current.toFixed(2)))
      }
      rafId = requestAnimationFrame(tick)
    }
    rafId = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(rafId)
  }, [playing, drawFrame])

  useEffect(() => {
    drawFrame(phaseRef.current)
  }, [
    rig,
    activeLayerId,
    showMesh,
    showUnderlap,
    showMarkers,
    showBackground,
    textureVersion,
    drawFrame,
  ])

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
      const layerMap = new Map(rig.layers.map((l) => [l.id, l]))
      for (let i = 0; i < rig.qa.protectedPoints.length; i++) {
        const pp = rig.qa.protectedPoints[i]!
        const targetLayer = pp.layerId ? layerMap.get(pp.layerId) : undefined
        const [px, py] = targetLayer
          ? evalPortraitVertex(targetLayer, pp.x, pp.y, phaseRef.current, rigW, rigH)
          : [pp.x * rigW, pp.y * rigH]
        const deformedNx = px / rigW
        const deformedNy = py / rigH
        if (Math.hypot(nx - deformedNx, ny - deformedNy) < hitTol) {
          dragRef.current = {
            kind: 'protected',
            index: i,
            offsetX: pp.x - deformedNx,
            offsetY: pp.y - deformedNy,
          }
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
      const clampedX = Math.max(0, Math.min(1, Number((pos[0] + target.offsetX).toFixed(3))))
      const clampedY = Math.max(0, Math.min(1, Number((pos[1] + target.offsetY).toFixed(3))))
      onUpdateProtectedPoint(target.index, clampedX, clampedY)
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
        <div className="flex flex-wrap items-center justify-between gap-2">
          <AppBackdropSwitcher
            value={backdrop}
            onChange={setBackdrop}
            size="xs"
            ariaLabel={t.wave3.portraitBackdropAria}
          />
          <label className="flex cursor-pointer items-center gap-2 text-xs text-[var(--app-fg)]">
            <AppCheckbox
              checked={showBackground}
              onCheckedChange={setShowBackground}
              ariaLabel={t.wave3.portraitShowBg}
            />
            <span>{t.wave3.portraitShowBg}</span>
          </label>
        </div>

        <div className="flex justify-center">
          <div
            className="w-full max-w-[540px] overflow-hidden rounded-xl border border-[var(--app-border)]"
            style={getMediaBackdropStyle(backdrop)}
          >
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
              className="block w-full cursor-crosshair"
            />
          </div>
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
