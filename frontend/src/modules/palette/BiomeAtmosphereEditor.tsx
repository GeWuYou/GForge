import { Sliders, SunMedium } from 'lucide-react'
import type { BiomeAtmosphere, BiomeLutConfig, BiomeSpec, BiomeThemeSpec } from '@/api/client'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AppSelect } from '@/components/AppSelect'
import { AppSlider } from '@/components/AppSlider'
import { useI18n } from '@/locales'
import { STYLE_PROFILES } from './preview/colorMath'

export interface BiomeAtmosphereEditorProps {
  styleProfile: BiomeThemeSpec['styleProfile']
  biome: BiomeSpec
  onStyleProfileChange: (next: BiomeThemeSpec['styleProfile']) => void
  onAtmosphereChange: (next: BiomeAtmosphere) => void
  onLutChange: (next: BiomeLutConfig) => void
}

type AtmosphereColorKey = 'keyLight' | 'shadowTint' | 'fogColor' | 'rimColor'

const LUT_SIZE_OPTIONS = [
  { value: '16', label: '16³' },
  { value: '32', label: '32³' },
] as const

const HEX6_RE = /^#[0-9a-fA-F]{6}$/

export function BiomeAtmosphereEditor({
  styleProfile,
  biome,
  onStyleProfileChange,
  onAtmosphereChange,
  onLutChange,
}: BiomeAtmosphereEditorProps) {
  const { t } = useI18n()

  const colorFields: readonly { key: AtmosphereColorKey; label: string }[] = [
    { key: 'keyLight', label: t.palette.atmosphereKeyLight },
    { key: 'shadowTint', label: t.palette.atmosphereShadowTint },
    { key: 'fogColor', label: t.palette.atmosphereFogColor },
    { key: 'rimColor', label: t.palette.atmosphereRimColor },
  ]

  const updateAtmosphere = <K extends keyof BiomeAtmosphere>(key: K, value: BiomeAtmosphere[K]) => {
    onAtmosphereChange({
      ...biome.atmosphere,
      [key]: value,
    })
  }

  const updateLut = <K extends keyof BiomeLutConfig>(key: K, value: BiomeLutConfig[K]) => {
    onLutChange({
      ...biome.lut,
      [key]: value,
    })
  }

  return (
    <AppCard>
      <AppCardHeader>
        <div className="flex items-center gap-2">
          <SunMedium className="h-4 w-4 text-[var(--app-primary)]" />
          <AppCardTitle>{t.palette.atmosphereTitle}</AppCardTitle>
        </div>
      </AppCardHeader>
      <AppCardContent className="space-y-4">
        {/* Style Profile Selector */}
        <div className="space-y-1.5">
          <span className="block text-xs font-medium text-[var(--app-fg-muted)]">
            {t.palette.styleProfile}
          </span>
          <AppSelect
            layout="field"
            value={styleProfile}
            onValueChange={(val) => {
              if (
                val === 'high-key-stylized' ||
                val === 'balanced-stylized' ||
                val === 'low-key-atmospheric'
              ) {
                onStyleProfileChange(val)
              }
            }}
            ariaLabel={t.palette.styleProfile}
            options={STYLE_PROFILES.map((profile) => ({
              value: profile,
              label: t.palette.styleProfiles[profile],
            }))}
          />
        </div>

        {/* 4 Atmosphere Color Pickers */}
        <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
          {colorFields.map(({ key, label }) => {
            const value = biome.atmosphere[key]
            const validHex = HEX6_RE.test(value)
            return (
              <div
                key={key}
                className="space-y-1 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2"
              >
                <label
                  htmlFor={`atmo-${key}`}
                  className="block truncate text-[11px] font-medium text-[var(--app-fg-muted)]"
                >
                  {label}
                </label>
                <div className="flex items-center gap-1.5">
                  <input
                    type="color"
                    aria-label={`${label} color picker`}
                    value={validHex ? value : undefined}
                    onChange={(e) => updateAtmosphere(key, e.target.value)}
                    className="h-7 w-8 shrink-0 cursor-pointer rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] p-0.5"
                  />
                  <input
                    id={`atmo-${key}`}
                    type="text"
                    value={value}
                    onChange={(e) => updateAtmosphere(key, e.target.value)}
                    className="h-7 min-w-0 flex-1 rounded border border-[var(--app-border-control)] bg-[var(--app-surface)] px-2 font-mono text-xs text-[var(--app-fg)]"
                  />
                </div>
              </div>
            )
          })}
        </div>

        {/* Biome Strength Slider */}
        <div className="space-y-1">
          <div className="flex items-center justify-between text-xs">
            <span className="text-[var(--app-fg-muted)]">{t.palette.atmosphereStrength}</span>
            <span className="font-mono text-[var(--app-fg)]">
              {biome.atmosphere.biomeStrength.toFixed(2)}
            </span>
          </div>
          <AppSlider
            value={biome.atmosphere.biomeStrength}
            min={0}
            max={1}
            step={0.01}
            ariaLabel={t.palette.atmosphereStrength}
            onValueChange={(val) => updateAtmosphere('biomeStrength', Number(val.toFixed(2)))}
          />
        </div>

        {/* 3D LUT Controls */}
        <div className="space-y-3 border-t border-[var(--app-border)] pt-3">
          <div className="flex items-center justify-between gap-2">
            <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--app-fg)]">
              <Sliders className="h-3.5 w-3.5 text-[var(--app-primary)]" />
              {t.palette.lutSectionTitle}
            </span>
            <div className="flex items-center gap-2">
              <span className="text-[11px] text-[var(--app-fg-muted)]">{t.palette.lutSize}</span>
              <AppSelect
                layout="inline"
                value={String(biome.lut.size)}
                onValueChange={(val) => {
                  const n = Number(val)
                  if (n === 16 || n === 32) {
                    updateLut('size', n)
                  }
                }}
                ariaLabel={t.palette.lutSize}
                className="h-7 w-20 text-xs"
                options={LUT_SIZE_OPTIONS}
              />
            </div>
          </div>

          <div className="space-y-1">
            <div className="flex items-center justify-between text-xs">
              <span className="text-[var(--app-fg-muted)]">{t.palette.lutContrast}</span>
              <span className="font-mono text-[var(--app-fg)]">
                {biome.lut.contrast.toFixed(2)}
              </span>
            </div>
            <AppSlider
              value={biome.lut.contrast}
              min={0.5}
              max={1.8}
              step={0.02}
              ariaLabel={t.palette.lutContrast}
              onValueChange={(val) => updateLut('contrast', Number(val.toFixed(2)))}
            />
          </div>

          <div className="space-y-1">
            <div className="flex items-center justify-between text-xs">
              <span className="text-[var(--app-fg-muted)]">{t.palette.lutSaturation}</span>
              <span className="font-mono text-[var(--app-fg)]">
                {biome.lut.saturation.toFixed(2)}
              </span>
            </div>
            <AppSlider
              value={biome.lut.saturation}
              min={0}
              max={2}
              step={0.02}
              ariaLabel={t.palette.lutSaturation}
              onValueChange={(val) => updateLut('saturation', Number(val.toFixed(2)))}
            />
          </div>

          <div className="space-y-1">
            <div className="flex items-center justify-between text-xs">
              <span className="text-[var(--app-fg-muted)]">{t.palette.lutShadowCool}</span>
              <span className="font-mono text-[var(--app-fg)]">
                {biome.lut.shadowCoolShift.toFixed(2)}
              </span>
            </div>
            <AppSlider
              value={Math.min(0.5, Math.max(0, biome.lut.shadowCoolShift))}
              min={0}
              max={0.5}
              step={0.01}
              ariaLabel={t.palette.lutShadowCool}
              onValueChange={(val) => updateLut('shadowCoolShift', Number(val.toFixed(2)))}
            />
          </div>

          <div className="space-y-1">
            <div className="flex items-center justify-between text-xs">
              <span className="text-[var(--app-fg-muted)]">{t.palette.lutHighlightWarm}</span>
              <span className="font-mono text-[var(--app-fg)]">
                {biome.lut.highlightWarmShift.toFixed(2)}
              </span>
            </div>
            <AppSlider
              value={Math.min(0.5, Math.max(0, biome.lut.highlightWarmShift))}
              min={0}
              max={0.5}
              step={0.01}
              ariaLabel={t.palette.lutHighlightWarm}
              onValueChange={(val) => updateLut('highlightWarmShift', Number(val.toFixed(2)))}
            />
          </div>
        </div>
      </AppCardContent>
    </AppCard>
  )
}
