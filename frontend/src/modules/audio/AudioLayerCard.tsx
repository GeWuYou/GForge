import { AppSelect, Input, NumberScrubberInput } from '@gewuyou/gkit-ui'
import { Plus, Trash2 } from 'lucide-react'
import type {
  AudioFilterSpec,
  AudioLayerSpec,
  AudioLayerType,
  AudioModalPartial,
  AudioNoiseColor,
  AudioWaveform,
} from '@/api/client'
import { AppButton } from '@/components/AppButton'
import { useI18n } from '@/locales'

const LAYER_TYPES: readonly AudioLayerType[] = ['osc', 'fm', 'modal', 'noise', 'pluck', 'sample']
const WAVEFORMS: readonly AudioWaveform[] = ['sine', 'square', 'saw', 'triangle']
const NOISE_COLORS: readonly AudioNoiseColor[] = ['white', 'pink', 'crackle']
const FILTER_TYPES: readonly ('none' | AudioFilterSpec['type'])[] = [
  'none',
  'lowpass',
  'highpass',
  'bandpass',
]

export interface AudioLayerCardProps {
  layer: AudioLayerSpec
  index: number
  cueDurationMs: number
  canDelete: boolean
  onChangeType: (nextType: AudioLayerType) => void
  onUpdate: (patch: Partial<AudioLayerSpec>) => void
  onDelete: () => void
  onUpdatePartial: (partialIdx: number, patch: Partial<AudioModalPartial>) => void
  onAddPartial: () => void
  onRemovePartial: (partialIdx: number) => void
}

