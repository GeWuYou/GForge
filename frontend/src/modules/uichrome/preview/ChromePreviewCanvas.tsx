import { useState, type CSSProperties } from 'react'
import { Eye, Grid3X3, Layers } from 'lucide-react'
import type { BakedPlatePreview, UiChromePlateSpec, UiChromePlateState } from '@/api/client'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { AppHorizontalScroll, AppScrollArea } from '@/components/AppScrollArea'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'
import { CHROME_BACKDROP_HEX } from './chromeDefaults'

export type ChromeBackdropId = 'dark' | 'game' | 'mid' | 'white' | 'checker'

const BACKDROP_IDS: readonly ChromeBackdropId[] = ['dark', 'game', 'mid', 'white', 'checker']
const ALL_STATES: readonly UiChromePlateState[] = ['normal', 'hover', 'pressed', 'disabled']

export interface ChromePreviewCanvasProps {
  plate: UiChromePlateSpec
  backdropHex: string
  bakedPlates: readonly BakedPlatePreview[]
  activeState: UiChromePlateState
  onActiveStateChange: (state: UiChromePlateState) => void
}

function getBackdropStyle(backdrop: ChromeBackdropId, gameHex: string): CSSProperties {
  if (backdrop === 'checker') {
    const a = CHROME_BACKDROP_HEX.checkerA
    const b = CHROME_BACKDROP_HEX.checkerB
    return {
      backgroundImage: `linear-gradient(45deg, ${a} 25%, transparent 25%), linear-gradient(-45deg, ${a} 25%, transparent 25%), linear-gradient(45deg, transparent 75%, ${a} 75%), linear-gradient(-45deg, transparent 75%, ${a} 75%)`,
      backgroundSize: '16px 16px',
      backgroundPosition: '0 0, 0 8px, 8px -8px, -8px 0px',
      backgroundColor: b,
    }
  }
  if (backdrop === 'game') {
    return { backgroundColor: gameHex || CHROME_BACKDROP_HEX.dark }
  }
  return { backgroundColor: CHROME_BACKDROP_HEX[backdrop] }
}

function toImgSrc(src?: string): string {
  if (!src) return ''
  if (
    src.startsWith('data:') ||
    src.startsWith('/') ||
    src.startsWith('http://') ||
    src.startsWith('https://')
  ) {
    return src
  }
  return `data:image/png;base64,${src}`
}

function buildNineSliceStyle(
  src: string,
  plate: UiChromePlateSpec,
  width: number,
  height: number,
): CSSProperties {
  const { left, top, right, bottom } = plate.margins
  const cm = plate.contentMargins
  return {
    width,
    height,
    borderStyle: 'solid',
    borderWidth: `${top}px ${right}px ${bottom}px ${left}px`,
    borderImageSource: `url("${src}")`,
    borderImageSlice: `${top} ${right} ${bottom} ${left} fill`,
    borderImageWidth: `${top}px ${right}px ${bottom}px ${left}px`,
    borderImageRepeat: 'stretch',
    padding: `${Math.max(0, cm.top - top)}px ${Math.max(0, cm.right - right)}px ${Math.max(0, cm.bottom - bottom)}px ${Math.max(0, cm.left - left)}px`,
    boxSizing: 'border-box',
    imageRendering: 'pixelated',
  }
}

