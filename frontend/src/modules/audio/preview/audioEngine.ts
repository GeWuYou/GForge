import { fetchArrayBuffer, type AudioCueSpec, type AudioLayerSpec } from '@/api/client'

type StopFn = () => void

let sharedAudioCtx: AudioContext | null = null
let activeBusStop: StopFn | null = null

function getAudioContext(): AudioContext | null {
  if (typeof window === 'undefined') return null
  const Ctor =
    window.AudioContext ??
    (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext
  if (!Ctor) return null
  if (!sharedAudioCtx || sharedAudioCtx.state === 'closed') {
    sharedAudioCtx = new Ctor()
  }
  if (sharedAudioCtx.state === 'suspended') {
    void sharedAudioCtx.resume().catch(() => {})
  }
  return sharedAudioCtx
}

/**
 * Exclusive studio audition bus: stops any currently playing cue/variant before starting a new one.
 */
export function registerExclusiveAudition(stopFn: StopFn): void {
  if (activeBusStop && activeBusStop !== stopFn) {
    try {
      activeBusStop()
    } catch {
      // Ignore cleanup errors on stopped audio nodes.
    }
  }
  activeBusStop = stopFn
}

export function stopExclusiveAudition(): void {
  if (activeBusStop) {
    try {
      activeBusStop()
    } catch {
      // Ignore cleanup errors.
    }
    activeBusStop = null
  }
}

function mapOscType(waveform?: AudioLayerSpec['waveform']): OscillatorType {
  if (waveform === 'saw') return 'sawtooth'
  if (waveform === 'square' || waveform === 'triangle' || waveform === 'sine') return waveform
  return 'sine'
}

function applyEnvelope(
  gainParam: AudioParam,
  startSec: number,
  durSec: number,
  peakGain: number,
  layer: AudioLayerSpec,
) {
  const atk = Math.max(0.001, (layer.env?.attackMs ?? 3) / 1000)
  const dec = Math.max(0.005, (layer.env?.decayMs ?? Math.min(80, durSec * 400)) / 1000)
  const sus = Math.max(0.001, Math.min(1, layer.env?.sustain ?? 0.35))
  const rel = Math.max(0.005, (layer.env?.releaseMs ?? 40) / 1000)
  const endSec = startSec + Math.max(0.02, durSec)

  // Clamp ADSR timestamps monotonically: startSec < tAtk <= tDec <= tRel <= endSec.
  const tAtk = Math.min(endSec, startSec + atk)
  const tDec = Math.min(endSec, Math.max(tAtk, tAtk + dec))
  const tRel = Math.min(endSec, Math.max(tDec, endSec - rel))

  gainParam.setValueAtTime(0.0001, startSec)
  gainParam.linearRampToValueAtTime(Math.max(0.001, peakGain), tAtk)
  if (tDec > tAtk) {
    gainParam.exponentialRampToValueAtTime(Math.max(0.0008, peakGain * sus), tDec)
  }
  gainParam.setValueAtTime(Math.max(0.0008, peakGain * sus), tRel)
  if (endSec > tRel) {
    gainParam.exponentialRampToValueAtTime(0.0001, endSec)
  }
}

function createNoiseBuffer(ctx: AudioContext, durSec: number, color: string): AudioBuffer {
  const len = Math.max(1, Math.ceil(ctx.sampleRate * durSec))
  const buf = ctx.createBuffer(1, len, ctx.sampleRate)
  const data = buf.getChannelData(0)
  let b0 = 0
  let b1 = 0
  let b2 = 0
  for (let i = 0; i < len; i++) {
    const white = Math.random() * 2 - 1
    if (color === 'pink') {
      b0 = 0.997 * b0 + white * 0.029
      b1 = 0.985 * b1 + white * 0.032
      b2 = 0.95 * b2 + white * 0.048
      data[i] = Math.max(-1, Math.min(1, (b0 + b1 + b2 + white * 0.18) * 1.4))
    } else if (color === 'crackle') {
      data[i] = Math.random() > 0.97 ? white : white * 0.06
    } else {
      data[i] = white
    }
  }
  return buf
}

export interface SynthPlaybackHandle {
  stop: () => void
  durationMs: number
}

export interface SynthPlaybackOptions {
  resolveSampleUrl?: (samplePath: string) => string | null
  onSampleWarning?: (samplePath: string) => void
}

function defaultResolveSampleUrl(samplePath: string): string | null {
  if (/^(?:https?:\/\/|\/|data:|blob:)/.test(samplePath)) {
    return samplePath
  }
  return null
}

/**
 * Real Web Audio API synthesis preview for an AudioCueSpec (osc, fm, modal, noise, pluck, sample + ADSR + filter).
 */
export function playCueWithWebAudio(
  cue: AudioCueSpec,
  onEnded?: () => void,
  options?: SynthPlaybackOptions,
): SynthPlaybackHandle | null {
  const ctx = getAudioContext()
  if (!ctx) return null

  const now = ctx.currentTime + 0.01
  const master = ctx.createGain()
  master.gain.value = 0.55
  master.connect(ctx.destination)

  const nodes: AudioNode[] = [master]
  const stoppables: Array<{ stop: () => void }> = []
  let maxEndSec = now + Math.max(0.05, cue.durationMs / 1000)
  let stopped = false
  const abortController = new AbortController()

  for (const layer of cue.layers) {
    const delaySec = Math.max(0, (layer.delayMs ?? 0) / 1000)
    const durSec = Math.max(0.02, (layer.durationMs ?? cue.durationMs) / 1000)
    const startSec = now + delaySec
    const endSec = startSec + durSec
    if (endSec > maxEndSec) maxEndSec = endSec

    const layerGain = ctx.createGain()
    const peakGain = Math.max(0.02, Math.min(1.5, layer.gain ?? 0.5))
    applyEnvelope(layerGain.gain, startSec, durSec, peakGain, layer)

    let target: AudioNode = layerGain
    if (layer.filter) {
      const filt = ctx.createBiquadFilter()
      filt.type = layer.filter.type
      filt.frequency.setValueAtTime(Math.max(40, Math.min(20000, layer.filter.freq)), startSec)
      filt.Q.setValueAtTime(Math.max(0.1, Math.min(20, layer.filter.q ?? 0.707)), startSec)
      filt.connect(layerGain)
      target = filt
      nodes.push(filt)
    }
    layerGain.connect(master)
    nodes.push(layerGain)

    if (layer.type === 'osc') {
      const osc = ctx.createOscillator()
      osc.type = mapOscType(layer.waveform)
      const f0 = Math.max(20, layer.freqStart ?? layer.freq ?? 440)
      const f1 = Math.max(20, layer.freqEnd ?? layer.freq ?? f0)
      osc.frequency.setValueAtTime(f0, startSec)
      if (f1 !== f0) {
        osc.frequency.exponentialRampToValueAtTime(f1, endSec)
      }
      osc.connect(target)
      osc.start(startSec)
      osc.stop(endSec + 0.01)
      stoppables.push(osc)
    } else if (layer.type === 'fm') {
      const carrier = ctx.createOscillator()
      const mod = ctx.createOscillator()
      const modGain = ctx.createGain()
      const c0 = Math.max(20, layer.carrierHz ?? 440)
      const c1 = Math.max(20, layer.carrierEndHz ?? c0)
      carrier.frequency.setValueAtTime(c0, startSec)
      if (c1 !== c0) carrier.frequency.exponentialRampToValueAtTime(c1, endSec)
      mod.frequency.setValueAtTime(Math.max(10, layer.modHz ?? 220), startSec)
      modGain.gain.setValueAtTime((layer.modIndex ?? 2.5) * (layer.modHz ?? 220), startSec)
      mod.connect(modGain)
      modGain.connect(carrier.frequency)
      carrier.connect(target)
      carrier.start(startSec)
      mod.start(startSec)
      carrier.stop(endSec + 0.01)
      mod.stop(endSec + 0.01)
      stoppables.push(carrier, mod)
    } else if (layer.type === 'modal') {
      const partials =
        layer.partials && layer.partials.length > 0
          ? layer.partials
          : [{ freq: 440, gain: 0.7, decayMs: 60 }]
      for (const p of partials) {
        const osc = ctx.createOscillator()
        const pg = ctx.createGain()
        const pStart = startSec + Math.max(0, (p.delayMs ?? 0) / 1000)
        const pEnd = Math.min(endSec, pStart + Math.max(0.02, (p.decayMs ?? 80) / 1000))
        osc.type = 'sine'
        const pf0 = Math.max(20, p.freq)
        const pf1 = Math.max(20, pf0 - (p.dropHz ?? 0))
        osc.frequency.setValueAtTime(pf0, pStart)
        if (pf1 !== pf0) osc.frequency.exponentialRampToValueAtTime(pf1, pEnd)
        pg.gain.setValueAtTime(Math.max(0.01, p.gain ?? 0.5), pStart)
        pg.gain.exponentialRampToValueAtTime(0.0001, pEnd)
        osc.connect(pg)
        pg.connect(target)
        osc.start(pStart)
        osc.stop(pEnd + 0.01)
        stoppables.push(osc)
      }
    } else if (layer.type === 'pluck') {
      const osc = ctx.createOscillator()
      const filt = ctx.createBiquadFilter()
      osc.type = 'sawtooth'
      osc.frequency.setValueAtTime(Math.max(40, layer.freq ?? 330), startSec)
      filt.type = 'lowpass'
      const bright = Math.max(0.1, Math.min(1, layer.brightness ?? 0.65))
      const damp = Math.max(0.05, Math.min(1, layer.damping ?? 0.5))
      filt.frequency.setValueAtTime(400 + bright * 5200, startSec)
      filt.frequency.exponentialRampToValueAtTime(180 + (1 - damp) * 900, endSec)
      osc.connect(filt)
      filt.connect(target)
      osc.start(startSec)
      osc.stop(endSec + 0.01)
      stoppables.push(osc)
    } else if (layer.type === 'noise') {
      const src = ctx.createBufferSource()
      src.buffer = createNoiseBuffer(ctx, durSec, layer.color ?? 'pink')
      src.connect(target)
      src.start(startSec)
      src.stop(endSec + 0.01)
      stoppables.push(src)
    } else if (layer.type === 'sample') {
      const samplePath = layer.source ?? layer.variantSources?.[0] ?? ''
      const resolvedUrl = samplePath
        ? (options?.resolveSampleUrl?.(samplePath) ?? defaultResolveSampleUrl(samplePath))
        : null
      if (!resolvedUrl) {
        options?.onSampleWarning?.(samplePath || 'sample')
      } else {
        void fetchArrayBuffer(resolvedUrl, abortController.signal)
          .then((buf) => ctx.decodeAudioData(buf))
          .then((decoded) => {
            if (stopped || abortController.signal.aborted) return
            const src = ctx.createBufferSource()
            src.buffer = decoded
            if (
              typeof layer.speed === 'number' &&
              Number.isFinite(layer.speed) &&
              layer.speed > 0
            ) {
              src.playbackRate.value = layer.speed
            }
            src.connect(target)
            const playStart = Math.max(ctx.currentTime, startSec)
            const offsetSec = Math.max(0, (layer.offsetMs ?? 0) / 1000)
            src.start(playStart, offsetSec)
            src.stop(Math.max(playStart + 0.02, endSec + 0.01))
            stoppables.push(src)
          })
          .catch(() => {
            if (!stopped && !abortController.signal.aborted) {
              options?.onSampleWarning?.(samplePath)
            }
          })
      }
    }
  }

  const totalMs = Math.max(60, Math.round((maxEndSec - now) * 1000))
  let endTimer: ReturnType<typeof setTimeout> | null = null

  const stop = () => {
    if (stopped) return
    stopped = true
    abortController.abort()
    if (endTimer) {
      clearTimeout(endTimer)
      endTimer = null
    }
    for (const s of stoppables) {
      try {
        s.stop()
      } catch {
        // Ignore already-stopped nodes.
      }
    }
    for (const n of nodes) {
      try {
        n.disconnect()
      } catch {
        // Ignore disconnect errors.
      }
    }
    onEnded?.()
  }

  registerExclusiveAudition(stop)
  endTimer = setTimeout(() => {
    stop()
  }, totalMs + 30)

  return { stop, durationMs: totalMs }
}

/**
 * Estimates integrated LUFS from RMS dB (K-weighted approximation for Studio meter display).
 */
export function estimateLufsFromRms(rmsDb?: number): number {
  if (typeof rmsDb !== 'number' || !Number.isFinite(rmsDb)) return -24
  return Math.max(-60, Math.min(0, rmsDb - 0.691))
}
