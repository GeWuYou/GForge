import { useRef, useState } from 'react'
import type { SpriteBoxRegion } from '@/api/client'
import {
  clampBoxToCell,
  computeSpriteFrameLayout,
  getBoxesByKind,
  hitTestResizeHandle,
  makeBoxKey,
  parseBoxKey,
  resizeBoxByHandle,
  withBoxesByKind,
  type BoxKind,
  type ResizeHandle,
  type SpriteCanvasTool,
  type SpriteMetaDraft,
} from './spriteBoxGeometry'
import { collectKeyedFrameBoxRegions, type SpriteSandboxMode } from './spriteCanvasDraw'

type DragMode =
  | { kind: 'nudge'; lastX: number; lastY: number; accumX: number; accumY: number }
  | { kind: 'pivot' }
  | {
      kind: 'move-box'
      boxKind: BoxKind
      index: number
      startX: number
      startY: number
      initial: SpriteBoxRegion
    }
  | {
      kind: 'resize-box'
      boxKind: BoxKind
      index: number
      handle: ResizeHandle
      startX: number
      startY: number
      initial: SpriteBoxRegion
    }
  | { kind: 'draw-box'; boxKind: BoxKind; startCellX: number; startCellY: number }

export interface UseSpriteCanvasPointerArgs {
  canvasSize: { w: number; h: number }
  cw: number
  ch: number
  zoom: number
  sandboxMode: SpriteSandboxMode
  activeTool: SpriteCanvasTool
  activeRow: number
  activeFrame: number
  offsets: Record<string, [number, number]>
  metaDraft: SpriteMetaDraft
  selectedBoxKey: string | null
  onSelectBoxKey: (key: string | null) => void
  onPausePlayback: () => void
  onNudge: (row: number, col: number, dx: number, dy: number) => void
  onMutateMeta: (
    updater: (prev: SpriteMetaDraft) => SpriteMetaDraft,
    opts?: { label?: string; immediate?: boolean },
  ) => void
}

