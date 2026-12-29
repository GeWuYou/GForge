import { useEffect, useMemo, useRef, useState } from 'react'
import { AppSelect, Card, CardContent, CardHeader, CardTitle } from '@gewuyou/gkit-ui'
import { Crosshair, Sliders } from 'lucide-react'
import type { AnchorRole, BiomeSpec, OklchAnchor } from '@/api/client'
import { useI18n } from '@/locales'
import {
  ANCHOR_ROLES,
  hexToLinearRgb,
  linearRgbToHex,
  oklchToHex,
  oklchToLinearRgbRaw,
  synthesizeBiomeRamps,
} from './colorMath'

export interface OklchGamutInspectorProps {
  biome: BiomeSpec
  onAnchorChange: (role: AnchorRole, next: OklchAnchor) => void
  onDragStart?: () => void
  onDragEnd?: () => void
}

const MAX_CHROMA = 0.36

function isInGamut(l: number, c: number, h: number): boolean {
  const rgb = oklchToLinearRgbRaw(l, c, h)
  const eps = 0.0005
  return (
    rgb.r >= -eps &&
    rgb.r <= 1 + eps &&
    rgb.g >= -eps &&
    rgb.g <= 1 + eps &&
    rgb.b >= -eps &&
    rgb.b <= 1 + eps
  )
}

function applyLutGradeHex(
  hex: string,
  contrast: number,
  saturation: number,
  shadowCool: number,
  highlightWarm: number,
): string {
  const rgb = hexToLinearRgb(hex)
  const lum = 0.2126 * rgb.r + 0.7152 * rgb.g + 0.0722 * rgb.b
  let r = (rgb.r - 0.5) * contrast + 0.5
  let g = (rgb.g - 0.5) * contrast + 0.5
  let b = (rgb.b - 0.5) * contrast + 0.5
  r = lum + (r - lum) * saturation
  g = lum + (g - lum) * saturation
  b = lum + (b - lum) * saturation
  const coolAmt = Math.max(0, 1 - lum * 2) * Math.min(0.4, shadowCool)
  const warmAmt = Math.max(0, (lum - 0.5) * 2) * Math.min(0.4, highlightWarm)
  r = r - coolAmt * 0.14 + warmAmt * 0.18
  g = g - coolAmt * 0.04 + warmAmt * 0.08
  b = b + coolAmt * 0.2 - warmAmt * 0.12
  return linearRgbToHex({ r, g, b })
}

const REFERENCE_CHIPS = [
  '#1f2937',
  '#374151',
  '#6b7280',
  '#d1d5db',
  '#f3f4f6',
  '#2563eb',
  '#10b981',
  '#f59e0b',
  '#ef4444',
  '#8b5cf6',
] as const

