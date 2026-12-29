import { useEffect, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { AppCheckbox, AppErrorFeedback, AppSelect, Input, Textarea } from '@gewuyou/gkit-ui'
import {
  CheckCircle2,
  MapPin,
  MessageSquare,
  Plus,
  RotateCcw,
  Send,
  ShieldAlert,
} from 'lucide-react'
import {
  addReviewAnnotation,
  ApiError,
  replyReviewAnnotation,
  resolveReviewAnnotation,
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

  const [fbStatus, setFbStatus] = useState<FeedbackStatus>(feedback?.status ?? 'pending')
  const [fbNotes, setFbNotes] = useState(feedback?.notes ?? '')
  const [biomeNote, setBiomeNote] = useState('')
  const [blockOnGateFail, setBlockOnGateFail] = useState(defaultBlockOnGateFail)
  const [gateBlockedError, setGateBlockedError] = useState<string | null>(null)
  const [savedTick, setSavedTick] = useState(false)

  const [localAnnotations, setLocalAnnotations] = useState<ReviewAnnotation[]>(() => [
    ...extractAnnotations(feedback, explicitAnnotations),
  ])
  const [newAnnotationBody, setNewAnnotationBody] = useState('')
  const [replyDrafts, setReplyDrafts] = useState<Record<string, string>>({})

  useEffect(() => {
    setFbStatus(feedback?.status ?? 'pending')
    setFbNotes(feedback?.notes ?? '')
    setGateBlockedError(null)
    if (domain === 'palette' && feedback && 'biomeNotes' in feedback && activeBiomeId) {
      const match = (feedback.biomeNotes ?? []).find((n) => n.biomeId === activeBiomeId)
      setBiomeNote(match?.note ?? '')
    }
  }, [targetId, feedback, domain, activeBiomeId])

  useEffect(() => {
    setLocalAnnotations([...extractAnnotations(feedback, explicitAnnotations)])
  }, [feedback, explicitAnnotations, targetId])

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
      setGateBlockedError(null)
      setSavedTick(true)
      setTimeout(() => setSavedTick(false), 2000)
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

  const addAnnotationMutation = useMutation({
    mutationFn: () =>
      addReviewAnnotation(workspaceSlug, domain, targetId, {
        kind: activeBiomeId ? 'biome' : 'pin',
        biome: activeBiomeId || undefined,
        body: newAnnotationBody.trim(),
      }),
    onSuccess: (created) => {
      setLocalAnnotations((prev) => [...prev, created])
      setNewAnnotationBody('')
      showToast('success', t.p1.reviewPinAddedToast)
      invalidateAll()
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const replyMutation = useMutation({
    mutationFn: ({ annotationId, body }: { annotationId: string; body: string }) =>
      replyReviewAnnotation(workspaceSlug, domain, targetId, annotationId, { body }),
    onSuccess: (updated) => {
      setLocalAnnotations((prev) => prev.map((item) => (item.id === updated.id ? updated : item)))
      setReplyDrafts((prev) => ({ ...prev, [updated.id]: '' }))
      showToast('success', t.p1.reviewReplyAddedToast)
      invalidateAll()
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const resolveMutation = useMutation({
    mutationFn: ({ annotationId, resolved }: { annotationId: string; resolved: boolean }) =>
      resolveReviewAnnotation(workspaceSlug, domain, targetId, annotationId, { resolved }),
    onSuccess: (updated) => {
      setLocalAnnotations((prev) => prev.map((item) => (item.id === updated.id ? updated : item)))
      invalidateAll()
    },
    onError: (err: Error) => showToast('error', err.message),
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
              setFbStatus(val as FeedbackStatus)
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
            onChange={(e) => setFbNotes(e.target.value)}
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
                onChange={(e) => setBiomeNote(e.target.value)}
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

      {/* Threaded Review Annotations */}
      <AppCard>
        <AppCardHeader>
          <div className="flex items-center gap-2">
            <MapPin className="h-4 w-4 text-[var(--app-primary)]" />
            <AppCardTitle as="h3">{t.p1.reviewAnnotationsTitle}</AppCardTitle>
          </div>
          <AppBadge tone="neutral">{localAnnotations.length}</AppBadge>
        </AppCardHeader>
        <AppCardContent className="space-y-3 text-xs">
          <div className="flex items-center gap-1.5">
            <Input
              value={newAnnotationBody}
              onChange={(e) => setNewAnnotationBody(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter' && newAnnotationBody.trim()) {
                  e.preventDefault()
                  addAnnotationMutation.mutate()
                }
              }}
              placeholder={t.p1.reviewAnnotationPlaceholder}
              aria-label={t.p1.reviewAddAnnotation}
              className="h-8 flex-1 text-xs"
            />
            <AppButton
              size="sm"
              variant="secondary"
              disabled={!newAnnotationBody.trim() || addAnnotationMutation.isPending}
              onClick={() => addAnnotationMutation.mutate()}
            >
              <Plus className="h-3.5 w-3.5" />
              {t.p1.reviewAddAnnotation}
            </AppButton>
          </div>

          {localAnnotations.length > 0 ? (
            <div className="space-y-2.5">
              {localAnnotations.map((ann) => {
                const replyDraft = replyDrafts[ann.id] ?? ''
                return (
                  <div
                    key={ann.id}
                    className="space-y-2 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-2.5"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <AppBadge tone={ann.resolved ? 'success' : 'warning'}>
                          {ann.resolved ? t.p1.reviewResolvedBadge : t.p1.reviewOpenBadge}
                        </AppBadge>
                        <AppBadge tone="neutral" className="font-mono text-[10px]">
                          {ann.kind}
                          {ann.coords
                            ? ` (${Math.round(ann.coords.x * 100)}%, ${Math.round(ann.coords.y * 100)}%)`
                            : ann.rangeMs && ann.rangeMs.length >= 2
                              ? ` ${ann.rangeMs[0]}–${ann.rangeMs[1]}ms`
                              : ann.biome
                                ? ` ${ann.biome}`
                                : ''}
                        </AppBadge>
                      </div>
                      <AppButton
                        size="sm"
                        variant="ghost"
                        disabled={resolveMutation.isPending}
                        onClick={() =>
                          resolveMutation.mutate({
                            annotationId: ann.id,
                            resolved: !ann.resolved,
                          })
                        }
                      >
                        {ann.resolved ? (
                          <RotateCcw className="h-3 w-3" />
                        ) : (
                          <CheckCircle2 className="h-3 w-3" />
                        )}
                        {ann.resolved ? t.p1.reviewReopen : t.p1.reviewResolve}
                      </AppButton>
                    </div>

                    <p className="leading-relaxed text-[var(--app-fg)]">{ann.body}</p>

                    {(ann.replies?.length ?? 0) > 0 ? (
                      <div className="space-y-1 border-l-2 border-[var(--app-border-strong)] pl-2.5">
                        {ann.replies!.map((rep) => (
                          <div key={rep.id} className="text-[11px] text-[var(--app-fg-muted)]">
                            <span className="font-semibold text-[var(--app-fg)]">{rep.author}</span>
                            : {rep.body}
                          </div>
                        ))}
                      </div>
                    ) : null}

                    <div className="flex items-center gap-1.5 pt-0.5">
                      <Input
                        value={replyDraft}
                        onChange={(e) =>
                          setReplyDrafts((prev) => ({ ...prev, [ann.id]: e.target.value }))
                        }
                        onKeyDown={(e) => {
                          if (e.key === 'Enter' && replyDraft.trim()) {
                            e.preventDefault()
                            replyMutation.mutate({
                              annotationId: ann.id,
                              body: replyDraft.trim(),
                            })
                          }
                        }}
                        placeholder={t.p1.reviewReplyPlaceholder}
                        aria-label={t.p1.reviewReplyPlaceholder}
                        className="h-7 flex-1 text-[11px]"
                      />
                      <AppButton
                        size="sm"
                        variant="ghost"
                        aria-label={t.p1.reviewReplySend}
                        disabled={!replyDraft.trim() || replyMutation.isPending}
                        onClick={() =>
                          replyMutation.mutate({
                            annotationId: ann.id,
                            body: replyDraft.trim(),
                          })
                        }
                      >
                        <Send className="h-3 w-3" />
                      </AppButton>
                    </div>
                  </div>
                )
              })}
            </div>
          ) : null}
        </AppCardContent>
      </AppCard>
    </div>
  )
}
