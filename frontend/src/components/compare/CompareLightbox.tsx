import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  Badge,
  Button,
  useCommandBindings,
  type BadgeProps,
  type CommandDefinition,
  type ShortcutBinding,
} from '@gewuyou/gkit-ui'
import {
  AppCompareLightbox,
  type MediaCompareAsset,
  type MediaComparePin,
  type MediaComparePinCoords,
} from '@gewuyou/gkit-ui/media'
import { Check, RotateCcw, ShieldAlert, X } from 'lucide-react'
import {
  ApiError,
  type AssetDomain,
  type FeedbackStatus,
  type ReviewAnnotation,
} from '@/api/client'
import { formatApiError } from '@/api/formatError'
import { useAppStore } from '@/app/store'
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
  onPrevAsset?: () => void
  onNextAsset?: () => void
  positionLabel?: string
  onVerdict?: (status: FeedbackStatus, opts?: { force?: boolean }) => Promise<void> | void
}

function isAudioMime(mime?: string, url?: string): boolean {
  if (mime?.startsWith('audio/')) return true
  return Boolean(url && /\.(?:wav|ogg|mp3|flac|m4a)(?:$|\?)/i.test(url))
}

function isVideoMime(mime?: string, url?: string): boolean {
  if (mime?.startsWith('video/')) return true
  return Boolean(url && /\.(?:mp4|webm|mov)(?:$|\?)/i.test(url))
}

function statusBadgeVariant(status: FeedbackStatus): NonNullable<BadgeProps['variant']> {
  if (status === 'approved') return 'success'
  if (status === 'revise') return 'warning'
  if (status === 'dropped') return 'danger'
  return 'neutral'
}

function isEditableElement(el: EventTarget | null): boolean {
  if (!(el instanceof HTMLElement)) return false
  const tag = el.tagName
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || el.isContentEditable
}

function findLightboxMediaElement(): HTMLMediaElement | null {
  if (typeof document === 'undefined') return null
  return document.querySelector<HTMLMediaElement>('[role="dialog"] video, [role="dialog"] audio')
}

