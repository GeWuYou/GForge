import { useEffect, useRef, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { AppCheckbox, AppErrorFeedback, AppSelect, Input, Textarea } from '@gewuyou/gkit-ui'
import { CheckCircle2, MessageSquare, ShieldAlert } from 'lucide-react'
import {
  ApiError,
  saveAssetFeedback,
  savePaletteFeedback,
  type AssetDomain,
  type AssetFeedback,
  type FeedbackStatus,
  type PaletteFeedback,
  type ReviewAnnotation,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { useI18n } from '@/locales'
import { ReviewAnnotationsCard } from './ReviewAnnotationsCard'

const FEEDBACK_STATUSES: readonly FeedbackStatus[] = ['pending', 'approved', 'revise', 'dropped']

export interface AssetReviewPanelProps {
  workspaceSlug: string
  domain: AssetDomain
  targetId: string
  title?: string
  notesPlaceholder?: string
  feedback?: AssetFeedback | PaletteFeedback | null
  activeBiomeId?: string
  /** Optional custom query keys invalidated alongside reviews & review-summary. */
  invalidateKeys?: readonly (readonly unknown[])[]
  /** Default value for `blockApproveOnGateFail`. */
  defaultBlockOnGateFail?: boolean
  /** Optional pre-populated annotations (e.g. from AssetFeedback). */
  annotations?: readonly ReviewAnnotation[]
}

function extractAnnotations(
  feedback?: AssetFeedback | PaletteFeedback | null,
  explicit?: readonly ReviewAnnotation[],
): readonly ReviewAnnotation[] {
  if (explicit) return explicit
  if (feedback && 'annotations' in feedback && Array.isArray(feedback.annotations)) {
    return feedback.annotations
  }
  return []
}

function extractBiomeNote(
  feedback?: AssetFeedback | PaletteFeedback | null,
  domain?: AssetDomain,
  activeBiomeId?: string,
): string {
  if (domain === 'palette' && feedback && 'biomeNotes' in feedback && activeBiomeId) {
    const match = (feedback.biomeNotes ?? []).find((n) => n.biomeId === activeBiomeId)
    return match?.note ?? ''
  }
  return ''
}

export function AssetReviewPanel({
  workspaceSlug,
  domain,
  targetId,
  title,
  notesPlaceholder,
  feedback,
  activeBiomeId,
  invalidateKeys = [],
  defaultBlockOnGateFail = true,
  annotations: explicitAnnotations,
}: AssetReviewPanelProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const serverStatus: FeedbackStatus = feedback?.status ?? 'pending'
  const serverNotes = feedback?.notes ?? ''
  const serverBiomeNote = extractBiomeNote(feedback, domain, activeBiomeId)
  const scopeKey = `${workspaceSlug}\0${domain}\0${targetId}\0${activeBiomeId ?? ''}`
  const serverSig = JSON.stringify([serverStatus, serverNotes, serverBiomeNote])

  const [fbStatus, setFbStatus] = useState<FeedbackStatus>(serverStatus)
  const [fbNotes, setFbNotes] = useState(serverNotes)
  const [biomeNote, setBiomeNote] = useState(serverBiomeNote)
  const [blockOnGateFail, setBlockOnGateFail] = useState(defaultBlockOnGateFail)
  const [gateBlockedError, setGateBlockedError] = useState<string | null>(null)
  const [savedTick, setSavedTick] = useState(false)

  const prevScopeKeyRef = useRef(scopeKey)
  const baselineRef = useRef({
    status: serverStatus,
    notes: serverNotes,
    biomeNote: serverBiomeNote,
  })
  const isDirtyRef = useRef(false)
  const savedTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  const [localAnnotations, setLocalAnnotations] = useState<ReviewAnnotation[]>(() => [
    ...extractAnnotations(feedback, explicitAnnotations),
  ])

  useEffect(() => {
    const scopeChanged = prevScopeKeyRef.current !== scopeKey
    if (scopeChanged) {
      prevScopeKeyRef.current = scopeKey
      baselineRef.current = {
        status: serverStatus,
        notes: serverNotes,
        biomeNote: serverBiomeNote,
      }
      isDirtyRef.current = false
      setFbStatus(serverStatus)
      setFbNotes(serverNotes)
      setBiomeNote(serverBiomeNote)
      setGateBlockedError(null)
      return
    }
    if (!isDirtyRef.current) {
      baselineRef.current = {
        status: serverStatus,
        notes: serverNotes,
        biomeNote: serverBiomeNote,
      }
      setFbStatus(serverStatus)
      setFbNotes(serverNotes)
      setBiomeNote(serverBiomeNote)
    }
  }, [scopeKey, serverSig, serverStatus, serverNotes, serverBiomeNote])

  useEffect(() => {
    setLocalAnnotations([...extractAnnotations(feedback, explicitAnnotations)])
  }, [feedback, explicitAnnotations, targetId])

  useEffect(
    () => () => {
      if (savedTimerRef.current) {
        clearTimeout(savedTimerRef.current)
        savedTimerRef.current = null
      }
    },
    [],
  )

  const updateDirtyFlag = (
    nextStatus: FeedbackStatus,
    nextNotes: string,
    nextBiomeNote: string,
  ) => {
    const base = baselineRef.current
    isDirtyRef.current =
      nextStatus !== base.status || nextNotes !== base.notes || nextBiomeNote !== base.biomeNote
  }

  const invalidateAll = () => {
    void queryClient.invalidateQueries({ queryKey: ['reviews', workspaceSlug] })
    void queryClient.invalidateQueries({ queryKey: ['review-summary', workspaceSlug] })
    void queryClient.invalidateQueries({ queryKey: ['workspace-context', workspaceSlug] })
    for (const key of invalidateKeys) {
      void queryClient.invalidateQueries({ queryKey: [...key] })
    }
  }

  const saveMutation = useMutation({
    mutationFn: async (opts?: { force?: boolean }) => {
      if (domain === 'palette' && !opts?.force) {
        const existingBiomeNotes =
          feedback && 'biomeNotes' in feedback ? (feedback.biomeNotes ?? []) : []
        const biomeNotes = activeBiomeId
          ? [
              ...existingBiomeNotes.filter((n) => n.biomeId !== activeBiomeId),
              ...(biomeNote.trim()
                ? [{ biomeId: activeBiomeId, status: fbStatus, note: biomeNote.trim() }]
                : []),
            ]
          : existingBiomeNotes
        return savePaletteFeedback(workspaceSlug, targetId, {
          status: fbStatus,
          notes: fbNotes.trim() || undefined,
          biomeNotes,
        })
      }
      const payload: {
        status: FeedbackStatus
        notes?: string
        blockApproveOnGateFail?: boolean
        force?: boolean
      } = {
        status: fbStatus,
        notes: fbNotes.trim() || undefined,
      }
      if (fbStatus === 'approved' && blockOnGateFail && !opts?.force) {
        payload.blockApproveOnGateFail = true
      }
      if (opts?.force) {
        payload.force = true
      }
      return saveAssetFeedback(workspaceSlug, domain, targetId, payload)
    },
    onSuccess: () => {
      baselineRef.current = {
        status: fbStatus,
        notes: fbNotes,
        biomeNote,
      }
      isDirtyRef.current = false
      setGateBlockedError(null)
      setSavedTick(true)
      if (savedTimerRef.current) clearTimeout(savedTimerRef.current)
      savedTimerRef.current = setTimeout(() => {
        savedTimerRef.current = null
        setSavedTick(false)
      }, 2000)
      showToast('success', t.palette.feedbackSaved)
      invalidateAll()
    },
    onError: (err: Error) => {
      if (err instanceof ApiError && err.status === 409) {
        setGateBlockedError(err.message || t.p1.reviewGateBlockConflict)
        return
      }
      showToast('error', err.message)
    },
  })

  return (
    <div className="space-y-4">
      <AppCard>
        <AppCardHeader>
          <div className="flex items-center gap-2">
            <MessageSquare className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle as="h2">{title ?? t.palette.feedbackTitle}</AppCardTitle>
          </div>
          {savedTick ? (
            <AppBadge tone="success">
              <CheckCircle2 className="h-3 w-3" />
              {t.palette.feedbackSaved}
            </AppBadge>
          ) : null}
        </AppCardHeader>
        <AppCardContent className="space-y-3">
          <AppSelect
            layout="field"
            value={fbStatus}
            onValueChange={(val) => {
              const nextStatus = val as FeedbackStatus
              setFbStatus(nextStatus)
              updateDirtyFlag(nextStatus, fbNotes, biomeNote)
              setGateBlockedError(null)
            }}
            ariaLabel={t.palette.feedbackStatus}
            options={FEEDBACK_STATUSES.map((status) => ({
              value: status,
              label: t.palette.feedbackStatuses[status],
            }))}
          />

          <Textarea
            rows={3}
            aria-label={t.palette.feedbackNotes}
            value={fbNotes}
            onChange={(e) => {
              const nextNotes = e.target.value
              setFbNotes(nextNotes)
              updateDirtyFlag(fbStatus, nextNotes, biomeNote)
            }}
            placeholder={notesPlaceholder ?? t.palette.feedbackNotesPlaceholder}
            className="text-xs"
          />

          {domain === 'palette' && activeBiomeId ? (
            <div className="space-y-1">
              <label
                htmlFor={`biome-note-${targetId}`}
                className="text-[11px] font-medium text-[var(--app-fg-muted)]"
              >
                {t.palette.biomeNoteLabel} ({activeBiomeId})
              </label>
              <Input
                id={`biome-note-${targetId}`}
                value={biomeNote}
                onChange={(e) => {
                  const nextBiomeNote = e.target.value
                  setBiomeNote(nextBiomeNote)
                  updateDirtyFlag(fbStatus, fbNotes, nextBiomeNote)
                }}
                placeholder={t.palette.biomeNotePlaceholder}
                className="h-8 text-xs"
              />
            </div>
          ) : null}

          {domain !== 'palette' ? (
            <label className="flex cursor-pointer items-center gap-2 text-xs text-[var(--app-fg-muted)]">
              <AppCheckbox
                checked={blockOnGateFail}
                onCheckedChange={setBlockOnGateFail}
                ariaLabel={t.p1.reviewBlockOnGateFail}
              />
              <span>{t.p1.reviewBlockOnGateFail}</span>
            </label>
          ) : null}

          {gateBlockedError ? (
            <div className="space-y-2">
              <AppErrorFeedback
                tone="warning"
                title={t.p1.reviewGateBlockConflict}
                message={gateBlockedError}
              />
              <AppButton
                size="sm"
                variant="danger"
                data-action-layout="block"
                className="w-full"
                disabled={saveMutation.isPending}
                onClick={() => saveMutation.mutate({ force: true })}
              >
                <ShieldAlert className="h-3.5 w-3.5" />
                {t.p1.reviewForceApprove}
              </AppButton>
            </div>
          ) : null}

          <AppButton
            variant="soft"
            data-action-layout="block"
            className="w-full"
            disabled={saveMutation.isPending}
            onClick={() => saveMutation.mutate({})}
          >
            {saveMutation.isPending ? t.palette.feedbackSaving : t.palette.feedbackSave}
          </AppButton>
        </AppCardContent>
      </AppCard>

      <ReviewAnnotationsCard
        workspaceSlug={workspaceSlug}
        domain={domain}
        targetId={targetId}
        activeBiomeId={activeBiomeId}
        annotations={localAnnotations}
        onAnnotationsChange={setLocalAnnotations}
        onInvalidate={invalidateAll}
      />
    </div>
  )
}
