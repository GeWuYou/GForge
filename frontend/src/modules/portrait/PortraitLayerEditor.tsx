import { AppCheckbox, AppSelect, AppTagInput, Input, NumberScrubberInput } from '@gewuyou/gkit-ui'
import { Sliders } from 'lucide-react'
import type { PortraitLayerSpec, PortraitSwayMode } from '@/api/client'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { useI18n } from '@/locales'

const KINDS = ['background', 'part', 'blink'] as const
const ROLES = [
  'background',
  'body',
  'head',
  'blink',
  'hair_back',
  'hair_front',
  'accessory',
  'weapon',
] as const
const SWAY_MODES: readonly PortraitSwayMode[] = ['rigid', 'linear', 'strand_flow', 'spline_flow']

export interface PortraitLayerEditorProps {
  layer: PortraitLayerSpec
  siblingLayerIds?: readonly string[]
  onUpdateLayer: (patch: Partial<PortraitLayerSpec>) => void
}

export function PortraitLayerEditor({
  layer,
  siblingLayerIds = [],
  onUpdateLayer,
}: PortraitLayerEditorProps) {
  const { t } = useI18n()

  const sway = layer.sway ?? {
    mode: 'rigid' as PortraitSwayMode,
    amplitude: 0,
    waveFreq: 1,
    periodMult: 1,
    phaseOffset: 0,
    directionDeg: 0,
    irregularity: 0,
    strandSpread: 1,
  }

  const motion = layer.motion ?? {
    pendulumDeg: 0,
    periodMult: 1,
    phaseOffset: 0,
    floatEnabled: false,
    floatAmp: 0,
  }

  const updateSway = (patch: Partial<typeof sway>) => {
    onUpdateLayer({ sway: { ...sway, ...patch } })
  }

  const updateMotion = (patch: Partial<typeof motion>) => {
    onUpdateLayer({ motion: { ...motion, ...patch } })
  }

  const toggleChestBounce = (enabled: boolean) => {
    if (!enabled) {
      onUpdateLayer({ chestBounce: undefined })
      return
    }
    onUpdateLayer({
      chestBounce: {
        cx: 0.5,
        cy: 0.52,
        rx: 0.036,
        ry: 0.034,
        breathLift: 0.004,
        jiggleAmp: 0.001,
        breathSwell: 0,
        periodMult: 1,
        phaseOffset: 0,
      },
    })
  }

  const updateChest = (patch: Partial<NonNullable<PortraitLayerSpec['chestBounce']>>) => {
    if (!layer.chestBounce) return
    onUpdateLayer({ chestBounce: { ...layer.chestBounce, ...patch } })
  }

  return (
    <div className="space-y-4">
      <AppCard>
        <AppCardHeader>
          <div className="flex items-center gap-2">
            <Sliders className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle>{t.portrait.layerPropsTitle}</AppCardTitle>
          </div>
        </AppCardHeader>
        <AppCardContent className="space-y-3 text-xs">
          <div className="space-y-1">
            <span className="text-[11px] text-[var(--app-fg-muted)]">{t.portrait.layerId}</span>
            <Input
              type="text"
              aria-label={t.portrait.layerId}
              value={layer.id}
              onChange={(e) => onUpdateLayer({ id: e.target.value })}
              className="h-8 font-mono text-xs"
            />
          </div>

          <div className="grid grid-cols-2 gap-2">
            <div className="space-y-1">
              <span className="text-[11px] text-[var(--app-fg-muted)]">{t.portrait.layerKind}</span>
              <AppSelect
                layout="field"
                value={layer.kind ?? 'part'}
                onValueChange={(v) => onUpdateLayer({ kind: v })}
                ariaLabel={t.portrait.layerKind}
                options={KINDS.map((k) => ({ value: k, label: t.portrait.kinds[k] }))}
              />
            </div>
            <div className="space-y-1">
              <span className="text-[11px] text-[var(--app-fg-muted)]">{t.portrait.layerRole}</span>
              <AppSelect
                layout="field"
                value={layer.role ?? 'accessory'}
                onValueChange={(v) => onUpdateLayer({ role: v })}
                ariaLabel={t.portrait.layerRole}
                options={ROLES.map((r) => ({ value: r, label: t.portrait.roles[r] }))}
              />
            </div>
          </div>

          {/* Sway Field */}
          <div className="space-y-2 border-t border-[var(--app-border)] pt-2.5">
            <div className="text-[11px] font-semibold text-[var(--app-fg)]">
              {t.portrait.swayTitle}
            </div>
            <AppSelect
              layout="field"
              value={sway.mode}
              onValueChange={(v) => updateSway({ mode: v as PortraitSwayMode })}
              ariaLabel={t.portrait.swayMode}
              options={SWAY_MODES.map((m) => ({ value: m, label: t.portrait.swayModes[m] }))}
            />
            <div className="grid grid-cols-3 gap-1.5">
              <NumberScrubberInput
                label="Amp"
                step={0.002}
                min={0}
                max={0.2}
                precision={3}
                ariaLabel={t.portrait.amplitude}
                value={sway.amplitude}
                onChange={(v) => updateSway({ amplitude: v })}
              />
              <NumberScrubberInput
                label="Freq"
                step={0.1}
                min={0.1}
                max={12}
                ariaLabel={t.portrait.waveFreq}
                value={sway.waveFreq}
                onChange={(v) => updateSway({ waveFreq: v })}
              />
              <NumberScrubberInput
                label="Per"
                step={1}
                min={1}
                max={8}
                ariaLabel={t.portrait.periodMult}
                value={sway.periodMult ?? 1}
                onChange={(v) => updateSway({ periodMult: Math.max(1, Math.round(v)) })}
              />
            </div>
          </div>

          {/* Motion */}
          <div className="space-y-2 border-t border-[var(--app-border)] pt-2.5">
            <div className="text-[11px] font-semibold text-[var(--app-fg)]">
              {t.portrait.motionTitle}
            </div>
            <div className="grid grid-cols-2 gap-1.5">
              <NumberScrubberInput
                label="Deg"
                step={0.2}
                min={-30}
                max={30}
                ariaLabel={t.portrait.pendulumDeg}
                value={motion.pendulumDeg}
                onChange={(v) => updateMotion({ pendulumDeg: v })}
              />
              <NumberScrubberInput
                label="Flt"
                step={0.002}
                min={0}
                max={0.1}
                precision={3}
                disabled={!motion.floatEnabled}
                ariaLabel={t.portrait.floatAmp}
                value={motion.floatAmp}
                onChange={(v) => updateMotion({ floatAmp: v })}
              />
            </div>
            <label className="flex cursor-pointer items-center gap-2 text-xs text-[var(--app-fg)]">
              <AppCheckbox
                checked={motion.floatEnabled}
                onCheckedChange={(checked) => updateMotion({ floatEnabled: checked })}
                ariaLabel={t.portrait.floatEnabled}
              />
              <span>{t.portrait.floatEnabled}</span>
            </label>
          </div>

          {/* Chest Bounce */}
          <div className="space-y-2 border-t border-[var(--app-border)] pt-2.5">
            <label className="flex cursor-pointer items-center gap-2 text-[11px] font-semibold text-[var(--app-fg)]">
              <AppCheckbox
                checked={Boolean(layer.chestBounce)}
                onCheckedChange={toggleChestBounce}
                ariaLabel={t.portrait.chestEnabled}
              />
              <span>{t.portrait.chestTitle}</span>
            </label>
            {layer.chestBounce ? (
              <div className="grid grid-cols-2 gap-1.5">
                <NumberScrubberInput
                  label="Rx"
                  step={0.004}
                  precision={3}
                  ariaLabel={t.portrait.chestRx}
                  value={layer.chestBounce.rx}
                  onChange={(v) => updateChest({ rx: v })}
                />
                <NumberScrubberInput
                  label="Ry"
                  step={0.004}
                  precision={3}
                  ariaLabel={t.portrait.chestRy}
                  value={layer.chestBounce.ry}
                  onChange={(v) => updateChest({ ry: v })}
                />
                <NumberScrubberInput
                  label="Lift"
                  step={0.001}
                  precision={3}
                  ariaLabel={t.portrait.breathLift}
                  value={layer.chestBounce.breathLift}
                  onChange={(v) => updateChest({ breathLift: v })}
                />
                <NumberScrubberInput
                  label="Swl"
                  step={0.001}
                  precision={3}
                  ariaLabel={t.portrait.breathSwell}
                  value={layer.chestBounce.breathSwell}
                  onChange={(v) => updateChest({ breathSwell: v })}
                />
              </div>
            ) : null}
          </div>

          {/* Underlap & Occlusion */}
          <div className="space-y-2 border-t border-[var(--app-border)] pt-2.5">
            <div className="text-[11px] font-semibold text-[var(--app-fg)]">
              {t.portrait.underlapTitle}
            </div>
            <NumberScrubberInput
              label="Pad"
              unit="px"
              step={2}
              min={0}
              max={128}
              ariaLabel={t.portrait.underlapPx}
              value={layer.underlapPx ?? 0}
              onChange={(v) => onUpdateLayer({ underlapPx: Math.max(0, Math.round(v)) })}
            />
            <div className="space-y-1">
              <span className="block text-[10px] text-[var(--app-fg-faint)]">
                {t.portrait.occludedBy}
              </span>
              <AppTagInput
                label={t.portrait.occludedBy}
                value={layer.occludedBy ?? []}
                placeholder={t.portrait.occludedByPlaceholder}
                suggestions={siblingLayerIds.filter((id) => id !== layer.id)}
                onChange={(list) =>
                  onUpdateLayer({ occludedBy: list.length > 0 ? list : undefined })
                }
              />
            </div>
          </div>
        </AppCardContent>
      </AppCard>
    </div>
  )
}
