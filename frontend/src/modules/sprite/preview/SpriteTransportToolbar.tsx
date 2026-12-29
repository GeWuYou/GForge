import { AppSelect, AppSlider, Button } from '@gewuyou/gkit-ui'
import { BoxSelect, ChevronLeft, ChevronRight, Crosshair, Layers, Pause, Play } from 'lucide-react'
import { useI18n } from '@/locales'
import type { SpritePlaybackMode } from './useSpriteSandboxPlayback'

const PLAYBACK_MODES: readonly SpritePlaybackMode[] = ['loop', 'once', 'pingpong']
export const SPRITE_ZOOM_LEVELS = [1, 2, 3, 4, 6, 8, 12, 16] as const
export type SpriteZoomLevel = (typeof SPRITE_ZOOM_LEVELS)[number]

export interface SpriteTransportToolbarProps {
  activeRow: number
  rowOptions: Array<{ value: string; label: string }>
  playing: boolean
  playbackMode: SpritePlaybackMode
  fps: number
  zoom: SpriteZoomLevel
  onionSkin: boolean
  showCrosshair: boolean
  showHitbox: boolean
  onActiveRowChange: (row: number) => void
  onPrevFrame: () => void
  onTogglePlay: () => void
  onNextFrame: () => void
  onPlaybackModeChange: (mode: SpritePlaybackMode) => void
  onFpsChange: (fps: number) => void
  onZoomChange: (zoom: SpriteZoomLevel) => void
  onToggleOnionSkin: () => void
  onToggleCrosshair: () => void
  onToggleHitbox: () => void
}

export function SpriteTransportToolbar({
  activeRow,
  rowOptions,
  playing,
  playbackMode,
  fps,
  zoom,
  onionSkin,
  showCrosshair,
  showHitbox,
  onActiveRowChange,
  onPrevFrame,
  onTogglePlay,
  onNextFrame,
  onPlaybackModeChange,
  onFpsChange,
  onZoomChange,
  onToggleOnionSkin,
  onToggleCrosshair,
  onToggleHitbox,
}: SpriteTransportToolbarProps) {
  const { t } = useI18n()

  return (
    <div className="flex flex-wrap items-center gap-2">
      <AppSelect
        layout="compact"
        value={String(activeRow)}
        onValueChange={(v) => onActiveRowChange(Number(v))}
        ariaLabel={t.sprite.rowLabel}
        options={rowOptions}
      />

      <div className="flex items-center gap-1">
        <Button size="sm" variant="secondary" aria-label={t.sprite.prevFrame} onClick={onPrevFrame}>
          <ChevronLeft className="h-3.5 w-3.5" />
        </Button>
        <Button size="sm" variant={playing ? 'soft' : 'default'} onClick={onTogglePlay}>
          {playing ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
          {playing ? t.sprite.pause : t.sprite.play}
        </Button>
        <Button size="sm" variant="secondary" aria-label={t.sprite.nextFrame} onClick={onNextFrame}>
          <ChevronRight className="h-3.5 w-3.5" />
        </Button>
      </div>

      <AppSelect
        layout="compact"
        value={playbackMode}
        onValueChange={(v) => onPlaybackModeChange(v as SpritePlaybackMode)}
        ariaLabel={t.wave3.spritePlaybackModeLabel}
        options={PLAYBACK_MODES.map((m) => ({
          value: m,
          label: t.wave3.spritePlaybackModes[m],
        }))}
      />

      <div className="flex items-center gap-2">
        <span className="font-mono text-xs text-[var(--app-fg-muted)]">
          {t.sprite.fpsLabel}: {fps}
        </span>
        <div className="w-24">
          <AppSlider
            value={fps}
            min={1}
            max={60}
            step={1}
            ariaLabel={t.sprite.fpsLabel}
            onValueChange={onFpsChange}
          />
        </div>
      </div>

      <AppSelect
        layout="compact"
        value={String(zoom)}
        onValueChange={(v) => onZoomChange(Number(v) as SpriteZoomLevel)}
        ariaLabel={t.p1.mediaVfxZoom}
        className="h-8 w-20 font-mono text-xs"
        options={SPRITE_ZOOM_LEVELS.map((z) => ({ value: String(z), label: `${z}×` }))}
      />

      <Button size="sm" variant={onionSkin ? 'soft' : 'secondary'} onClick={onToggleOnionSkin}>
        <Layers className="h-3.5 w-3.5" />
        {t.sprite.onionSkin}
      </Button>

      <Button size="sm" variant={showCrosshair ? 'soft' : 'secondary'} onClick={onToggleCrosshair}>
        <Crosshair className="h-3.5 w-3.5" />
        {t.sprite.crosshair}
      </Button>

      <Button
        size="sm"
        variant={showHitbox ? 'soft' : 'secondary'}
        aria-pressed={showHitbox}
        onClick={onToggleHitbox}
      >
        <BoxSelect className="h-3.5 w-3.5" />
        {t.p1.spriteHitbox}
      </Button>
    </div>
  )
}