export function AudioLayerCard({
  layer,
  index,
  cueDurationMs,
  canDelete,
  onChangeType,
  onUpdate,
  onDelete,
  onUpdatePartial,
  onAddPartial,
  onRemovePartial,
}: AudioLayerCardProps) {
  const { t } = useI18n()

  return (
    <div className="space-y-2.5 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5">
      <div className="flex items-center justify-between gap-2">
        <div className="min-w-0 flex-1">
          <AppSelect
            layout="field"
            value={layer.type}
            onValueChange={(val) => onChangeType(val as AudioLayerType)}
            ariaLabel={`${t.audio.layerType} ${index + 1}`}
            options={LAYER_TYPES.map((lt) => ({
              value: lt,
              label: t.audio.layerTypes[lt],
            }))}
          />
        </div>
        {canDelete ? (
          <button
            type="button"
            aria-label={`${t.audio.deleteLayer} ${index + 1}`}
            onClick={onDelete}
            className="cursor-pointer rounded p-1 text-[var(--app-fg-muted)] hover:text-[var(--app-danger)]"
          >
            <Trash2 className="h-3.5 w-3.5" />
          </button>
        ) : null}
      </div>

      <div className="grid grid-cols-3 gap-1.5">
        <NumberScrubberInput
          label="G"
          min={0}
          max={2}
          step={0.05}
          value={layer.gain ?? 0.5}
          ariaLabel={t.audio.gain}
          onChange={(v) => onUpdate({ gain: v })}
        />
        <NumberScrubberInput
          label="Dly"
          unit="ms"
          min={0}
          max={5000}
          step={5}
          value={layer.delayMs ?? 0}
          ariaLabel={t.audio.delayMs}
          onChange={(v) => onUpdate({ delayMs: v })}
        />
        <NumberScrubberInput
          label="Len"
          unit="ms"
          min={10}
          max={15000}
          step={10}
          value={layer.durationMs ?? cueDurationMs}
          ariaLabel={t.audio.layerDurationMs}
          onChange={(v) => onUpdate({ durationMs: v })}
        />
      </div>

      {layer.type === 'osc' ? (
        <div className="grid grid-cols-3 gap-1.5">
          <AppSelect
            layout="field"
            value={layer.waveform ?? 'sine'}
            onValueChange={(v) => onUpdate({ waveform: v as AudioWaveform })}
            ariaLabel={`${t.audio.waveform} ${index + 1}`}
            options={WAVEFORMS.map((w) => ({ value: w, label: t.audio.waveforms[w] }))}
          />
          <NumberScrubberInput
            label="F0"
            unit="Hz"
            min={20}
            max={12000}
            step={10}
            value={layer.freqStart ?? layer.freq ?? 440}
            ariaLabel={t.audio.freqStart}
            onChange={(v) => onUpdate({ freqStart: v })}
          />
          <NumberScrubberInput
            label="F1"
            unit="Hz"
            min={20}
            max={12000}
            step={10}
            value={layer.freqEnd ?? layer.freq ?? 120}
            ariaLabel={t.audio.freqEnd}
            onChange={(v) => onUpdate({ freqEnd: v })}
          />
        </div>
      ) : null}

      {layer.type === 'noise' ? (
        <AppSelect
          layout="field"
          value={layer.color ?? 'pink'}
          onValueChange={(v) => onUpdate({ color: v as AudioNoiseColor })}
          ariaLabel={`${t.audio.noiseColor} ${index + 1}`}
          options={NOISE_COLORS.map((c) => ({ value: c, label: t.audio.noiseColors[c] }))}
        />
      ) : null}

      {layer.type === 'fm' ? (
        <div className="grid grid-cols-3 gap-1.5">
          <NumberScrubberInput
            label="Car"
            unit="Hz"
            min={20}
            max={12000}
            step={10}
            value={layer.carrierHz ?? 440}
            ariaLabel={t.audio.carrierHz}
            onChange={(v) => onUpdate({ carrierHz: v })}
          />
          <NumberScrubberInput
            label="Mod"
            unit="Hz"
            min={10}
            max={8000}
            step={10}
            value={layer.modHz ?? 220}
            ariaLabel={t.audio.modHz}
            onChange={(v) => onUpdate({ modHz: v })}
          />
          <NumberScrubberInput
            label="Idx"
            min={0}
            max={20}
            step={0.1}
            value={layer.modIndex ?? 2.5}
            ariaLabel={t.audio.modIndex}
            onChange={(v) => onUpdate({ modIndex: v })}
          />
        </div>
      ) : null}

      {layer.type === 'modal' ? (
        <div className="space-y-1.5 border-t border-[var(--app-border)] pt-2">
          <div className="flex items-center justify-between">
            <span className="text-[10px] font-semibold text-[var(--app-fg-muted)]">
              {t.p1.audioModalPartials}
            </span>
            <AppButton size="sm" variant="ghost" onClick={onAddPartial}>
              <Plus className="h-3 w-3" />
              {t.p1.audioAddPartial}
            </AppButton>
          </div>
          {(layer.partials ?? []).map((p, pIdx) => (
            <div key={pIdx} className="grid grid-cols-[1fr_1fr_1fr_auto] items-center gap-1">
              <NumberScrubberInput
                label="Hz"
                min={40}
                max={12000}
                step={10}
                value={p.freq}
                ariaLabel={t.p1.audioPartialFreq}
                onChange={(v) => onUpdatePartial(pIdx, { freq: v })}
              />
              <NumberScrubberInput
                label="G"
                min={0.05}
                max={1.5}
                step={0.05}
                value={p.gain ?? 0.5}
                ariaLabel={t.p1.audioPartialGain}
                onChange={(v) => onUpdatePartial(pIdx, { gain: v })}
              />
              <NumberScrubberInput
                label="Dec"
                unit="ms"
                min={5}
                max={2000}
                step={5}
                value={p.decayMs ?? 60}
                ariaLabel={t.p1.audioPartialDecay}
                onChange={(v) => onUpdatePartial(pIdx, { decayMs: v })}
              />
              <button
                type="button"
                aria-label={`${t.audio.deleteLayer} partial ${pIdx + 1}`}
                onClick={() => onRemovePartial(pIdx)}
                className="cursor-pointer rounded p-1 text-[var(--app-fg-muted)] hover:text-[var(--app-danger)]"
              >
                <Trash2 className="h-3 w-3" />
              </button>
            </div>
          ))}
        </div>
      ) : null}

      {layer.type === 'pluck' ? (
        <div className="grid grid-cols-3 gap-1.5">
          <NumberScrubberInput
            label="Hz"
            min={40}
            max={4000}
            step={5}
            value={layer.freq ?? 330}
            ariaLabel={t.p1.audioPartialFreq}
            onChange={(v) => onUpdate({ freq: v })}
          />
          <NumberScrubberInput
            label="Dmp"
            min={0.05}
            max={1}
            step={0.02}
            value={layer.damping ?? 0.5}
            ariaLabel={t.p1.audioPluckDamping}
            onChange={(v) => onUpdate({ damping: v })}
          />
          <NumberScrubberInput
            label="Brt"
            min={0.05}
            max={1}
            step={0.02}
            value={layer.brightness ?? 0.65}
            ariaLabel={t.p1.audioPluckBrightness}
            onChange={(v) => onUpdate({ brightness: v })}
          />
        </div>
      ) : null}

      {layer.type === 'sample' ? (
        <Input
          type="text"
          value={layer.source ?? ''}
          aria-label={t.audio.sampleSource}
          onChange={(e) => onUpdate({ source: e.target.value })}
          className="h-7 font-mono text-[11px]"
        />
      ) : null}

      <div className="space-y-1 border-t border-[var(--app-border)] pt-2">
        <span className="text-[10px] font-semibold text-[var(--app-fg-muted)]">
          {t.p1.audioEnvTitle}
        </span>
        <div className="grid grid-cols-4 gap-1">
          <NumberScrubberInput
            label="A"
            min={0}
            max={1000}
            step={1}
            value={layer.env?.attackMs ?? 2}
            ariaLabel={t.p1.audioAttackMs}
            onChange={(v) => onUpdate({ env: { ...layer.env, attackMs: v } })}
          />
          <NumberScrubberInput
            label="D"
            min={0}
            max={2000}
            step={5}
            value={layer.env?.decayMs ?? 60}
            ariaLabel={t.p1.audioDecayMs}
            onChange={(v) => onUpdate({ env: { ...layer.env, decayMs: v } })}
          />
          <NumberScrubberInput
            label="S"
            min={0}
            max={1}
            step={0.05}
            value={layer.env?.sustain ?? 0.35}
            ariaLabel={t.p1.audioSustain}
            onChange={(v) => onUpdate({ env: { ...layer.env, sustain: v } })}
          />
          <NumberScrubberInput
            label="R"
            min={0}
            max={2000}
            step={5}
            value={layer.env?.releaseMs ?? 40}
            ariaLabel={t.p1.audioReleaseMs}
            onChange={(v) => onUpdate({ env: { ...layer.env, releaseMs: v } })}
          />
        </div>
      </div>

      <div className="space-y-1 border-t border-[var(--app-border)] pt-2">
        <span className="text-[10px] font-semibold text-[var(--app-fg-muted)]">
          {t.p1.audioFilterTitle}
        </span>
        <div className="grid grid-cols-3 gap-1.5">
          <AppSelect
            layout="field"
            value={layer.filter?.type ?? 'none'}
            onValueChange={(v) => {
              if (v === 'none') {
                onUpdate({ filter: undefined })
              } else {
                onUpdate({
                  filter: {
                    type: v as AudioFilterSpec['type'],
                    freq: layer.filter?.freq ?? 1800,
                    q: layer.filter?.q ?? 0.8,
                  },
                })
              }
            }}
            ariaLabel={t.p1.audioFilterTitle}
            options={FILTER_TYPES.map((ft) => ({
              value: ft,
              label: ft === 'none' ? t.p1.audioFilterNone : ft,
            }))}
          />
          {layer.filter ? (
            <>
              <NumberScrubberInput
                label="Hz"
                min={40}
                max={18000}
                step={50}
                value={layer.filter.freq}
                ariaLabel={t.p1.audioFilterFreq}
                onChange={(v) => onUpdate({ filter: { ...layer.filter!, freq: v } })}
              />
              <NumberScrubberInput
                label="Q"
                min={0.1}
                max={12}
                step={0.1}
                value={layer.filter.q ?? 0.7}
                ariaLabel={t.p1.audioFilterQ}
                onChange={(v) => onUpdate({ filter: { ...layer.filter!, q: v } })}
              />
            </>
          ) : null}
        </div>
      </div>
    </div>
  )
}
