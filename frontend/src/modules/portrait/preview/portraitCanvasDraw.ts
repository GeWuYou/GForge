import type { PortraitRigSpec } from '@/api/client'
import { computeLayerMaxDispPx, evalPortraitVertex, getLayerBounds } from './portraitMath'

export const PORTRAIT_LAYER_TINTS = [
  { stroke: '#38bdf8', fill: 'rgba(56, 189, 248, 0.24)', accent: '#0284c7' },
  { stroke: '#a78bfa', fill: 'rgba(167, 139, 250, 0.24)', accent: '#7c3aed' },
  { stroke: '#34d399', fill: 'rgba(52, 211, 153, 0.24)', accent: '#059669' },
  { stroke: '#fbbf24', fill: 'rgba(251, 191, 36, 0.24)', accent: '#d97706' },
  { stroke: '#fb7185', fill: 'rgba(251, 113, 133, 0.24)', accent: '#e11d48' },
  { stroke: '#22d3ee', fill: 'rgba(34, 211, 238, 0.24)', accent: '#0891b2' },
] as const

function drawTexturedTriangle(
  ctx: CanvasRenderingContext2D,
  tex: CanvasImageSource,
  x0: number,
  y0: number,
  x1: number,
  y1: number,
  x2: number,
  y2: number,
  u0: number,
  v0: number,
  u1: number,
  v1: number,
  u2: number,
  v2: number,
) {
  const denom = (u1 - u0) * (v2 - v0) - (u2 - u0) * (v1 - v0)
  if (Math.abs(denom) < 1e-4) return
  ctx.save()
  ctx.beginPath()
  ctx.moveTo(x0, y0)
  ctx.lineTo(x1, y1)
  ctx.lineTo(x2, y2)
  ctx.closePath()
  ctx.clip()

  const a = ((x1 - x0) * (v2 - v0) - (x2 - x0) * (v1 - v0)) / denom
  const b = ((y1 - y0) * (v2 - v0) - (y2 - y0) * (v1 - v0)) / denom
  const c = ((x2 - x0) * (u1 - u0) - (x1 - x0) * (u2 - u0)) / denom
  const d = ((y2 - y0) * (u1 - u0) - (y1 - y0) * (u2 - u0)) / denom
  const e = x0 - a * u0 - c * v0
  const f = y0 - b * u0 - d * v0

  ctx.transform(a, b, c, d, e, f)
  ctx.drawImage(tex, 0, 0)
  ctx.restore()
}

export function buildFallbackLayerCanvas(
  role: string,
  tint: (typeof PORTRAIT_LAYER_TINTS)[number],
): HTMLCanvasElement {
  const c = document.createElement('canvas')
  c.width = 128
  c.height = 128
  const ctx = c.getContext('2d')
  if (!ctx) return c
  const grad = ctx.createLinearGradient(0, 0, 0, 128)
  grad.addColorStop(0, tint.stroke)
  grad.addColorStop(1, tint.accent)
  ctx.globalAlpha = 0.42
  ctx.fillStyle = grad
  ctx.beginPath()
  if (role === 'head') {
    ctx.arc(64, 64, 48, 0, Math.PI * 2)
  } else if (role === 'hair_back' || role === 'hair_front') {
    ctx.moveTo(20, 16)
    ctx.quadraticCurveTo(64, 2, 108, 16)
    ctx.lineTo(118, 118)
    ctx.quadraticCurveTo(64, 100, 10, 118)
    ctx.closePath()
  } else {
    ctx.roundRect(12, 10, 104, 108, 18)
  }
  ctx.fill()
  ctx.globalAlpha = 0.35
  ctx.strokeStyle = '#ffffff'
  ctx.lineWidth = 3
  ctx.stroke()
  return c
}

export interface PortraitDrawParams {
  rig: PortraitRigSpec
  activeLayerId: string
  phase: number
  viewW: number
  viewH: number
  showMesh: boolean
  showUnderlap: boolean
  showMarkers: boolean
  showBackground?: boolean
  textures: ReadonlyMap<string, CanvasImageSource>
}

