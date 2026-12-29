import { useEffect, useRef, useState } from 'react'
import {
  AppSegmentedControl,
  AppSlider,
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@gewuyou/gkit-ui'
import {
  AppBackdropSwitcher,
  getMediaBackdropStyle,
  MediaViewportCanvas,
  type MediaBackdropId,
} from '@gewuyou/gkit-ui/media'
import { Check, Eye, RotateCcw, ShieldAlert, X } from 'lucide-react'
import {
  ApiError,
  type AssetDomain,
  type FeedbackStatus,
  type ReviewAnnotation,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { useI18n } from '@/locales'
import { CompareAnnotationsPanel } from './CompareAnnotationsPanel'

export interface CompareTarget {
  id: string
  workspaceSlug?: string
  domain?: AssetDomain
  name: string
  relPath?: string
  mimeType?: string
  previewUrl?: string
  headPreviewUrl?: string
  status?: FeedbackStatus
  annotations?: readonly ReviewAnnotation[]
}

export interface CompareLightboxProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  target: CompareTarget | null
  onVerdict?: (status: FeedbackStatus, opts?: { force?: boolean }) => Promise<void> | void
}

type CompareMode = 'side-by-side' | 'split' | 'flicker' | 'diff'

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
  const showToast = useAppStore((s) => s.showToast)

  const [mode, setMode] = useState<CompareMode>('side-by-side')
  const [backdrop, setBackdrop] = useState<MediaBackdropId>('checker')
  const [splitPct, setSplitPct] = useState(50)
  const [holdingHead, setHoldingHead] = useState(false)
  const [diffError, setDiffError] = useState<string | null>(null)
  const [annotations, setAnnotations] = useState<ReviewAnnotation[]>([])
  const [pendingPin, setPendingPin] = useState<{ x: number; y: number } | null>(null)
  const [conflictBlocked, setConflictBlocked] = useState(false)
  const diffCanvasRef = useRef<HTMLCanvasElement | null>(null)

  const isAudio = isAudioMime(target?.mimeType, target?.previewUrl)
  const isVideo = isVideoMime(target?.mimeType, target?.previewUrl)
  const hasHead = Boolean(target?.headPreviewUrl)
  const canAnnotate = Boolean(target?.workspaceSlug && target?.domain && target?.id)

  useEffect(() => {
    setAnnotations([...(target?.annotations ?? [])])
    setPendingPin(null)
    setConflictBlocked(false)
  }, [target])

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

  const handleVerdictClick = async (status: FeedbackStatus, force = false) => {
    if (!onVerdict) return
    try {
      await onVerdict(status, { force })
      setConflictBlocked(false)
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        setConflictBlocked(true)
        return
      }
      if (err instanceof Error) showToast('error', err.message)
    }
  }

  const handleImagePinClick = (e: React.MouseEvent<HTMLButtonElement>) => {
    if (!canAnnotate) return
    const rect = e.currentTarget.getBoundingClientRect()
    if (rect.width <= 0 || rect.height <= 0) return
    const x = Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width))
    const y = Math.max(0, Math.min(1, (e.clientY - rect.top) / rect.height))
    setPendingPin({ x: Number(x.toFixed(3)), y: Number(y.toFixed(3)) })
  }

  const pinMarkers = annotations.filter((a) => a.coords && !a.resolved)

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent scrollable={false} closeLabel={t.app.close} size="5xl">
        <DialogHeader sticky>
          <DialogTitle className="flex flex-wrap items-center gap-2">
            <span>{target?.name ?? t.compare.title}</span>
            {target?.relPath ? (
              <span className="font-mono text-xs font-normal text-[var(--app-fg-muted)]">
                {target.relPath}
              </span>
            ) : null}
          </DialogTitle>
          <DialogDescription className="sr-only">{t.compare.title}</DialogDescription>
        </DialogHeader>

        <DialogBody>
          {target ? (
            <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_280px]">
              <div className="min-w-0 space-y-3">
                {!isAudio && !isVideo ? (
                  <div className="flex min-w-0 flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)]/50 p-2">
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
                    <AppBackdropSwitcher value={backdrop} onChange={setBackdrop} size="xs" />
                  </div>
                ) : null}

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
                    style={getMediaBackdropStyle('dark')}
                  >
                    {target.previewUrl ? (
                      <video controls src={target.previewUrl} className="max-h-[52vh] max-w-full" />
                    ) : null}
                  </div>
                ) : mode === 'side-by-side' ? (
                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <div className="overflow-hidden rounded-xl border border-[var(--app-border)] bg-[var(--app-surface)]">
                      <div className="flex items-center justify-between border-b border-[var(--app-border)] px-3 py-1.5">
                        <AppBadge tone="neutral">{t.compare.beforeHead}</AppBadge>
                      </div>
                      <MediaViewportCanvas backdrop={backdrop} defaultPixelated height={300}>
                        {hasHead ? (
                          <img
                            src={target.headPreviewUrl}
                            alt={t.compare.beforeHead}
                            className="max-h-[260px] max-w-full object-contain [image-rendering:pixelated]"
                          />
                        ) : (
                          <span className="rounded-lg border border-[var(--app-border)] bg-[var(--app-surface)] px-3 py-1.5 text-xs text-[var(--app-fg-muted)]">
                            {t.compare.noHeadBaseline}
                          </span>
                        )}
                      </MediaViewportCanvas>
                    </div>
                    <div className="overflow-hidden rounded-xl border border-[var(--app-border)] bg-[var(--app-surface)]">
                      <div className="flex items-center justify-between border-b border-[var(--app-border)] px-3 py-1.5">
                        <AppBadge tone="primary">{t.compare.afterCurrent}</AppBadge>
                      </div>
                      <MediaViewportCanvas backdrop={backdrop} defaultPixelated height={300}>
                        <button
                          type="button"
                          aria-label={t.p1.reviewPinHint}
                          onClick={handleImagePinClick}
                          className="relative inline-block cursor-crosshair border-0 bg-transparent p-0"
                        >
                          {target.previewUrl ? (
                            <img
                              src={target.previewUrl}
                              alt={t.compare.afterCurrent}
                              className="max-h-[260px] max-w-full object-contain [image-rendering:pixelated]"
                            />
                          ) : null}
                          {pinMarkers.map((pin, idx) => (
                            <span
                              key={pin.id}
                              style={{
                                left: `${(pin.coords!.x * 100).toFixed(1)}%`,
                                top: `${(pin.coords!.y * 100).toFixed(1)}%`,
                              }}
                              className="pointer-events-none absolute inline-flex h-5 w-5 -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-full border border-[var(--app-surface)] bg-[var(--app-primary)] font-mono text-[10px] font-bold text-[var(--app-on-primary)]"
                            >
                              {idx + 1}
                            </span>
                          ))}
                          {pendingPin ? (
                            <span
                              style={{
                                left: `${(pendingPin.x * 100).toFixed(1)}%`,
                                top: `${(pendingPin.y * 100).toFixed(1)}%`,
                              }}
                              className="pointer-events-none absolute h-4 w-4 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-[var(--app-warning)] bg-[var(--app-warning-soft)]"
                            />
                          ) : null}
                        </button>
                      </MediaViewportCanvas>
                    </div>
                  </div>
                ) : mode === 'split' ? (
                  <div className="space-y-2">
                    <div
                      className="relative flex min-h-[300px] items-center justify-center overflow-hidden rounded-lg border border-[var(--app-border)] p-4"
                      style={getMediaBackdropStyle(backdrop)}
                    >
                      {target.previewUrl ? (
                        <img
                          src={target.previewUrl}
                          alt={t.compare.afterCurrent}
                          className="max-h-[280px] max-w-full object-contain [image-rendering:pixelated]"
                        />
                      ) : null}
                      {hasHead ? (
                        <div
                          className="pointer-events-none absolute inset-0 flex items-center justify-center p-4"
                          style={{ clipPath: `inset(0 ${100 - splitPct}% 0 0)` }}
                        >
                          <img
                            src={target.headPreviewUrl}
                            alt={t.compare.beforeHead}
                            className="max-h-[280px] max-w-full object-contain [image-rendering:pixelated]"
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
                    <MediaViewportCanvas backdrop={backdrop} defaultPixelated height={320}>
                      <img
                        src={holdingHead && hasHead ? target.headPreviewUrl : target.previewUrl}
                        alt={target.name}
                        className="max-h-[280px] max-w-full object-contain [image-rendering:pixelated]"
                      />
                    </MediaViewportCanvas>
                  </div>
                ) : (
                  <MediaViewportCanvas backdrop={backdrop} defaultPixelated height={320}>
                    {diffError ? (
                      <span className="rounded-lg border border-[var(--app-border)] bg-[var(--app-surface)] px-3 py-1.5 text-xs text-[var(--app-fg-muted)]">
                        {diffError}
                      </span>
                    ) : (
                      <canvas ref={diffCanvasRef} className="[image-rendering:pixelated]" />
                    )}
                  </MediaViewportCanvas>
                )}
              </div>

              <CompareAnnotationsPanel
                workspaceSlug={target.workspaceSlug}
                domain={target.domain}
                assetId={target.id}
                isTimeBased={isAudio || isVideo}
                annotations={annotations}
                pendingPin={pendingPin}
                onAnnotationsChange={setAnnotations}
                onClearPendingPin={() => setPendingPin(null)}
              />
            </div>
          ) : null}
        </DialogBody>

        <DialogFooter sticky className="flex-wrap justify-between gap-2">
          {onVerdict ? (
            <div className="flex shrink-0 flex-wrap items-center gap-1.5">
              <AppButton
                size="sm"
                variant="soft"
                onClick={() => void handleVerdictClick('approved')}
              >
                <Check className="h-3.5 w-3.5" />
                {t.verdictBar.approve}
              </AppButton>
              <AppButton
                size="sm"
                variant="secondary"
                onClick={() => void handleVerdictClick('revise')}
              >
                <RotateCcw className="h-3.5 w-3.5" />
                {t.verdictBar.revise}
              </AppButton>
              <AppButton
                size="sm"
                variant="ghost"
                onClick={() => void handleVerdictClick('dropped')}
              >
                <X className="h-3.5 w-3.5" />
                {t.verdictBar.drop}
              </AppButton>
              {conflictBlocked ? (
                <AppButton
                  size="sm"
                  variant="danger"
                  onClick={() => void handleVerdictClick('approved', true)}
                >
                  <ShieldAlert className="h-3.5 w-3.5" />
                  {t.p1.reviewForceApprove}
                </AppButton>
              ) : null}
            </div>
          ) : (
            <div />
          )}
          <AppButton size="sm" variant="secondary" onClick={() => onOpenChange(false)}>
            {t.app.close}
          </AppButton>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
