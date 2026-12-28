import { useEffect, useRef, useState } from 'react'
import { Pause, Play, ScanFace } from 'lucide-react'
import type { PortraitRigSpec } from '@/api/client'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AppCheckbox } from '@/components/AppCheckbox'
import { AppSlider } from '@/components/AppSlider'
import { useI18n } from '@/locales'
import { computeLayerMaxDispPx, evalPortraitVertex, getLayerBounds } from './portraitMath'

const LAYER_TINTS = [
  { stroke: '#38bdf8', fill: 'rgba(56, 189, 248, 0.14)' },
  { stroke: '#a78bfa', fill: 'rgba(167, 139, 250, 0.14)' },
  { stroke: '#34d399', fill: 'rgba(52, 211, 153, 0.14)' },
  { stroke: '#fbbf24', fill: 'rgba(251, 191, 36, 0.14)' },
  { stroke: '#fb7185', fill: 'rgba(251, 113, 133, 0.14)' },
  { stroke: '#22d3ee', fill: 'rgba(34, 211, 238, 0.14)' },
] as const

export interface PortraitRigCanvasProps {
  rig: PortraitRigSpec
  activeLayerId: string
}

export function PortraitRigCanvas({ rig, activeLayerId }: PortraitRigCanvasProps) {
  const { t } = useI18n()
  const canvasRef = useRef<HTMLCanvasElement | null>(null)
  const [playing, setPlaying] = useState(true)
  const [phase, setPhase] = useState(0)
  const [showMesh, setShowMesh] = useState(true)
  const [showUnderlap, setShowUnderlap] = useState(true)
  const [showMarkers, setShowMarkers] = useState(true)

  useEffect(() => {
    if (!playing) return
    let rafId = 0
    let lastTs = performance.now()
    const tick = (now: number) => {
      const dtSec = Math.min(0.1, (now - lastTs) / 1000)
      lastTs = now
      setPhase((prev) => (prev + dtSec / 3.2) % 1)
      rafId = requestAnimationFrame(tick)
    }
    rafId = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(rafId)
  }, [playing])

  useEffect(() => {
    const canvas = canvasRef.current
    if (!canvas) return
    const ctx = canvas.getContext('2d')
    if (!ctx) return

    const viewW = canvas.width
    const viewH = canvas.height
    const rigW = rig.canvasWidth > 0 ? rig.canvasWidth : 1024
    const rigH = rig.canvasHeight > 0 ? rig.canvasHeight : 1024
    const scaleX = viewW / rigW
    const scaleY = viewH / rigH

    ctx.clearRect(0, 0, viewW, viewH)
    ctx.fillStyle = '#0f172a'
    ctx.fillRect(0, 0, viewW, viewH)

    // Subtle 8x8 reference grid
    ctx.strokeStyle = 'rgba(148, 163, 184, 0.12)'
    ctx.lineWidth = 1
    for (let i = 1; i < 8; i++) {
      const gx = (viewW * i) / 8
      const gy = (viewH * i) / 8
      ctx.beginPath()
      ctx.moveTo(gx, 0)
      ctx.lineTo(gx, viewH)
      ctx.stroke()
      ctx.beginPath()
      ctx.moveTo(0, gy)
      ctx.lineTo(viewW, gy)
      ctx.stroke()
    }

    const sortedLayers = [...rig.layers].sort((a, b) => (a.zDepth ?? 0) - (b.zDepth ?? 0))
    const gridSteps = 8

    sortedLayers.forEach((layer, layerIdx) => {
      if (layer.kind === 'background') return
      const bounds = getLayerBounds(layer)
      const [bx0, by0, bx1, by1] = bounds
      const tint = LAYER_TINTS[layerIdx % LAYER_TINTS.length] ?? LAYER_TINTS[0]
      const isSelected = layer.id === activeLayerId

      const cols = gridSteps + 1
      const pts: [number, number][] = []
      for (let j = 0; j < cols; j++) {
        const v = by0 + (by1 - by0) * (j / gridSteps)
        for (let i = 0; i < cols; i++) {
          const u = bx0 + (bx1 - bx0) * (i / gridSteps)
          const [px, py] = evalPortraitVertex(layer, u, v, phase, rigW, rigH)
          pts.push([px * scaleX, py * scaleY])
        }
      }

      // Filled deformed silhouette quad perimeter
      ctx.fillStyle = isSelected ? 'rgba(56, 189, 248, 0.24)' : tint.fill
      ctx.beginPath()
      for (let i = 0; i < cols; i++) {
        const p = pts[i]!
        if (i === 0) ctx.moveTo(p[0], p[1])
        else ctx.lineTo(p[0], p[1])
      }
      for (let j = 1; j < cols; j++) {
        const p = pts[j * cols + (cols - 1)]!
        ctx.lineTo(p[0], p[1])
      }
      for (let i = cols - 2; i >= 0; i--) {
        const p = pts[(cols - 1) * cols + i]!
        ctx.lineTo(p[0], p[1])
      }
      for (let j = cols - 2; j >= 1; j--) {
        const p = pts[j * cols]!
        ctx.lineTo(p[0], p[1])
      }
      ctx.closePath()
      ctx.fill()

      // Deformed grid mesh lines
      if (showMesh) {
        ctx.strokeStyle = isSelected ? '#ffffff' : tint.stroke
        ctx.lineWidth = isSelected ? 1.5 : 1
        for (let j = 0; j < cols; j++) {
          ctx.beginPath()
          for (let i = 0; i < cols; i++) {
            const p = pts[j * cols + i]!
            if (i === 0) ctx.moveTo(p[0], p[1])
            else ctx.lineTo(p[0], p[1])
          }
          ctx.stroke()
        }
        for (let i = 0; i < cols; i++) {
          ctx.beginPath()
          for (let j = 0; j < cols; j++) {
            const p = pts[j * cols + i]!
            if (j === 0) ctx.moveTo(p[0], p[1])
            else ctx.lineTo(p[0], p[1])
          }
          ctx.stroke()
        }
      }

      // Underlap displacement budget ring (1.5x maxDispPx around layer center)
      if (showUnderlap) {
        const maxDisp = computeLayerMaxDispPx(layer, rigW, rigH)
        if (maxDisp > 0.5) {
          const cx = ((bx0 + bx1) / 2) * viewW
          const cy = ((by0 + by1) / 2) * viewH
          const budgetR = maxDisp * 1.5 * Math.min(scaleX, scaleY)
          ctx.save()
          ctx.setLineDash([4, 3])
          ctx.strokeStyle = isSelected ? '#f59e0b' : 'rgba(245, 158, 11, 0.5)'
          ctx.lineWidth = isSelected ? 1.8 : 1
          ctx.beginPath()
          ctx.arc(cx, cy, Math.max(4, budgetR), 0, Math.PI * 2)
          ctx.stroke()
          ctx.restore()
        }
      }

      // Pin root (x0, y0) and axis (x1, y1)
      if (layer.pin && (isSelected || showMarkers)) {
        const p0x = layer.pin.x0 * viewW
        const p0y = layer.pin.y0 * viewH
        const p1x = layer.pin.x1 * viewW
        const p1y = layer.pin.y1 * viewH
        ctx.strokeStyle = isSelected ? '#facc15' : 'rgba(250, 204, 21, 0.55)'
        ctx.lineWidth = isSelected ? 2 : 1.2
        ctx.beginPath()
        ctx.moveTo(p0x, p0y)
        ctx.lineTo(p1x, p1y)
        ctx.stroke()

        ctx.fillStyle = '#facc15'
        ctx.beginPath()
        ctx.arc(p0x, p0y, isSelected ? 4.5 : 3, 0, Math.PI * 2)
        ctx.fill()
      }

      // Eye blink ellipses
      if (showMarkers && layer.blink?.eyeEllipses?.length) {
        ctx.strokeStyle = '#f472b6'
        ctx.lineWidth = 1.8
        for (const eye of layer.blink.eyeEllipses) {
          const [ex, ey] = evalPortraitVertex(layer, eye.cx, eye.cy, phase, rigW, rigH)
          ctx.beginPath()
          ctx.ellipse(
            ex * scaleX,
            ey * scaleY,
            Math.max(2, eye.rx * viewW),
            Math.max(2, eye.ry * viewH),
            0,
            0,
            Math.PI * 2,
          )
          ctx.stroke()
        }
      }

      // Layer label
      const topLeft = pts[0]!
      ctx.fillStyle = isSelected ? '#ffffff' : tint.stroke
      ctx.font = '11px monospace'
      ctx.fillText(layer.id, topLeft[0] + 4, Math.max(12, topLeft[1] + 12))
    })

    // Protected breath points (Gate F)
    if (showMarkers && rig.qa?.protectedPoints?.length) {
      const layerMap = new Map(rig.layers.map((l) => [l.id, l]))
      for (const pp of rig.qa.protectedPoints) {
        const target = pp.layerId ? layerMap.get(pp.layerId) : undefined
        const [px, py] = target
          ? evalPortraitVertex(target, pp.x, pp.y, phase, rigW, rigH)
          : [pp.x * rigW, pp.y * rigH]
        const sx = px * scaleX
        const sy = py * scaleY
        ctx.strokeStyle = '#ef4444'
        ctx.lineWidth = 2
        ctx.beginPath()
        ctx.moveTo(sx - 5, sy)
        ctx.lineTo(sx + 5, sy)
        ctx.moveTo(sx, sy - 5)
        ctx.lineTo(sx, sy + 5)
        ctx.stroke()
        ctx.fillStyle = '#fca5a5'
        ctx.font = '10px monospace'
        ctx.fillText(pp.name, sx + 7, sy + 3)
      }
    }
  }, [rig, activeLayerId, phase, showMesh, showUnderlap, showMarkers])

  return (
    <AppCard>
      <AppCardHeader className="flex-wrap">
        <div className="flex items-center gap-2">
          <ScanFace className="h-4 w-4 text-[var(--app-primary)]" />
          <AppCardTitle>{t.portrait.canvasTitle}</AppCardTitle>
        </div>
        <div className="flex items-center gap-2">
          <AppBadge tone="neutral" className="font-mono">
            {rig.canvasWidth}×{rig.canvasHeight}
          </AppBadge>
          <AppButton
            size="sm"
            variant={playing ? 'soft' : 'primary'}
            onClick={() => setPlaying((p) => !p)}
          >
            {playing ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
            {playing ? t.portrait.pause : t.portrait.play}
          </AppButton>
        </div>
      </AppCardHeader>

      <AppCardContent className="space-y-3">
        <div className="flex justify-center">
          <canvas
            ref={canvasRef}
            width={520}
            height={520}
            aria-label={`Portrait rig canvas ${rig.id ?? 'rig'}`}
            className="aspect-square w-full max-w-[520px] rounded-xl border border-[var(--app-border)]"
          />
        </div>

        <div className="space-y-2 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3">
          <div className="flex items-center justify-between text-xs">
            <span className="font-medium text-[var(--app-fg-muted)]">{t.portrait.phaseLabel}</span>
            <span className="font-mono text-[var(--app-fg)]">{phase.toFixed(2)}</span>
          </div>
          <AppSlider
            value={phase}
            min={0}
            max={1}
            step={0.01}
            ariaLabel={t.portrait.phaseLabel}
            onValueChange={(v) => {
              setPlaying(false)
              setPhase(v)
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
      </AppCardContent>
    </AppCard>
  )
}
