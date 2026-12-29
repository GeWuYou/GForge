import { useEffect, useMemo, useRef, useState } from 'react'
import { AppSelect } from '@gewuyou/gkit-ui'
import { Camera, Eye, Grid2X2, Layers } from 'lucide-react'
import type { BiomeSpec } from '@/api/client'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { useI18n } from '@/locales'
import type { VisionFilterMode } from './colorMath'
import { DioramaSvg } from './DioramaSvg'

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

const SPLIT_MODES: readonly VisionFilterMode[] = [
  'normal',
  'deuteranopia',
  'protanopia',
  'tritanopia',
] as const

function isEditableTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false
  const tag = target.tagName
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target.isContentEditable
}

export function DioramaPreview({ biome, baselineBiome }: DioramaPreviewProps) {
  const { t } = useI18n()
  const [vision, setVision] = useState<VisionFilterMode>('normal')
  const [splitCvd, setSplitCvd] = useState(false)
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
      } else if ((event.key === 'q' || event.key === 'Q') && (snap1 || snap2)) {
        event.preventDefault()
        setViewMode((prev) => {
          if (snap1 && snap2) return prev === 'snap1' ? 'snap2' : 'snap1'
          if (snap1) return prev === 'snap1' ? 'live' : 'snap1'
          return prev === 'snap2' ? 'live' : 'snap2'
        })
      } else if ((event.key === 'c' || event.key === 'C') && baselineBiome && !event.repeat) {
        setHoldingBaseline(true)
      }
    }

    const onKeyUp = (event: KeyboardEvent) => {
      if (event.key === 'c' || event.key === 'C') setHoldingBaseline(false)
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
            onValueChange={(val) => {
              setSplitCvd(false)
              setVision(val as VisionFilterMode)
            }}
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
                variant={!splitCvd && vision === mode ? 'primary' : 'secondary'}
                onClick={() => {
                  setSplitCvd(false)
                  setVision(mode)
                }}
              >
                {visionLabels[mode]}
              </AppButton>
            ))}
          </div>
          <AppButton
            size="sm"
            variant={splitCvd ? 'primary' : 'secondary'}
            aria-pressed={splitCvd}
            onClick={() => setSplitCvd((prev) => !prev)}
          >
            <Grid2X2 className="h-3.5 w-3.5" />
            {t.p1.paletteCvdSplit}
          </AppButton>
        </div>

        <AppBadge tone={showingBaseline ? 'warning' : viewMode === 'live' ? 'success' : 'primary'}>
          <Layers className="h-3 w-3" />
          <span>{activeModeLabel}</span>
        </AppBadge>
      </div>

      {/* Single or 2x2 Brettel CVD Split View */}
      {splitCvd ? (
        <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
          {SPLIT_MODES.map((mode) => (
            <div
              key={mode}
              className="overflow-hidden rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface)]"
            >
              <div className="border-b border-[var(--app-border)] px-2.5 py-1 text-[11px] font-medium text-[var(--app-fg-muted)]">
                {visionLabels[mode]}
              </div>
              <DioramaSvg
                biome={displayedBiome}
                vision={mode}
                uid={`split-${mode}`}
                ariaLabel={`${t.palette.dioramaTitle} (${visionLabels[mode]})`}
                hudTitle={t.palette.hudSampleTitle}
                hudBody={t.palette.hudSampleBody}
                hudAction={t.palette.hudSampleAction}
              />
            </div>
          ))}
        </div>
      ) : (
        <div className="overflow-hidden rounded-[var(--app-radius-surface)] border border-[var(--app-border)] shadow-[var(--app-shadow-card)]">
          <DioramaSvg
            biome={displayedBiome}
            vision={vision}
            uid="main"
            ariaLabel={t.palette.dioramaTitle}
            hudTitle={t.palette.hudSampleTitle}
            hudBody={t.palette.hudSampleBody}
            hudAction={t.palette.hudSampleAction}
          />
        </div>
      )}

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
