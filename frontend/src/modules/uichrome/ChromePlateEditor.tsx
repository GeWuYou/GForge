import { Tooltip } from '@gewuyou/gkit-ui'
import { Link2, Sliders } from 'lucide-react'
import type {
  PaletteSummary,
  UiChromeMargins,
  UiChromePaletteRef,
  UiChromePlateKind,
  UiChromePlateSpec,
  UiChromePlateState,
  UiChromeSpec,
} from '@/api/client'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AppCheckbox } from '@/components/AppCheckbox'
import { AppSelect } from '@/components/AppSelect'
import { AppSlider } from '@/components/AppSlider'
import { useI18n } from '@/locales'

const PLATE_KINDS: readonly UiChromePlateKind[] = [
  'panel_recessed',
  'panel_elevated',
  'button',
  'tab',
  'card',
  'slot',
]

const ALL_STATES: readonly UiChromePlateState[] = ['normal', 'hover', 'pressed', 'disabled']
const CUSTOM_SENTINEL = '__custom__'

export interface ChromePlateEditorProps {
  spec: UiChromeSpec
  plate: UiChromePlateSpec
  resolvedRamp: readonly string[]
  palettes: readonly PaletteSummary[]
  linkedBiomes: readonly { id: string; name: string }[]
  onUpdatePaletteRef: (ref: UiChromePaletteRef | undefined) => void
  onUpdateBackdropHex: (hex: string) => void
  onUpdatePlate: (patch: Partial<UiChromePlateSpec>) => void
}

function clampInt(raw: string, fallback: number, min: number, max: number): number {
  const n = Number.parseInt(raw, 10)
  if (!Number.isFinite(n)) return fallback
  return Math.max(min, Math.min(max, n))
}

