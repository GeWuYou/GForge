import { AppCheckbox, AppSelect, Input, NumberScrubberInput } from '@gewuyou/gkit-ui'
import { Layers, Plus, Sliders } from 'lucide-react'
import type {
  AudioCueCategory,
  AudioCueSpec,
  AudioLayerSpec,
  AudioLayerType,
  AudioModalPartial,
} from '@/api/client'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { useI18n } from '@/locales'
import { AudioLayerCard } from './AudioLayerCard'
import { buildNewAudioLayer } from './preview/audioDefaults'

const CATEGORIES: readonly AudioCueCategory[] = [
  'ui',
  'impact',
  'skill',
  'explosion',
  'loop',
  'ambient',
]

export interface AudioCueEditorProps {
  cue: AudioCueSpec
  onUpdateCue: (patch: Partial<AudioCueSpec>) => void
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
      env: prev?.env ?? base.env,
      filter: prev?.filter ?? base.filter,
    }
    onUpdateCue({ layers: cue.layers.map((layer, i) => (i === index ? merged : layer)) })
  }

  const updateModalPartial = (
    layerIdx: number,
    partialIdx: number,
    patch: Partial<AudioModalPartial>,
  ) => {
    const layer = cue.layers[layerIdx]
    const partials = [...(layer?.partials ?? [])]
    if (!partials[partialIdx]) return
    partials[partialIdx] = { ...partials[partialIdx]!, ...patch }
    updateLayer(layerIdx, { partials })
  }

  const addModalPartial = (layerIdx: number) => {
    const layer = cue.layers[layerIdx]
    const partials = [...(layer?.partials ?? [])]
    partials.push({ freq: 520 + partials.length * 190, gain: 0.45, decayMs: 55, dropHz: 30 })
    updateLayer(layerIdx, { partials })
  }

  const removeModalPartial = (layerIdx: number, partialIdx: number) => {
    const layer = cue.layers[layerIdx]
    const partials = (layer?.partials ?? []).filter((_, i) => i !== partialIdx)
    updateLayer(layerIdx, { partials })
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
            <div className="space-y-1">
              <span className="text-[11px] text-[var(--app-fg-muted)]">{t.audio.cueId}</span>
              <Input
                type="text"
                aria-label={t.audio.cueId}
                value={cue.id}
                onChange={(e) => onUpdateCue({ id: e.target.value })}
                className="h-8 font-mono text-xs"
              />
            </div>
            <div className="space-y-1">
              <span className="text-[11px] text-[var(--app-fg-muted)]">{t.audio.category}</span>
              <AppSelect
                layout="field"
                value={cue.category}
                onValueChange={(v) => onUpdateCue({ category: v as AudioCueCategory })}
                ariaLabel={t.audio.category}
                options={CATEGORIES.map((c) => ({ value: c, label: t.audio.categories[c] }))}
              />
            </div>
          </div>

          <div className="grid grid-cols-2 gap-2">
            <NumberScrubberInput
              label="Dur"
              unit="ms"
              min={20}
              max={15000}
              step={10}
              value={cue.durationMs}
              ariaLabel={t.audio.durationMs}
              onChange={(v) => onUpdateCue({ durationMs: Math.max(20, Math.round(v)) })}
            />
            <NumberScrubberInput
              label="Var"
              min={1}
              max={8}
              step={1}
              value={cue.variants ?? 1}
              ariaLabel={t.audio.variantsCount}
              onChange={(v) => onUpdateCue({ variants: Math.min(8, Math.max(1, Math.round(v))) })}
            />
          </div>

          <div className="grid grid-cols-2 gap-2">
            <div className="space-y-1">
              <span className="text-[11px] text-[var(--app-fg-muted)]">{t.audio.bus}</span>
              <Input
                type="text"
                aria-label={t.audio.bus}
                value={cue.bus ?? 'SFX'}
                onChange={(e) => onUpdateCue({ bus: e.target.value })}
                className="h-8 font-mono text-xs"
              />
            </div>
            <div className="space-y-1">
              <span className="text-[11px] text-[var(--app-fg-muted)]">{t.audio.voiceGroup}</span>
              <Input
                type="text"
                aria-label={t.audio.voiceGroup}
                value={cue.voiceGroup ?? 'Combat'}
                onChange={(e) => onUpdateCue({ voiceGroup: e.target.value })}
                className="h-8 font-mono text-xs"
              />
            </div>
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
          <AppButton
            size="sm"
            variant="secondary"
            onClick={() => onUpdateCue({ layers: [...cue.layers, buildNewAudioLayer('osc')] })}
          >
            <Plus className="h-3.5 w-3.5" />
            {t.audio.addLayer}
          </AppButton>
        </AppCardHeader>
        <AppCardContent className="space-y-3 text-xs">
          {cue.layers.map((layer, idx) => (
            <AudioLayerCard
              key={`${cue.id}-layer-${idx}`}
              layer={layer}
              index={idx}
              cueDurationMs={cue.durationMs}
              canDelete={cue.layers.length > 1}
              onChangeType={(nextType) => changeLayerType(idx, nextType)}
              onUpdate={(patch) => updateLayer(idx, patch)}
              onDelete={() => onUpdateCue({ layers: cue.layers.filter((_, i) => i !== idx) })}
              onUpdatePartial={(pIdx, patch) => updateModalPartial(idx, pIdx, patch)}
              onAddPartial={() => addModalPartial(idx)}
              onRemovePartial={(pIdx) => removeModalPartial(idx, pIdx)}
            />
          ))}
        </AppCardContent>
      </AppCard>
    </div>
  )
}
