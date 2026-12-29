import { useMemo, useState } from 'react'
import { Tooltip } from '@gewuyou/gkit-ui'
import type { AnchorRole, BiomeSpec, OklchAnchor } from '@/api/client'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AppSelect } from '@gewuyou/gkit-ui'
import { AppSlider } from '@gewuyou/gkit-ui'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'
import { ANCHOR_ROLES, synthesizeBiomeRamps } from './preview/colorMath'

export interface AnchorControlsProps {
  biome: BiomeSpec
  onAnchorChange: (role: AnchorRole, next: OklchAnchor) => void
}

const RAMP_STOP_OPTIONS = [
  { value: '3', label: '3 stops' },
  { value: '5', label: '5 stops' },
  { value: '7', label: '7 stops' },
  { value: '9', label: '9 stops' },
] as const

export function AnchorControls({ biome, onAnchorChange }: AnchorControlsProps) {
  const { t } = useI18n()
  const [activeRole, setActiveRole] = useState<AnchorRole>('ground')

  const ramps = useMemo(() => synthesizeBiomeRamps(biome), [biome])
  const currentAnchor = biome.anchors[activeRole]
  const currentRamp = ramps[activeRole]

  const updateField = <K extends keyof OklchAnchor>(key: K, value: OklchAnchor[K]) => {
    onAnchorChange(activeRole, {
      ...currentAnchor,
      [key]: value,
    })
  }

  return (
    <AppCard>
      <AppCardHeader>
        <AppCardTitle>{t.palette.anchorsTitle}</AppCardTitle>
      </AppCardHeader>
      <AppCardContent className="space-y-4">
        {/* All 7 semantic anchors with live synthesized ramp strips */}
        <div className="space-y-1.5">
          {ANCHOR_ROLES.map((role) => {
            const roleRamp = ramps[role]
            const isSelected = role === activeRole
            return (
              <button
                key={role}
                type="button"
                data-action-layout="block"
                onClick={() => setActiveRole(role)}
                className={cn(
                  'flex w-full cursor-pointer items-center justify-between gap-2 rounded-[var(--app-radius-control)] border px-2.5 py-1.5 text-left transition-colors',
                  isSelected
                    ? 'border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                    : 'border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[var(--app-fg)] hover:bg-[var(--app-surface-hover)]',
                )}
              >
                <span className="min-w-0 flex-1 truncate text-xs font-medium">
                  {t.palette.anchorNames[role]}
                </span>
                <span className="flex h-4 w-20 shrink-0 overflow-hidden rounded-xs border border-[var(--app-border)] sm:w-24">
                  {roleRamp.map((stop) => (
                    <Tooltip key={stop.index} content={stop.hex}>
                      <span className="block h-full flex-1" style={{ backgroundColor: stop.hex }} />
                    </Tooltip>
                  ))}
                </span>
              </button>
            )
          })}
        </div>

        {/* Active Anchor Sliders */}
        <div className="space-y-3 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3">
          <div className="flex items-center justify-between gap-2">
            <span className="text-xs font-semibold text-[var(--app-fg)]">
              {t.palette.anchorNames[activeRole]}
            </span>
            <div className="flex items-center gap-2">
              <span className="text-[11px] text-[var(--app-fg-muted)]">
                {t.palette.anchorStops}
              </span>
              <AppSelect
                layout="inline"
                value={String(currentAnchor.rampStops)}
                onValueChange={(val) => {
                  const n = Number(val)
                  if (n === 3 || n === 5 || n === 7 || n === 9) {
                    updateField('rampStops', n)
                  }
                }}
                ariaLabel={t.palette.anchorStops}
                className="h-7 w-24 text-xs"
                options={RAMP_STOP_OPTIONS}
              />
            </div>
          </div>

          <div className="space-y-1">
            <div className="flex items-center justify-between text-xs">
              <span className="text-[var(--app-fg-muted)]">{t.palette.anchorLightness}</span>
              <span className="font-mono text-[var(--app-fg)]">{currentAnchor.l.toFixed(3)}</span>
            </div>
            <AppSlider
              value={currentAnchor.l}
              min={0.05}
              max={0.98}
              step={0.005}
              ariaLabel={`${t.palette.anchorNames[activeRole]} ${t.palette.anchorLightness}`}
              onValueChange={(val) => updateField('l', Number(val.toFixed(3)))}
            />
          </div>

          <div className="space-y-1">
            <div className="flex items-center justify-between text-xs">
              <span className="text-[var(--app-fg-muted)]">{t.palette.anchorChroma}</span>
              <span className="font-mono text-[var(--app-fg)]">{currentAnchor.c.toFixed(3)}</span>
            </div>
            <AppSlider
              value={currentAnchor.c}
              min={0}
              max={0.35}
              step={0.005}
              ariaLabel={`${t.palette.anchorNames[activeRole]} ${t.palette.anchorChroma}`}
              onValueChange={(val) => updateField('c', Number(val.toFixed(3)))}
            />
          </div>

          <div className="space-y-1">
            <div className="flex items-center justify-between text-xs">
              <span className="text-[var(--app-fg-muted)]">{t.palette.anchorHue}</span>
              <span className="font-mono text-[var(--app-fg)]">{Math.round(currentAnchor.h)}°</span>
            </div>
            <AppSlider
              value={currentAnchor.h}
              min={0}
              max={360}
              step={1}
              ariaLabel={`${t.palette.anchorNames[activeRole]} ${t.palette.anchorHue}`}
              onValueChange={(val) => updateField('h', Math.round(val))}
            />
          </div>

          {/* Live Hex Strip for Active Ramp */}
          <div
            className={cn(
              'grid gap-1 pt-1',
              currentRamp.length <= 5
                ? 'grid-cols-5'
                : 'grid-cols-[repeat(auto-fit,minmax(42px,1fr))]',
            )}
          >
            {currentRamp.map((stop) => (
              <div key={stop.index} className="min-w-0 space-y-0.5 text-center">
                <div
                  className="h-6 w-full rounded-xs border border-[var(--app-border)]"
                  style={{ backgroundColor: stop.hex }}
                />
                <div className="truncate font-mono text-[9px] text-[var(--app-fg-muted)]">
                  {stop.hex}
                </div>
              </div>
            ))}
          </div>
        </div>
      </AppCardContent>
    </AppCard>
  )
}