export function renderPortraitRigFrame(ctx: CanvasRenderingContext2D, params: PortraitDrawParams) {
  const {
    rig,
    activeLayerId,
    phase,
    viewW,
    viewH,
    showMesh,
    showUnderlap,
    showMarkers,
    showBackground = true,
    textures,
  } = params
  const curRigW = rig.canvasWidth > 0 ? rig.canvasWidth : 1024
  const curRigH = rig.canvasHeight > 0 ? rig.canvasHeight : 1024
  const scaleX = viewW / curRigW
  const scaleY = viewH / curRigH

  ctx.clearRect(0, 0, viewW, viewH)

  ctx.strokeStyle = 'rgba(200, 200, 200, 0.14)'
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
  const gridSteps = 6
  const cols = gridSteps + 1

  sortedLayers.forEach((layer, layerIdx) => {
    if (!showBackground && layer.kind === 'background') return
    const [bx0, by0, bx1, by1] = getLayerBounds(layer)
    const tint =
      PORTRAIT_LAYER_TINTS[layerIdx % PORTRAIT_LAYER_TINTS.length] ?? PORTRAIT_LAYER_TINTS[0]
    const isSelected = layer.id === activeLayerId

    const pts: [number, number][] = []
    for (let j = 0; j < cols; j++) {
      const v = by0 + (by1 - by0) * (j / gridSteps)
      for (let i = 0; i < cols; i++) {
        const u = bx0 + (bx1 - bx0) * (i / gridSteps)
        const [px, py] = evalPortraitVertex(layer, u, v, phase, curRigW, curRigH)
        pts.push([px * scaleX, py * scaleY])
      }
    }

    const tex = textures.get(layer.id)
    if (tex) {
      const tw = 'naturalWidth' in tex ? tex.naturalWidth || 128 : (tex as HTMLCanvasElement).width
      const th =
        'naturalHeight' in tex ? tex.naturalHeight || 128 : (tex as HTMLCanvasElement).height
      for (let j = 0; j < gridSteps; j++) {
        for (let i = 0; i < gridSteps; i++) {
          const p00 = pts[j * cols + i]!
          const p10 = pts[j * cols + (i + 1)]!
          const p01 = pts[(j + 1) * cols + i]!
          const p11 = pts[(j + 1) * cols + (i + 1)]!
          const u0 = (i / gridSteps) * tw
          const u1 = ((i + 1) / gridSteps) * tw
          const v0 = (j / gridSteps) * th
          const v1 = ((j + 1) / gridSteps) * th
          drawTexturedTriangle(
            ctx,
            tex,
            p00[0],
            p00[1],
            p10[0],
            p10[1],
            p11[0],
            p11[1],
            u0,
            v0,
            u1,
            v0,
            u1,
            v1,
          )
          drawTexturedTriangle(
            ctx,
            tex,
            p00[0],
            p00[1],
            p11[0],
            p11[1],
            p01[0],
            p01[1],
            u0,
            v0,
            u1,
            v1,
            u0,
            v1,
          )
        }
      }
    }

    if (showMesh) {
      ctx.strokeStyle = isSelected ? '#ffffff' : tint.stroke
      ctx.lineWidth = isSelected ? 1.4 : 0.9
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

    if (showUnderlap) {
      const maxDisp = computeLayerMaxDispPx(layer, curRigW, curRigH)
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
      ctx.arc(p0x, p0y, isSelected ? 5.5 : 3.5, 0, Math.PI * 2)
      ctx.fill()
      ctx.strokeStyle = '#181818'
      ctx.lineWidth = 1.5
      ctx.stroke()

      ctx.fillStyle = '#fde047'
      ctx.beginPath()
      ctx.arc(p1x, p1y, isSelected ? 4.5 : 3, 0, Math.PI * 2)
      ctx.fill()
    }

    if (showMarkers && layer.blink?.eyeEllipses?.length) {
      ctx.strokeStyle = '#f472b6'
      ctx.lineWidth = 1.8
      for (const eye of layer.blink.eyeEllipses) {
        const [ex, ey] = evalPortraitVertex(layer, eye.cx, eye.cy, phase, curRigW, curRigH)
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

    const topLeft = pts[0]!
    ctx.fillStyle = isSelected ? '#ffffff' : tint.stroke
    ctx.font = '11px monospace'
    ctx.fillText(layer.id, topLeft[0] + 4, Math.max(12, topLeft[1] + 12))
  })

  if (showMarkers && rig.qa?.protectedPoints?.length) {
    const layerMap = new Map(rig.layers.map((l) => [l.id, l]))
    for (const pp of rig.qa.protectedPoints) {
      const target = pp.layerId ? layerMap.get(pp.layerId) : undefined
      const [px, py] = target
        ? evalPortraitVertex(target, pp.x, pp.y, phase, curRigW, curRigH)
        : [pp.x * curRigW, pp.y * curRigH]
      const sx = px * scaleX
      const sy = py * scaleY
      ctx.strokeStyle = '#ef4444'
      ctx.lineWidth = 2
      ctx.beginPath()
      ctx.moveTo(sx - 6, sy)
      ctx.lineTo(sx + 6, sy)
      ctx.moveTo(sx, sy - 6)
      ctx.lineTo(sx, sy + 6)
      ctx.stroke()
      ctx.fillStyle = '#fca5a5'
      ctx.font = '10px monospace'
      ctx.fillText(pp.name, sx + 8, sy + 3)
    }
  }
}
