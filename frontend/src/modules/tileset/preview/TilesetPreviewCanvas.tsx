import { Badge, Card, CardContent, CardHeader, CardTitle } from '@gewuyou/gkit-ui'
import { useEffect, useMemo, useRef, useState } from 'react'
import { getMediaBackdropStyle } from '@gewuyou/gkit-ui/media'
import type { TilesetSpec, TileSlot } from '@/api/client'
import { useI18n } from '@/locales'

const GRID_SIZE = 7

function createInitialTerrain(): boolean[][] {
  return Array.from({ length: GRID_SIZE }, (_, r) =>
    Array.from(
      { length: GRID_SIZE },
      (_, c) => r >= 1 && r <= 5 && c >= 1 && c <= 5 && !(r === 3 && c === 3),
    ),
  )
}

function computeBlobMask(grid: boolean[][], r: number, c: number): number {
  const solid = (rr: number, cc: number) =>
    rr >= 0 && rr < GRID_SIZE && cc >= 0 && cc < GRID_SIZE && grid[rr][cc]
  const n = solid(r - 1, c)
  const e = solid(r, c + 1)
  const s = solid(r + 1, c)
  const w = solid(r, c - 1)
  let mask = 0
  if (n) mask |= 1
  if (n && e && solid(r - 1, c + 1)) mask |= 2
  if (e) mask |= 4
  if (e && s && solid(r + 1, c + 1)) mask |= 8
  if (s) mask |= 16
  if (s && w && solid(r + 1, c - 1)) mask |= 32
  if (w) mask |= 64
  if (w && n && solid(r - 1, c - 1)) mask |= 128
  return mask
}

export interface TilesetPreviewCanvasProps {
  spec: TilesetSpec
  texturePreviewUrl?: string
  onToggleSlotPresent: (bitmask: number) => void
}

