import type { SpriteBoxRegion, SpriteDetailResponse, SpriteSheetMeta } from '@/api/client'
import type { MediaBackdropId } from '@gewuyou/gkit-ui/media'

export type SpriteBackdropId = MediaBackdropId
export type SpriteSandboxMode = 'inspect' | 'scroll' | 'wasd_side' | 'wasd_top'

const BACKDROP_COLORS: Record<string, string> = {
  dark: '#181818',
  mid: '#808080',
  light: '#e5e5e5',
  white: '#ffffff',
}

const BOX_KIND_STYLES: Record<
  SpriteBoxRegion['kind'],
  { stroke: string; fill: string; textBg: string }
> = {
  hitbox: {
    stroke: '#f43f5e',
    fill: 'rgba(244, 63, 94, 0.2)',
    textBg: 'rgba(244, 63, 94, 0.88)',
  },
  hurtbox: {
    stroke: '#10b981',
    fill: 'rgba(16, 185, 129, 0.18)',
    textBg: 'rgba(16, 185, 129, 0.88)',
  },
  collider: {
    stroke: '#38bdf8',
    fill: 'rgba(56, 189, 248, 0.18)',
    textBg: 'rgba(56, 189, 248, 0.88)',
  },
}

/**
 * Collects hitboxes, hurtboxes, and colliders matching the active `row:col` frame
 * (plus frame-agnostic regions whose `frame` is omitted or empty).
 */
export function collectFrameBoxRegions(
  meta: SpriteSheetMeta,
  activeRow: number,
  activeCol: number,
): SpriteBoxRegion[] {
  const frameKey = `${activeRow}:${activeCol}`
  const merged: SpriteBoxRegion[] = []
  const appendList = (
    list: readonly SpriteBoxRegion[] | undefined,
    fallbackKind: SpriteBoxRegion['kind'],
  ) => {
    if (!list) return
    for (const region of list) {
      const targetFrame = region.frame?.trim() ?? ''
      if (targetFrame !== '' && targetFrame !== frameKey) continue
      merged.push({ ...region, kind: region.kind || fallbackKind })
    }
  }
  appendList(meta.colliders, 'collider')
  appendList(meta.hurtboxes, 'hurtbox')
  appendList(meta.hitboxes, 'hitbox')
  return merged
}

export interface SpriteRenderState {
  detail: SpriteDetailResponse
  img: HTMLImageElement | null
  activeRow: number
  activeFrame: number
  rowFrameCount: number
  zoom: number
  onionSkin: boolean
  showCrosshair: boolean
  showHitbox: boolean
  backdrop: SpriteBackdropId
  sandboxMode: SpriteSandboxMode
  offsets: Record<string, [number, number]>
  scrollOffset: number
  playerX: number
  playerY: number
  facing: number
}

let cachedTintCanvas: HTMLCanvasElement | null = null

function getTintOffscreenCanvas(cw: number, ch: number): HTMLCanvasElement {
  if (!cachedTintCanvas) {
    cachedTintCanvas = document.createElement('canvas')
  }
  if (cachedTintCanvas.width !== cw) cachedTintCanvas.width = cw
  if (cachedTintCanvas.height !== ch) cachedTintCanvas.height = ch
  return cachedTintCanvas
}

function drawTintedCell(
  ctx: CanvasRenderingContext2D,
  img: HTMLImageElement,
  sx: number,
  sy: number,
  cw: number,
  ch: number,
  dx: number,
  dy: number,
  dw: number,
  dh: number,
  tint: string,
  alpha: number,
  flip: boolean,
) {
  const off = getTintOffscreenCanvas(cw, ch)
  const octx = off.getContext('2d')
  if (!octx) return
  octx.globalCompositeOperation = 'source-over'
  octx.clearRect(0, 0, cw, ch)
  octx.imageSmoothingEnabled = false
  octx.drawImage(img, sx, sy, cw, ch, 0, 0, cw, ch)
  octx.globalCompositeOperation = 'source-atop'
  octx.fillStyle = tint
  octx.fillRect(0, 0, cw, ch)
  octx.globalCompositeOperation = 'source-over'

  ctx.save()
  ctx.imageSmoothingEnabled = false
  ctx.globalAlpha = alpha
  if (flip) {
    ctx.translate(dx + dw, dy)
    ctx.scale(-1, 1)
    ctx.drawImage(off, 0, 0, cw, ch, 0, 0, dw, dh)
  } else {
    ctx.drawImage(off, 0, 0, cw, ch, dx, dy, dw, dh)
  }
  ctx.restore()
}

