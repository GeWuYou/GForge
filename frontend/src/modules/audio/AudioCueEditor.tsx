import { Layers, Plus, Sliders, Trash2 } from 'lucide-react'
import type {
  AudioCueCategory,
  AudioCueSpec,
  AudioLayerSpec,
  AudioLayerType,
  AudioNoiseColor,
  AudioWaveform,
} from '@/api/client'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AppCheckbox } from '@/components/AppCheckbox'
import { AppSelect } from '@/components/AppSelect'
import { useI18n } from '@/locales'
import { buildNewAudioLayer } from './preview/audioDefaults'

const CATEGORIES: readonly AudioCueCategory[] = [
  'ui',
  'impact',
  'skill',
  'explosion',
  'loop',
  'ambient',
]
const LAYER_TYPES: readonly AudioLayerType[] = ['osc', 'fm', 'modal', 'noise', 'pluck', 'sample']
const WAVEFORMS: readonly AudioWaveform[] = ['sine', 'square', 'saw', 'triangle']
const NOISE_COLORS: readonly AudioNoiseColor[] = ['white', 'pink', 'crackle']

export interface AudioCueEditorProps {
  cue: AudioCueSpec
  onUpdateCue: (patch: Partial<AudioCueSpec>) => void
}

function numOrUndef(raw: string): number | undefined {
  const n = Number(raw)
  return raw.trim() === '' || Number.isNaN(n) ? undefined : n
}

