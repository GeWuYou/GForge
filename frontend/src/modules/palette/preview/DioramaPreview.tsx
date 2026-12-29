import { useEffect, useMemo, useRef, useState } from 'react'
import { Camera, Eye, Layers } from 'lucide-react'
import type { AnchorRole, BiomeSpec, RampStop } from '@/api/client'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppSelect } from '@/components/AppSelect'
import { useI18n } from '@/locales'
import { applyVisionFilter, synthesizeBiomeRamps, type VisionFilterMode } from './colorMath'

export interface DioramaPreviewProps {
  biome: BiomeSpec
  baselineBiome?: BiomeSpec | null
}

type ActiveViewMode = 'live' | 'snap1' | 'snap2'

const VISION_MODES: readonly VisionFilterMode[] = [
  'normal',
  'grayscale',
  'deuteranopia',
  'protanopia',
  'tritanopia',
] as const

function pickStop(ramps: Record<AnchorRole, RampStop[]>, role: AnchorRole, ratio: number): string {
  const list = ramps[role]
  if (!list || list.length === 0) return '#808080'
  const idx = Math.min(list.length - 1, Math.max(0, Math.round((list.length - 1) * ratio)))
  return list[idx]?.hex ?? '#808080'
}

function isEditableTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false
  const tag = target.tagName
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target.isContentEditable
}

