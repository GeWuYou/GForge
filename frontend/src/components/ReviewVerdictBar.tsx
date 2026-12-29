import { useEffect, useState } from 'react'
import { formatApiError } from '@/api/formatError'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Button, cn, Input } from '@gewuyou/gkit-ui'
import { Check, MessageSquare, RotateCcw, ShieldAlert, X } from 'lucide-react'
import { ApiError, saveAssetFeedback, type AssetDomain, type FeedbackStatus } from '@/api/client'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'

export interface ReviewVerdictBarProps {
  workspaceSlug: string
  domain: AssetDomain
  targetId: string
  initialStatus?: FeedbackStatus
  initialNotes?: string
  contentSha256?: string
}

export function ReviewVerdictBar({
  workspaceSlug,
  domain,
  targetId,
  initialStatus = 'pending',
  initialNotes = '',
  contentSha256,
}: ReviewVerdictBarProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)
  const [status, setStatus] = useState<FeedbackStatus>(initialStatus)
  const [notes, setNotes] = useState(initialNotes)
  const [blockedConflict, setBlockedConflict] = useState(false)

  useEffect(() => {
    setStatus(initialStatus)
    setNotes(initialNotes)
    setBlockedConflict(false)
  }, [initialStatus, initialNotes, targetId])

  const saveMutation = useMutation({
    mutationFn: (next: {
      status: FeedbackStatus
      notes: string
      force?: boolean
      prevStatus: FeedbackStatus
    }) =>
      saveAssetFeedback(workspaceSlug, domain, targetId, {
        status: next.status,
        notes: next.notes.trim() || undefined,
        contentSha256,
        blockApproveOnGateFail: next.status === 'approved' && !next.force,
        force: next.force,
      }),
    onSuccess: (saved) => {
      setStatus(saved.status)
      setBlockedConflict(false)
      showToast('success', t.palette.feedbackSaved)
      void queryClient.invalidateQueries({ queryKey: ['reviews', workspaceSlug] })
      void queryClient.invalidateQueries({ queryKey: ['review-summary', workspaceSlug] })
      void queryClient.invalidateQueries({ queryKey: ['workspace-context', workspaceSlug] })
      void queryClient.invalidateQueries({ queryKey: ['observed', workspaceSlug] })
    },
    onError: (err: Error, vars) => {
      setStatus(vars.prevStatus)
      if (err instanceof ApiError && err.status === 409) {
        setBlockedConflict(true)
        return
      }
      showToast('error', formatApiError(err, t.app.unknownError))
    },
  })

  if (!workspaceSlug || !targetId) return null

  const applyVerdict = (nextStatus: FeedbackStatus) => {
    const prevStatus = status
    setStatus(nextStatus)
    setBlockedConflict(false)
    saveMutation.mutate({ status: nextStatus, notes, prevStatus })
  }

  return (
    <div className="space-y-2 rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface)] p-2.5">
      <div className="flex flex-wrap items-center justify-between gap-1.5">
        <span className="flex items-center gap-1.5 text-[11px] font-semibold text-[var(--app-fg-muted)]">
          <MessageSquare className="h-3.5 w-3.5 text-[var(--app-primary)]" />
          {t.verdictBar.label}
        </span>
        <div className="flex items-center gap-1">
          {(
            [
              { val: 'approved', label: t.verdictBar.approve, icon: Check },
              { val: 'revise', label: t.verdictBar.revise, icon: RotateCcw },
              { val: 'dropped', label: t.verdictBar.drop, icon: X },
            ] as const
          ).map((btn) => {
            const Icon = btn.icon
            const active = status === btn.val
            return (
              <button
                key={btn.val}
                type="button"
                aria-pressed={active}
                disabled={saveMutation.isPending}
                onClick={() => applyVerdict(btn.val)}
                className={cn(
                  'inline-flex cursor-pointer items-center gap-1 rounded-md border px-2 py-1 text-[11px] font-medium transition-colors',
                  active
                    ? btn.val === 'approved'
                      ? 'border-[var(--app-success-border)] bg-[var(--app-success-soft)] text-[var(--app-success)]'
                      : btn.val === 'revise'
                        ? 'border-[var(--app-warning-border)] bg-[var(--app-warning-soft)] text-[var(--app-warning)]'
                        : 'border-[var(--app-danger-border)] bg-[var(--app-danger-soft)] text-[var(--app-danger)]'
                    : 'border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[var(--app-fg-muted)] hover:text-[var(--app-fg)]',
                )}
              >
                <Icon className="h-3 w-3" />
                {btn.label}
              </button>
            )
          })}
        </div>
      </div>

      {blockedConflict ? (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-[var(--app-warning-border)] bg-[var(--app-warning-soft)] px-2 py-1.5 text-[11px] text-[var(--app-warning)]">
          <span>{t.p1.reviewGateBlockConflict}</span>
          <Button
            size="sm"
            variant="danger"
            onClick={() =>
              saveMutation.mutate({ status: 'approved', notes, force: true, prevStatus: status })
            }
          >
            <ShieldAlert className="h-3 w-3" />
            {t.p1.reviewForceApprove}
          </Button>
        </div>
      ) : null}

      <div className="flex items-center gap-1.5">
        <Input
          type="text"
          value={notes}
          onChange={(e) => setNotes(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault()
              saveMutation.mutate({ status, notes, prevStatus: status })
            }
          }}
          placeholder={t.verdictBar.notePlaceholder}
          aria-label={t.verdictBar.notePlaceholder}
          className="h-7 min-w-0 flex-1 text-xs"
        />
        <Button
          size="sm"
          variant="soft"
          disabled={saveMutation.isPending}
          onClick={() => saveMutation.mutate({ status, notes, prevStatus: status })}
        >
          {t.verdictBar.save}
        </Button>
      </div>
    </div>
  )
}