export function AudioCueEditor({ cue, onUpdateCue }: AudioCueEditorProps) {
  const { t } = useI18n()

  const updateLayer = (index: number, patch: Partial<AudioLayerSpec>) => {
    const nextLayers = cue.layers.map((layer, i) => (i === index ? { ...layer, ...patch } : layer))
    onUpdateCue({ layers: nextLayers })
  }

  const changeLayerType = (index: number, nextType: AudioLayerType) => {
    const base = buildNewAudioLayer(nextType)
    const prev = cue.layers[index]
    const merged: AudioLayerSpec = {
      ...base,
      gain: prev?.gain ?? base.gain,
      delayMs: prev?.delayMs ?? base.delayMs,
      durationMs: prev?.durationMs ?? base.durationMs,
    }
    const nextLayers = cue.layers.map((layer, i) => (i === index ? merged : layer))
    onUpdateCue({ layers: nextLayers })
  }

  const addLayer = () => {
    onUpdateCue({ layers: [...cue.layers, buildNewAudioLayer('osc')] })
  }

  const removeLayer = (index: number) => {
    if (cue.layers.length <= 1) return
    onUpdateCue({ layers: cue.layers.filter((_, i) => i !== index) })
  }

  return (
    <div className="space-y-4">
      <AppCard>
        <AppCardHeader>
          <div className="flex items-center gap-2">
            <Sliders className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle>{t.audio.cuePropsTitle}</AppCardTitle>
          </div>
        </AppCardHeader>
        <AppCardContent className="space-y-3 text-xs">
          <div className="grid grid-cols-2 gap-2">
            <label className="space-y-1">
              <span className="text-[11px] text-[var(--app-fg-muted)]">{t.audio.cueId}</span>
              <input
                type="text"
                aria-label={t.audio.cueId}
                value={cue.id}
                onChange={(e) => onUpdateCue({ id: e.target.value })}
                className="h-8 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] px-2 font-mono text-xs text-[var(--app-fg)]"
              />
            </label>
            <div className="space-y-1">
              <span className="text-[11px] text-[var(--app-fg-muted)]">{t.audio.category}</span>
              <AppSelect
                value={cue.category}
                onValueChange={(v) => onUpdateCue({ category: v as AudioCueCategory })}
                ariaLabel={t.audio.category}
                className="w-full"
                options={CATEGORIES.map((c) => ({ value: c, label: t.audio.categories[c] }))}
              />
            </div>
          </div>

          <div className="grid grid-cols-2 gap-2">
            <label className="space-y-1">
              <span className="text-[11px] text-[var(--app-fg-muted)]">{t.audio.durationMs}</span>
              <input
                type="number"
                min={20}
                max={15000}
                step={10}
                aria-label={t.audio.durationMs}
                value={cue.durationMs}
                onChange={(e) =>
                  onUpdateCue({ durationMs: Math.max(20, Number(e.target.value) || 20) })
                }
                className="h-8 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] px-2 font-mono text-xs text-[var(--app-fg)]"
              />
            </label>
            <label className="space-y-1">
              <span className="text-[11px] text-[var(--app-fg-muted)]">
                {t.audio.variantsCount}
              </span>
              <input
                type="number"
                min={1}
                max={8}
                step={1}
                aria-label={t.audio.variantsCount}
                value={cue.variants ?? 1}
                onChange={(e) =>
                  onUpdateCue({
                    variants: Math.min(8, Math.max(1, Number(e.target.value) || 1)),
                  })
                }
                className="h-8 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] px-2 font-mono text-xs text-[var(--app-fg)]"
              />
            </label>
          </div>

          <div className="grid grid-cols-2 gap-2">
            <label className="space-y-1">
              <span className="text-[11px] text-[var(--app-fg-muted)]">{t.audio.bus}</span>
              <input
                type="text"
                aria-label={t.audio.bus}
                value={cue.bus ?? 'SFX'}
                onChange={(e) => onUpdateCue({ bus: e.target.value })}
                className="h-8 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] px-2 font-mono text-xs text-[var(--app-fg)]"
              />
            </label>
            <label className="space-y-1">
              <span className="text-[11px] text-[var(--app-fg-muted)]">{t.audio.voiceGroup}</span>
              <input
                type="text"
                aria-label={t.audio.voiceGroup}
                value={cue.voiceGroup ?? 'Combat'}
                onChange={(e) => onUpdateCue({ voiceGroup: e.target.value })}
                className="h-8 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] px-2 font-mono text-xs text-[var(--app-fg)]"
              />
            </label>
          </div>

          <label className="flex cursor-pointer items-center gap-2 pt-1 text-xs text-[var(--app-fg)]">
            <AppCheckbox
              checked={Boolean(cue.loop)}
              onCheckedChange={(checked) => onUpdateCue({ loop: checked })}
              ariaLabel={t.audio.loopFlag}
            />
            <span>{t.audio.loopFlag}</span>
          </label>
        </AppCardContent>
      </AppCard>

      <AppCard>
        <AppCardHeader>
          <div className="flex items-center gap-2">
            <Layers className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle>
              {t.audio.layersTitle} ({cue.layers.length})
            </AppCardTitle>
          </div>
          <AppButton size="sm" variant="secondary" onClick={addLayer}>
            <Plus className="h-3.5 w-3.5" />
            {t.audio.addLayer}
          </AppButton>
        </AppCardHeader>
        <AppCardContent className="space-y-3 text-xs">
          {cue.layers.map((layer, idx) => (
            <div
              key={`${cue.id}-layer-${idx}`}
              className="space-y-2.5 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5"
            >
              <div className="flex items-center justify-between gap-2">
                <div className="min-w-0 flex-1">
                  <AppSelect
                    value={layer.type}
                    onValueChange={(val) => changeLayerType(idx, val as AudioLayerType)}
                    ariaLabel={`${t.audio.layerType} ${idx + 1}`}
                    className="w-full"
                    options={LAYER_TYPES.map((lt) => ({
                      value: lt,
                      label: t.audio.layerTypes[lt],
                    }))}
                  />
                </div>
                {cue.layers.length > 1 ? (
                  <button
                    type="button"
                    aria-label={`${t.audio.deleteLayer} ${idx + 1}`}
                    onClick={() => removeLayer(idx)}
                    className="cursor-pointer rounded p-1 text-[var(--app-fg-muted)] hover:text-[var(--app-danger)]"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                ) : null}
              </div>

              <div className="grid grid-cols-3 gap-2">
                <label className="space-y-0.5">
                  <span className="text-[10px] text-[var(--app-fg-faint)]">{t.audio.gain}</span>
                  <input
                    type="number"
                    step={0.05}
                    min={0}
                    max={2}
                    value={layer.gain ?? 0.5}
                    onChange={(e) => updateLayer(idx, { gain: numOrUndef(e.target.value) })}
                    className="h-7 w-full rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-1.5 font-mono text-[11px] text-[var(--app-fg)]"
                  />
                </label>
                <label className="space-y-0.5">
                  <span className="text-[10px] text-[var(--app-fg-faint)]">{t.audio.delayMs}</span>
                  <input
                    type="number"
                    step={5}
                    min={0}
                    value={layer.delayMs ?? 0}
                    onChange={(e) => updateLayer(idx, { delayMs: numOrUndef(e.target.value) })}
                    className="h-7 w-full rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-1.5 font-mono text-[11px] text-[var(--app-fg)]"
                  />
                </label>
                <label className="space-y-0.5">
                  <span className="text-[10px] text-[var(--app-fg-faint)]">
                    {t.audio.layerDurationMs}
                  </span>
                  <input
                    type="number"
                    step={10}
                    min={0}
                    value={layer.durationMs ?? ''}
                    placeholder={String(cue.durationMs)}
                    onChange={(e) => updateLayer(idx, { durationMs: numOrUndef(e.target.value) })}
                    className="h-7 w-full rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-1.5 font-mono text-[11px] text-[var(--app-fg)]"
                  />
                </label>
              </div>

              {layer.type === 'osc' ? (
                <div className="grid grid-cols-3 gap-2">
                  <div className="space-y-0.5">
                    <span className="text-[10px] text-[var(--app-fg-faint)]">
                      {t.audio.waveform}
                    </span>
                    <AppSelect
                      value={layer.waveform ?? 'sine'}
                      onValueChange={(v) => updateLayer(idx, { waveform: v as AudioWaveform })}
                      ariaLabel={`${t.audio.waveform} ${idx + 1}`}
                      className="w-full"
                      options={WAVEFORMS.map((w) => ({ value: w, label: t.audio.waveforms[w] }))}
                    />
                  </div>
                  <label className="space-y-0.5">
                    <span className="text-[10px] text-[var(--app-fg-faint)]">
                      {t.audio.freqStart}
                    </span>
                    <input
                      type="number"
                      step={10}
                      value={layer.freqStart ?? layer.freq ?? 440}
                      onChange={(e) => updateLayer(idx, { freqStart: numOrUndef(e.target.value) })}
                      className="h-7 w-full rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-1.5 font-mono text-[11px] text-[var(--app-fg)]"
                    />
                  </label>
                  <label className="space-y-0.5">
                    <span className="text-[10px] text-[var(--app-fg-faint)]">
                      {t.audio.freqEnd}
                    </span>
                    <input
                      type="number"
                      step={10}
                      value={layer.freqEnd ?? layer.freq ?? 120}
                      onChange={(e) => updateLayer(idx, { freqEnd: numOrUndef(e.target.value) })}
                      className="h-7 w-full rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-1.5 font-mono text-[11px] text-[var(--app-fg)]"
                    />
                  </label>
                </div>
              ) : null}

              {layer.type === 'noise' ? (
                <div className="space-y-0.5">
                  <span className="text-[10px] text-[var(--app-fg-faint)]">
                    {t.audio.noiseColor}
                  </span>
                  <AppSelect
                    value={layer.color ?? 'pink'}
                    onValueChange={(v) => updateLayer(idx, { color: v as AudioNoiseColor })}
                    ariaLabel={`${t.audio.noiseColor} ${idx + 1}`}
                    className="w-full"
                    options={NOISE_COLORS.map((c) => ({
                      value: c,
                      label: t.audio.noiseColors[c],
                    }))}
                  />
                </div>
              ) : null}

              {layer.type === 'fm' ? (
                <div className="grid grid-cols-3 gap-2">
                  <label className="space-y-0.5">
                    <span className="text-[10px] text-[var(--app-fg-faint)]">
                      {t.audio.carrierHz}
                    </span>
                    <input
                      type="number"
                      step={10}
                      value={layer.carrierHz ?? 440}
                      onChange={(e) => updateLayer(idx, { carrierHz: numOrUndef(e.target.value) })}
                      className="h-7 w-full rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-1.5 font-mono text-[11px] text-[var(--app-fg)]"
                    />
                  </label>
                  <label className="space-y-0.5">
                    <span className="text-[10px] text-[var(--app-fg-faint)]">{t.audio.modHz}</span>
                    <input
                      type="number"
                      step={10}
                      value={layer.modHz ?? 220}
                      onChange={(e) => updateLayer(idx, { modHz: numOrUndef(e.target.value) })}
                      className="h-7 w-full rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-1.5 font-mono text-[11px] text-[var(--app-fg)]"
                    />
                  </label>
                  <label className="space-y-0.5">
                    <span className="text-[10px] text-[var(--app-fg-faint)]">
                      {t.audio.modIndex}
                    </span>
                    <input
                      type="number"
                      step={0.2}
                      value={layer.modIndex ?? 2.5}
                      onChange={(e) => updateLayer(idx, { modIndex: numOrUndef(e.target.value) })}
                      className="h-7 w-full rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-1.5 font-mono text-[11px] text-[var(--app-fg)]"
                    />
                  </label>
                </div>
              ) : null}

              {layer.type === 'sample' ? (
                <label className="block space-y-0.5">
                  <span className="text-[10px] text-[var(--app-fg-faint)]">
                    {t.audio.sampleSource}
                  </span>
                  <input
                    type="text"
                    value={layer.source ?? ''}
                    onChange={(e) => updateLayer(idx, { source: e.target.value })}
                    className="h-7 w-full rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-2 font-mono text-[11px] text-[var(--app-fg)]"
                  />
                </label>
              ) : null}
            </div>
          ))}
        </AppCardContent>
      </AppCard>
    </div>
  )
}