export function CompareLightbox({
  open,
  onOpenChange,
  target,
  onPrevAsset,
  onNextAsset,
  positionLabel,
  onVerdict,
}: CompareLightboxProps) {
  const { t } = useI18n()
  const showToast = useAppStore((s) => s.showToast)

  const [annotations, setAnnotations] = useState<ReviewAnnotation[]>([])
  const [pendingPin, setPendingPin] = useState<{ x: number; y: number } | null>(null)
  const [activePinId, setActivePinId] = useState<string | null>(null)
  const [conflictBlocked, setConflictBlocked] = useState(false)

  const isAudio = isAudioMime(target?.mimeType, target?.previewUrl)
  const isVideo = isVideoMime(target?.mimeType, target?.previewUrl)
  const canAnnotate = Boolean(target?.workspaceSlug && target?.domain && target?.id)

  useEffect(() => {
    setAnnotations([...(target?.annotations ?? [])])
    setPendingPin(null)
    setActivePinId(null)
    setConflictBlocked(false)
  }, [target])

  const asset = useMemo<MediaCompareAsset | null>(() => {
    if (!target) return null
    return {
      id: target.id,
      name: target.name,
      subtitle: target.relPath,
      mimeType: target.mimeType,
      beforeUrl: target.headPreviewUrl,
      afterUrl: target.previewUrl,
      beforeLabel: isAudio ? t.compare.audioBefore : t.compare.beforeHead,
      afterLabel: isAudio ? t.compare.audioAfter : t.compare.afterCurrent,
    }
  }, [
    target,
    isAudio,
    t.compare.audioBefore,
    t.compare.audioAfter,
    t.compare.beforeHead,
    t.compare.afterCurrent,
  ])

  const { pins, pinNumberById } = useMemo(() => {
    const out: MediaComparePin[] = []
    const numMap = new Map<string, number>()
    let num = 1
    for (const ann of annotations) {
      if (!ann.coords || ann.resolved) continue
      numMap.set(ann.id, num)
      out.push({
        id: ann.id,
        x: ann.coords.x,
        y: ann.coords.y,
        label: String(num),
        active: activePinId === ann.id,
      })
      num += 1
    }
    if (pendingPin) {
      out.push({
        id: '__pending__',
        x: pendingPin.x,
        y: pendingPin.y,
        label: '+',
        active: true,
      })
    }
    return { pins: out, pinNumberById: numMap }
  }, [annotations, pendingPin, activePinId])

  const handlePinAdd = canAnnotate
    ? (coords: MediaComparePinCoords) => {
        setPendingPin({
          x: Number(coords.x.toFixed(3)),
          y: Number(coords.y.toFixed(3)),
        })
      }
    : undefined

  const handleVerdictClick = useCallback(
    async (status: FeedbackStatus, force = false) => {
      if (!onVerdict) return
      try {
        await onVerdict(status, { force })
        setConflictBlocked(false)
      } catch (err) {
        if (err instanceof ApiError && err.status === 409) {
          setConflictBlocked(true)
          return
        }
        showToast('error', formatApiError(err, t.app.unknownError))
      }
    },
    [onVerdict, showToast, t.app.unknownError],
  )

  const latestRef = useRef({ onPrevAsset, onNextAsset, handleVerdictClick, open })
  latestRef.current = { onPrevAsset, onNextAsset, handleVerdictClick, open }

  const shortcutScope = useMemo(
    () => ({
      id: 'compare-lightbox-dailies',
      kind: 'overlay' as const,
      active: () => latestRef.current.open,
    }),
    [],
  )

  const shortcutCommands = useMemo<readonly CommandDefinition[]>(
    () => [
      {
        id: 'compare.prev-asset',
        label: t.wave3.shortcutComparePrev,
        group: t.wave3.shortcutGroupDailies,
        canExecute: () => Boolean(latestRef.current.onPrevAsset),
        execute: () => latestRef.current.onPrevAsset?.(),
      },
      {
        id: 'compare.next-asset',
        label: t.wave3.shortcutCompareNext,
        group: t.wave3.shortcutGroupDailies,
        canExecute: () => Boolean(latestRef.current.onNextAsset),
        execute: () => latestRef.current.onNextAsset?.(),
      },
      {
        id: 'compare.approve',
        label: t.verdictBar.approve,
        group: t.wave3.shortcutGroupDailies,
        canExecute: () => Boolean(onVerdict),
        execute: () => void latestRef.current.handleVerdictClick('approved'),
      },
      {
        id: 'compare.revise',
        label: t.verdictBar.revise,
        group: t.wave3.shortcutGroupDailies,
        canExecute: () => Boolean(onVerdict),
        execute: () => void latestRef.current.handleVerdictClick('revise'),
      },
      {
        id: 'compare.drop',
        label: t.verdictBar.drop,
        group: t.wave3.shortcutGroupDailies,
        canExecute: () => Boolean(onVerdict),
        execute: () => void latestRef.current.handleVerdictClick('dropped'),
      },
    ],
    [
      t.wave3.shortcutComparePrev,
      t.wave3.shortcutCompareNext,
      t.wave3.shortcutGroupDailies,
      t.verdictBar.approve,
      t.verdictBar.revise,
      t.verdictBar.drop,
      onVerdict,
    ],
  )

  const shortcutBindings = useMemo<readonly ShortcutBinding[]>(
    () => [
      { command: 'compare.prev-asset', keys: ['ArrowLeft', 'K'], category: 'navigation' },
      { command: 'compare.next-asset', keys: ['ArrowRight', 'J'], category: 'navigation' },
      { command: 'compare.approve', keys: ['A'], category: 'action' },
      { command: 'compare.revise', keys: ['R'], category: 'action' },
      { command: 'compare.drop', keys: ['X'], category: 'action' },
    ],
    [],
  )

  useCommandBindings(shortcutScope, shortcutCommands, shortcutBindings)

  useEffect(() => {
    if (!open) return
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.ctrlKey || e.metaKey || e.altKey || isEditableElement(e.target)) {
        return
      }
      const key = e.key.toLowerCase()
      if ((e.key === 'ArrowLeft' || key === 'k') && latestRef.current.onPrevAsset) {
        e.preventDefault()
        latestRef.current.onPrevAsset()
      } else if ((e.key === 'ArrowRight' || key === 'j') && latestRef.current.onNextAsset) {
        e.preventDefault()
        latestRef.current.onNextAsset()
      } else if (key === 'a') {
        e.preventDefault()
        void latestRef.current.handleVerdictClick('approved')
      } else if (key === 'r') {
        e.preventDefault()
        void latestRef.current.handleVerdictClick('revise')
      } else if (key === 'x') {
        e.preventDefault()
        void latestRef.current.handleVerdictClick('dropped')
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [open])

  const getPlayheadMs = useCallback(() => {
    const media = findLightboxMediaElement()
    return media && Number.isFinite(media.currentTime) ? Math.round(media.currentTime * 1000) : 0
  }, [])

  const seekPlayheadMs = useCallback((ms: number) => {
    const media = findLightboxMediaElement()
    if (!media) return
    media.currentTime = Math.max(0, ms / 1000)
    void media.play?.().catch(() => {})
  }, [])

  const headerExtra = target?.status ? (
    <Badge variant={statusBadgeVariant(target.status)}>
      {t.palette.feedbackStatuses[target.status]}
    </Badge>
  ) : undefined

  const footerExtra = onVerdict ? (
    <div className="flex shrink-0 flex-wrap items-center gap-1.5">
      <Button
        size="sm"
        variant={target?.status === 'approved' ? 'default' : 'soft'}
        aria-pressed={target?.status === 'approved'}
        onClick={() => void handleVerdictClick('approved')}
      >
        <Check className="h-3.5 w-3.5" />
        {t.verdictBar.approve}
      </Button>
      <Button
        size="sm"
        variant={target?.status === 'revise' ? 'default' : 'secondary'}
        aria-pressed={target?.status === 'revise'}
        onClick={() => void handleVerdictClick('revise')}
      >
        <RotateCcw className="h-3.5 w-3.5" />
        {t.verdictBar.revise}
      </Button>
      <Button
        size="sm"
        variant={target?.status === 'dropped' ? 'dangerSolid' : 'ghost'}
        aria-pressed={target?.status === 'dropped'}
        onClick={() => void handleVerdictClick('dropped')}
      >
        <X className="h-3.5 w-3.5" />
        {t.verdictBar.drop}
      </Button>
      {conflictBlocked ? (
        <Button
          size="sm"
          variant="danger"
          onClick={() => void handleVerdictClick('approved', true)}
        >
          <ShieldAlert className="h-3.5 w-3.5" />
          {t.p1.reviewForceApprove}
        </Button>
      ) : null}
    </div>
  ) : undefined

  const sidePanel = target ? (
    <CompareAnnotationsPanel
      workspaceSlug={target.workspaceSlug}
      domain={target.domain}
      assetId={target.id}
      isTimeBased={isAudio || isVideo}
      annotations={annotations}
      pendingPin={pendingPin}
      activePinId={activePinId}
      pinNumberById={pinNumberById}
      onSelectPin={setActivePinId}
      onGetPlayheadMs={getPlayheadMs}
      onSeekPlayheadMs={seekPlayheadMs}
      onAnnotationsChange={setAnnotations}
      onClearPendingPin={() => setPendingPin(null)}
    />
  ) : undefined

  return (
    <AppCompareLightbox
      open={open}
      onOpenChange={onOpenChange}
      asset={asset}
      defaultPixelated
      pins={pins}
      activePinId={activePinId}
      onPinSelect={(id) => {
        if (id !== '__pending__') setActivePinId(id)
      }}
      onPinAdd={handlePinAdd}
      onPrevAsset={onPrevAsset}
      onNextAsset={onNextAsset}
      positionLabel={positionLabel}
      sidePanel={sidePanel}
      headerExtra={headerExtra}
      footerExtra={footerExtra}
    />
  )
}
