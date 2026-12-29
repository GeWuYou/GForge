import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Input } from '@gewuyou/gkit-ui'
import { CheckCircle2, MapPin, Plus, RotateCcw, Send } from 'lucide-react'
import {
  addReviewAnnotation,
  replyReviewAnnotation,
  resolveReviewAnnotation,
  type AssetDomain,
  type ReviewAnnotation,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppCard, AppCardContent, AppCardHeader, AppCardTitle } from '@/components/AppCard'
import { useI18n } from '@/locales'

export interface ReviewAnnotationsCardProps {
  workspaceSlug: string
  domain: AssetDomain
  targetId: string
  activeBiomeId?: string
  annotations: readonly ReviewAnnotation[]
  onAnnotationsChange: (updater: (prev: ReviewAnnotation[]) => ReviewAnnotation[]) => void
  onInvalidate: () => void
}

export function ReviewAnnotationsCard({
  workspaceSlug,
  domain,
  targetId,
  activeBiomeId,
  annotations,
  onAnnotationsChange,
  onInvalidate,
}: ReviewAnnotationsCardProps) {
  const { t } = useI18n()
  const showToast = useAppStore((s) => s.showToast)
  const [newAnnotationBody, setNewAnnotationBody] = useState('')
  const [replyDrafts, setReplyDrafts] = useState<Record<string, string>>({})

  const addAnnotationMutation = useMutation({
    mutationFn: () =>
      addReviewAnnotation(workspaceSlug, domain, targetId, {
        kind: activeBiomeId ? 'biome' : 'pin',
        biome: activeBiomeId || undefined,
        body: newAnnotationBody.trim(),
      }),
    onSuccess: (created) => {
      onAnnotationsChange((prev) => [...prev, created])
      setNewAnnotationBody('')
      showToast('success', t.p1.reviewPinAddedToast)
      onInvalidate()
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const replyMutation = useMutation({
    mutationFn: ({ annotationId, body }: { annotationId: string; body: string }) =>
      replyReviewAnnotation(workspaceSlug, domain, targetId, annotationId, { body }),
    onSuccess: (updated) => {
      onAnnotationsChange((prev) => prev.map((item) => (item.id === updated.id ? updated : item)))
      setReplyDrafts((prev) => ({ ...prev, [updated.id]: '' }))
      showToast('success', t.p1.reviewReplyAddedToast)
      onInvalidate()
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  const resolveMutation = useMutation({
    mutationFn: ({ annotationId, resolved }: { annotationId: string; resolved: boolean }) =>
      resolveReviewAnnotation(workspaceSlug, domain, targetId, annotationId, { resolved }),
    onSuccess: (updated) => {
      onAnnotationsChange((prev) => prev.map((item) => (item.id === updated.id ? updated : item)))
      onInvalidate()
    },
    onError: (err: Error) => showToast('error', err.message),
  })

  return (
    <AppCard>
      <AppCardHeader>
        <div className="flex items-center gap-2">
          <MapPin className="h-4 w-4 text-[var(--app-primary)]" />
          <AppCardTitle as="h3">{t.p1.reviewAnnotationsTitle}</AppCardTitle>
        </div>
        <AppBadge tone="neutral">{annotations.length}</AppBadge>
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

        {annotations.length > 0 ? (
          <div className="space-y-2.5">
            {annotations.map((ann) => {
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
                          <span className="font-semibold text-[var(--app-fg)]">{rep.author}</span>:{' '}
                          {rep.body}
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
  )
}