export function ChromePlateEditor({
  spec,
  plate,
  resolvedRamp,
  palettes,
  linkedBiomes,
  onUpdatePaletteRef,
  onUpdateBackdropHex,
  onUpdatePlate,
}: ChromePlateEditorProps) {
  const { t } = useI18n()

  const rampSwatches = resolvedRamp.length > 0 ? resolvedRamp : spec.rampHex
  const currentPaletteId = spec.paletteRef?.paletteId ?? CUSTOM_SENTINEL
  const currentBiomeId = spec.paletteRef?.biomeId ?? linkedBiomes[0]?.id ?? ''

  const handlePaletteSelect = (val: string) => {
    if (val === CUSTOM_SENTINEL) {
      onUpdatePaletteRef(undefined)
      return
    }
    onUpdatePaletteRef({
      paletteId: val,
      biomeId:
        val === spec.paletteRef?.paletteId && spec.paletteRef.biomeId
          ? spec.paletteRef.biomeId
          : (linkedBiomes[0]?.id ?? 'default'),
    })
  }

  const updateMarginField = (
    field: 'margins' | 'contentMargins',
    side: keyof UiChromeMargins,
    raw: string,
  ) => {
    const nextVal = clampInt(raw, plate[field][side], 0, 256)
    onUpdatePlate({
      [field]: {
        ...plate[field],
        [side]: nextVal,
      },
    })
  }

  const toggleState = (state: UiChromePlateState) => {
    const has = plate.states.includes(state)
    const next = has ? plate.states.filter((s) => s !== state) : [...plate.states, state]
    onUpdatePlate({ states: next.length > 0 ? next : ['normal'] })
  }

  return (
    <div className="space-y-4">
      {/* Palette / Biome Linkage */}
      <AppCard>
        <AppCardHeader>
          <div className="flex items-center gap-2">
            <Link2 className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle>{t.uiChrome.paletteLinkTitle}</AppCardTitle>
          </div>
        </AppCardHeader>
        <AppCardContent className="space-y-3">
          <AppSelect
            layout="field"
            value={currentPaletteId}
            onValueChange={handlePaletteSelect}
            ariaLabel={t.uiChrome.paletteLinkTitle}
            options={[
              { value: CUSTOM_SENTINEL, label: t.uiChrome.customRamp },
              ...palettes.map((p) => ({ value: p.id, label: p.name, hint: p.id })),
            ]}
          />

          {spec.paletteRef && linkedBiomes.length > 0 ? (
            <AppSelect
              layout="field"
              value={currentBiomeId}
              onValueChange={(biomeId) =>
                onUpdatePaletteRef({ paletteId: spec.paletteRef!.paletteId, biomeId })
              }
              ariaLabel={t.palette.biomesTitle}
              options={linkedBiomes.map((b) => ({ value: b.id, label: b.name, hint: b.id }))}
            />
          ) : null}

          <div className="space-y-1.5">
            <div className="flex items-center justify-between text-[11px] font-medium text-[var(--app-fg-muted)]">
              <span>{t.uiChrome.linkedRamp}</span>
              <span className="font-mono">{rampSwatches.length}</span>
            </div>
            <div className="grid grid-cols-7 gap-1">
              {rampSwatches.slice(0, 7).map((hex, idx) => (
                <div key={`${idx}-${hex}`} className="space-y-0.5 text-center">
                  <Tooltip content={hex}>
                    <div
                      className="h-6 rounded border border-[var(--app-border)]"
                      style={{ backgroundColor: hex }}
                    />
                  </Tooltip>
                  <span className="block truncate font-mono text-[9px] text-[var(--app-fg-faint)]">
                    {hex}
                  </span>
                </div>
              ))}
            </div>
          </div>

          <div className="space-y-1">
            <label
              htmlFor="chrome-backdrop-hex"
              className="text-xs font-medium text-[var(--app-fg-muted)]"
            >
              {t.uiChrome.backdropHexLabel}
            </label>
            <div className="flex items-center gap-2">
              <span
                className="h-7 w-7 shrink-0 rounded border border-[var(--app-border)]"
                style={{ backgroundColor: spec.backdropHex }}
              />
              <input
                id="chrome-backdrop-hex"
                type="text"
                value={spec.backdropHex}
                onChange={(e) => onUpdateBackdropHex(e.target.value)}
                className="h-8 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] px-2.5 font-mono text-xs text-[var(--app-fg)]"
              />
            </div>
          </div>
        </AppCardContent>
      </AppCard>

      {/* Active Plate Properties */}
      <AppCard>
        <AppCardHeader>
          <div className="flex items-center gap-2">
            <Sliders className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle>{t.uiChrome.platePropsTitle}</AppCardTitle>
          </div>
        </AppCardHeader>
        <AppCardContent className="space-y-3">
          <div className="space-y-1">
            <label
              htmlFor="chrome-plate-name"
              className="text-xs font-medium text-[var(--app-fg-muted)]"
            >
              {t.uiChrome.plateName}
            </label>
            <input
              id="chrome-plate-name"
              type="text"
              value={plate.name}
              onChange={(e) => onUpdatePlate({ name: e.target.value })}
              className="h-8 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] px-2.5 text-xs text-[var(--app-fg)]"
            />
          </div>

          <div className="space-y-1">
            <span className="text-xs font-medium text-[var(--app-fg-muted)]">
              {t.uiChrome.plateKind}
            </span>
            <AppSelect
              layout="field"
              value={plate.kind}
              onValueChange={(val) => onUpdatePlate({ kind: val as UiChromePlateKind })}
              ariaLabel={t.uiChrome.plateKind}
              options={PLATE_KINDS.map((k) => ({ value: k, label: t.uiChrome.kinds[k] }))}
            />
          </div>

          <div className="grid grid-cols-2 gap-2">
            <div className="space-y-1">
              <label
                htmlFor="chrome-plate-w"
                className="text-[11px] font-medium text-[var(--app-fg-muted)]"
              >
                {t.uiChrome.width}
              </label>
              <input
                id="chrome-plate-w"
                type="number"
                min={16}
                max={512}
                value={plate.width}
                onChange={(e) =>
                  onUpdatePlate({ width: clampInt(e.target.value, plate.width, 16, 512) })
                }
                className="h-8 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] px-2 font-mono text-xs text-[var(--app-fg)]"
              />
            </div>
            <div className="space-y-1">
              <label
                htmlFor="chrome-plate-h"
                className="text-[11px] font-medium text-[var(--app-fg-muted)]"
              >
                {t.uiChrome.height}
              </label>
              <input
                id="chrome-plate-h"
                type="number"
                min={16}
                max={512}
                value={plate.height}
                onChange={(e) =>
                  onUpdatePlate({ height: clampInt(e.target.value, plate.height, 16, 512) })
                }
                className="h-8 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] px-2 font-mono text-xs text-[var(--app-fg)]"
              />
            </div>
          </div>

          {/* 9-Slice Margins */}
          <div className="space-y-1">
            <span className="text-[11px] font-medium text-[var(--app-fg-muted)]">
              {t.uiChrome.marginsTitle}
            </span>
            <div className="grid grid-cols-4 gap-1.5">
              {(['left', 'top', 'right', 'bottom'] as const).map((side) => (
                <input
                  key={`m-${side}`}
                  type="number"
                  min={0}
                  max={256}
                  aria-label={`margin-${side}`}
                  value={plate.margins[side]}
                  onChange={(e) => updateMarginField('margins', side, e.target.value)}
                  className="h-8 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] px-1.5 text-center font-mono text-xs text-[var(--app-fg)]"
                />
              ))}
            </div>
          </div>

          {/* Content Margins */}
          <div className="space-y-1">
            <span className="text-[11px] font-medium text-[var(--app-fg-muted)]">
              {t.uiChrome.contentMarginsTitle}
            </span>
            <div className="grid grid-cols-4 gap-1.5">
              {(['left', 'top', 'right', 'bottom'] as const).map((side) => (
                <input
                  key={`cm-${side}`}
                  type="number"
                  min={0}
                  max={256}
                  aria-label={`content-margin-${side}`}
                  value={plate.contentMargins[side]}
                  onChange={(e) => updateMarginField('contentMargins', side, e.target.value)}
                  className="h-8 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] px-1.5 text-center font-mono text-xs text-[var(--app-fg)]"
                />
              ))}
            </div>
          </div>

          {/* Chamfer, Bevel, Grain */}
          <div className="space-y-2.5 pt-1">
            <div className="space-y-1">
              <div className="flex justify-between text-xs">
                <span className="text-[var(--app-fg-muted)]">{t.uiChrome.cornerChamfer}</span>
                <span className="font-mono">{plate.cornerChamfer}px</span>
              </div>
              <AppSlider
                value={plate.cornerChamfer}
                min={0}
                max={32}
                step={1}
                ariaLabel={t.uiChrome.cornerChamfer}
                onValueChange={(v) => onUpdatePlate({ cornerChamfer: v })}
              />
            </div>

            <div className="space-y-1">
              <div className="flex justify-between text-xs">
                <span className="text-[var(--app-fg-muted)]">{t.uiChrome.bevelWidth}</span>
                <span className="font-mono">{plate.bevelWidth}px</span>
              </div>
              <AppSlider
                value={plate.bevelWidth}
                min={0}
                max={12}
                step={1}
                ariaLabel={t.uiChrome.bevelWidth}
                onValueChange={(v) => onUpdatePlate({ bevelWidth: v })}
              />
            </div>

            <div className="space-y-1">
              <div className="flex justify-between text-xs">
                <span className="text-[var(--app-fg-muted)]">{t.uiChrome.grainStrength}</span>
                <span className="font-mono">{plate.grainStrength.toFixed(2)}</span>
              </div>
              <AppSlider
                value={plate.grainStrength}
                min={0}
                max={0.5}
                step={0.01}
                ariaLabel={t.uiChrome.grainStrength}
                onValueChange={(v) => onUpdatePlate({ grainStrength: v })}
              />
            </div>
          </div>

          {/* States */}
          <div className="space-y-1.5 border-t border-[var(--app-border)] pt-2.5">
            <span className="text-xs font-medium text-[var(--app-fg-muted)]">
              {t.uiChrome.statesTitle}
            </span>
            <div className="grid grid-cols-2 gap-1.5">
              {ALL_STATES.map((state) => (
                <label
                  key={state}
                  className="flex cursor-pointer items-center gap-2 text-xs text-[var(--app-fg)]"
                >
                  <AppCheckbox
                    checked={plate.states.includes(state)}
                    onCheckedChange={() => toggleState(state)}
                    ariaLabel={t.uiChrome.states[state]}
                  />
                  <span>{t.uiChrome.states[state]}</span>
                </label>
              ))}
            </div>
          </div>
        </AppCardContent>
      </AppCard>
    </div>
  )
}
