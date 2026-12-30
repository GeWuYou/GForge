import {
  useMemo,
  useRef,
  useState,
  type FormEvent,
  type KeyboardEvent,
  type PointerEvent,
} from 'react'
import { Button, Input } from '@gewuyou/gkit-ui'
import { MapPin, Plus } from 'lucide-react'
import type { ReviewAnnotation } from '@/api/client'
import { useI18n } from '@/locales'

interface TimelinePin {
  id: string
  startSec: number
  endSec: number
  body: string
  resolved: boolean
}

export interface TrailerTimelineScrubberProps {
  currentTimeSec: number
  effectiveDuration: number
  fps: number
  annotations: readonly ReviewAnnotation[]
  creatingPin?: boolean
  onSeek: (sec: number) => void
  onCreatePin?: (rangeMs: [number, number], body: string) => Promise<void> | void
}

export function TrailerTimelineScrubber({
  currentTimeSec,
  effectiveDuration,
  fps,
  annotations,
  creatingPin = false,
  onSeek,
  onCreatePin,
}: TrailerTimelineScrubberProps) {
  const { t } = useI18n()
  const draggingRef = useRef(false)
  const [activePinId, setActivePinId] = useState<string | null>(null)
  const [composingPin, setComposingPin] = useState(false)
  const [pinBody, setPinBody] = useState('')
  const [pinError, setPinError] = useState<string | null>(null)

  const timelinePins = useMemo<TimelinePin[]>(() => {
    const out: TimelinePin[] = []
    for (const ann of annotations) {
      if (!ann.rangeMs || ann.rangeMs.length === 0) continue
      const startSec = Math.max(0, (ann.rangeMs[0] ?? 0) / 1000)
      const endSec = Math.max(startSec, (ann.rangeMs[1] ?? ann.rangeMs[0] ?? 0) / 1000)
      out.push({ id: ann.id, startSec, endSec, body: ann.body, resolved: ann.resolved })
    }
    return out.sort((a, b) => a.startSec - b.startSec)
  }, [annotations])

  const scrubFromPointer = (e: PointerEvent<HTMLDivElement>) => {
    const rect = e.currentTarget.getBoundingClientRect()
    const width = rect.width > 0 ? rect.width : 1
    const ratio = Math.max(0, Math.min(1, (e.clientX - rect.left) / width))
    onSeek(ratio * effectiveDuration)
  }

  const handleScrubKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    const frameStep = 1 / Math.max(1, fps)
    const step = e.shiftKey ? frameStep : Math.max(0.25, effectiveDuration * 0.05)
    if (e.key === 'ArrowRight') {
      e.preventDefault()
      onSeek(currentTimeSec + step)
    } else if (e.key === 'ArrowLeft') {
      e.preventDefault()
      onSeek(currentTimeSec - step)
    } else if (e.key === 'Home') {
      e.preventDefault()
      onSeek(0)
    } else if (e.key === 'End') {
      e.preventDefault()
      onSeek(effectiveDuration)
    }
  }

  const handleSubmitPin = async (e: FormEvent) => {
    e.preventDefault()
    if (!onCreatePin) return
    if (!pinBody.trim()) {
      setPinError(t.wave3.trailerPinPlaceholder.replace('{time}', currentTimeSec.toFixed(1)))
      return
    }
    setPinError(null)
    const startMs = Math.max(0, Math.round(currentTimeSec * 1000))
    const endMs = Math.min(
      Math.max(startMs, Math.round(effectiveDuration * 1000)),
      startMs + Math.max(500, Math.round(1000 / Math.max(1, fps))),
    )
    await onCreatePin([startMs, endMs], pinBody.trim())
    setPinBody('')
    setPinError(null)
    setComposingPin(false)
  }

  const progressPct = Math.max(0, Math.min(100, (currentTimeSec / effectiveDuration) * 100))
  const activePin = timelinePins.find((p) => p.id === activePinId) ?? null

  return (
    <div className="space-y-2 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5">
      {/* Slider track + sibling pin overlay (avoids nested interactive controls inside role="slider") */}
      <div className="relative h-6 w-full">
        <div
          role="slider"
          tabIndex={0}
          aria-label={t.wave3.trailerScrubAria}
          aria-valuemin={0}
          aria-valuemax={Number(effectiveDuration.toFixed(2))}
          aria-valuenow={Number(currentTimeSec.toFixed(2))}
          data-testid="trailer-timeline-scrubber"
          onPointerDown={(e) => {
            draggingRef.current = true
            e.currentTarget.setPointerCapture?.(e.pointerId)
            scrubFromPointer(e)
          }}
          onPointerMove={(e) => {
            if (!draggingRef.current) return
            scrubFromPointer(e)
          }}
          onPointerUp={(e) => {
            draggingRef.current = false
            e.currentTarget.releasePointerCapture?.(e.pointerId)
          }}
          onPointerCancel={(e) => {
            draggingRef.current = false
            e.currentTarget.releasePointerCapture?.(e.pointerId)
          }}
          onKeyDown={handleScrubKeyDown}
          className="relative h-full w-full cursor-pointer rounded bg-[var(--app-surface)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--app-ring)]"
        >
          <div
            className="pointer-events-none absolute inset-y-0 left-0 rounded-l bg-[var(--app-primary-soft-strong)]"
            style={{ width: `${progressPct.toFixed(2)}%` }}
          />
          <div
            className="pointer-events-none absolute top-0 bottom-0 w-0.5 bg-[var(--app-primary)]"
            style={{ left: `${progressPct.toFixed(2)}%` }}
          />
        </div>

        {timelinePins.length > 0 ? (
          <div className="pointer-events-none absolute inset-0" data-testid="trailer-pin-overlay">
            {timelinePins.map((pin) => {
              const pct = Math.max(0, Math.min(100, (pin.startSec / effectiveDuration) * 100))
              const isSelected = activePinId === pin.id
              return (
                <button
                  key={pin.id}
                  type="button"
                  aria-label={t.wave3.trailerPinJump.replace('{time}', pin.startSec.toFixed(1))}
                  aria-pressed={isSelected}
                  onClick={() => {
                    setActivePinId(pin.id)
                    onSeek(pin.startSec)
                  }}
                  style={{ left: `${pct.toFixed(2)}%` }}
                  className={`pointer-events-auto absolute top-1/2 h-3.5 w-3.5 -translate-x-1/2 -translate-y-1/2 cursor-pointer rounded-full border transition-transform ${
                    isSelected
                      ? 'scale-125 border-[var(--app-fg)] bg-[var(--app-primary)]'
                      : pin.resolved
                        ? 'border-[var(--app-surface)] bg-[var(--app-success)]'
                        : 'border-[var(--app-surface)] bg-[var(--app-warning)]'
                  }`}
                />
              )
            })}
          </div>
        ) : null}
      </div>

      <div className="grid grid-cols-8 gap-1">
        {Array.from({ length: 8 }, (_, idx) => {
          const tSec = (idx / 7) * effectiveDuration
          const activeCell = Math.abs(currentTimeSec - tSec) < effectiveDuration / 14
          return (
            <button
              key={idx}
              type="button"
              onClick={() => onSeek(tSec)}
              className={`cursor-pointer rounded border px-1 py-1.5 text-center font-mono text-[10px] transition-colors ${
                activeCell
                  ? 'border-[var(--app-primary)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                  : 'border-[var(--app-border)] bg-[var(--app-surface)] text-[var(--app-fg-muted)] hover:text-[var(--app-fg)]'
              }`}
            >
              {tSec.toFixed(1)}s
            </button>
          )
        })}
      </div>

      <div className="space-y-1.5 border-t border-[var(--app-border)] pt-2">
        <div className="flex flex-wrap items-center justify-between gap-2 text-[10px] text-[var(--app-fg-muted)]">
          <span className="inline-flex items-center gap-1 font-medium">
            <MapPin className="h-3 w-3 text-[var(--app-primary)]" />
            {t.wave3.trailerAnnotationPins} ({timelinePins.length})
          </span>
          {onCreatePin ? (
            <Button
              type="button"
              size="sm"
              variant={composingPin ? 'soft' : 'secondary'}
              className="h-6 px-2 text-[11px]"
              onClick={() => setComposingPin((prev) => !prev)}
            >
              <Plus className="h-3 w-3" />
              {t.wave3.trailerPinAtCurrent.replace('{time}', currentTimeSec.toFixed(1))}
            </Button>
          ) : null}
        </div>

        {composingPin && onCreatePin ? (
          <form onSubmit={(e) => void handleSubmitPin(e)} className="space-y-1">
            <div className="flex items-center gap-1.5">
              <Input
                value={pinBody}
                onChange={(e) => {
                  setPinBody(e.target.value)
                  if (pinError) setPinError(null)
                }}
                placeholder={t.wave3.trailerPinPlaceholder.replace(
                  '{time}',
                  currentTimeSec.toFixed(1),
                )}
                aria-label={t.wave3.trailerPinAtCurrent.replace(
                  '{time}',
                  currentTimeSec.toFixed(1),
                )}
                aria-invalid={pinError ? true : undefined}
                className="h-7 flex-1 text-xs"
              />
              <Button type="submit" size="sm" variant="default" disabled={creatingPin}>
                {t.wave3.trailerPinSubmit}
              </Button>
            </div>
            {pinError ? (
              <p role="alert" className="text-[11px] text-[var(--app-danger)]">
                {pinError}
              </p>
            ) : null}
          </form>
        ) : null}

        {timelinePins.length === 0 ? (
          <p className="text-[10px] text-[var(--app-fg-faint)]">{t.wave3.trailerNoTimecodePins}</p>
        ) : (
          <div className="flex flex-wrap gap-1.5">
            {timelinePins.map((pin) => {
              const isSelected = activePinId === pin.id
              return (
                <Button
                  key={pin.id}
                  size="sm"
                  variant={isSelected ? 'soft' : 'secondary'}
                  aria-pressed={isSelected}
                  onClick={() => {
                    setActivePinId(pin.id)
                    onSeek(pin.startSec)
                  }}
                >
                  <MapPin className="h-3 w-3" />
                  <span className="font-mono">{pin.startSec.toFixed(1)}s</span>
                </Button>
              )
            })}
          </div>
        )}
        {activePin ? (
          <div className="rounded border border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] px-2 py-1 text-[11px] text-[var(--app-fg)]">
            <span className="mr-1.5 font-mono text-[10px] text-[var(--app-primary-text)]">
              {activePin.startSec.toFixed(1)}s–{activePin.endSec.toFixed(1)}s
            </span>
            <span>{activePin.body}</span>
          </div>
        ) : null}
      </div>
    </div>
  )
}
