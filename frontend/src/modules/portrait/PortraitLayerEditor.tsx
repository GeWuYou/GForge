import { Sliders } from 'lucide-react'
import type { PortraitLayerSpec, PortraitSwayMode } from '@/api/client'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AppCheckbox } from '@/components/AppCheckbox'
import { AppSelect } from '@/components/AppSelect'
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
  onUpdateLayer: (patch: Partial<PortraitLayerSpec>) => void
}

function parseNum(raw: string, fallback = 0): number {
  const v = Number(raw)
  return Number.isFinite(v) ? v : fallback
}

export function PortraitLayerEditor({ layer, onUpdateLayer }: PortraitLayerEditorProps) {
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
          <label className="block space-y-1">
            <span className="text-[11px] text-[var(--app-fg-muted)]">{t.portrait.layerId}</span>
            <input
              type="text"
              aria-label={t.portrait.layerId}
              value={layer.id}
              onChange={(e) => onUpdateLayer({ id: e.target.value })}
              className="h-8 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] px-2 font-mono text-xs text-[var(--app-fg)]"
            />
          </label>

          <div className="grid grid-cols-2 gap-2">
            <div className="space-y-1">
              <span className="text-[11px] text-[var(--app-fg-muted)]">{t.portrait.layerKind}</span>
              <AppSelect
                value={layer.kind ?? 'part'}
                onValueChange={(v) => onUpdateLayer({ kind: v })}
                ariaLabel={t.portrait.layerKind}
                className="w-full"
                options={KINDS.map((k) => ({ value: k, label: t.portrait.kinds[k] }))}
              />
            </div>
            <div className="space-y-1">
              <span className="text-[11px] text-[var(--app-fg-muted)]">{t.portrait.layerRole}</span>
              <AppSelect
                value={layer.role ?? 'accessory'}
                onValueChange={(v) => onUpdateLayer({ role: v })}
                ariaLabel={t.portrait.layerRole}
                className="w-full"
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
              value={sway.mode}
              onValueChange={(v) => updateSway({ mode: v as PortraitSwayMode })}
              ariaLabel={t.portrait.swayMode}
              className="w-full"
              options={SWAY_MODES.map((m) => ({ value: m, label: t.portrait.swayModes[m] }))}
            />
            <div className="grid grid-cols-3 gap-2">
              <label className="space-y-0.5">
                <span className="text-[10px] text-[var(--app-fg-faint)]">
                  {t.portrait.amplitude}
                </span>
                <input
                  type="number"
                  step={0.002}
                  aria-label={t.portrait.amplitude}
                  value={sway.amplitude}
                  onChange={(e) => updateSway({ amplitude: parseNum(e.target.value, 0) })}
                  className="h-7 w-full rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-1.5 font-mono text-[11px] text-[var(--app-fg)]"
                />
              </label>
              <label className="space-y-0.5">
                <span className="text-[10px] text-[var(--app-fg-faint)]">
                  {t.portrait.waveFreq}
                </span>
                <input
                  type="number"
                  step={0.1}
                  aria-label={t.portrait.waveFreq}
                  value={sway.waveFreq}
                  onChange={(e) => updateSway({ waveFreq: parseNum(e.target.value, 1) })}
                  className="h-7 w-full rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-1.5 font-mono text-[11px] text-[var(--app-fg)]"
                />
              </label>
              <label className="space-y-0.5">
                <span className="text-[10px] text-[var(--app-fg-faint)]">
                  {t.portrait.periodMult}
                </span>
                <input
                  type="number"
                  step={1}
                  min={1}
                  aria-label={t.portrait.periodMult}
                  value={sway.periodMult ?? 1}
                  onChange={(e) =>
                    updateSway({ periodMult: Math.max(1, Math.round(parseNum(e.target.value, 1))) })
                  }
                  className="h-7 w-full rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-1.5 font-mono text-[11px] text-[var(--app-fg)]"
                />
              </label>
            </div>
          </div>

          {/* Motion */}
          <div className="space-y-2 border-t border-[var(--app-border)] pt-2.5">
            <div className="text-[11px] font-semibold text-[var(--app-fg)]">
              {t.portrait.motionTitle}
            </div>
            <div className="grid grid-cols-2 gap-2">
              <label className="space-y-0.5">
                <span className="text-[10px] text-[var(--app-fg-faint)]">
                  {t.portrait.pendulumDeg}
                </span>
                <input
                  type="number"
                  step={0.2}
                  aria-label={t.portrait.pendulumDeg}
                  value={motion.pendulumDeg}
                  onChange={(e) => updateMotion({ pendulumDeg: parseNum(e.target.value, 0) })}
                  className="h-7 w-full rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-1.5 font-mono text-[11px] text-[var(--app-fg)]"
                />
              </label>
              <label className="space-y-0.5">
                <span className="text-[10px] text-[var(--app-fg-faint)]">
                  {t.portrait.floatAmp}
                </span>
                <input
                  type="number"
                  step={0.002}
                  disabled={!motion.floatEnabled}
                  aria-label={t.portrait.floatAmp}
                  value={motion.floatAmp}
                  onChange={(e) => updateMotion({ floatAmp: parseNum(e.target.value, 0) })}
                  className="h-7 w-full rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-1.5 font-mono text-[11px] text-[var(--app-fg)] disabled:opacity-50"
                />
              </label>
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
              <div className="grid grid-cols-2 gap-2">
                <label className="space-y-0.5">
                  <span className="text-[10px] text-[var(--app-fg-faint)]">
                    {t.portrait.chestRx}
                  </span>
                  <input
                    type="number"
                    step={0.004}
                    value={layer.chestBounce.rx}
                    onChange={(e) => updateChest({ rx: parseNum(e.target.value, 0.036) })}
                    className="h-7 w-full rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-1.5 font-mono text-[11px] text-[var(--app-fg)]"
                  />
                </label>
                <label className="space-y-0.5">
                  <span className="text-[10px] text-[var(--app-fg-faint)]">
                    {t.portrait.chestRy}
                  </span>
                  <input
                    type="number"
                    step={0.004}
                    value={layer.chestBounce.ry}
                    onChange={(e) => updateChest({ ry: parseNum(e.target.value, 0.034) })}
                    className="h-7 w-full rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-1.5 font-mono text-[11px] text-[var(--app-fg)]"
                  />
                </label>
                <label className="space-y-0.5">
                  <span className="text-[10px] text-[var(--app-fg-faint)]">
                    {t.portrait.breathLift}
                  </span>
                  <input
                    type="number"
                    step={0.001}
                    value={layer.chestBounce.breathLift}
                    onChange={(e) => updateChest({ breathLift: parseNum(e.target.value, 0.004) })}
                    className="h-7 w-full rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-1.5 font-mono text-[11px] text-[var(--app-fg)]"
                  />
                </label>
                <label className="space-y-0.5">
                  <span className="text-[10px] text-[var(--app-fg-faint)]">
                    {t.portrait.breathSwell}
                  </span>
                  <input
                    type="number"
                    step={0.001}
                    value={layer.chestBounce.breathSwell}
                    onChange={(e) => updateChest({ breathSwell: parseNum(e.target.value, 0) })}
                    className="h-7 w-full rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-1.5 font-mono text-[11px] text-[var(--app-fg)]"
                  />
                </label>
              </div>
            ) : null}
          </div>

          {/* Underlap & Occlusion */}
          <div className="space-y-2 border-t border-[var(--app-border)] pt-2.5">
            <div className="text-[11px] font-semibold text-[var(--app-fg)]">
              {t.portrait.underlapTitle}
            </div>
            <label className="block space-y-0.5">
              <span className="text-[10px] text-[var(--app-fg-faint)]">
                {t.portrait.underlapPx}
              </span>
              <input
                type="number"
                step={2}
                min={0}
                aria-label={t.portrait.underlapPx}
                value={layer.underlapPx ?? 0}
                onChange={(e) =>
                  onUpdateLayer({ underlapPx: Math.max(0, parseNum(e.target.value, 0)) })
                }
                className="h-7 w-full rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-2 font-mono text-[11px] text-[var(--app-fg)]"
              />
            </label>
            <label className="block space-y-0.5">
              <span className="text-[10px] text-[var(--app-fg-faint)]">
                {t.portrait.occludedBy}
              </span>
              <input
                type="text"
                aria-label={t.portrait.occludedBy}
                value={(layer.occludedBy ?? []).join(', ')}
                placeholder={t.portrait.occludedByPlaceholder}
                onChange={(e) => {
                  const list = e.target.value
                    .split(',')
                    .map((s) => s.trim())
                    .filter(Boolean)
                  onUpdateLayer({ occludedBy: list.length > 0 ? list : undefined })
                }}
                className="h-7 w-full rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-2 font-mono text-[11px] text-[var(--app-fg)]"
              />
            </label>
          </div>
        </AppCardContent>
      </AppCard>
    </div>
  )
}
