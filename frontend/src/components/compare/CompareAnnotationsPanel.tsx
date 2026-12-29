import { useEffect, useRef, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { AppScrollArea, Badge, Button, Input, NumberScrubberInput, cn } from '@gewuyou/gkit-ui'
import { CheckCircle2, Clock, MapPin, Play, Send } from 'lucide-react'
import {
  addReviewAnnotation,
  replyReviewAnnotation,
  resolveReviewAnnotation,
  type AssetDomain,
  type ReviewAnnotation,
} from '@/api/client'
import { formatApiError } from '@/api/formatError'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'

function formatMsShort(ms: number): string {
  return `${(ms / 1000).toFixed(2)}s`
}

export interface CompareAnnotationsPanelProps {
  workspaceSlug?: string
  domain?: AssetDomain
  assetId: string
  isTimeBased: boolean
  annotations: readonly ReviewAnnotation[]
  pendingPin: { x: number; y: number } | null
  activePinId?: string | null
  pinNumberById?: ReadonlyMap<string, number>
  onSelectPin?: (id: string) => void
  onGetPlayheadMs?: () => number
  onSeekPlayheadMs?: (ms: number) => void
  onAnnotationsChange: (updater: (prev: ReviewAnnotation[]) => ReviewAnnotation[]) => void
  onClearPendingPin: () => void
}

export function CompareAnnotationsPanel({
  workspaceSlug,
  domain,
  assetId,
  isTimeBased,
  annotations,
  pendingPin,
  activePinId,
  pinNumberById,
  onSelectPin,
  onGetPlayheadMs,
  onSeekPlayheadMs,
  onAnnotationsChange,
  onClearPendingPin,
}: CompareAnnotationsPanelProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [pinBody, setPinBody] = useState('')
  const [rangeStartMs, setRangeStartMs] = useState(0)
  const [rangeEndMs, setRangeEndMs] = useState(500)
  const [replyDrafts, setReplyDrafts] = useState<Record<string, string>>({})
  const cardRefs = useRef<Map<string, HTMLDivElement>>(new Map())

  const canAnnotate = Boolean(workspaceSlug && domain && assetId)

  useEffect(() => {
    if (!activePinId) return
    const el = cardRefs.current.get(activePinId)
    el?.scrollIntoView?.({ block: 'nearest', behavior: 'smooth' })
  }, [activePinId])

  const addPinMutation = useMutation({
    mutationFn: () => {
      if (!workspaceSlug || !domain) throw new Error('Missing review context')
      return addReviewAnnotation(workspaceSlug, domain, assetId, {
        kind: isTimeBased ? 'timecode' : 'pin',
        coords: !isTimeBased && pendingPin ? pendingPin : undefined,
        rangeMs: isTimeBased ? [rangeStartMs, Math.max(rangeStartMs, rangeEndMs)] : undefined,
        body: pinBody.trim(),
      })
    },
    onSuccess: (created) => {
      onAnnotationsChange((prev) => [...prev, created])
      onClearPendingPin()
      setPinBody('')
      showToast('success', t.p1.reviewPinAddedToast)
      if (workspaceSlug) {
        void queryClient.invalidateQueries({ queryKey: ['reviews', workspaceSlug] })
      }
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const replyMutation = useMutation({
    mutationFn: ({ annotationId, body }: { annotationId: string; body: string }) => {
      if (!workspaceSlug || !domain) throw new Error('Missing review context')
      return replyReviewAnnotation(workspaceSlug, domain, assetId, annotationId, { body })
    },
    onSuccess: (updated) => {
      onAnnotationsChange((prev) => prev.map((a) => (a.id === updated.id ? updated : a)))
      setReplyDrafts((prev) => ({ ...prev, [updated.id]: '' }))
      showToast('success', t.p1.reviewReplyAddedToast)
      if (workspaceSlug) {
        void queryClient.invalidateQueries({ queryKey: ['reviews', workspaceSlug] })
      }
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const resolveMutation = useMutation({
    mutationFn: ({ annotationId, resolved }: { annotationId: string; resolved: boolean }) => {
      if (!workspaceSlug || !domain) throw new Error('Missing review context')
      return resolveReviewAnnotation(workspaceSlug, domain, assetId, annotationId, { resolved })
    },
    onSuccess: (updated) => {
      onAnnotationsChange((prev) => prev.map((a) => (a.id === updated.id ? updated : a)))
      if (workspaceSlug) {
        void queryClient.invalidateQueries({ queryKey: ['reviews', workspaceSlug] })
      }
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const handleMarkIn = () => {
    const ms = onGetPlayheadMs?.() ?? 0
    setRangeStartMs(ms)
    if (rangeEndMs < ms) setRangeEndMs(ms + 500)
  }

  const handleMarkOut = () => {
    const ms = onGetPlayheadMs?.() ?? 0
    setRangeEndMs(Math.max(rangeStartMs, ms))
  }

  return (
    <div className="flex min-w-0 flex-col space-y-2.5 text-xs">
      <div className="flex items-center justify-between gap-2">
        <span className="flex items-center gap-1.5 font-semibold text-[var(--app-fg)]">
          <MapPin className="h-3.5 w-3.5 text-[var(--app-primary)]" />
          {t.p1.reviewAnnotationsTitle}
        </span>
        <Badge variant="neutral">{annotations.length}</Badge>
      </div>

      {canAnnotate ? (
        <div className="space-y-2 border-b border-[var(--app-border)] pb-2.5">
          {!isTimeBased ? (
            <div className="text-[11px] text-[var(--app-fg-muted)]">
              {pendingPin
                ? `Pin (${Math.round(pendingPin.x * 100)}%, ${Math.round(pendingPin.y * 100)}%)`
                : t.p1.reviewPinHint}
            </div>
          ) : (
            <div className="space-y-1.5">
              <div className="grid grid-cols-2 gap-1.5">
                <NumberScrubberInput
                  label="t0"
                  unit="ms"
                  min={0}
                  step={50}
                  value={rangeStartMs}
                  onChange={setRangeStartMs}
                  ariaLabel={t.p1.reviewTimecodeStart}
                />
                <NumberScrubberInput
                  label="t1"
                  unit="ms"
                  min={0}
                  step={50}
                  value={rangeEndMs}
                  onChange={setRangeEndMs}
                  ariaLabel={t.p1.reviewTimecodeEnd}
                />
              </div>
              <div className="flex items-center gap-1.5">
                <Button
                  size="sm"
                  variant="secondary"
                  data-action-layout="block"
                  className="h-6 flex-1 px-2 text-[11px]"
                  data-testid="compare-mark-in"
                  onClick={handleMarkIn}
                >
                  <Clock className="h-3 w-3" />
                  {t.wave3.compareMarkIn}
                </Button>
                <Button
                  size="sm"
                  variant="secondary"
                  data-action-layout="block"
                  className="h-6 flex-1 px-2 text-[11px]"
                  data-testid="compare-mark-out"
                  onClick={handleMarkOut}
                >
                  <Clock className="h-3 w-3" />
                  {t.wave3.compareMarkOut}
                </Button>
              </div>
            </div>
          )}
          <div className="flex items-center gap-1.5">
            <Input
              value={pinBody}
              onChange={(e) => setPinBody(e.target.value)}
              placeholder={t.p1.reviewAnnotationPlaceholder}
              aria-label={t.p1.reviewAddAnnotation}
              className="h-7 flex-1 text-xs"
            />
            <Button
              size="sm"
              variant="default"
              aria-label={t.p1.reviewAddAnnotation}
              disabled={!pinBody.trim() || addPinMutation.isPending}
              onClick={() => addPinMutation.mutate()}
            >
              <Send className="h-3 w-3" />
            </Button>
          </div>
        </div>
      ) : null}

      <AppScrollArea className="max-h-[260px]" viewportClassName="space-y-2">
        {annotations.map((ann) => {
          const pinNum = pinNumberById?.get(ann.id)
          const isSelected = Boolean(activePinId && activePinId === ann.id)
          const hasTimecode = Boolean(ann.rangeMs && ann.rangeMs.length >= 2)
          return (
            <div
              key={ann.id}
              ref={(node) => {
                if (node) cardRefs.current.set(ann.id, node)
                else cardRefs.current.delete(ann.id)
              }}
              data-annotation-id={ann.id}
              data-selected={isSelected ? 'true' : 'false'}
              className={cn(
                'space-y-1.5 rounded-lg border p-2 transition-colors',
                isSelected
                  ? 'border-[var(--app-primary-border)] bg-[var(--app-primary-soft)]'
                  : 'border-[var(--app-border)] bg-[var(--app-surface-muted)]',
              )}
            >
              <div className="flex items-center justify-between gap-1">
                <div className="flex flex-wrap items-center gap-1">
                  {pinNum !== undefined ? (
                    <button
                      type="button"
                      onClick={() => onSelectPin?.(ann.id)}
                      className="inline-flex h-5 min-w-5 cursor-pointer items-center justify-center rounded-full border border-[var(--app-primary-border)] bg-[var(--app-primary-soft-strong)] px-1 font-mono text-[10px] font-semibold text-[var(--app-primary-text)]"
                      aria-label={`${t.wave3.compareSelectPin} #${pinNum}`}
                    >
                      {pinNum}
                    </button>
                  ) : null}
                  {hasTimecode ? (
                    <button
                      type="button"
                      data-testid={`compare-seek-${ann.id}`}
                      onClick={() => onSeekPlayheadMs?.(ann.rangeMs![0]!)}
                      className="inline-flex cursor-pointer items-center gap-1 rounded-full border border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] px-2 py-0.5 font-mono text-[10px] font-medium text-[var(--app-primary-text)] hover:bg-[var(--app-primary-soft-strong)]"
                    >
                      <Play className="h-2.5 w-2.5" />
                      {formatMsShort(ann.rangeMs![0]!)}–{formatMsShort(ann.rangeMs![1]!)}
                    </button>
                  ) : (
                    <Badge variant={ann.resolved ? 'success' : 'warning'}>
                      {ann.kind}
                      {ann.coords
                        ? ` ${Math.round(ann.coords.x * 100)}%,${Math.round(ann.coords.y * 100)}%`
                        : ''}
                    </Badge>
                  )}
                </div>
                {canAnnotate ? (
                  <Button
                    size="sm"
                    variant="ghost"
                    aria-label={ann.resolved ? t.p1.reviewReopen : t.p1.reviewResolve}
                    onClick={() =>
                      resolveMutation.mutate({
                        annotationId: ann.id,
                        resolved: !ann.resolved,
                      })
                    }
                  >
                    <CheckCircle2 className="h-3 w-3" />
                  </Button>
                ) : null}
              </div>
              <p className="text-[11px] text-[var(--app-fg)]">{ann.body}</p>
              {(ann.replies ?? []).map((rep) => (
                <div key={rep.id} className="pl-2 text-[10px] text-[var(--app-fg-muted)]">
                  <strong>{rep.author}</strong>: {rep.body}
                </div>
              ))}
              {canAnnotate ? (
                <div className="flex items-center gap-1">
                  <Input
                    value={replyDrafts[ann.id] ?? ''}
                    onChange={(e) =>
                      setReplyDrafts((prev) => ({ ...prev, [ann.id]: e.target.value }))
                    }
                    placeholder={t.p1.reviewReplyPlaceholder}
                    aria-label={t.p1.reviewReplyPlaceholder}
                    className="h-6 flex-1 text-[11px]"
                  />
                  <Button
                    size="sm"
                    variant="ghost"
                    aria-label={t.p1.reviewReplySend}
                    disabled={!(replyDrafts[ann.id] ?? '').trim()}
                    onClick={() =>
                      replyMutation.mutate({
                        annotationId: ann.id,
                        body: (replyDrafts[ann.id] ?? '').trim(),
                      })
                    }
                  >
                    <Send className="h-2.5 w-2.5" />
                  </Button>
                </div>
              ) : null}
            </div>
          )
        })}
      </AppScrollArea>
    </div>
  )
}
