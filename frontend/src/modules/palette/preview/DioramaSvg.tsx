import { useMemo } from 'react'
import type { AnchorRole, BiomeSpec, RampStop } from '@/api/client'
import { applyVisionFilter, synthesizeBiomeRamps, type VisionFilterMode } from './colorMath'

function pickStop(ramps: Record<AnchorRole, RampStop[]>, role: AnchorRole, ratio: number): string {
  const list = ramps[role]
  if (!list || list.length === 0) return '#808080'
  const idx = Math.min(list.length - 1, Math.max(0, Math.round((list.length - 1) * ratio)))
  return list[idx]?.hex ?? '#808080'
}

function resolveDioramaColors(displayedBiome: BiomeSpec, vision: VisionFilterMode) {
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
}

export interface DioramaSvgProps {
  biome: BiomeSpec
  vision: VisionFilterMode
  uid: string
  ariaLabel: string
  hudTitle: string
  hudBody: string
  hudAction: string
}

export function DioramaSvg({
  biome,
  vision,
  uid,
  ariaLabel,
  hudTitle,
  hudBody,
  hudAction,
}: DioramaSvgProps) {
  const colors = useMemo(() => resolveDioramaColors(biome, vision), [biome, vision])
  return (
    <svg
      viewBox="0 0 640 360"
      role="img"
      aria-label={ariaLabel}
      className="block aspect-[16/9] w-full"
    >
      <defs>
        <linearGradient id={`gforge-sky-${uid}`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor={colors.skyTop} />
          <stop offset="68%" stopColor={colors.skyMid} />
          <stop offset="100%" stopColor={colors.skySun} />
        </linearGradient>
        <linearGradient id={`gforge-fog-${uid}`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor={colors.skyMid} stopOpacity="0" />
          <stop offset="100%" stopColor={colors.skyMid} stopOpacity="0.48" />
        </linearGradient>
        <radialGradient id={`gforge-hazard-${uid}`} cx="50%" cy="50%" r="50%">
          <stop offset="0%" stopColor={colors.hazardBright} stopOpacity="0.95" />
          <stop offset="55%" stopColor={colors.hazardMid} stopOpacity="0.5" />
          <stop offset="100%" stopColor={colors.hazardDark} stopOpacity="0" />
        </radialGradient>
        <radialGradient id={`gforge-beacon-${uid}`} cx="50%" cy="50%" r="50%">
          <stop offset="0%" stopColor={colors.interactiveBright} stopOpacity="0.9" />
          <stop offset="60%" stopColor={colors.interactiveMid} stopOpacity="0.35" />
          <stop offset="100%" stopColor={colors.interactiveDark} stopOpacity="0" />
        </radialGradient>
      </defs>

      <rect x="0" y="0" width="640" height="360" fill={`url(#gforge-sky-${uid})`} />
      <circle cx="115" cy="72" r="34" fill={colors.skySun} opacity="0.65" />
      <polygon
        points="0,235 90,150 185,205 290,132 410,208 530,155 640,218 640,360 0,360"
        fill={colors.structDark}
        opacity="0.7"
      />
      <rect x="0" y="135" width="640" height="120" fill={`url(#gforge-fog-${uid})`} />
      <g>
        <rect x="52" y="155" width="28" height="110" rx="3" fill={colors.structMid} />
        <rect x="132" y="168" width="24" height="97" rx="3" fill={colors.structMid} />
        <rect x="44" y="144" width="122" height="16" rx="3" fill={colors.structLight} />
        <rect x="52" y="155" width="6" height="110" fill={colors.structLight} opacity="0.45" />
        <rect x="148" y="168" width="8" height="97" fill={colors.structDark} opacity="0.55" />
      </g>
      <path d="M0,256 Q160,232 320,248 T640,242 L640,360 L0,360 Z" fill={colors.groundMid} />
      <path d="M0,282 Q210,264 410,286 T640,276 L640,360 L0,360 Z" fill={colors.groundDark} />
      <g opacity="0.72">
        <rect x="28" y="268" width="76" height="14" rx="4" fill={colors.groundLight} />
        <rect x="130" y="274" width="92" height="12" rx="4" fill={colors.groundLight} />
        <rect x="260" y="265" width="110" height="14" rx="4" fill={colors.groundLight} />
        <rect x="404" y="272" width="88" height="13" rx="4" fill={colors.groundLight} />
      </g>
      <g>
        <circle cx="96" cy="248" r="24" fill={colors.foliageDark} />
        <circle cx="116" cy="244" r="20" fill={colors.foliageMid} />
        <circle cx="105" cy="236" r="13" fill={colors.foliageLight} />
        <circle cx="515" cy="246" r="28" fill={colors.foliageDark} />
        <circle cx="542" cy="240" r="22" fill={colors.foliageMid} />
        <circle cx="534" cy="231" r="13" fill={colors.foliageLight} />
      </g>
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
        <circle cx="384" cy="252" r="26" fill={`url(#gforge-beacon-${uid})`} />
        <polygon
          points="384,234 396,252 384,270 372,252"
          fill={colors.interactiveMid}
          stroke={colors.interactiveBright}
          strokeWidth="2"
        />
      </g>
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
      <g>
        <circle cx="315" cy="182" r="28" fill={`url(#gforge-hazard-${uid})`} />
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
        <text
          x="16"
          y="28"
          fill={colors.uiText}
          fontSize="11"
          fontWeight="700"
          letterSpacing="0.08em"
        >
          {hudTitle}
        </text>
        <text x="16" y="48" fill={colors.uiTextMuted} fontSize="10">
          {hudBody.slice(0, 28)}
        </text>
        <text x="16" y="63" fill={colors.uiTextMuted} fontSize="10">
          {hudBody.slice(28) || biome.name}
        </text>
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
          {hudAction}
        </text>
        <circle cx="176" cy="86" r="6" fill={colors.hazardMid} />
      </g>
    </svg>
  )
}