export function useSpriteCanvasPointer(args: UseSpriteCanvasPointerArgs) {
  const dragRef = useRef<DragMode | null>(null)
  const [draftRect, setDraftRect] = useState<{
    kind: BoxKind
    x: number
    y: number
    w: number
    h: number
  } | null>(null)

  const getLayout = () => {
    const [dx, dy] = args.offsets[`${args.activeRow}:${args.activeFrame}`] ?? [0, 0]
    return computeSpriteFrameLayout({
      width: args.canvasSize.w,
      height: args.canvasSize.h,
      cw: args.cw,
      ch: args.ch,
      zoom: args.zoom,
      anchorXRatio: args.metaDraft.anchorXRatio,
      bottomPadRatio: args.metaDraft.bottomPadRatio,
      sandboxMode: args.sandboxMode,
      offsetX: dx,
      offsetY: dy,
    })
  }

  const getCanvasPoint = (e: React.PointerEvent<HTMLCanvasElement>) => {
    const rect = e.currentTarget.getBoundingClientRect()
    const scaleX = rect.width > 0 ? args.canvasSize.w / rect.width : 1
    const scaleY = rect.height > 0 ? args.canvasSize.h / rect.height : 1
    return {
      x: (e.clientX - rect.left) * scaleX,
      y: (e.clientY - rect.top) * scaleY,
      scaleX,
      scaleY,
    }
  }

  const onPointerDown = (e: React.PointerEvent<HTMLCanvasElement>) => {
    if (args.sandboxMode !== 'inspect') return
    args.onPausePlayback()
    e.currentTarget.setPointerCapture?.(e.pointerId)
    const pt = getCanvasPoint(e)
    const layout = getLayout()

    if (args.activeTool === 'nudge') {
      dragRef.current = { kind: 'nudge', lastX: e.clientX, lastY: e.clientY, accumX: 0, accumY: 0 }
      return
    }

    if (args.activeTool === 'pivot') {
      dragRef.current = { kind: 'pivot' }
      const nextX = Math.max(0, Math.min(1, (pt.x - layout.baseX) / Math.max(1, layout.drawW)))
      const nextBottomPad = Math.max(
        0,
        Math.min(0.5, 1 - (pt.y - layout.baseY) / Math.max(1, layout.drawH)),
      )
      args.onMutateMeta(
        (prev) => ({
          ...prev,
          anchorXRatio: Number(nextX.toFixed(3)),
          bottomPadRatio: Number(nextBottomPad.toFixed(3)),
        }),
        { label: 'Drag pivot' },
      )
      return
    }

    // Box editing tools: check resize handles on currently selected box first
    const sel = parseBoxKey(args.selectedBoxKey)
    if (sel) {
      const selBox = getBoxesByKind(args.metaDraft, sel.kind)[sel.index]
      if (selBox) {
        const handle = hitTestResizeHandle(
          pt.x,
          pt.y,
          selBox,
          layout.originX,
          layout.originY,
          args.zoom,
        )
        if (handle) {
          dragRef.current = {
            kind: 'resize-box',
            boxKind: sel.kind,
            index: sel.index,
            handle,
            startX: pt.x,
            startY: pt.y,
            initial: { ...selBox },
          }
          return
        }
      }
    }

    // Hit-test existing boxes on this frame (topmost first)
    const cellX = (pt.x - layout.originX) / args.zoom
    const cellY = (pt.y - layout.originY) / args.zoom
    const visible = collectKeyedFrameBoxRegions(args.metaDraft, args.activeRow, args.activeFrame)
    for (let i = visible.length - 1; i >= 0; i--) {
      const entry = visible[i]!
      const b = entry.box
      if (cellX >= b.x && cellX <= b.x + b.w && cellY >= b.y && cellY <= b.y + b.h) {
        const parsed = parseBoxKey(entry.key)
        if (parsed) {
          args.onSelectBoxKey(entry.key)
          dragRef.current = {
            kind: 'move-box',
            boxKind: parsed.kind,
            index: parsed.index,
            startX: pt.x,
            startY: pt.y,
            initial: { ...b },
          }
          return
        }
      }
    }

    // Otherwise start drawing a new box of activeTool kind
    const startCellX = Math.max(0, Math.min(args.cw, Math.floor(cellX)))
    const startCellY = Math.max(0, Math.min(args.ch, Math.floor(cellY)))
    dragRef.current = { kind: 'draw-box', boxKind: args.activeTool, startCellX, startCellY }
    setDraftRect({ kind: args.activeTool, x: startCellX, y: startCellY, w: 1, h: 1 })
  }

  const onPointerMove = (e: React.PointerEvent<HTMLCanvasElement>) => {
    const drag = dragRef.current
    if (!drag) return
    const pt = getCanvasPoint(e)
    const layout = getLayout()

    if (drag.kind === 'nudge') {
      drag.accumX += ((e.clientX - drag.lastX) * pt.scaleX) / args.zoom
      drag.accumY += ((e.clientY - drag.lastY) * pt.scaleY) / args.zoom
      drag.lastX = e.clientX
      drag.lastY = e.clientY
      const stepX = Math.trunc(drag.accumX)
      const stepY = Math.trunc(drag.accumY)
      if (stepX !== 0 || stepY !== 0) {
        drag.accumX -= stepX
        drag.accumY -= stepY
        args.onNudge(args.activeRow, args.activeFrame, stepX, stepY)
      }
      return
    }

    if (drag.kind === 'pivot') {
      const nextX = Math.max(0, Math.min(1, (pt.x - layout.baseX) / Math.max(1, layout.drawW)))
      const nextBottomPad = Math.max(
        0,
        Math.min(0.5, 1 - (pt.y - layout.baseY) / Math.max(1, layout.drawH)),
      )
      args.onMutateMeta(
        (prev) => ({
          ...prev,
          anchorXRatio: Number(nextX.toFixed(3)),
          bottomPadRatio: Number(nextBottomPad.toFixed(3)),
        }),
        { label: 'Drag pivot' },
      )
      return
    }

    if (drag.kind === 'move-box') {
      const dxPx = Math.round((pt.x - drag.startX) / args.zoom)
      const dyPx = Math.round((pt.y - drag.startY) / args.zoom)
      const moved = clampBoxToCell(
        { ...drag.initial, x: drag.initial.x + dxPx, y: drag.initial.y + dyPx },
        args.cw,
        args.ch,
      )
      args.onMutateMeta(
        (prev) =>
          withBoxesByKind(
            prev,
            drag.boxKind,
            getBoxesByKind(prev, drag.boxKind).map((b, i) => (i === drag.index ? moved : b)),
          ),
        { label: `Move ${drag.boxKind}` },
      )
      return
    }

    if (drag.kind === 'resize-box') {
      const dxPx = Math.round((pt.x - drag.startX) / args.zoom)
      const dyPx = Math.round((pt.y - drag.startY) / args.zoom)
      const resized = resizeBoxByHandle(drag.initial, drag.handle, dxPx, dyPx, args.cw, args.ch)
      args.onMutateMeta(
        (prev) =>
          withBoxesByKind(
            prev,
            drag.boxKind,
            getBoxesByKind(prev, drag.boxKind).map((b, i) => (i === drag.index ? resized : b)),
          ),
        { label: `Resize ${drag.boxKind}` },
      )
      return
    }

    if (drag.kind === 'draw-box') {
      const curX = Math.max(0, Math.min(args.cw, Math.round((pt.x - layout.originX) / args.zoom)))
      const curY = Math.max(0, Math.min(args.ch, Math.round((pt.y - layout.originY) / args.zoom)))
      const x = Math.min(drag.startCellX, curX)
      const y = Math.min(drag.startCellY, curY)
      const w = Math.max(1, Math.abs(curX - drag.startCellX))
      const h = Math.max(1, Math.abs(curY - drag.startCellY))
      setDraftRect({ kind: drag.boxKind, x, y, w, h })
    }
  }

  const finishDrag = (e: React.PointerEvent<HTMLCanvasElement>) => {
    const drag = dragRef.current
    dragRef.current = null
    e.currentTarget.releasePointerCapture?.(e.pointerId)
    if (drag?.kind === 'draw-box' && draftRect && (draftRect.w >= 2 || draftRect.h >= 2)) {
      const list = getBoxesByKind(args.metaDraft, drag.boxKind)
      const nextBox = clampBoxToCell(
        {
          name: `${drag.boxKind}_${list.length + 1}`,
          kind: drag.boxKind,
          x: draftRect.x,
          y: draftRect.y,
          w: draftRect.w,
          h: draftRect.h,
          frame: `${args.activeRow}:${args.activeFrame}`,
        },
        args.cw,
        args.ch,
      )
      const nextKey = makeBoxKey(drag.boxKind, list.length)
      args.onMutateMeta(
        (prev) =>
          withBoxesByKind(prev, drag.boxKind, [...getBoxesByKind(prev, drag.boxKind), nextBox]),
        { label: `Draw ${drag.boxKind}`, immediate: true },
      )
      args.onSelectBoxKey(nextKey)
    }
    setDraftRect(null)
  }

  return {
    draftRect,
    onPointerDown,
    onPointerMove,
    onPointerUp: finishDrag,
    onPointerCancel: finishDrag,
  }
}