export function DioramaPreview({ biome, baselineBiome }: DioramaPreviewProps) {
  const { t } = useI18n()
  const [vision, setVision] = useState<VisionFilterMode>('normal')
  const [snap1, setSnap1] = useState<BiomeSpec | null>(null)
  const [snap2, setSnap2] = useState<BiomeSpec | null>(null)
  const [viewMode, setViewMode] = useState<ActiveViewMode>('live')
  const [holdingBaseline, setHoldingBaseline] = useState(false)
  const [pinnedBaseline, setPinnedBaseline] = useState(false)
  const pressStartRef = useRef<number>(0)

  const showingBaseline = Boolean(baselineBiome && (holdingBaseline || pinnedBaseline))

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (
        event.ctrlKey ||
        event.metaKey ||
        event.altKey ||
        isEditableTarget(event.target) ||
        Boolean(document.querySelector('[role="dialog"]'))
      ) {
        return
      }
      if (event.key === '1' && snap1) {
        event.preventDefault()
        setViewMode((prev) => (prev === 'snap1' ? 'live' : 'snap1'))
      } else if (event.key === '2' && snap2) {
        event.preventDefault()
        setViewMode((prev) => (prev === 'snap2' ? 'live' : 'snap2'))
      } else if (
        (event.key === '\\' || event.key === 'q' || event.key === 'Q') &&
        (snap1 || snap2)
      ) {
        event.preventDefault()
        setViewMode((prev) => {
          if (snap1 && snap2) {
            return prev === 'snap1' ? 'snap2' : 'snap1'
          }
          if (snap1) {
            return prev === 'snap1' ? 'live' : 'snap1'
          }
          return prev === 'snap2' ? 'live' : 'snap2'
        })
      } else if ((event.key === 'c' || event.key === 'C') && baselineBiome && !event.repeat) {
        setHoldingBaseline(true)
      }
    }

    const onKeyUp = (event: KeyboardEvent) => {
      if (event.key === 'c' || event.key === 'C') {
        setHoldingBaseline(false)
      }
    }

    const onBlur = () => setHoldingBaseline(false)

    window.addEventListener('keydown', onKeyDown)
    window.addEventListener('keyup', onKeyUp)
    window.addEventListener('blur', onBlur)
    return () => {
      window.removeEventListener('keydown', onKeyDown)
      window.removeEventListener('keyup', onKeyUp)
      window.removeEventListener('blur', onBlur)
    }
  }, [snap1, snap2, baselineBiome])

  const displayedBiome = useMemo(() => {
    if (showingBaseline && baselineBiome) return baselineBiome
    if (viewMode === 'snap1' && snap1) return snap1
    if (viewMode === 'snap2' && snap2) return snap2
    return biome
  }, [showingBaseline, baselineBiome, viewMode, snap1, snap2, biome])

  const colors = useMemo(() => {
    const ramps = synthesizeBiomeRamps(displayedBiome)
    const f = (hex: string) => applyVisionFilter(hex, vision)
    return {
      skyTop: f(displayedBiome.atmosphere.shadowTint),
      skyMid: f(displayedBiome.atmosphere.fogColor),
      skySun: f(displayedBiome.atmosphere.keyLight),
      rim: f(displayedBiome.atmosphere.rimColor),
      groundDark: f(pickStop(ramps, 'ground', 0.15)),
      groundMid: f(pickStop(ramps, 'ground', 0.5)),
      groundLight: f(pickStop(ramps, 'ground', 0.85)),
      foliageDark: f(pickStop(ramps, 'foliage', 0.2)),
      foliageMid: f(pickStop(ramps, 'foliage', 0.55)),
      foliageLight: f(pickStop(ramps, 'foliage', 0.9)),
      structDark: f(pickStop(ramps, 'structural', 0.15)),
      structMid: f(pickStop(ramps, 'structural', 0.5)),
      structLight: f(pickStop(ramps, 'structural', 0.85)),
      interactiveDark: f(pickStop(ramps, 'interactive', 0.25)),
      interactiveMid: f(pickStop(ramps, 'interactive', 0.6)),
      interactiveBright: f(pickStop(ramps, 'interactive', 0.95)),
      hazardDark: f(pickStop(ramps, 'hazard', 0.25)),
      hazardMid: f(pickStop(ramps, 'hazard', 0.6)),
      hazardBright: f(pickStop(ramps, 'hazard', 0.92)),
      uiBg: f(pickStop(ramps, 'uiSurface', 0.45)),
      uiBorder: f(pickStop(ramps, 'uiSurface', 0.82)),
      uiInner: f(pickStop(ramps, 'uiSurface', 0.25)),
      uiText: f(pickStop(ramps, 'uiText', 0.85)),
      uiTextMuted: f(pickStop(ramps, 'uiText', 0.45)),
    }
  }, [displayedBiome, vision])

  const activeModeLabel =
    showingBaseline && baselineBiome
      ? t.palette.compareBaseline
      : viewMode === 'snap1'
        ? t.palette.compareSnap1
        : viewMode === 'snap2'
          ? t.palette.compareSnap2
          : t.palette.compareLive

  const visionLabels: Record<VisionFilterMode, string> = {
    normal: t.palette.visionNormal,
    grayscale: t.palette.visionGrayscale,
    deuteranopia: t.palette.visionDeuteranopia,
    protanopia: t.palette.visionProtanopia,
    tritanopia: t.palette.visionTritanopia,
  }

  return (
    <div className="space-y-3">
      {/* Vision Filter Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex min-w-0 flex-wrap items-center gap-1.5">
          <span className="inline-flex items-center gap-1 text-xs font-medium text-[var(--app-fg-muted)]">
            <Eye className="h-3.5 w-3.5" />
            {t.palette.visionTitle}
          </span>
          <AppSelect
            layout="compact"
            value={vision}
            onValueChange={(val) => setVision(val as VisionFilterMode)}
            ariaLabel={t.palette.visionTitle}
            className="h-8 w-40 text-xs sm:hidden"
            options={VISION_MODES.map((mode) => ({
              value: mode,
              label: visionLabels[mode],
            }))}
          />
          <div className="hidden flex-wrap items-center gap-1.5 sm:flex">
            {VISION_MODES.map((mode) => (
              <AppButton
                key={mode}
                size="sm"
                variant={vision === mode ? 'primary' : 'secondary'}
                onClick={() => setVision(mode)}
              >
                {visionLabels[mode]}
              </AppButton>
            ))}
          </div>
        </div>

        <AppBadge tone={showingBaseline ? 'warning' : viewMode === 'live' ? 'success' : 'primary'}>
          <Layers className="h-3 w-3" />
          <span>{activeModeLabel}</span>
        </AppBadge>
      </div>

      {/* SVG Interactive Game Diorama + 9-Slice HUD */}
      <div className="overflow-hidden rounded-[var(--app-radius-surface)] border border-[var(--app-border)] shadow-[var(--app-shadow-card)]">
        <svg
          viewBox="0 0 640 360"
          role="img"
          aria-label={t.palette.dioramaTitle}
          className="block aspect-[16/9] w-full"
        >
          <defs>
            <linearGradient id="gforge-sky" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={colors.skyTop} />
              <stop offset="68%" stopColor={colors.skyMid} />
              <stop offset="100%" stopColor={colors.skySun} />
            </linearGradient>
            <linearGradient id="gforge-fog" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={colors.skyMid} stopOpacity="0" />
              <stop offset="100%" stopColor={colors.skyMid} stopOpacity="0.48" />
            </linearGradient>
            <radialGradient id="gforge-hazard-glow" cx="50%" cy="50%" r="50%">
              <stop offset="0%" stopColor={colors.hazardBright} stopOpacity="0.95" />
              <stop offset="55%" stopColor={colors.hazardMid} stopOpacity="0.5" />
              <stop offset="100%" stopColor={colors.hazardDark} stopOpacity="0" />
            </radialGradient>
            <radialGradient id="gforge-beacon-glow" cx="50%" cy="50%" r="50%">
              <stop offset="0%" stopColor={colors.interactiveBright} stopOpacity="0.9" />
              <stop offset="60%" stopColor={colors.interactiveMid} stopOpacity="0.35" />
              <stop offset="100%" stopColor={colors.interactiveDark} stopOpacity="0" />
            </radialGradient>
          </defs>

          {/* Sky Backdrop */}
          <rect x="0" y="0" width="640" height="360" fill="url(#gforge-sky)" />
          <circle cx="115" cy="72" r="34" fill={colors.skySun} opacity="0.65" />

          {/* Distant Structural Mountains / Ridges */}
          <polygon
            points="0,235 90,150 185,205 290,132 410,208 530,155 640,218 640,360 0,360"
            fill={colors.structDark}
            opacity="0.7"
          />
          <rect x="0" y="135" width="640" height="120" fill="url(#gforge-fog)" />

          {/* Structural Ruin Archway */}
          <g>
            <rect x="52" y="155" width="28" height="110" rx="3" fill={colors.structMid} />
            <rect x="132" y="168" width="24" height="97" rx="3" fill={colors.structMid} />
            <rect x="44" y="144" width="122" height="16" rx="3" fill={colors.structLight} />
            <rect x="52" y="155" width="6" height="110" fill={colors.structLight} opacity="0.45" />
            <rect x="148" y="168" width="8" height="97" fill={colors.structDark} opacity="0.55" />
          </g>

          {/* Ground Terrain Tiles */}
          <path d="M0,256 Q160,232 320,248 T640,242 L640,360 L0,360 Z" fill={colors.groundMid} />
          <path d="M0,282 Q210,264 410,286 T640,276 L640,360 L0,360 Z" fill={colors.groundDark} />
          <g opacity="0.72">
            <rect x="28" y="268" width="76" height="14" rx="4" fill={colors.groundLight} />
            <rect x="130" y="274" width="92" height="12" rx="4" fill={colors.groundLight} />
            <rect x="260" y="265" width="110" height="14" rx="4" fill={colors.groundLight} />
            <rect x="404" y="272" width="88" height="13" rx="4" fill={colors.groundLight} />
          </g>

          {/* Foliage Clusters */}
          <g>
            <circle cx="96" cy="248" r="24" fill={colors.foliageDark} />
            <circle cx="116" cy="244" r="20" fill={colors.foliageMid} />
            <circle cx="105" cy="236" r="13" fill={colors.foliageLight} />

            <circle cx="515" cy="246" r="28" fill={colors.foliageDark} />
            <circle cx="542" cy="240" r="22" fill={colors.foliageMid} />
            <circle cx="534" cy="231" r="13" fill={colors.foliageLight} />
          </g>

          {/* Interactive Track & Pickup Beacon */}
          <g>
            <path
              d="M210,308 Q305,286 384,264"
              fill="none"
              stroke={colors.interactiveDark}
              strokeWidth="12"
              strokeLinecap="round"
              opacity="0.55"
            />
            <path
              d="M210,308 Q305,286 384,264"
              fill="none"
              stroke={colors.interactiveBright}
              strokeWidth="4"
              strokeDasharray="10 8"
              strokeLinecap="round"
            />
            <circle cx="384" cy="252" r="26" fill="url(#gforge-beacon-glow)" />
            <polygon
              points="384,234 396,252 384,270 372,252"
              fill={colors.interactiveMid}
              stroke={colors.interactiveBright}
              strokeWidth="2"
            />
          </g>

          {/* Character Silhouette with Rim Highlight */}
          <g>
            <ellipse cx="222" cy="296" rx="22" ry="6" fill={colors.structDark} opacity="0.55" />
            <path
              d="M208,292 L214,244 Q222,232 230,244 L236,292 Z"
              fill={colors.structDark}
              stroke={colors.rim}
              strokeWidth="2.5"
            />
            <circle
              cx="222"
              cy="228"
              r="12"
              fill={colors.structDark}
              stroke={colors.rim}
              strokeWidth="2.5"
            />
            <rect x="224" y="225" width="7" height="3.5" rx="1.5" fill={colors.interactiveBright} />
          </g>

          {/* Hazard Projectile */}
          <g>
            <circle cx="315" cy="182" r="28" fill="url(#gforge-hazard-glow)" />
            <line
              x1="344"
              y1="168"
              x2="318"
              y2="181"
              stroke={colors.hazardBright}
              strokeWidth="3.5"
              strokeLinecap="round"
            />
            <polygon
              points="315,168 327,182 315,196 303,182"
              fill={colors.hazardMid}
              stroke={colors.hazardBright}
              strokeWidth="2"
            />
          </g>

          {/* 9-Slice HUD Card Overlay */}
          <g transform="translate(418, 20)">
            <rect
              x="0"
              y="0"
              width="202"
              height="112"
              rx="10"
              fill={colors.uiBg}
              stroke={colors.uiBorder}
              strokeWidth="2"
            />
            <rect
              x="6"
              y="6"
              width="190"
              height="100"
              rx="6"
              fill={colors.uiInner}
              stroke={colors.uiBorder}
              strokeWidth="1"
              opacity="0.7"
            />
            {/* Corner 9-slice notches */}
            <rect x="3" y="3" width="8" height="8" rx="1.5" fill={colors.uiBorder} />
            <rect x="191" y="3" width="8" height="8" rx="1.5" fill={colors.uiBorder} />
            <rect x="3" y="101" width="8" height="8" rx="1.5" fill={colors.uiBorder} />
            <rect x="191" y="101" width="8" height="8" rx="1.5" fill={colors.uiBorder} />

            <text
              x="16"
              y="28"
              fill={colors.uiText}
              fontSize="11"
              fontWeight="700"
              letterSpacing="0.08em"
            >
              {t.palette.hudSampleTitle}
            </text>
            <text x="16" y="48" fill={colors.uiTextMuted} fontSize="10">
              {t.palette.hudSampleBody.slice(0, 28)}
            </text>
            <text x="16" y="63" fill={colors.uiTextMuted} fontSize="10">
              {t.palette.hudSampleBody.slice(28) || displayedBiome.name}
            </text>

            {/* Primary Action Button inside HUD */}
            <rect
              x="16"
              y="74"
              width="86"
              height="24"
              rx="5"
              fill={colors.interactiveMid}
              stroke={colors.interactiveBright}
              strokeWidth="1.5"
            />
            <text
              x="59"
              y="90"
              textAnchor="middle"
              fill={colors.uiInner}
              fontSize="10"
              fontWeight="700"
            >
              {t.palette.hudSampleAction}
            </text>

            {/* Hazard indicator dot in HUD */}
            <circle cx="176" cy="86" r="6" fill={colors.hazardMid} />
          </g>
        </svg>
      </div>

      {/* A/B Snapshot & Baseline Diff Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-3 py-2">
        <div className="flex flex-wrap items-center gap-1.5">
          <AppButton
            size="sm"
            variant={viewMode === 'live' && !showingBaseline ? 'primary' : 'secondary'}
            onClick={() => {
              setPinnedBaseline(false)
              setViewMode('live')
            }}
          >
            {t.palette.compareLive}
          </AppButton>
          <AppButton
            size="sm"
            variant="secondary"
            onClick={() => {
              setSnap1(structuredClone(biome))
              setViewMode('snap1')
            }}
          >
            <Camera className="h-3.5 w-3.5" />
            {t.palette.saveSnap1}
          </AppButton>
          <AppButton
            size="sm"
            variant={viewMode === 'snap1' ? 'soft' : 'ghost'}
            disabled={!snap1}
            onClick={() => setViewMode('snap1')}
          >
            {t.palette.compareSnap1}
          </AppButton>
          <AppButton
            size="sm"
            variant="secondary"
            onClick={() => {
              setSnap2(structuredClone(biome))
              setViewMode('snap2')
            }}
          >
            <Camera className="h-3.5 w-3.5" />
            {t.palette.saveSnap2}
          </AppButton>
          <AppButton
            size="sm"
            variant={viewMode === 'snap2' ? 'soft' : 'ghost'}
            disabled={!snap2}
            onClick={() => setViewMode('snap2')}
          >
            {t.palette.compareSnap2}
          </AppButton>
        </div>

        <div className="flex items-center gap-2">
          <span className="hidden text-[11px] text-[var(--app-fg-muted)] xl:inline">
            {t.palette.toggleAbHint}
          </span>
          <AppButton
            size="sm"
            variant={showingBaseline ? 'primary' : 'secondary'}
            aria-pressed={pinnedBaseline}
            disabled={!baselineBiome}
            onPointerDown={() => {
              if (!baselineBiome) return
              pressStartRef.current = Date.now()
              setHoldingBaseline(true)
            }}
            onPointerUp={() => setHoldingBaseline(false)}
            onPointerLeave={() => setHoldingBaseline(false)}
            onPointerCancel={() => setHoldingBaseline(false)}
            onClick={() => {
              if (!baselineBiome) return
              const elapsed = Date.now() - pressStartRef.current
              if (pressStartRef.current === 0 || elapsed < 350) {
                setPinnedBaseline((prev) => !prev)
              }
              pressStartRef.current = 0
            }}
          >
            {pinnedBaseline ? t.palette.baselinePinned : t.palette.holdBaseline}
          </AppButton>
        </div>
      </div>
    </div>
  )
}
