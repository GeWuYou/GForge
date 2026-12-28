import { useCallback, useEffect, useRef, useState } from 'react'
import { CheckCircle2, Play, Repeat, Shuffle, Square, Volume2, XCircle, Zap } from 'lucide-react'
import type { AudioAuditMetrics, AudioCueSpec, RenderedVariantPreview } from '@/api/client'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'

export interface AudioWaveformCardProps {
  cue: AudioCueSpec
  variants: readonly RenderedVariantPreview[]
  auditMetrics: readonly AudioAuditMetrics[]
}

function WaveformCanvas({
  waveform,
  active,
  passed,
}: {
  waveform: readonly number[]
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
    ctx.clearRect(0, 0, width, height)

    ctx.fillStyle = '#0f172a'
    ctx.fillRect(0, 0, width, height)

    // Center zero line
    ctx.strokeStyle = 'rgba(148, 163, 184, 0.25)'
    ctx.lineWidth = 1
    ctx.beginPath()
    ctx.moveTo(0, height / 2)
    ctx.lineTo(width, height / 2)
    ctx.stroke()

    const bins = waveform.length > 0 ? waveform : new Array<number>(64).fill(0)
    const barSlot = width / bins.length
    const barW = Math.max(1.5, barSlot - 1.5)
    ctx.fillStyle = active ? '#38bdf8' : passed ? '#34d399' : '#f87171'

    for (let i = 0; i < bins.length; i++) {
      const amp = Math.max(0.03, Math.min(1, Math.abs(bins[i] ?? 0)))
      const barH = amp * (height - 10)
      const x = i * barSlot + (barSlot - barW) / 2
      const y = (height - barH) / 2
      ctx.fillRect(x, y, barW, barH)
    }
  }, [waveform, active, passed])

  return (
    <canvas
      ref={canvasRef}
      width={320}
      height={64}
      className="h-16 w-full rounded-md border border-[var(--app-border)]"
    />
  )
}

export function AudioWaveformCard({ cue, variants, auditMetrics }: AudioWaveformCardProps) {
  const { t } = useI18n()
  const [playingFilename, setPlayingFilename] = useState<string | null>(null)
  const [loopingSeam, setLoopingSeam] = useState(false)
  const lastShuffleIdxRef = useRef<number>(-1)
  const activeAudiosRef = useRef<Set<HTMLAudioElement>>(new Set())
  const rapidTimersRef = useRef<ReturnType<typeof setTimeout>[]>([])

  const stopAll = useCallback(() => {
    for (const timer of rapidTimersRef.current) {
      clearTimeout(timer)
    }
    rapidTimersRef.current = []
    for (const audio of activeAudiosRef.current) {
      audio.pause()
      audio.currentTime = 0
      audio.loop = false
    }
    activeAudiosRef.current.clear()
    setPlayingFilename(null)
    setLoopingSeam(false)
  }, [])

  useEffect(() => {
    return () => stopAll()
  }, [cue.id, stopAll])

  const playVariant = useCallback(
    (variant: RenderedVariantPreview, opts?: { stopExisting?: boolean; loopSeam?: boolean }) => {
      if (opts?.stopExisting !== false) {
        stopAll()
      }
      const src = variant.previewUrl || variant.dataUrl
      if (typeof Audio === 'undefined' || !src) return

      const el = new Audio(src)
      activeAudiosRef.current.add(el)
      setPlayingFilename(variant.filename)

      if (opts?.loopSeam) {
        el.loop = true
        setLoopingSeam(true)
        const startLoop = () => {
          const durSec =
            Number.isFinite(el.duration) && el.duration > 0
              ? el.duration
              : variant.durationMs / 1000
          el.currentTime = Math.max(0, durSec - 1.5)
          void el.play().catch(() => {})
        }
        if (el.readyState >= 1) {
          startLoop()
        } else {
          el.addEventListener('loadedmetadata', startLoop, { once: true })
          void el.play().catch(() => {})
        }
      } else {
        el.addEventListener(
          'ended',
          () => {
            activeAudiosRef.current.delete(el)
            if (activeAudiosRef.current.size === 0) {
              setPlayingFilename(null)
            }
          },
          { once: true },
        )
        void el.play().catch(() => {})
      }
    },
    [stopAll],
  )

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
    stopAll()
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
    <AppCard>
      <AppCardHeader className="flex-wrap">
        <div className="flex items-center gap-2">
          <Volume2 className="h-4 w-4 text-[var(--app-primary)]" />
          <AppCardTitle className="font-mono">{cue.id}</AppCardTitle>
          <AppBadge tone="neutral">{t.audio.categories[cue.category]}</AppBadge>
          {cue.loop ? <AppBadge tone="info">LOOP</AppBadge> : null}
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          <AppBadge tone={allPassed ? 'success' : 'danger'}>
            {allPassed ? <CheckCircle2 className="h-3 w-3" /> : <XCircle className="h-3 w-3" />}
            <span>{allPassed ? t.audio.auditPassed : t.audio.auditFailed}</span>
          </AppBadge>
          <AppButton
            size="sm"
            variant="primary"
            disabled={variants.length === 0}
            onClick={handlePlayShuffle}
          >
            <Shuffle className="h-3.5 w-3.5" />
            {t.audio.playShuffle}
          </AppButton>
          <AppButton
            size="sm"
            variant="secondary"
            disabled={variants.length === 0}
            onClick={handleRapidFour}
          >
            <Zap className="h-3.5 w-3.5" />
            {t.audio.rapid4}
          </AppButton>
          {cue.loop ? (
            <AppButton
              size="sm"
              variant={loopingSeam ? 'soft' : 'secondary'}
              disabled={variants.length === 0}
              onClick={handleLoopSeam}
            >
              <Repeat className="h-3.5 w-3.5" />
              {t.audio.loopSeam}
            </AppButton>
          ) : null}
          {playingFilename ? (
            <AppButton size="sm" variant="ghost" onClick={stopAll}>
              <Square className="h-3 w-3" />
              {t.audio.stopPlayback}
            </AppButton>
          ) : null}
        </div>
      </AppCardHeader>

      <AppCardContent className="space-y-3">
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
                    <AppButton
                      size="sm"
                      variant="secondary"
                      aria-label={`${t.audio.variantLabel} ${variant.filename}`}
                      onClick={() => playVariant(variant, { stopExisting: true })}
                    >
                      <Play className="h-3 w-3" />
                      {t.audio.variantLabel} {variant.variantIndex}
                    </AppButton>
                  </div>

                  <WaveformCanvas waveform={variant.waveform} active={active} passed={passed} />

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
      </AppCardContent>
    </AppCard>
  )
}
