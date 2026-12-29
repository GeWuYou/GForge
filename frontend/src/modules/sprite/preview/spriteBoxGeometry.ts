import type {
  SpriteAnchorMode,
  SpriteBoxRegion,
  SpriteFrameEvent,
  SpriteSheetMeta,
} from '@/api/client'
import type { SpriteSandboxMode } from './spriteCanvasDraw'

export type SpriteCanvasTool = 'nudge' | 'pivot' | 'hitbox' | 'hurtbox' | 'collider'
export type BoxKind = SpriteBoxRegion['kind']
export type ResizeHandle = 'nw' | 'n' | 'ne' | 'e' | 'se' | 's' | 'sw' | 'w'

export interface SpriteMetaDraft {
  anchorXRatio: number
  bottomPadRatio: number
  anchorMode: SpriteAnchorMode
  fps: number
  animations: Record<string, number>
  frameDurationsMs: Record<string, number>
  frameEvents: SpriteFrameEvent[]
  hitboxes: SpriteBoxRegion[]
  hurtboxes: SpriteBoxRegion[]
  colliders: SpriteBoxRegion[]
}

export function extractSpriteMetaDraft(meta: SpriteSheetMeta): SpriteMetaDraft {
  return {
    anchorXRatio: meta.anchorXRatio ?? 0.5,
    bottomPadRatio: meta.bottomPadRatio ?? 0.08,
    anchorMode: (meta.anchorMode as SpriteAnchorMode | undefined) ?? 'foot',
    fps: meta.fps ?? 9,
    animations: { ...(meta.animations ?? {}) },
    frameDurationsMs: { ...(meta.frameDurationsMs ?? {}) },
    frameEvents: (meta.frameEvents ?? []).map((ev) => ({ ...ev })),
    hitboxes: (meta.hitboxes ?? []).map((b) => ({ ...b, kind: 'hitbox' as const })),
    hurtboxes: (meta.hurtboxes ?? []).map((b) => ({ ...b, kind: 'hurtbox' as const })),
    colliders: (meta.colliders ?? []).map((b) => ({ ...b, kind: 'collider' as const })),
  }
}

export function makeBoxKey(kind: BoxKind, index: number): string {
  return `${kind}:${index}`
}

export function parseBoxKey(key: string | null): { kind: BoxKind; index: number } | null {
  if (!key) return null
  const [kind, rawIdx] = key.split(':')
  if (kind !== 'hitbox' && kind !== 'hurtbox' && kind !== 'collider') return null
  const index = Number(rawIdx)
  if (!Number.isInteger(index) || index < 0) return null
  return { kind, index }
}

export function getBoxesByKind(draft: SpriteMetaDraft, kind: BoxKind): SpriteBoxRegion[] {
  if (kind === 'hitbox') return draft.hitboxes
  if (kind === 'hurtbox') return draft.hurtboxes
  return draft.colliders
}

export function withBoxesByKind(
  draft: SpriteMetaDraft,
  kind: BoxKind,
  next: SpriteBoxRegion[],
): SpriteMetaDraft {
  if (kind === 'hitbox') return { ...draft, hitboxes: next }
  if (kind === 'hurtbox') return { ...draft, hurtboxes: next }
  return { ...draft, colliders: next }
}

export interface SpriteFrameLayout {
  cw: number
  ch: number
  drawW: number
  drawH: number
  baseX: number
  baseY: number
  originX: number
  originY: number
  anchorX: number
  anchorY: number
}

export function computeSpriteFrameLayout(params: {
  width: number
  height: number
  cw: number
  ch: number
  zoom: number
  anchorXRatio: number
  bottomPadRatio: number
  sandboxMode: SpriteSandboxMode
  offsetX: number
  offsetY: number
  playerX?: number
  playerY?: number
}): SpriteFrameLayout {
  const {
    width,
    height,
    cw,
    ch,
    zoom,
    anchorXRatio,
    bottomPadRatio,
    sandboxMode,
    offsetX,
    offsetY,
    playerX = 0,
    playerY = 0,
  } = params
  const drawW = Math.round(cw * zoom)
  const drawH = Math.round(ch * zoom)
  const groundY = Math.round(height * 0.78)
  const baseX = Math.round(
    width / 2 -
      drawW * anchorXRatio +
      (sandboxMode === 'wasd_side' || sandboxMode === 'wasd_top' ? playerX : 0),
  )
  const baseY = Math.round(
    (sandboxMode === 'inspect' ? (height - drawH) / 2 : groundY - drawH * (1 - bottomPadRatio)) +
      (sandboxMode === 'wasd_top' ? playerY : 0),
  )
  return {
    cw,
    ch,
    drawW,
    drawH,
    baseX,
    baseY,
    originX: baseX + offsetX * zoom,
    originY: baseY + offsetY * zoom,
    anchorX: Math.round(baseX + drawW * anchorXRatio),
    anchorY: Math.round(baseY + drawH * (1 - bottomPadRatio)),
  }
}

export function clampBoxToCell(box: SpriteBoxRegion, cw: number, ch: number): SpriteBoxRegion {
  const w = Math.max(1, Math.min(cw, Math.round(box.w)))
  const h = Math.max(1, Math.min(ch, Math.round(box.h)))
  const x = Math.max(0, Math.min(cw - w, Math.round(box.x)))
  const y = Math.max(0, Math.min(ch - h, Math.round(box.y)))
  return { ...box, x, y, w, h }
}

export function getHandlePositions(
  box: SpriteBoxRegion,
  originX: number,
  originY: number,
  zoom: number,
): Record<ResizeHandle, { x: number; y: number }> {
  const left = originX + box.x * zoom
  const top = originY + box.y * zoom
  const right = left + box.w * zoom
  const bottom = top + box.h * zoom
  const midX = (left + right) / 2
  const midY = (top + bottom) / 2
  return {
    nw: { x: left, y: top },
    n: { x: midX, y: top },
    ne: { x: right, y: top },
    e: { x: right, y: midY },
    se: { x: right, y: bottom },
    s: { x: midX, y: bottom },
    sw: { x: left, y: bottom },
    w: { x: left, y: midY },
  }
}

export function hitTestResizeHandle(
  canvasX: number,
  canvasY: number,
  box: SpriteBoxRegion,
  originX: number,
  originY: number,
  zoom: number,
  radius = 7,
): ResizeHandle | null {
  const handles = getHandlePositions(box, originX, originY, zoom)
  for (const [handle, pos] of Object.entries(handles) as [
    ResizeHandle,
    { x: number; y: number },
  ][]) {
    if (Math.abs(canvasX - pos.x) <= radius && Math.abs(canvasY - pos.y) <= radius) {
      return handle
    }
  }
  return null
}

export function resizeBoxByHandle(
  initial: SpriteBoxRegion,
  handle: ResizeHandle,
  dxPx: number,
  dyPx: number,
  cw: number,
  ch: number,
): SpriteBoxRegion {
  let left = initial.x
  let top = initial.y
  let right = initial.x + initial.w
  let bottom = initial.y + initial.h

  if (handle.includes('w')) left = Math.min(right - 1, Math.max(0, initial.x + dxPx))
  if (handle.includes('e')) right = Math.max(left + 1, Math.min(cw, initial.x + initial.w + dxPx))
  if (handle.includes('n')) top = Math.min(bottom - 1, Math.max(0, initial.y + dyPx))
  if (handle.includes('s')) bottom = Math.max(top + 1, Math.min(ch, initial.y + initial.h + dyPx))

  return clampBoxToCell({ ...initial, x: left, y: top, w: right - left, h: bottom - top }, cw, ch)
}
