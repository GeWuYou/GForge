import { useEffect, useRef, useState, type KeyboardEvent, type PointerEvent } from 'react'
import {
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  cn,
  NumberScrubberInput,
} from '@gewuyou/gkit-ui'
import {
  CheckCircle2,
  Play,
  Radio,
  Repeat,
  Shuffle,
  Square,
  Volume2,
  XCircle,
  Zap,
} from 'lucide-react'
import type { AudioAuditMetrics, AudioCueSpec, RenderedVariantPreview } from '@/api/client'
import { useI18n } from '@/locales'
import { estimateLufsFromRms } from './audioEngine'
import { useAudioAudition } from './useAudioAudition'

export interface AudioWaveformCardProps {
  cue: AudioCueSpec
  variants: readonly RenderedVariantPreview[]
  auditMetrics: readonly AudioAuditMetrics[]
}

function WaveformSpectrogramCanvas({
  waveform,
  durationMs,
  vfxBeatMs,
  peakTimeMs,
  playheadMs,
  loop,
  loopingSeam,
  active,
  passed,
  scrubAriaLabel,
  onScrub,
}: {
  waveform: readonly number[]
  durationMs: number
  vfxBeatMs: number
  peakTimeMs?: number
  playheadMs: number
  loop: boolean
  loopingSeam: boolean
  active: boolean
  passed: boolean
  scrubAriaLabel: string
  onScrub: (targetMs: number) => void
}) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null)
  const draggingRef = useRef(false)

  useEffect(() => {
    const canvas = canvasRef.current
    if (!canvas) return
    const ctx = canvas.getContext('2d')
    if (!ctx) return

    const width = canvas.width
    const height = canvas.height
    const waveH = Math.round(height * 0.62)
    const specY = waveH + 2
    const specH = height - specY

    ctx.clearRect(0, 0, width, height)
    ctx.fillStyle = '#181818'
    ctx.fillRect(0, 0, width, height)

    // Loop region shading & markers when loop is enabled
    if (loop && durationMs > 0) {
      const loopStartMs = loopingSeam ? Math.max(0, durationMs - 1500) : 0
      const lx = Math.max(0, Math.min(width, (loopStartMs / durationMs) * width))
      ctx.fillStyle = 'rgba(16, 185, 129, 0.14)'
      ctx.fillRect(lx, 0, width - lx, waveH)
      ctx.strokeStyle = '#10b981'
      ctx.lineWidth = 1.5
      ctx.beginPath()
      ctx.moveTo(lx + 1, 0)
      ctx.lineTo(lx + 1, waveH)
      ctx.moveTo(width - 1, 0)
      ctx.lineTo(width - 1, waveH)
      ctx.stroke()
    }

    // Center zero line for waveform
    ctx.strokeStyle = 'rgba(200, 200, 200, 0.2)'
    ctx.lineWidth = 1
    ctx.beginPath()
    ctx.moveTo(0, waveH / 2)
    ctx.lineTo(width, waveH / 2)
    ctx.stroke()

    const bins = waveform.length > 0 ? waveform : new Array<number>(64).fill(0)
    const barSlot = width / bins.length
    const barW = Math.max(1.5, barSlot - 1.5)
    ctx.fillStyle = active ? '#38bdf8' : passed ? '#34d399' : '#f87171'

    for (let i = 0; i < bins.length; i++) {
      const amp = Math.max(0.03, Math.min(1, Math.abs(bins[i] ?? 0)))
      const barH = amp * (waveH - 8)
      const x = i * barSlot + (barSlot - barW) / 2
      const y = (waveH - barH) / 2
      ctx.fillRect(x, y, barW, barH)

      const prevAmp = Math.abs(bins[Math.max(0, i - 1)] ?? 0)
      const transient = Math.min(1, Math.abs(amp - prevAmp) * 3.5)
      for (let band = 0; band < 4; band++) {
        const energy =
          band === 0 ? amp * 0.9 : band === 1 ? amp * 0.7 : band === 2 ? transient * 0.8 : transient
        const lum = Math.round(28 + energy * 190)
        const r = Math.min(255, Math.round(lum * 1.15))
        const g = Math.min(255, Math.round(lum * 0.85))
        const b = Math.min(255, Math.round(45 + lum * 0.5))
        ctx.fillStyle = `rgb(${r}, ${g}, ${b})`
        const bh = specH / 4
        ctx.fillRect(i * barSlot, specY + (3 - band) * bh, Math.ceil(barSlot), Math.ceil(bh))
      }
      ctx.fillStyle = active ? '#38bdf8' : passed ? '#34d399' : '#f87171'
    }

    // Peak transient marker
    if (typeof peakTimeMs === 'number' && durationMs > 0) {
      const px = Math.max(1, Math.min(width - 1, (peakTimeMs / durationMs) * width))
      ctx.strokeStyle = '#38bdf8'
      ctx.lineWidth = 1.2
      ctx.setLineDash([2, 2])
      ctx.beginPath()
      ctx.moveTo(px, 0)
      ctx.lineTo(px, height)
      ctx.stroke()
      ctx.setLineDash([])
    }

    // VFX Beat marker line
    if (vfxBeatMs > 0 && durationMs > 0) {
      const bx = Math.max(1, Math.min(width - 1, (vfxBeatMs / durationMs) * width))
      ctx.strokeStyle = '#f59e0b'
      ctx.lineWidth = 2
      ctx.beginPath()
      ctx.moveTo(bx, 0)
      ctx.lineTo(bx, height)
      ctx.stroke()
    }

    // Playhead progress tint & vertical scrubber needle
    if (durationMs > 0 && (playheadMs > 0 || active)) {
      const ratio = Math.max(0, Math.min(1, playheadMs / durationMs))
      const hx = Math.round(ratio * width)
      ctx.fillStyle = 'rgba(56, 189, 248, 0.14)'
      ctx.fillRect(0, 0, hx, height)
      ctx.strokeStyle = '#f8fafc'
      ctx.lineWidth = 1.75
      ctx.beginPath()
      ctx.moveTo(hx, 0)
      ctx.lineTo(hx, height)
      ctx.stroke()
      ctx.fillStyle = '#38bdf8'
      ctx.fillRect(Math.max(0, hx - 3), 0, 6, 5)
    }
  }, [waveform, durationMs, vfxBeatMs, peakTimeMs, playheadMs, loop, loopingSeam, active, passed])

  const computeMsFromPointer = (e: PointerEvent<HTMLCanvasElement>): number => {
    const rect = e.currentTarget.getBoundingClientRect()
    const width = rect.width > 0 ? rect.width : 320
    const ratio = Math.max(0, Math.min(1, (e.clientX - rect.left) / width))
    return Math.round(ratio * Math.max(1, durationMs))
  }

  const handleKeyDown = (e: KeyboardEvent<HTMLCanvasElement>) => {
    const step = Math.max(10, Math.round(durationMs * 0.05))
    if (e.key === 'ArrowRight') {
      e.preventDefault()
      onScrub(Math.min(durationMs, playheadMs + step))
    } else if (e.key === 'ArrowLeft') {
      e.preventDefault()
      onScrub(Math.max(0, playheadMs - step))
    } else if (e.key === 'Home') {
      e.preventDefault()
      onScrub(0)
    } else if (e.key === 'End') {
      e.preventDefault()
      onScrub(durationMs)
    }
  }

  return (
    <canvas
      ref={canvasRef}
      width={320}
      height={96}
      role="slider"
      tabIndex={0}
      aria-label={scrubAriaLabel}
      aria-valuemin={0}
      aria-valuemax={Math.max(1, Math.round(durationMs))}
      aria-valuenow={Math.round(playheadMs)}
      data-testid="audio-waveform-scrubber"
      onPointerDown={(e) => {
        draggingRef.current = true
        e.currentTarget.setPointerCapture?.(e.pointerId)
        onScrub(computeMsFromPointer(e))
      }}
      onPointerMove={(e) => {
        if (!draggingRef.current) return
        onScrub(computeMsFromPointer(e))
      }}
      onPointerUp={(e) => {
        draggingRef.current = false
        e.currentTarget.releasePointerCapture?.(e.pointerId)
      }}
      onPointerCancel={(e) => {
        draggingRef.current = false
        e.currentTarget.releasePointerCapture?.(e.pointerId)
      }}
      onKeyDown={handleKeyDown}
      className="h-24 w-full cursor-pointer rounded-md border border-[var(--app-border)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--app-ring)]"
    />
  )
}