export function TilesetPreviewCanvas({
  spec,
  texturePreviewUrl,
  onToggleSlotPresent,
}: TilesetPreviewCanvasProps) {
  const { t } = useI18n()
  const canvasRef = useRef<HTMLCanvasElement | null>(null)
  const atlasImgRef = useRef<HTMLImageElement | null>(null)
  const [atlasLoaded, setAtlasLoaded] = useState(false)
  const [terrain, setTerrain] = useState<boolean[][]>(createInitialTerrain)

  const slotByMask = useMemo(() => {
    const map = new Map<number, TileSlot>()
    for (const slot of spec.tiles) {
      if (slot.present && !map.has(slot.bitmask)) {
        map.set(slot.bitmask, slot)
      }
    }
    return map
  }, [spec.tiles])

  const presentMasks = useMemo(() => new Set(slotByMask.keys()), [slotByMask])
  const tilePx = 36

  useEffect(() => {
    atlasImgRef.current = null
    setAtlasLoaded(false)
    if (!texturePreviewUrl) return
    let cancelled = false
    const img = new Image()
    img.crossOrigin = 'anonymous'
    img.onload = () => {
      if (cancelled) return
      atlasImgRef.current = img
      setAtlasLoaded(true)
    }
    img.onerror = () => {
      if (cancelled) return
      atlasImgRef.current = null
      setAtlasLoaded(false)
    }
    img.src = texturePreviewUrl
    return () => {
      cancelled = true
    }
  }, [texturePreviewUrl])

  useEffect(() => {
    const canvas = canvasRef.current
    if (!canvas) return
    const ctx = canvas.getContext('2d')
    if (!ctx) return
    const size = GRID_SIZE * tilePx
    const dpr = Math.max(1, Math.min(3, window.devicePixelRatio || 1))
    canvas.width = Math.round(size * dpr)
    canvas.height = Math.round(size * dpr)
    ctx.save()
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
    ctx.clearRect(0, 0, size, size)
    ctx.imageSmoothingEnabled = false

    const atlasImg = atlasLoaded ? atlasImgRef.current : null
    const margin = Math.max(0, spec.marginPx ?? 0)
    const spacing = Math.max(0, spec.spacingPx ?? 0)
    const tw = Math.max(1, spec.tileWidth)
    const th = Math.max(1, spec.tileHeight)

    for (let r = 0; r < GRID_SIZE; r++) {
      for (let c = 0; c < GRID_SIZE; c++) {
        const x = c * tilePx
        const y = r * tilePx
        if (!terrain[r][c]) {
          ctx.fillStyle = '#1b1f27'
          ctx.fillRect(x + 1, y + 1, tilePx - 2, tilePx - 2)
          continue
        }
        const rawMask = computeBlobMask(terrain, r, c)
        const mask =
          spec.autotileMode === 'wang16'
            ? (rawMask & 1 ? 1 : 0) |
              (rawMask & 4 ? 2 : 0) |
              (rawMask & 16 ? 4 : 0) |
              (rawMask & 64 ? 8 : 0)
            : rawMask
        const matchedSlot = slotByMask.get(mask)
        const hasTile = Boolean(matchedSlot)

        if (atlasImg && matchedSlot) {
          const sx = margin + matchedSlot.col * (tw + spacing)
          const sy = margin + matchedSlot.row * (th + spacing)
          ctx.drawImage(atlasImg, sx, sy, tw, th, x, y, tilePx, tilePx)
        } else {
          ctx.fillStyle = hasTile ? '#3e7b58' : '#a8384b'
          ctx.fillRect(x + 1, y + 1, tilePx - 2, tilePx - 2)
          ctx.fillStyle = hasTile ? '#8ed4a6' : '#f5a1ad'
          if ((rawMask & 1) === 0) ctx.fillRect(x + 1, y + 1, tilePx - 2, 4)
          if ((rawMask & 16) === 0) ctx.fillRect(x + 1, y + tilePx - 5, tilePx - 2, 4)
          if ((rawMask & 64) === 0) ctx.fillRect(x + 1, y + 1, 4, tilePx - 2)
          if ((rawMask & 4) === 0) ctx.fillRect(x + tilePx - 5, y + 1, 4, tilePx - 2)

          ctx.fillStyle = '#f8fafc'
          ctx.font = '10px monospace'
          ctx.textAlign = 'center'
          ctx.textBaseline = 'middle'
          ctx.fillText(String(mask), x + tilePx / 2, y + tilePx / 2)
        }
      }
    }
    ctx.restore()
  }, [
    terrain,
    spec.autotileMode,
    spec.tileWidth,
    spec.tileHeight,
    spec.marginPx,
    spec.spacingPx,
    slotByMask,
    atlasLoaded,
  ])

  const handleCanvasClick = (evt: React.MouseEvent<HTMLCanvasElement>) => {
    const rect = evt.currentTarget.getBoundingClientRect()
    const c = Math.floor(((evt.clientX - rect.left) / rect.width) * GRID_SIZE)
    const r = Math.floor(((evt.clientY - rect.top) / rect.height) * GRID_SIZE)
    if (r < 0 || r >= GRID_SIZE || c < 0 || c >= GRID_SIZE) return
    setTerrain((prev) =>
      prev.map((row, ri) => (ri === r ? row.map((v, ci) => (ci === c ? !v : v)) : row)),
    )
  }

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader className="flex-wrap">
          <CardTitle>{t.p2.tileset.autotilePreviewTitle}</CardTitle>
          <div className="flex flex-wrap items-center gap-1.5">
            <Badge variant={atlasLoaded ? 'success' : 'neutral'} className="font-mono">
              {atlasLoaded ? t.p2.tileset.atlasLoaded : t.p2.tileset.atlasFallback}
            </Badge>
            <Badge variant="info" className="font-mono">
              {spec.autotileMode === 'wang16' ? t.p2.tileset.modeWang16 : t.p2.tileset.modeBlob47}
            </Badge>
          </div>
        </CardHeader>
        <CardContent className="space-y-3">
          <p className="text-xs text-[var(--app-fg-muted)]">{t.p2.tileset.autotilePreviewHint}</p>
          <div
            className="flex items-center justify-center rounded-xl border border-[var(--app-border)] p-4"
            style={getMediaBackdropStyle('checker')}
          >
            <canvas
              ref={canvasRef}
              onClick={handleCanvasClick}
              data-testid="tileset-autotile-canvas"
              data-atlas-loaded={atlasLoaded ? 'true' : 'false'}
              aria-label={t.p2.tileset.autotilePreviewTitle}
              className="h-[252px] w-[252px] cursor-pointer rounded-md border border-[var(--app-border)] [image-rendering:pixelated]"
            />
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader className="flex-wrap">
          <CardTitle>{t.p2.tileset.paintGridTitle}</CardTitle>
          <Badge variant="neutral" className="font-mono">
            {presentMasks.size}/{spec.tiles.length}
          </Badge>
        </CardHeader>
        <CardContent className="space-y-2.5">
          <p className="text-xs text-[var(--app-fg-muted)]">{t.p2.tileset.paintGridHint}</p>
          <div className="grid grid-cols-6 gap-1.5 sm:grid-cols-8">
            {spec.tiles.map((slot) => (
              <button
                key={`${slot.bitmask}-${slot.col}-${slot.row}`}
                type="button"
                data-action-layout="tile"
                onClick={() => onToggleSlotPresent(slot.bitmask)}
                aria-pressed={slot.present}
                className={
                  slot.present
                    ? 'flex cursor-pointer flex-col items-center justify-center rounded-md border border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] px-1 py-1.5 font-mono text-[10px] font-semibold text-[var(--app-primary-text)]'
                    : 'flex cursor-pointer flex-col items-center justify-center rounded-md border border-[var(--app-danger-border)] bg-[var(--app-danger-soft)] px-1 py-1.5 font-mono text-[10px] text-[var(--app-danger)]'
                }
              >
                <span>#{slot.bitmask}</span>
                <span className="text-[9px] opacity-75">
                  {slot.col},{slot.row}
                </span>
              </button>
            ))}
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
