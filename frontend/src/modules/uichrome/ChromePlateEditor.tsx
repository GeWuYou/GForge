import {
  AppCheckbox,
  AppSelect,
  AppSlider,
  Input,
  NumberScrubberInput,
  Tooltip,
} from '@gewuyou/gkit-ui'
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

const MARGIN_LABELS: Record<keyof UiChromeMargins, string> = {
  left: 'L',
  top: 'T',
  right: 'R',
  bottom: 'B',
}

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
  const validBiomeId =
    spec.paletteRef?.biomeId && linkedBiomes.some((b) => b.id === spec.paletteRef?.biomeId)
      ? spec.paletteRef.biomeId
      : (linkedBiomes[0]?.id ?? '')

  const handlePaletteSelect = (val: string) => {
    if (val === CUSTOM_SENTINEL) {
      onUpdatePaletteRef(undefined)
      return
    }
    onUpdatePaletteRef({
      paletteId: val,
      // Clear stale biomeId when switching to a different palette; parent reconciles once loaded.
      biomeId: val === spec.paletteRef?.paletteId ? (spec.paletteRef.biomeId ?? '') : '',
    })
  }

  const updateMarginField = (
    field: 'margins' | 'contentMargins',
    side: keyof UiChromeMargins,
    val: number,
  ) => {
    const nextVal = Math.max(0, Math.min(256, Math.round(val)))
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
              value={validBiomeId}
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
              <Input
                id="chrome-backdrop-hex"
                type="text"
                value={spec.backdropHex}
                onChange={(e) => onUpdateBackdropHex(e.target.value)}
                className="h-8 font-mono text-xs"
              />
            </div>
          </div>
        </AppCardContent>
      </AppCard>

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
            <Input
              id="chrome-plate-name"
              type="text"
              value={plate.name}
              onChange={(e) => onUpdatePlate({ name: e.target.value })}
              className="h-8 text-xs"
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
            <NumberScrubberInput
              label="W"
              unit="px"
              min={16}
              max={512}
              step={2}
              value={plate.width}
              ariaLabel={t.uiChrome.width}
              onChange={(v) => onUpdatePlate({ width: Math.max(16, Math.min(512, Math.round(v))) })}
            />
            <NumberScrubberInput
              label="H"
              unit="px"
              min={16}
              max={512}
              step={2}
              value={plate.height}
              ariaLabel={t.uiChrome.height}
              onChange={(v) =>
                onUpdatePlate({ height: Math.max(16, Math.min(512, Math.round(v))) })
              }
            />
          </div>

          {/* 9-Slice Margins (L/T/R/B NumberScrubberInput) */}
          <div className="space-y-1">
            <span className="text-[11px] font-medium text-[var(--app-fg-muted)]">
              {t.uiChrome.marginsTitle}
            </span>
            <div className="grid grid-cols-2 gap-1.5">
              {(['left', 'top', 'right', 'bottom'] as const).map((side) => (
                <NumberScrubberInput
                  key={`m-${side}`}
                  label={MARGIN_LABELS[side]}
                  unit="px"
                  min={0}
                  max={256}
                  step={1}
                  ariaLabel={`margin-${side}`}
                  value={plate.margins[side]}
                  onChange={(v) => updateMarginField('margins', side, v)}
                />
              ))}
            </div>
          </div>

          {/* Content Margins (L/T/R/B NumberScrubberInput) */}
          <div className="space-y-1">
            <span className="text-[11px] font-medium text-[var(--app-fg-muted)]">
              {t.uiChrome.contentMarginsTitle}
            </span>
            <div className="grid grid-cols-2 gap-1.5">
              {(['left', 'top', 'right', 'bottom'] as const).map((side) => (
                <NumberScrubberInput
                  key={`cm-${side}`}
                  label={MARGIN_LABELS[side]}
                  unit="px"
                  min={0}
                  max={256}
                  step={1}
                  ariaLabel={`content-margin-${side}`}
                  value={plate.contentMargins[side]}
                  onChange={(v) => updateMarginField('contentMargins', side, v)}
                />
              ))}
            </div>
          </div>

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