export function AudioWaveformCard({ cue, variants, auditMetrics }: AudioWaveformCardProps) {
  const { t } = useI18n()
  const [vfxBeatMs, setVfxBeatMs] = useState(() => Math.round(cue.durationMs * 0.25))
  const {
    playingFilename,
    synthPlaying,
    loopingSeam,
    playheadByFile,
    playVariant,
    seekVariant,
    stopAll,
    handleSynthPreview,
    handlePlayShuffle,
    handleRapidFour,
    handleLoopSeam,
  } = useAudioAudition(cue, variants)

  const allPassed = auditMetrics.length === 0 || auditMetrics.every((m) => m.passed)
  const metricByFile = new Map(auditMetrics.map((m) => [m.file, m]))

  return (
    <Card>
      <CardHeader className="flex-wrap">
        <div className="flex items-center gap-2">
          <Volume2 className="h-4 w-4 text-[var(--app-primary)]" />
          <CardTitle className="font-mono">{cue.id}</CardTitle>
          <Badge variant="neutral">{t.audio.categories[cue.category]}</Badge>
          {cue.loop ? <Badge variant="info">LOOP</Badge> : null}
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          <Badge variant={allPassed ? 'success' : 'danger'}>
            {allPassed ? <CheckCircle2 className="h-3 w-3" /> : <XCircle className="h-3 w-3" />}
            <span>{allPassed ? t.audio.auditPassed : t.audio.auditFailed}</span>
          </Badge>
          <Button
            size="sm"
            variant={synthPlaying ? 'soft' : 'secondary'}
            onClick={handleSynthPreview}
          >
            <Radio className="h-3.5 w-3.5" />
            {t.p1.audioWebAudioPreview}
          </Button>
          <Button
            size="sm"
            variant="default"
            disabled={variants.length === 0}
            onClick={handlePlayShuffle}
          >
            <Shuffle className="h-3.5 w-3.5" />
            {t.audio.playShuffle}
          </Button>
          <Button
            size="sm"
            variant="secondary"
            disabled={variants.length === 0}
            onClick={handleRapidFour}
          >
            <Zap className="h-3.5 w-3.5" />
            {t.audio.rapid4}
          </Button>
          {cue.loop ? (
            <Button
              size="sm"
              variant={loopingSeam ? 'soft' : 'secondary'}
              disabled={variants.length === 0}
              onClick={handleLoopSeam}
            >
              <Repeat className="h-3.5 w-3.5" />
              {t.audio.loopSeam}
            </Button>
          ) : null}
          {playingFilename || synthPlaying ? (
            <Button size="sm" variant="ghost" onClick={stopAll}>
              <Square className="h-3 w-3" />
              {t.audio.stopPlayback}
            </Button>
          ) : null}
        </div>
      </CardHeader>

      <CardContent className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-2.5 py-1.5 text-[11px]">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-[var(--app-fg-muted)]">
              {t.p1.audioSpectrogram} · {t.p1.audioVfxBeatMs}
            </span>
            {cue.loop ? (
              <Badge variant="success" className="font-mono text-[10px]">
                {t.wave3.audioLoopRegion}
              </Badge>
            ) : null}
          </div>
          <div className="w-32">
            <NumberScrubberInput
              label="Beat"
              unit="ms"
              min={0}
              max={Math.max(50, Math.round(cue.durationMs))}
              step={5}
              value={vfxBeatMs}
              ariaLabel={t.p1.audioVfxBeatMs}
              onChange={setVfxBeatMs}
            />
          </div>
        </div>

        {variants.length === 0 ? (
          <div className="rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-4 text-center text-xs text-[var(--app-fg-muted)]">
            {t.audio.noRenderedVariants}
          </div>
        ) : (
          <div className="grid gap-3 md:grid-cols-2">
            {variants.map((variant) => {
              const metrics =
                metricByFile.get(variant.filename) ?? auditMetrics[variant.variantIndex - 1]
              const passed = metrics ? metrics.passed : true
              const active = playingFilename === variant.filename
              const playheadMs = playheadByFile[variant.filename] ?? 0
              const lufs =
                typeof metrics?.integratedLufs === 'number'
                  ? metrics.integratedLufs
                  : estimateLufsFromRms(metrics?.rmsDb)
              const lufsPct = Math.max(0, Math.min(100, ((lufs + 48) / 48) * 100))
              const edgeVal =
                metrics?.loopSeamDelta !== undefined
                  ? `Δ${metrics.loopSeamDelta.toFixed(4)}`
                  : metrics
                    ? `${Math.max(metrics.startEdge, metrics.endEdge).toFixed(4)}`
                    : '—'
              return (
                <div
                  key={variant.filename}
                  className={cn(
                    'space-y-2 rounded-[var(--app-radius-control)] border p-3 transition-colors',
                    active
                      ? 'border-[var(--app-primary)] bg-[var(--app-primary-soft)]'
                      : 'border-[var(--app-border)] bg-[var(--app-surface-muted)]',
                  )}
                >
                  <div className="flex items-center justify-between gap-2">
                    <div className="min-w-0 flex-1">
                      <div className="truncate font-mono text-xs font-semibold text-[var(--app-fg)]">
                        {variant.filename}
                      </div>
                      <div className="font-mono text-[10px] text-[var(--app-fg-muted)]">
                        {playheadMs} / {Math.round(variant.durationMs)} ms · sha256:{' '}
                        {variant.sha256.slice(0, 8)}
                      </div>
                    </div>
                    <Button
                      size="sm"
                      variant="secondary"
                      aria-label={`${t.audio.variantLabel} ${variant.filename}`}
                      onClick={() =>
                        playVariant(variant, { stopExisting: true, startAtMs: playheadMs })
                      }
                    >
                      <Play className="h-3 w-3" />
                      {t.audio.variantLabel} {variant.variantIndex}
                    </Button>
                  </div>

                  <WaveformSpectrogramCanvas
                    waveform={variant.waveform}
                    durationMs={variant.durationMs}
                    vfxBeatMs={vfxBeatMs}
                    peakTimeMs={metrics?.peakTimeMs}
                    playheadMs={playheadMs}
                    loop={Boolean(cue.loop)}
                    loopingSeam={loopingSeam && active}
                    active={active}
                    passed={passed}
                    scrubAriaLabel={t.wave3.audioScrubAria.replace('{file}', variant.filename)}
                    onScrub={(ms) => seekVariant(variant, ms)}
                  />

                  {/* LUFS & True Peak Loudness Meter */}
                  <div className="space-y-1">
                    <div className="flex items-center justify-between font-mono text-[10px]">
                      <span className="text-[var(--app-fg-faint)]">{t.p1.audioLufsMeter}</span>
                      <span className="text-[var(--app-fg)]">
                        {lufs.toFixed(1)} LUFS
                        {typeof metrics?.truePeakDbtp === 'number'
                          ? ` · ${metrics.truePeakDbtp.toFixed(1)} dBTP`
                          : ''}
                      </span>
                    </div>
                    <div className="h-1.5 w-full overflow-hidden rounded-full bg-[var(--app-surface)]">
                      <div
                        className="h-full rounded-full transition-all"
                        style={{
                          width: `${lufsPct.toFixed(0)}%`,
                          backgroundColor:
                            lufs > -6 ? '#ef4444' : lufs > -16 ? '#f59e0b' : '#22c55e',
                        }}
                      />
                    </div>
                  </div>

                  {metrics ? (
                    <div className="space-y-1.5">
                      <div className="grid grid-cols-4 gap-1 text-center font-mono text-[10px]">
                        <div className="rounded bg-[var(--app-surface)] px-1.5 py-1">
                          <span className="block text-[9px] text-[var(--app-fg-faint)]">
                            {t.audio.rmsDb}
                          </span>
                          <span className="text-[var(--app-fg)]">{metrics.rmsDb.toFixed(1)}</span>
                        </div>
                        <div className="rounded bg-[var(--app-surface)] px-1.5 py-1">
                          <span className="block text-[9px] text-[var(--app-fg-faint)]">
                            {t.audio.peakDb}
                          </span>
                          <span className="text-[var(--app-fg)]">{metrics.peakDb.toFixed(1)}</span>
                        </div>
                        <div className="rounded bg-[var(--app-surface)] px-1.5 py-1">
                          <span className="block text-[9px] text-[var(--app-fg-faint)]">
                            {t.audio.dcOffset}
                          </span>
                          <span className="text-[var(--app-fg)]">
                            {metrics.dcOffset.toFixed(4)}
                          </span>
                        </div>
                        <div className="rounded bg-[var(--app-surface)] px-1.5 py-1">
                          <span className="block text-[9px] text-[var(--app-fg-faint)]">
                            {t.audio.seamEdge}
                          </span>
                          <span className="text-[var(--app-fg)]">{edgeVal}</span>
                        </div>
                      </div>

                      {metrics.issues.length > 0 ? (
                        <div className="space-y-0.5 rounded border border-[var(--app-danger-border)] bg-[var(--app-danger-soft)] p-2 text-[11px] text-[var(--app-danger)]">
                          {metrics.issues.map((issue) => (
                            <div key={issue}>• {issue}</div>
                          ))}
                        </div>
                      ) : null}
                    </div>
                  ) : null}
                </div>
              )
            })}
          </div>
        )}
      </CardContent>
    </Card>
  )
}
