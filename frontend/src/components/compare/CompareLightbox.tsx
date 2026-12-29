import { useEffect, useRef, useState } from 'react'
import { AppSegmentedControl } from '@gewuyou/gkit-ui'
import { Check, Eye, RotateCcw, X } from 'lucide-react'
import type { FeedbackStatus } from '@/api/client'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import {
  AppDialog,
  AppDialogBody,
  AppDialogContent,
  AppDialogDescription,
  AppDialogFooter,
  AppDialogHeader,
  AppDialogTitle,
} from '@/components/AppDialog'
import { AppScrollArea } from '@/components/AppScrollArea'
import { AppSlider } from '@/components/AppSlider'
import { useI18n } from '@/locales'
import { BackdropSwitcher, getBackdropStyle, type PreviewBackdrop } from './BackdropSwitcher'

export interface CompareTarget {
  id: string
  name: string
  relPath?: string
  mimeType?: string
  previewUrl?: string
  headPreviewUrl?: string
  status?: FeedbackStatus
}

export interface CompareLightboxProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  target: CompareTarget | null
  onVerdict?: (status: FeedbackStatus) => void
}

type CompareMode = 'side-by-side' | 'split' | 'flicker' | 'diff'
type ZoomLevel = 'fit' | 1 | 2 | 4

function isAudioMime(mime?: string, url?: string): boolean {
  if (mime?.startsWith('audio/')) return true
  return Boolean(url && /\.(?:wav|ogg|mp3|flac|m4a)(?:$|\?)/i.test(url))
}

function isVideoMime(mime?: string, url?: string): boolean {
  if (mime?.startsWith('video/')) return true
  return Boolean(url && /\.(?:mp4|webm|mov)(?:$|\?)/i.test(url))
}

function isEditableElement(el: EventTarget | null): boolean {
  if (!(el instanceof HTMLElement)) return false
  const tag = el.tagName
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || el.isContentEditable
}