export function ChromePreviewCanvas({
  plate,
  backdropHex,
  bakedPlates,
  activeState,
  onActiveStateChange,
}: ChromePreviewCanvasProps) {
  const { t } = useI18n()
  const [backdrop, setBackdrop] = useState<ChromeBackdropId>('dark')
  const [showGuides, setShowGuides] = useState(true)
  const [interactiveHover, setInteractiveHover] = useState(false)
  const [interactivePressed, setInteractivePressed] = useState(false)

  const states = plate.states.length > 0 ? plate.states : (['normal'] as UiChromePlateState[])
  const currentState = states.includes(activeState) ? activeState : states[0]

  const findBake = (state: UiChromePlateState) =>
    bakedPlates.find((b) => b.plateId === plate.id && b.state === state)

  const activeBake = findBake(currentState) ?? findBake('normal')
  const buttonState: UiChromePlateState = interactivePressed
    ? findBake('pressed')
      ? 'pressed'
      : currentState
    : interactiveHover
      ? findBake('hover')
        ? 'hover'
        : currentState
      : currentState
  const buttonBake = findBake(buttonState) ?? activeBake

  const backdropStyle = getBackdropStyle(backdrop, backdropHex)
  const textColor = backdrop === 'white' ? '#111827' : '#F3F6FC'
  const mutedTextColor = backdrop === 'white' ? '#4B5563' : '#CBD5E1'

  const renderTile = (scale: 1 | 2, label: string) => {
    const w = plate.width * scale
    const h = plate.height * scale
    const m = plate.margins
    const c = plate.contentMargins

    return (
      <div className="space-y-1.5">
        <div className="flex items-center justify-between text-[11px] font-medium text-[var(--app-fg-muted)]">
          <span>{label}</span>
          <span className="font-mono">
            {plate.width}×{plate.height}px
          </span>
        </div>
        <AppScrollArea
          orientation="both"
          className="h-[180px] rounded-[var(--app-radius-control)] border border-[var(--app-border)]"
          viewportClassName="flex items-center justify-center p-4"
          style={backdropStyle}
        >
          {activeBake ? (
            <div className="relative shrink-0" style={{ width: w, height: h }}>
              <img
                src={toImgSrc(activeBake.previewUrl || activeBake.dataUrl)}
                alt={`${plate.name} (${currentState}) ${scale}x`}
                width={w}
                height={h}
                className="block h-full w-full select-none"
                style={{ imageRendering: 'pixelated' }}
              />
              {showGuides ? (
                <div className="pointer-events-none absolute inset-0">
                  <div
                    className="absolute top-0 bottom-0 border-l border-dashed"
                    style={{ left: m.left * scale, borderColor: '#38BDF8' }}
                  />
                  <div
                    className="absolute top-0 bottom-0 border-l border-dashed"
                    style={{ right: m.right * scale, borderColor: '#38BDF8' }}
                  />
                  <div
                    className="absolute right-0 left-0 border-t border-dashed"
                    style={{ top: m.top * scale, borderColor: '#38BDF8' }}
                  />
                  <div
                    className="absolute right-0 left-0 border-t border-dashed"
                    style={{ bottom: m.bottom * scale, borderColor: '#38BDF8' }}
                  />
                  <div
                    className="absolute border border-dotted"
                    style={{
                      left: c.left * scale,
                      top: c.top * scale,
                      right: c.right * scale,
                      bottom: c.bottom * scale,
                      borderColor: '#FBBF24',
                    }}
                  />
                </div>
              ) : null}
            </div>
          ) : (
            <span className="text-xs" style={{ color: mutedTextColor }}>
              {t.uiChrome.noBakedPreview}
            </span>
          )}
        </AppScrollArea>
      </div>
    )
  }

  return (
    <div className="space-y-4">
      <AppCard>
        <AppCardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <Layers className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle>{t.uiChrome.previewTitle}</AppCardTitle>
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            {ALL_STATES.filter((st) => states.includes(st)).map((st) => (
              <AppButton
                key={st}
                size="sm"
                variant={currentState === st ? 'primary' : 'secondary'}
                onClick={() => onActiveStateChange(st)}
              >
                {t.uiChrome.states[st]}
              </AppButton>
            ))}
            <AppButton
              size="sm"
              variant={showGuides ? 'soft' : 'secondary'}
              onClick={() => setShowGuides((prev) => !prev)}
            >
              <Grid3X3 className="h-3.5 w-3.5" />
              {t.uiChrome.showGuides}
            </AppButton>
          </div>
        </AppCardHeader>
        <AppCardContent className="space-y-4">
          {/* 5-Backdrop Switcher */}
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="mr-1 inline-flex items-center gap-1 text-xs font-medium text-[var(--app-fg-muted)]">
              <Eye className="h-3.5 w-3.5" />
              {t.uiChrome.backdropLabel}:
            </span>
            {BACKDROP_IDS.map((id) => (
              <button
                key={id}
                type="button"
                aria-pressed={backdrop === id}
                onClick={() => setBackdrop(id)}
                className={cn(
                  'cursor-pointer rounded-md border px-2 py-1 text-xs font-medium transition-colors',
                  backdrop === id
                    ? 'border-[var(--app-primary)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                    : 'border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[var(--app-fg-muted)] hover:text-[var(--app-fg)]',
                )}
              >
                {t.uiChrome.backdrops[id]}
              </button>
            ))}
          </div>

          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            {renderTile(1, t.uiChrome.nativeTile)}
            {renderTile(2, t.uiChrome.zoomedTile)}
          </div>
        </AppCardContent>
      </AppCard>

      {/* Live Stretched 9-Slice Stress Preview */}
      <AppCard>
        <AppCardHeader>
          <AppCardTitle>{t.uiChrome.stressTitle}</AppCardTitle>
          <AppBadge tone="neutral" className="font-mono">
            L{plate.margins.left} T{plate.margins.top} R{plate.margins.right} B
            {plate.margins.bottom}
          </AppBadge>
        </AppCardHeader>
        <AppCardContent>
          <AppHorizontalScroll
            className="rounded-[var(--app-radius-control)] border border-[var(--app-border)]"
            trackClassName="flex flex-wrap items-start justify-around gap-5 p-5"
            style={backdropStyle}
          >
            {activeBake ? (
              <>
                <button
                  type="button"
                  onMouseEnter={() => setInteractiveHover(true)}
                  onMouseLeave={() => {
                    setInteractiveHover(false)
                    setInteractivePressed(false)
                  }}
                  onMouseDown={() => setInteractivePressed(true)}
                  onMouseUp={() => setInteractivePressed(false)}
                  className="flex shrink-0 cursor-pointer items-center justify-center text-xs font-semibold tracking-wider select-none"
                  style={{
                    ...buildNineSliceStyle(
                      toImgSrc(
                        (buttonBake ?? activeBake).previewUrl || (buttonBake ?? activeBake).dataUrl,
                      ),
                      plate,
                      220,
                      48,
                    ),
                    color: textColor,
                  }}
                >
                  {t.uiChrome.stressButton}
                </button>

                <div
                  className="flex shrink-0 flex-col justify-between"
                  style={{
                    ...buildNineSliceStyle(
                      toImgSrc(activeBake.previewUrl || activeBake.dataUrl),
                      plate,
                      320,
                      160,
                    ),
                    color: textColor,
                  }}
                >
                  <div className="text-xs font-semibold tracking-wider">
                    {t.uiChrome.stressModalTitle}
                  </div>
                  <p className="text-xs leading-relaxed" style={{ color: mutedTextColor }}>
                    {t.uiChrome.stressModalBody}
                  </p>
                </div>

                <div
                  className="flex shrink-0 flex-col justify-between"
                  style={{
                    ...buildNineSliceStyle(
                      toImgSrc(activeBake.previewUrl || activeBake.dataUrl),
                      plate,
                      150,
                      180,
                    ),
                    color: textColor,
                  }}
                >
                  <div className="text-[11px] font-semibold tracking-wider">
                    {t.uiChrome.stressCardTitle}
                  </div>
                  <p className="text-[11px]" style={{ color: mutedTextColor }}>
                    {t.uiChrome.stressCardBody}
                  </p>
                </div>
              </>
            ) : (
              <span className="py-6 text-xs" style={{ color: mutedTextColor }}>
                {t.uiChrome.noBakedPreview}
              </span>
            )}
          </AppHorizontalScroll>
        </AppCardContent>
      </AppCard>
    </div>
  )
}
