import type { AudioCueSpec, AudioLayerSpec, AudioLayerType, AudioRecipePack } from '@/api/client'

export function buildSampleAudioPack(id: string, name: string): AudioRecipePack {
  return {
    schemaVersion: 1,
    id: id || 'starter-sfx',
    name: name || 'Starter SFX Pack',
    sampleRate: 44100,
    peakCeilingDb: -1.0,
    highpassHz: 30,
    lowpassHz: 18000,
    resPrefix: 'res://assets/audio',
    cues: [
      {
        id: 'ui_click',
        category: 'ui',
        durationMs: 75,
        variants: 2,
        loop: false,
        seed: 101,
        voiceGroup: 'Interface',
        priority: 1,
        minIntervalMsec: 45,
        maxConcurrentSameCue: 2,
        pitchJitter: 0.03,
        volumeJitterDb: 0.5,
        bus: 'UI',
        layers: [
          {
            type: 'osc',
            waveform: 'triangle',
            freqStart: 1650,
            freqEnd: 880,
            curve: 'exp',
            gain: 0.65,
            env: { attackMs: 2, decayMs: 22 },
            filter: { type: 'bandpass', freq: 1400, q: 1.2 },
          },
          {
            type: 'noise',
            color: 'white',
            durationMs: 28,
            gain: 0.25,
            env: { attackMs: 1, decayMs: 10 },
            filter: { type: 'highpass', freq: 2400, q: 0.8 },
          },
        ],
      },
      {
        id: 'hit_impact',
        category: 'impact',
        durationMs: 180,
        variants: 2,
        loop: false,
        seed: 202,
        voiceGroup: 'Combat',
        priority: 2,
        minIntervalMsec: 60,
        maxConcurrentSameCue: 3,
        pitchJitter: 0.05,
        volumeJitterDb: 1.0,
        bus: 'SFX',
        layers: [
          {
            type: 'osc',
            waveform: 'sine',
            freqStart: 185,
            freqEnd: 52,
            curve: 'exp',
            gain: 0.85,
            env: { attackMs: 2, decayMs: 65 },
          },
          {
            type: 'modal',
            gain: 0.45,
            attackMs: 1.5,
            partials: [
              { freq: 310, gain: 0.7, decayMs: 55, dropHz: 45 },
              { freq: 690, gain: 0.45, decayMs: 40, dropHz: 80 },
            ],
          },
          {
            type: 'noise',
            color: 'pink',
            durationMs: 90,
            gain: 0.4,
            env: { attackMs: 1.5, decayMs: 35 },
            filter: { type: 'bandpass', freq: 1100, q: 0.9 },
          },
        ],
      },
      {
        id: 'plasma_burst',
        category: 'skill',
        durationMs: 320,
        variants: 2,
        loop: false,
        seed: 303,
        voiceGroup: 'Combat',
        priority: 3,
        minIntervalMsec: 60,
        maxConcurrentSameCue: 3,
        pitchJitter: 0.05,
        volumeJitterDb: 1.0,
        bus: 'SFX',
        layers: [
          {
            type: 'fm',
            carrierHz: 620,
            carrierEndHz: 190,
            modHz: 310,
            modIndex: 3.2,
            modDecayMs: 140,
            gain: 0.6,
            env: { attackMs: 6, decayMs: 110, sustain: 0.3, releaseMs: 85 },
            filter: { type: 'lowpass', freq: 3800, q: 0.85 },
          },
          {
            type: 'osc',
            waveform: 'saw',
            freqStart: 260,
            freqEnd: 95,
            curve: 'sqrt',
            gain: 0.35,
            env: { attackMs: 4, decayMs: 120 },
            filter: { type: 'lowpass', freq: 1800, q: 0.707 },
          },
          {
            type: 'noise',
            color: 'pink',
            durationMs: 240,
            gain: 0.35,
            env: { attackMs: 8, decayMs: 95 },
            filter: { type: 'bandpass', freq: 2100, q: 1.1 },
          },
        ],
      },
      {
        id: 'wind_loop',
        category: 'loop',
        durationMs: 1200,
        variants: 1,
        loop: true,
        seed: 404,
        voiceGroup: 'Ambient',
        priority: 0,
        minIntervalMsec: 100,
        maxConcurrentSameCue: 1,
        pitchJitter: 0.02,
        volumeJitterDb: 0.5,
        bus: 'SFX',
        layers: [
          {
            type: 'noise',
            color: 'pink',
            gain: 0.75,
            flutterMs: 140,
            env: { attackMs: 20, decayMs: 40, sustain: 1.0, releaseMs: 20 },
            filter: { type: 'bandpass', freq: 520, q: 1.3 },
          },
          {
            type: 'osc',
            waveform: 'sine',
            freq: 110,
            lockPitch: true,
            gain: 0.15,
            env: { attackMs: 20, decayMs: 40, sustain: 1.0, releaseMs: 20 },
          },
        ],
      },
    ],
  }
}

export function buildNewAudioLayer(type: AudioLayerType = 'osc'): AudioLayerSpec {
  if (type === 'noise') {
    return { type: 'noise', color: 'pink', gain: 0.35, delayMs: 0, durationMs: 100 }
  }
  if (type === 'fm') {
    return {
      type: 'fm',
      carrierHz: 440,
      carrierEndHz: 180,
      modHz: 220,
      modIndex: 2.5,
      gain: 0.5,
      delayMs: 0,
    }
  }
  if (type === 'modal') {
    return {
      type: 'modal',
      gain: 0.45,
      delayMs: 0,
      partials: [
        { freq: 340, gain: 0.7, decayMs: 60, dropHz: 30 },
        { freq: 720, gain: 0.4, decayMs: 45, dropHz: 50 },
      ],
    }
  }
  if (type === 'pluck') {
    return { type: 'pluck', freq: 330, damping: 0.5, brightness: 0.65, gain: 0.5, delayMs: 0 }
  }
  if (type === 'sample') {
    return { type: 'sample', source: 'raw/hit.wav', speed: 1, gain: 0.6, delayMs: 0 }
  }
  return {
    type: 'osc',
    waveform: 'sine',
    freqStart: 440,
    freqEnd: 120,
    curve: 'exp',
    gain: 0.6,
    delayMs: 0,
    env: { attackMs: 2, decayMs: 60 },
  }
}

export function buildNewAudioCue(id: string): AudioCueSpec {
  return {
    id,
    category: 'impact',
    durationMs: 180,
    variants: 2,
    loop: false,
    bus: 'SFX',
    voiceGroup: 'Combat',
    layers: [buildNewAudioLayer('osc')],
  }
}