export function CompareLightbox({ open, onOpenChange, target, onVerdict }: CompareLightboxProps) {
  const { t } = useI18n()
  const [mode, setMode] = useState<CompareMode>('side-by-side')
  const [backdrop, setBackdrop] = useState<PreviewBackdrop>('checker')
  const [zoom, setZoom] = useState<ZoomLevel>('fit')
  const [splitPct, setSplitPct] = useState(50)
  const [holdingHead, setHoldingHead] = useState(false)
  const [diffError, setDiffError] = useState<string | null>(null)
  const diffCanvasRef = useRef<HTMLCanvasElement | null>(null)

  const isAudio = isAudioMime(target?.mimeType, target?.previewUrl)
  const isVideo = isVideoMime(target?.mimeType, target?.previewUrl)
  const hasHead = Boolean(target?.headPreviewUrl)

  useEffect(() => {
    if (!open) {
      setHoldingHead(false)
      return
    }
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.ctrlKey || e.metaKey || e.altKey || isEditableElement(e.target)) return
      if (e.key.toLowerCase() === 'c' && !e.repeat) setHoldingHead(true)
    }
    const onKeyUp = (e: KeyboardEvent) => {
      if (e.key.toLowerCase() === 'c') setHoldingHead(false)
    }
    const onBlur = () => setHoldingHead(false)
    window.addEventListener('keydown', onKeyDown)
    window.addEventListener('keyup', onKeyUp)
    window.addEventListener('blur', onBlur)
    return () => {
      window.removeEventListener('keydown', onKeyDown)
      window.removeEventListener('keyup', onKeyUp)
      window.removeEventListener('blur', onBlur)
    }
  }, [open])

  useEffect(() => {
    if (
      !open ||
      mode !== 'diff' ||
      isAudio ||
      isVideo ||
      !target?.previewUrl ||
      !target.headPreviewUrl
    ) {
      return
    }
    let cancelled = false
    setDiffError(null)
    const imgA = new Image()
    const imgB = new Image()
    imgA.crossOrigin = 'anonymous'
    imgB.crossOrigin = 'anonymous'
    let loaded = 0
    const tryDraw = () => {
      loaded++
      if (loaded < 2 || cancelled) return
      const canvas = diffCanvasRef.current
      if (!canvas) return
      const w = Math.max(imgA.naturalWidth, imgB.naturalWidth)
      const h = Math.max(imgA.naturalHeight, imgB.naturalHeight)
      if (w === 0 || h === 0) return
      canvas.width = w
      canvas.height = h
      const ctx = canvas.getContext('2d')
      if (!ctx) return
      const cA = document.createElement('canvas')
      const cB = document.createElement('canvas')
      cA.width = w
      cA.height = h
      cB.width = w
      cB.height = h
      const ctxA = cA.getContext('2d')
      const ctxB = cB.getContext('2d')
      if (!ctxA || !ctxB) return
      ctxA.drawImage(imgA, 0, 0)
      ctxB.drawImage(imgB, 0, 0)
      try {
        const dA = ctxA.getImageData(0, 0, w, h).data
        const dB = ctxB.getImageData(0, 0, w, h).data
        const out = ctx.createImageData(w, h)
        for (let i = 0; i < dA.length; i += 4) {
          const delta =
            Math.abs(dA[i] - dB[i]) +
            Math.abs(dA[i + 1] - dB[i + 1]) +
            Math.abs(dA[i + 2] - dB[i + 2]) +
            Math.abs(dA[i + 3] - dB[i + 3])
          if (delta > 6) {
            out.data[i] = 240
            out.data[i + 1] = Math.max(0, 220 - Math.min(220, delta))
            out.data[i + 2] = 60
            out.data[i + 3] = 235
          } else {
            out.data[i] = dB[i]
            out.data[i + 1] = dB[i + 1]
            out.data[i + 2] = dB[i + 2]
            out.data[i + 3] = Math.round(dB[i + 3] * 0.25)
          }
        }
        ctx.putImageData(out, 0, 0)
      } catch {
        setDiffError(t.compare.diffUnavailable)
      }
    }
    imgA.onload = tryDraw
    imgB.onload = tryDraw
    imgA.onerror = () => !cancelled && setDiffError(t.compare.noHeadBaseline)
    imgB.onerror = () => !cancelled && setDiffError(t.compare.diffUnavailable)
    imgA.src = target.headPreviewUrl
    imgB.src = target.previewUrl
    return () => {
      cancelled = true
    }
  }, [open, mode, isAudio, isVideo, target, t.compare.diffUnavailable, t.compare.noHeadBaseline])

  const imgStyle =
    zoom === 'fit'
      ? {
          minHeight: '140px',
          maxWidth: '100%',
          maxHeight: '52vh',
          objectFit: 'contain' as const,
          imageRendering: 'pixelated' as const,
        }
      : {
          transform: `scale(${zoom})`,
          transformOrigin: 'center center',
          imageRendering: 'pixelated' as const,
        }

  return (
    <AppDialog open={open} onOpenChange={onOpenChange}>
      <AppDialogContent scrollable={false} closeLabel={t.app.close} size="5xl">
        <AppDialogHeader sticky>
          <AppDialogTitle className="flex flex-wrap items-center gap-2">
            <span>{target?.name ?? t.compare.title}</span>
            {target?.relPath ? (
              <span className="font-mono text-xs font-normal text-[var(--app-fg-muted)]">
                {target.relPath}
              </span>
            ) : null}
          </AppDialogTitle>
          <AppDialogDescription className="sr-only">{t.compare.title}</AppDialogDescription>
        </AppDialogHeader>

        <AppDialogBody>
          {target ? (
            <div className="space-y-3">
              {/* Single-Row Controls Bar */}
              {!isAudio && !isVideo ? (
                <div className="flex min-w-0 flex-wrap items-center gap-2 rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)]/50 p-2">
                  <AppSegmentedControl
                    size="xs"
                    scrollable
                    value={mode}
                    onValueChange={setMode}
                    options={[
                      { value: 'side-by-side', label: t.compare.modeSideBySide },
                      { value: 'split', label: t.compare.modeSplit },
                      { value: 'flicker', label: t.compare.modeFlicker },
                      { value: 'diff', label: t.compare.modeDiff },
                    ]}
                  />
                  <BackdropSwitcher value={backdrop} onChange={setBackdrop} />
                  <AppSegmentedControl
                    size="xs"
                    value={String(zoom)}
                    onValueChange={(val) =>
                      setZoom(val === 'fit' ? 'fit' : (Number(val) as ZoomLevel))
                    }
                    options={[
                      { value: 'fit', label: t.compare.zoomFit },
                      { value: '1', label: '1x' },
                      { value: '2', label: '2x' },
                      { value: '4', label: '4x' },
                    ]}
                  />
                </div>
              ) : null}

              {/* Stage */}
              {isAudio ? (
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <div className="space-y-2 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-4">
                    <div className="text-xs font-semibold text-[var(--app-fg)]">
                      {t.compare.audioBefore}
                    </div>
                    {target.headPreviewUrl ? (
                      <audio controls src={target.headPreviewUrl} className="w-full" />
                    ) : (
                      <p className="text-xs text-[var(--app-fg-muted)]">
                        {t.compare.noHeadBaseline}
                      </p>
                    )}
                  </div>
                  <div className="space-y-2 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-4">
                    <div className="text-xs font-semibold text-[var(--app-fg)]">
                      {t.compare.audioAfter}
                    </div>
                    {target.previewUrl ? (
                      <audio controls src={target.previewUrl} className="w-full" />
                    ) : null}
                  </div>
                </div>
              ) : isVideo ? (
                <div
                  className="flex items-center justify-center rounded-lg border border-[var(--app-border)] p-3"
                  style={getBackdropStyle('dark')}
                >
                  {target.previewUrl ? (
                    <video controls src={target.previewUrl} className="max-h-[56vh] max-w-full" />
                  ) : null}
                </div>
              ) : mode === 'side-by-side' ? (
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <div className="overflow-hidden rounded-xl border border-[var(--app-border)] bg-[var(--app-surface)]">
                    <div className="flex items-center justify-between border-b border-[var(--app-border)] px-3 py-2">
                      <AppBadge tone="neutral">{t.compare.beforeHead}</AppBadge>
                    </div>
                    <AppScrollArea
                      orientation="both"
                      className="h-[320px]"
                      style={getBackdropStyle(backdrop)}
                    >
                      <div className="flex min-h-[320px] min-w-full items-center justify-center p-4">
                        {hasHead ? (
                          <img
                            src={target.headPreviewUrl}
                            alt={t.compare.beforeHead}
                            style={imgStyle}
                          />
                        ) : (
                          <span className="rounded-lg border border-[var(--app-border)] bg-[var(--app-surface)] px-3 py-1.5 text-xs text-[var(--app-fg-muted)] shadow-xs">
                            {t.compare.noHeadBaseline}
                          </span>
                        )}
                      </div>
                    </AppScrollArea>
                  </div>
                  <div className="overflow-hidden rounded-xl border border-[var(--app-border)] bg-[var(--app-surface)]">
                    <div className="flex items-center justify-between border-b border-[var(--app-border)] px-3 py-2">
                      <AppBadge tone="primary">{t.compare.afterCurrent}</AppBadge>
                    </div>
                    <AppScrollArea
                      orientation="both"
                      className="h-[320px]"
                      style={getBackdropStyle(backdrop)}
                    >
                      <div className="flex min-h-[320px] min-w-full items-center justify-center p-4">
                        {target.previewUrl ? (
                          <img
                            src={target.previewUrl}
                            alt={t.compare.afterCurrent}
                            style={imgStyle}
                          />
                        ) : null}
                      </div>
                    </AppScrollArea>
                  </div>
                </div>
              ) : mode === 'split' ? (
                <div className="space-y-2">
                  <div
                    className="relative flex min-h-[300px] items-center justify-center overflow-hidden rounded-lg border border-[var(--app-border)] p-4"
                    style={getBackdropStyle(backdrop)}
                  >
                    {target.previewUrl ? (
                      <img src={target.previewUrl} alt={t.compare.afterCurrent} style={imgStyle} />
                    ) : null}
                    {hasHead ? (
                      <div
                        className="pointer-events-none absolute inset-0 flex items-center justify-center p-4"
                        style={{ clipPath: `inset(0 ${100 - splitPct}% 0 0)` }}
                      >
                        <img
                          src={target.headPreviewUrl}
                          alt={t.compare.beforeHead}
                          style={imgStyle}
                        />
                      </div>
                    ) : null}
                  </div>
                  <AppSlider
                    min={0}
                    max={100}
                    step={1}
                    value={splitPct}
                    onValueChange={setSplitPct}
                    ariaLabel={t.compare.modeSplit}
                  />
                </div>
              ) : mode === 'flicker' ? (
                <div className="space-y-2">
                  <div className="flex items-center justify-between">
                    <span className="text-xs text-[var(--app-fg-muted)]">
                      {t.compare.flickerHint}
                    </span>
                    <AppButton
                      size="sm"
                      variant={holdingHead ? 'primary' : 'secondary'}
                      disabled={!hasHead}
                      onMouseDown={() => setHoldingHead(true)}
                      onMouseUp={() => setHoldingHead(false)}
                      onMouseLeave={() => setHoldingHead(false)}
                    >
                      <Eye className="h-3.5 w-3.5" />
                      {holdingHead && hasHead ? t.compare.holdingHead : t.compare.showingCurrent}
                    </AppButton>
                  </div>
                  <AppScrollArea
                    orientation="both"
                    className="h-[340px] rounded-xl border border-[var(--app-border)]"
                    style={getBackdropStyle(backdrop)}
                  >
                    <div className="flex min-h-[340px] min-w-full items-center justify-center p-4">
                      <img
                        src={holdingHead && hasHead ? target.headPreviewUrl : target.previewUrl}
                        alt={target.name}
                        style={imgStyle}
                      />
                    </div>
                  </AppScrollArea>
                </div>
              ) : (
                <AppScrollArea
                  orientation="both"
                  className="h-[340px] rounded-xl border border-[var(--app-border)]"
                  style={getBackdropStyle(backdrop)}
                >
                  <div className="flex min-h-[340px] min-w-full items-center justify-center p-4">
                    {diffError ? (
                      <span className="rounded-lg border border-[var(--app-border)] bg-[var(--app-surface)] px-3 py-1.5 text-xs text-[var(--app-fg-muted)] shadow-xs">
                        {diffError}
                      </span>
                    ) : (
                      <canvas ref={diffCanvasRef} style={imgStyle} />
                    )}
                  </div>
                </AppScrollArea>
              )}
            </div>
          ) : null}
        </AppDialogBody>

        <AppDialogFooter sticky className="justify-between">
          {onVerdict ? (
            <div className="flex shrink-0 flex-wrap items-center gap-1.5">
              <AppButton size="sm" variant="soft" onClick={() => onVerdict('approved')}>
                <Check className="h-3.5 w-3.5" />
                {t.verdictBar.approve}
              </AppButton>
              <AppButton size="sm" variant="secondary" onClick={() => onVerdict('revise')}>
                <RotateCcw className="h-3.5 w-3.5" />
                {t.verdictBar.revise}
              </AppButton>
              <AppButton size="sm" variant="ghost" onClick={() => onVerdict('dropped')}>
                <X className="h-3.5 w-3.5" />
                {t.verdictBar.drop}
              </AppButton>
            </div>
          ) : (
            <div />
          )}
          <AppButton size="sm" variant="secondary" onClick={() => onOpenChange(false)}>
            {t.app.close}
          </AppButton>
        </AppDialogFooter>
      </AppDialogContent>
    </AppDialog>
  )
}