export function OklchGamutInspector({
  biome,
  onAnchorChange,
  onDragStart,
  onDragEnd,
}: OklchGamutInspectorProps) {
  const { t } = useI18n()
  const [role, setRole] = useState<AnchorRole>('interactive')
  const gamutCanvasRef = useRef<HTMLCanvasElement | null>(null)
  const gamutCacheRef = useRef<{ hue: number; w: number; h: number; data: ImageData } | null>(null)
  const draggingRef = useRef(false)

  const anchor = biome.anchors[role]
  const ramps = useMemo(() => synthesizeBiomeRamps(biome), [biome])
  const activeRamp = useMemo(() => ramps[role] ?? [], [ramps, role])

  useEffect(() => {
    const canvas = gamutCanvasRef.current
    if (!canvas) return
    const ctx = canvas.getContext('2d')
    if (!ctx) return

    const w = canvas.width
    const h = canvas.height
    const cached = gamutCacheRef.current
    if (cached && cached.hue === anchor.h && cached.w === w && cached.h === h) {
      ctx.putImageData(cached.data, 0, 0)
    } else {
      ctx.clearRect(0, 0, w, h)
      ctx.fillStyle = '#181818'
      ctx.fillRect(0, 0, w, h)

      const cellW = 4
      const cellH = 4
      for (let py = 0; py < h; py += cellH) {
        const l = 1 - py / h
        for (let px = 0; px < w; px += cellW) {
          const c = (px / w) * MAX_CHROMA
          if (isInGamut(l, c, anchor.h)) {
            ctx.fillStyle = oklchToHex(l, c, anchor.h)
            ctx.fillRect(px, py, cellW, cellH)
          }
        }
      }
      if (typeof ctx.getImageData === 'function') {
        try {
          gamutCacheRef.current = {
            hue: anchor.h,
            w,
            h,
            data: ctx.getImageData(0, 0, w, h),
          }
        } catch {
          // Ignore canvas readback restrictions in test environments.
        }
      }
    }

    // Plot ramp curve across L/C plane
    if (activeRamp.length > 1) {
      ctx.strokeStyle = 'rgba(255,255,255,0.7)'
      ctx.lineWidth = 1.5
      ctx.beginPath()
      activeRamp.forEach((stop, idx) => {
        const sx = (Math.min(MAX_CHROMA, stop.c) / MAX_CHROMA) * w
        const sy = (1 - stop.l) * h
        if (idx === 0) ctx.moveTo(sx, sy)
        else ctx.lineTo(sx, sy)
      })
      ctx.stroke()

      for (const stop of activeRamp) {
        const sx = (Math.min(MAX_CHROMA, stop.c) / MAX_CHROMA) * w
        const sy = (1 - stop.l) * h
        ctx.fillStyle = stop.hex
        ctx.strokeStyle = '#ffffff'
        ctx.lineWidth = 1.2
        ctx.beginPath()
        ctx.arc(sx, sy, 3.5, 0, Math.PI * 2)
        ctx.fill()
        ctx.stroke()
      }
    }

    // Active anchor reticle
    const ax = (Math.min(MAX_CHROMA, anchor.c) / MAX_CHROMA) * w
    const ay = (1 - anchor.l) * h
    ctx.strokeStyle = '#ffffff'
    ctx.lineWidth = 2
    ctx.beginPath()
    ctx.arc(ax, ay, 6, 0, Math.PI * 2)
    ctx.stroke()
  }, [anchor.h, anchor.l, anchor.c, activeRamp])

  const updateFromPointer = (clientX: number, clientY: number) => {
    const canvas = gamutCanvasRef.current
    if (!canvas) return
    const rect = canvas.getBoundingClientRect()
    if (rect.width <= 0 || rect.height <= 0) return
    const nx = Math.max(0, Math.min(1, (clientX - rect.left) / rect.width))
    const ny = Math.max(0, Math.min(1, (clientY - rect.top) / rect.height))
    const nextL = Number((1 - ny).toFixed(3))
    const nextC = Number((nx * MAX_CHROMA).toFixed(3))
    onAnchorChange(role, { ...anchor, l: Math.max(0.05, Math.min(0.96, nextL)), c: nextC })
  }

  return (
    <div className="grid gap-3 lg:grid-cols-2">
      <Card>
        <CardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <Crosshair className="h-4 w-4 text-[var(--app-primary)]" />
            <CardTitle>{t.p1.paletteGamutTitle}</CardTitle>
          </div>
          <AppSelect
            layout="compact"
            value={role}
            onValueChange={(v) => setRole(v as AnchorRole)}
            ariaLabel={t.palette.anchorsTitle}
            className="h-7 text-xs"
            options={ANCHOR_ROLES.map((r) => ({ value: r, label: t.palette.anchorNames[r] }))}
          />
        </CardHeader>
        <CardContent className="space-y-2">
          <canvas
            ref={gamutCanvasRef}
            width={280}
            height={148}
            aria-label={t.p1.paletteGamutTitle}
            onPointerDown={(e) => {
              draggingRef.current = true
              onDragStart?.()
              e.currentTarget.setPointerCapture?.(e.pointerId)
              updateFromPointer(e.clientX, e.clientY)
            }}
            onPointerMove={(e) => {
              if (!draggingRef.current) return
              updateFromPointer(e.clientX, e.clientY)
            }}
            onPointerUp={(e) => {
              if (draggingRef.current) {
                draggingRef.current = false
                onDragEnd?.()
              }
              e.currentTarget.releasePointerCapture?.(e.pointerId)
            }}
            onPointerCancel={(e) => {
              if (draggingRef.current) {
                draggingRef.current = false
                onDragEnd?.()
              }
              e.currentTarget.releasePointerCapture?.(e.pointerId)
            }}
            className="h-[148px] w-full cursor-crosshair rounded-lg border border-[var(--app-border)]"
          />
          <div className="flex items-center justify-between font-mono text-[10px] text-[var(--app-fg-muted)]">
            <span>{t.p1.paletteGamutHint}</span>
            <span>
              L {anchor.l.toFixed(2)} · C {anchor.c.toFixed(3)} · H {Math.round(anchor.h)}°
            </span>
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Sliders className="h-4 w-4 text-[var(--app-primary)]" />
            <CardTitle>{t.p1.paletteLutPreviewTitle}</CardTitle>
          </div>
          <span className="font-mono text-[10px] text-[var(--app-fg-muted)]">
            {biome.lut.size}³ · C {biome.lut.contrast.toFixed(2)} · S{' '}
            {biome.lut.saturation.toFixed(2)}
          </span>
        </CardHeader>
        <CardContent className="space-y-2.5">
          <div className="space-y-1">
            <div className="text-[10px] text-[var(--app-fg-faint)]">
              {t.palette.compareBaseline}
            </div>
            <div className="grid grid-cols-10 gap-1">
              {REFERENCE_CHIPS.map((hex) => (
                <div
                  key={`raw-${hex}`}
                  className="h-8 rounded-xs border border-[var(--app-border)]"
                  style={{ backgroundColor: hex }}
                />
              ))}
            </div>
          </div>
          <div className="space-y-1">
            <div className="text-[10px] text-[var(--app-fg-faint)]">
              {t.palette.lutSectionTitle}
            </div>
            <div className="grid grid-cols-10 gap-1">
              {REFERENCE_CHIPS.map((hex) => (
                <div
                  key={`lut-${hex}`}
                  className="h-8 rounded-xs border border-[var(--app-border)]"
                  style={{
                    backgroundColor: applyLutGradeHex(
                      hex,
                      biome.lut.contrast,
                      biome.lut.saturation,
                      biome.lut.shadowCoolShift,
                      biome.lut.highlightWarmShift,
                    ),
                  }}
                />
              ))}
            </div>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
