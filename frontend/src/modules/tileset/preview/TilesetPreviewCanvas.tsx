import { useEffect, useMemo, useRef, useState } from 'react'
import { getMediaBackdropStyle } from '@gewuyou/gkit-ui/media'
import type { TilesetSpec } from '@/api/client'
import { AppBadge } from '@/components/AppBadge'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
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
  onToggleSlotPresent: (bitmask: number) => void
}

export function TilesetPreviewCanvas({ spec, onToggleSlotPresent }: TilesetPreviewCanvasProps) {
  const { t } = useI18n()
  const canvasRef = useRef<HTMLCanvasElement | null>(null)
  const [terrain, setTerrain] = useState<boolean[][]>(createInitialTerrain)

  const presentMasks = useMemo(
    () => new Set(spec.tiles.filter((slot) => slot.present).map((slot) => slot.bitmask)),
    [spec.tiles],
  )
  const tilePx = 36

  useEffect(() => {
    const canvas = canvasRef.current
    if (!canvas) return
    const ctx = canvas.getContext('2d')
    if (!ctx) return
    const size = GRID_SIZE * tilePx
    canvas.width = size
    canvas.height = size
    ctx.clearRect(0, 0, size, size)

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
        const hasTile = presentMasks.has(mask)
        ctx.fillStyle = hasTile ? '#3e7b58' : '#a8384b'
        ctx.fillRect(x + 1, y + 1, tilePx - 2, tilePx - 2)
        // Draw exposed borders for unlinked cardinal edges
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
  }, [terrain, spec.autotileMode, presentMasks])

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
      <AppCard>
        <AppCardHeader className="flex-wrap">
          <AppCardTitle>{t.p2.tileset.autotilePreviewTitle}</AppCardTitle>
          <AppBadge tone="info" className="font-mono">
            {spec.autotileMode === 'wang16' ? t.p2.tileset.modeWang16 : t.p2.tileset.modeBlob47}
          </AppBadge>
        </AppCardHeader>
        <AppCardContent className="space-y-3">
          <p className="text-xs text-[var(--app-fg-muted)]">{t.p2.tileset.autotilePreviewHint}</p>
          <div
            className="flex items-center justify-center rounded-xl border border-[var(--app-border)] p-4"
            style={getMediaBackdropStyle('checker')}
          >
            <canvas
              ref={canvasRef}
              onClick={handleCanvasClick}
              data-testid="tileset-autotile-canvas"
              aria-label={t.p2.tileset.autotilePreviewTitle}
              className="h-[252px] w-[252px] cursor-pointer rounded-md border border-[var(--app-border)] [image-rendering:pixelated]"
            />
          </div>
        </AppCardContent>
      </AppCard>

      <AppCard>
        <AppCardHeader className="flex-wrap">
          <AppCardTitle>{t.p2.tileset.paintGridTitle}</AppCardTitle>
          <AppBadge tone="neutral" className="font-mono">
            {presentMasks.size}/{spec.tiles.length}
          </AppBadge>
        </AppCardHeader>
        <AppCardContent className="space-y-2.5">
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
        </AppCardContent>
      </AppCard>
    </div>
  )
}
