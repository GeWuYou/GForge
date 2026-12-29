import { useCallback, useEffect, useRef, useState } from 'react'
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
import {
  estimateLufsFromRms,
  playCueWithWebAudio,
  registerExclusiveAudition,
  stopExclusiveAudition,
} from './audioEngine'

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
  active,
  passed,
}: {
  waveform: readonly number[]
  durationMs: number
  vfxBeatMs: number
  peakTimeMs?: number
  active: boolean
  passed: boolean
}) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null)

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

      // Pseudo-spectrogram bands derived from local envelope & transient gradient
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
  }, [waveform, durationMs, vfxBeatMs, peakTimeMs, active, passed])

  return (
    <canvas
      ref={canvasRef}
      width={320}
      height={96}
      className="h-24 w-full rounded-md border border-[var(--app-border)]"
    />
  )
}

export function AudioWaveformCard({ cue, variants, auditMetrics }: AudioWaveformCardProps) {
  const { t } = useI18n()
  const [playingFilename, setPlayingFilename] = useState<string | null>(null)
  const [synthPlaying, setSynthPlaying] = useState(false)
  const [loopingSeam, setLoopingSeam] = useState(false)
  const [vfxBeatMs, setVfxBeatMs] = useState(() => Math.round(cue.durationMs * 0.25))
  const lastShuffleIdxRef = useRef<number>(-1)
  const activeAudiosRef = useRef<Set<HTMLAudioElement>>(new Set())
  const rapidTimersRef = useRef<ReturnType<typeof setTimeout>[]>([])
  const listenerAbortRef = useRef<AbortController | null>(null)

  const stopLocal = useCallback(() => {
    listenerAbortRef.current?.abort()
    listenerAbortRef.current = null
    for (const timer of rapidTimersRef.current) clearTimeout(timer)
    rapidTimersRef.current = []
    for (const audio of activeAudiosRef.current) {
      audio.pause()
      audio.currentTime = 0
      audio.loop = false
    }
    activeAudiosRef.current.clear()
    setPlayingFilename(null)
    setSynthPlaying(false)
    setLoopingSeam(false)
  }, [])

  const stopAll = useCallback(() => {
    stopLocal()
    stopExclusiveAudition()
  }, [stopLocal])

  useEffect(() => {
    return () => stopAll()
  }, [cue.id, stopAll])

  const playVariant = useCallback(
    (variant: RenderedVariantPreview, opts?: { stopExisting?: boolean; loopSeam?: boolean }) => {
      if (opts?.stopExisting !== false) {
        stopLocal()
        registerExclusiveAudition(stopLocal)
      }
      const src = variant.previewUrl || variant.dataUrl
      if (typeof Audio === 'undefined' || !src) return

      if (!listenerAbortRef.current || listenerAbortRef.current.signal.aborted) {
        listenerAbortRef.current = new AbortController()
      }
      const { signal } = listenerAbortRef.current

      const el = new Audio(src)
      activeAudiosRef.current.add(el)
      setPlayingFilename(variant.filename)

      if (opts?.loopSeam) {
        el.loop = true
        setLoopingSeam(true)
        const startLoop = () => {
          if (signal.aborted) return
          const durSec =
            Number.isFinite(el.duration) && el.duration > 0
              ? el.duration
              : variant.durationMs / 1000
          el.currentTime = Math.max(0, durSec - 1.5)
          void el.play().catch(() => {})
        }
        if (el.readyState >= 1) startLoop()
        else {
          el.addEventListener('loadedmetadata', startLoop, { once: true, signal })
          void el.play().catch(() => {})
        }
      } else {
        el.addEventListener(
          'ended',
          () => {
            activeAudiosRef.current.delete(el)
            if (activeAudiosRef.current.size === 0) setPlayingFilename(null)
          },
          { once: true, signal },
        )
        void el.play().catch(() => {})
      }
    },
    [stopLocal],
  )

  const handleSynthPreview = () => {
    stopLocal()
    const handle = playCueWithWebAudio(cue, () => setSynthPlaying(false))
    if (handle) setSynthPlaying(true)
  }

  const handlePlayShuffle = () => {
    if (variants.length === 0) return
    let idx = 0
    if (variants.length > 1) {
      const candidates = variants.map((_, i) => i).filter((i) => i !== lastShuffleIdxRef.current)
      idx = candidates[Math.floor(Math.random() * candidates.length)] ?? 0
    }
    lastShuffleIdxRef.current = idx
    const picked = variants[idx]
    if (picked) playVariant(picked, { stopExisting: true })
  }

  const handleRapidFour = () => {
    if (variants.length === 0) return
    stopLocal()
    registerExclusiveAudition(stopLocal)
    for (let hit = 0; hit < 4; hit++) {
      const timer = setTimeout(() => {
        const picked = variants[hit % variants.length]
        if (picked) playVariant(picked, { stopExisting: false })
      }, hit * 120)
      rapidTimersRef.current.push(timer)
    }
  }

  const handleLoopSeam = () => {
    const first = variants[0]
    if (!first) return
    if (loopingSeam) {
      stopAll()
      return
    }
    playVariant(first, { stopExisting: true, loopSeam: true })
  }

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
          <span className="text-[var(--app-fg-muted)]">
            {t.p1.audioSpectrogram} · {t.p1.audioVfxBeatMs}
          </span>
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
              const lufs = estimateLufsFromRms(metrics?.rmsDb)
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
                        {Math.round(variant.durationMs)} ms · sha256: {variant.sha256.slice(0, 8)}
                      </div>
                    </div>
                    <Button
                      size="sm"
                      variant="secondary"
                      aria-label={`${t.audio.variantLabel} ${variant.filename}`}
                      onClick={() => playVariant(variant, { stopExisting: true })}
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
                    active={active}
                    passed={passed}
                  />

                  {/* LUFS Loudness Meter */}
                  <div className="space-y-1">
                    <div className="flex items-center justify-between font-mono text-[10px]">
                      <span className="text-[var(--app-fg-faint)]">{t.p1.audioLufsMeter}</span>
                      <span className="text-[var(--app-fg)]">{lufs.toFixed(1)} LUFS</span>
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