export function renderSpriteCanvasFrame(
  ctx: CanvasRenderingContext2D,
  width: number,
  height: number,
  state: SpriteRenderState,
): void {
  const { detail, img, activeRow, activeFrame, rowFrameCount, zoom, backdrop, sandboxMode } = state
  ctx.imageSmoothingEnabled = false

  if (backdrop === 'checker') {
    const size = 14
    for (let y = 0; y < height; y += size) {
      for (let x = 0; x < width; x += size) {
        ctx.fillStyle = ((x / size + y / size) & 1) === 0 ? '#2b2b2b' : '#3a3a3a'
        ctx.fillRect(x, y, size, size)
      }
    }
  } else {
    ctx.fillStyle = BACKDROP_COLORS[backdrop] ?? '#181818'
    ctx.fillRect(0, 0, width, height)
  }

  const cw = detail.meta.cellWidth
  const ch = detail.meta.cellHeight
  const drawW = Math.round(cw * zoom)
  const drawH = Math.round(ch * zoom)
  const anchorXRatio = detail.meta.anchorXRatio ?? 0.5
  const bottomPadRatio = detail.meta.bottomPadRatio ?? 0.08
  const standingRatio = detail.meta.standingHeightRatio ?? 0.72
  const groundY = Math.round(height * 0.78)

  if (sandboxMode !== 'inspect') {
    ctx.strokeStyle = backdrop === 'white' || backdrop === 'light' ? '#94a3b8' : '#404040'
    ctx.lineWidth = 1
    if (sandboxMode === 'wasd_top') {
      for (let gx = 0; gx < width; gx += 32) {
        ctx.beginPath()
        ctx.moveTo(gx, 0)
        ctx.lineTo(gx, height)
        ctx.stroke()
      }
      for (let gy = 0; gy < height; gy += 32) {
        ctx.beginPath()
        ctx.moveTo(0, gy)
        ctx.lineTo(width, gy)
        ctx.stroke()
      }
    } else {
      ctx.fillStyle = backdrop === 'white' || backdrop === 'light' ? '#d4d4d4' : '#212121'
      ctx.fillRect(0, groundY, width, height - groundY)
      ctx.beginPath()
      ctx.moveTo(0, groundY)
      ctx.lineTo(width, groundY)
      ctx.stroke()
      const offset = sandboxMode === 'scroll' ? state.scrollOffset : 0
      for (let gx = -32; gx < width + 32; gx += 32) {
        const x = gx - offset
        ctx.beginPath()
        ctx.moveTo(x, groundY)
        ctx.lineTo(x - 18, height)
        ctx.stroke()
      }
    }
  }

  const baseX = Math.round(
    width / 2 -
      drawW * anchorXRatio +
      (sandboxMode === 'wasd_side' || sandboxMode === 'wasd_top' ? state.playerX : 0),
  )
  const baseY = Math.round(
    (sandboxMode === 'inspect' ? (height - drawH) / 2 : groundY - drawH * (1 - bottomPadRatio)) +
      (sandboxMode === 'wasd_top' ? state.playerY : 0),
  )

  const flip = sandboxMode === 'wasd_side' && state.facing < 0

  const drawCell = (col: number, alpha: number, tint?: string) => {
    if (!img) return
    const [dx, dy] = state.offsets[`${activeRow}:${col}`] ?? [0, 0]
    const drawX = Math.round(baseX + (flip ? -dx : dx) * zoom)
    const drawY = Math.round(baseY + dy * zoom)
    if (tint) {
      drawTintedCell(
        ctx,
        img,
        col * cw,
        activeRow * ch,
        cw,
        ch,
        drawX,
        drawY,
        drawW,
        drawH,
        tint,
        alpha,
        flip,
      )
      return
    }
    ctx.save()
    ctx.imageSmoothingEnabled = false
    ctx.globalAlpha = alpha
    if (flip) {
      ctx.translate(baseX + drawW, baseY)
      ctx.scale(-1, 1)
      ctx.drawImage(img, col * cw, activeRow * ch, cw, ch, -dx * zoom, dy * zoom, drawW, drawH)
    } else {
      ctx.drawImage(img, col * cw, activeRow * ch, cw, ch, drawX, drawY, drawW, drawH)
    }
    ctx.restore()
  }

  // Red/Blue Onion-Skin: red = previous frame, blue = next frame
  if (state.onionSkin && rowFrameCount > 1) {
    const prevCol = (activeFrame - 1 + rowFrameCount) % rowFrameCount
    const nextCol = (activeFrame + 1) % rowFrameCount
    drawCell(prevCol, 0.34, 'rgba(239, 68, 68, 0.72)')
    if (nextCol !== prevCol) {
      drawCell(nextCol, 0.3, 'rgba(59, 130, 246, 0.72)')
    }
  }
  drawCell(activeFrame, 1)

  const ax = Math.round(baseX + drawW * anchorXRatio)
  const ay = Math.round(baseY + drawH * (1 - bottomPadRatio))

  // Pivot, Hitbox / Hurtbox / Collider Overlay
  if (state.showHitbox) {
    const [activeDx, activeDy] = state.offsets[`${activeRow}:${activeFrame}`] ?? [0, 0]
    const frameRegions = collectFrameBoxRegions(detail.meta, activeRow, activeFrame)

    ctx.save()
    ctx.strokeStyle = 'rgba(251, 191, 36, 0.75)'
    ctx.lineWidth = 1
    ctx.setLineDash([3, 3])
    ctx.strokeRect(baseX + 0.5, baseY + 0.5, drawW, drawH)
    ctx.setLineDash([])

    if (frameRegions.length > 0) {
      const originX = baseX + (flip ? -activeDx : activeDx) * zoom
      const originY = baseY + activeDy * zoom
      ctx.font = '10px monospace'
      for (const box of frameRegions) {
        const style = BOX_KIND_STYLES[box.kind] ?? BOX_KIND_STYLES.hitbox
        const localX = flip ? cw - (box.x + box.w) : box.x
        const rx = Math.round(originX + localX * zoom)
        const ry = Math.round(originY + box.y * zoom)
        const rw = Math.max(1, Math.round(box.w * zoom))
        const rh = Math.max(1, Math.round(box.h * zoom))
        ctx.fillStyle = style.fill
        ctx.strokeStyle = style.stroke
        ctx.lineWidth = 1.5
        ctx.fillRect(rx, ry, rw, rh)
        ctx.strokeRect(rx + 0.5, ry + 0.5, rw, rh)
        if (zoom >= 2 && box.name) {
          const textW = Math.min(rw, box.name.length * 6 + 6)
          ctx.fillStyle = style.textBg
          ctx.fillRect(rx, Math.max(0, ry - 13), textW, 13)
          ctx.fillStyle = '#ffffff'
          ctx.fillText(box.name, rx + 3, Math.max(10, ry - 3))
        }
      }
    } else {
      const hbH = Math.round(drawH * standingRatio)
      const hbW = Math.round(drawW * 0.54)
      const hbX = Math.round(ax - hbW / 2)
      const hbY = Math.round(ay - hbH)
      ctx.strokeStyle = '#10b981'
      ctx.fillStyle = 'rgba(16, 185, 129, 0.14)'
      ctx.lineWidth = 1.5
      ctx.fillRect(hbX, hbY, hbW, hbH)
      ctx.strokeRect(hbX + 0.5, hbY + 0.5, hbW, hbH)
    }
    ctx.restore()
  }

  if (state.showCrosshair) {
    ctx.strokeStyle = '#38bdf8'
    ctx.lineWidth = 1
    ctx.setLineDash([4, 3])
    ctx.beginPath()
    ctx.moveTo(ax, 0)
    ctx.lineTo(ax, height)
    ctx.moveTo(0, ay)
    ctx.lineTo(width, ay)
    ctx.stroke()
    ctx.setLineDash([])
    ctx.fillStyle = '#f59e0b'
    ctx.fillRect(ax - 3, ay - 3, 6, 6)
  }
}
