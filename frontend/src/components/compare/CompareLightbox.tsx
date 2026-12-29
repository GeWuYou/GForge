import { useEffect, useMemo, useState } from 'react'
import { Badge, Button, type BadgeProps } from '@gewuyou/gkit-ui'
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

export function CompareLightbox({ open, onOpenChange, target, onVerdict }: CompareLightboxProps) {
  const { t } = useI18n()
  const showToast = useAppStore((s) => s.showToast)

  const [annotations, setAnnotations] = useState<ReviewAnnotation[]>([])
  const [pendingPin, setPendingPin] = useState<{ x: number; y: number } | null>(null)
  const [conflictBlocked, setConflictBlocked] = useState(false)

  const isAudio = isAudioMime(target?.mimeType, target?.previewUrl)
  const isVideo = isVideoMime(target?.mimeType, target?.previewUrl)
  const canAnnotate = Boolean(target?.workspaceSlug && target?.domain && target?.id)

  useEffect(() => {
    setAnnotations([...(target?.annotations ?? [])])
    setPendingPin(null)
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

  const pins = useMemo<MediaComparePin[]>(() => {
    const out: MediaComparePin[] = annotations
      .filter((a) => Boolean(a.coords) && !a.resolved)
      .map((pin, idx) => ({
        id: pin.id,
        x: pin.coords!.x,
        y: pin.coords!.y,
        label: String(idx + 1),
      }))
    if (pendingPin) {
      out.push({
        id: '__pending__',
        x: pendingPin.x,
        y: pendingPin.y,
        label: '+',
        active: true,
      })
    }
    return out
  }, [annotations, pendingPin])

  const handlePinAdd = canAnnotate
    ? (coords: MediaComparePinCoords) => {
        setPendingPin({
          x: Number(coords.x.toFixed(3)),
          y: Number(coords.y.toFixed(3)),
        })
      }
    : undefined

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
      showToast('error', formatApiError(err, t.app.unknownError))
    }
  }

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
      onPinAdd={handlePinAdd}
      sidePanel={sidePanel}
      headerExtra={headerExtra}
      footerExtra={footerExtra}
    />
  )
}
