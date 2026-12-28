import type { SpriteDetailResponse } from '@/api/client'

export type SpriteBackdropId = 'dark' | 'mid' | 'light' | 'white' | 'checker'
export type SpriteSandboxMode = 'inspect' | 'scroll' | 'wasd_side' | 'wasd_top'

const BACKDROP_COLORS: Record<Exclude<SpriteBackdropId, 'checker'>, string> = {
  dark: '#15171C',
  mid: '#4A505C',
  light: '#CBD5E1',
  white: '#FFFFFF',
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
  backdrop: SpriteBackdropId
  sandboxMode: SpriteSandboxMode
  offsets: Record<string, [number, number]>
  scrollOffset: number
  playerX: number
  playerY: number
  facing: number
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
        ctx.fillStyle = ((x / size + y / size) & 1) === 0 ? '#2B2F38' : '#3E4452'
        ctx.fillRect(x, y, size, size)
      }
    }
  } else {
    ctx.fillStyle = BACKDROP_COLORS[backdrop]
    ctx.fillRect(0, 0, width, height)
  }

  const cw = detail.meta.cellWidth
  const ch = detail.meta.cellHeight
  const drawW = cw * zoom
  const drawH = ch * zoom
  const anchorXRatio = detail.meta.anchorXRatio ?? 0.5
  const bottomPadRatio = detail.meta.bottomPadRatio ?? 0.08
  const groundY = Math.round(height * 0.78)

  if (sandboxMode !== 'inspect') {
    ctx.strokeStyle = backdrop === 'white' || backdrop === 'light' ? '#94A3B8' : '#334155'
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
      ctx.fillStyle = backdrop === 'white' || backdrop === 'light' ? '#E2E8F0' : '#0F172A'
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

  const drawCell = (col: number, alpha: number) => {
    if (!img) return
    const [dx, dy] = state.offsets[`${activeRow}:${col}`] ?? [0, 0]
    const flip = sandboxMode === 'wasd_side' && state.facing < 0
    ctx.save()
    ctx.globalAlpha = alpha
    if (flip) {
      ctx.translate(baseX + drawW, baseY)
      ctx.scale(-1, 1)
      ctx.drawImage(img, col * cw, activeRow * ch, cw, ch, -dx * zoom, dy * zoom, drawW, drawH)
    } else {
      ctx.drawImage(
        img,
        col * cw,
        activeRow * ch,
        cw,
        ch,
        baseX + dx * zoom,
        baseY + dy * zoom,
        drawW,
        drawH,
      )
    }
    ctx.restore()
  }

  if (state.onionSkin && rowFrameCount > 1) {
    const prevCol = (activeFrame - 1 + rowFrameCount) % rowFrameCount
    drawCell(prevCol, 0.3)
  }
  drawCell(activeFrame, 1)

  if (state.showCrosshair) {
    const ax = Math.round(baseX + drawW * anchorXRatio)
    const ay = Math.round(baseY + drawH * (1 - bottomPadRatio))
    ctx.strokeStyle = '#38BDF8'
    ctx.lineWidth = 1
    ctx.setLineDash([4, 3])
    ctx.beginPath()
    ctx.moveTo(ax, 0)
    ctx.lineTo(ax, height)
    ctx.moveTo(0, ay)
    ctx.lineTo(width, ay)
    ctx.stroke()
    ctx.setLineDash([])
    ctx.fillStyle = '#F59E0B'
    ctx.fillRect(ax - 3, ay - 3, 6, 6)
  }
}
