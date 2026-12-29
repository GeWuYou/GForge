import { useMemo, useRef, useState, type CSSProperties } from 'react'
import { AppHorizontalScroll, AppScrollArea } from '@gewuyou/gkit-ui'
import {
  AppBackdropSwitcher,
  DEFAULT_MEDIA_BACKDROPS,
  getMediaBackdropStyle,
  type MediaBackdropId,
  type MediaBackdropPreset,
} from '@gewuyou/gkit-ui/media'
import { Eye, Grid3X3, Layers } from 'lucide-react'
import type {
  BakedPlatePreview,
  UiChromeMargins,
  UiChromePlateSpec,
  UiChromePlateState,
} from '@/api/client'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { useI18n } from '@/locales'
import { CHROME_BACKDROP_HEX } from './chromeDefaults'

const ALL_STATES: readonly UiChromePlateState[] = ['normal', 'hover', 'pressed', 'disabled']

export interface ChromePreviewCanvasProps {
  plate: UiChromePlateSpec
  backdropHex: string
  bakedPlates: readonly BakedPlatePreview[]
  activeState: UiChromePlateState
  onActiveStateChange: (state: UiChromePlateState) => void
  onUpdateMargins?: (next: UiChromeMargins) => void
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
  onUpdateMargins,
}: ChromePreviewCanvasProps) {
  const { t } = useI18n()
  const [backdrop, setBackdrop] = useState<MediaBackdropId>('dark')
  const [showGuides, setShowGuides] = useState(true)
  const [interactiveHover, setInteractiveHover] = useState(false)
  const [interactivePressed, setInteractivePressed] = useState(false)
  const dragSideRef = useRef<{
    side: keyof UiChromeMargins
    scale: number
    startClient: number
    startVal: number
  } | null>(null)

  const backdropPresets = useMemo<MediaBackdropPreset[]>(
    () => [
      ...DEFAULT_MEDIA_BACKDROPS,
      {
        id: 'game',
        label: t.uiChrome.backdrops.game,
        style: { backgroundColor: backdropHex || CHROME_BACKDROP_HEX.dark },
      },
    ],
    [backdropHex, t.uiChrome.backdrops.game],
  )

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

  const backdropStyle = getMediaBackdropStyle(backdrop, backdropPresets)
  const isLightBackdrop = backdrop === 'light' || backdrop === 'white'
  const textColor = isLightBackdrop ? '#111827' : '#F3F6FC'
  const mutedTextColor = isLightBackdrop ? '#4B5563' : '#CBD5E1'

  const startMarginDrag = (
    e: React.PointerEvent<HTMLDivElement>,
    side: keyof UiChromeMargins,
    scale: number,
  ) => {
    if (!onUpdateMargins) return
    e.preventDefault()
    e.stopPropagation()
    e.currentTarget.setPointerCapture?.(e.pointerId)
    dragSideRef.current = {
      side,
      scale,
      startClient: side === 'left' || side === 'right' ? e.clientX : e.clientY,
      startVal: plate.margins[side],
    }
  }

  const moveMarginDrag = (e: React.PointerEvent<HTMLDivElement>) => {
    const drag = dragSideRef.current
    if (!drag || !onUpdateMargins) return
    const current = drag.side === 'left' || drag.side === 'right' ? e.clientX : e.clientY
    const rawDelta = (current - drag.startClient) / drag.scale
    const signedDelta = drag.side === 'right' || drag.side === 'bottom' ? -rawDelta : rawDelta
    const maxBound =
      drag.side === 'left' || drag.side === 'right'
        ? Math.max(0, Math.floor(plate.width / 2) - 1)
        : Math.max(0, Math.floor(plate.height / 2) - 1)
    const nextVal = Math.max(0, Math.min(maxBound, Math.round(drag.startVal + signedDelta)))
    if (nextVal !== plate.margins[drag.side]) {
      onUpdateMargins({ ...plate.margins, [drag.side]: nextVal })
    }
  }

  const endMarginDrag = (e: React.PointerEvent<HTMLDivElement>) => {
    dragSideRef.current = null
    e.currentTarget.releasePointerCapture?.(e.pointerId)
  }

  const renderTile = (scale: 1 | 2, label: string) => {
    const w = plate.width * scale
    const h = plate.height * scale
    const m = plate.margins
    const c = plate.contentMargins
    const interactive = scale === 2 && Boolean(onUpdateMargins)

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
          className="h-[196px] rounded-[var(--app-radius-control)] border border-[var(--app-border)]"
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
                <div className="absolute inset-0">
                  <div
                    role={interactive ? 'slider' : undefined}
                    aria-label={interactive ? 'Drag left 9-slice margin' : undefined}
                    aria-valuenow={interactive ? m.left : undefined}
                    onPointerDown={
                      interactive ? (e) => startMarginDrag(e, 'left', scale) : undefined
                    }
                    onPointerMove={interactive ? moveMarginDrag : undefined}
                    onPointerUp={interactive ? endMarginDrag : undefined}
                    className={`absolute top-0 bottom-0 border-l-2 border-dashed ${interactive ? 'w-2 -translate-x-1 cursor-ew-resize' : 'pointer-events-none'}`}
                    style={{ left: m.left * scale, borderColor: '#38BDF8' }}
                  />
                  <div
                    role={interactive ? 'slider' : undefined}
                    aria-label={interactive ? 'Drag right 9-slice margin' : undefined}
                    aria-valuenow={interactive ? m.right : undefined}
                    onPointerDown={
                      interactive ? (e) => startMarginDrag(e, 'right', scale) : undefined
                    }
                    onPointerMove={interactive ? moveMarginDrag : undefined}
                    onPointerUp={interactive ? endMarginDrag : undefined}
                    className={`absolute top-0 bottom-0 border-r-2 border-dashed ${interactive ? 'w-2 translate-x-1 cursor-ew-resize' : 'pointer-events-none'}`}
                    style={{ right: m.right * scale, borderColor: '#38BDF8' }}
                  />
                  <div
                    role={interactive ? 'slider' : undefined}
                    aria-label={interactive ? 'Drag top 9-slice margin' : undefined}
                    aria-valuenow={interactive ? m.top : undefined}
                    onPointerDown={
                      interactive ? (e) => startMarginDrag(e, 'top', scale) : undefined
                    }
                    onPointerMove={interactive ? moveMarginDrag : undefined}
                    onPointerUp={interactive ? endMarginDrag : undefined}
                    className={`absolute right-0 left-0 border-t-2 border-dashed ${interactive ? 'h-2 -translate-y-1 cursor-ns-resize' : 'pointer-events-none'}`}
                    style={{ top: m.top * scale, borderColor: '#38BDF8' }}
                  />
                  <div
                    role={interactive ? 'slider' : undefined}
                    aria-label={interactive ? 'Drag bottom 9-slice margin' : undefined}
                    aria-valuenow={interactive ? m.bottom : undefined}
                    onPointerDown={
                      interactive ? (e) => startMarginDrag(e, 'bottom', scale) : undefined
                    }
                    onPointerMove={interactive ? moveMarginDrag : undefined}
                    onPointerUp={interactive ? endMarginDrag : undefined}
                    className={`absolute right-0 left-0 border-b-2 border-dashed ${interactive ? 'h-2 translate-y-1 cursor-ns-resize' : 'pointer-events-none'}`}
                    style={{ bottom: m.bottom * scale, borderColor: '#38BDF8' }}
                  />
                  <div
                    className="pointer-events-none absolute border border-dotted"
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
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <span className="inline-flex items-center gap-1 text-xs font-medium text-[var(--app-fg-muted)]">
                <Eye className="h-3.5 w-3.5" />
                {t.uiChrome.backdropLabel}:
              </span>
              <AppBackdropSwitcher
                value={backdrop}
                onChange={setBackdrop}
                presets={backdropPresets}
                size="xs"
              />
            </div>
            {showGuides && onUpdateMargins ? (
              <span className="text-[11px] text-[var(--app-fg-muted)]">
                {t.p1.uiChromeGizmoHint}
              </span>
            ) : null}
          </div>

          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            {renderTile(1, t.uiChrome.nativeTile)}
            {renderTile(2, t.uiChrome.zoomedTile)}
          </div>
        </AppCardContent>
      </AppCard>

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
