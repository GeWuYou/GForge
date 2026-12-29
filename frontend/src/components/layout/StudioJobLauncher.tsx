import { useState, type FormEvent } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { AppFormValidationFeedback, AppSelect, Button, Input } from '@gewuyou/gkit-ui'
import { AppCodeEditor } from '@gewuyou/gkit-ui/editor'
import { ChevronDown, ChevronUp, Play } from 'lucide-react'
import { submitWorkspaceJob, type SubmitJobRequest } from '@/api/client'
import { formatApiError } from '@/api/formatError'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'

const JOB_KINDS: readonly SubmitJobRequest['kind'][] = [
  'audio_render',
  'ui_bake',
  'trailer_probe',
  'trailer_contact_sheet',
  'plugin_exec',
  'aseprite_export',
  'resvg_rasterize',
  'godot_headless',
  'blender_render',
]

export interface StudioJobLauncherProps {
  workspaceSlug?: string
}

export function StudioJobLauncher({ workspaceSlug }: StudioJobLauncherProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [expanded, setExpanded] = useState(false)
  const [kind, setKind] = useState<SubmitJobRequest['kind']>('audio_render')
  const [targetId, setTargetId] = useState('')
  const [paramsText, setParamsText] = useState('{}')
  const [paramsError, setParamsError] = useState<string | null>(null)

  const submitMutation = useMutation({
    mutationFn: (payload: SubmitJobRequest) => {
      if (!workspaceSlug) throw new Error('Workspace is required')
      return submitWorkspaceJob(workspaceSlug, payload)
    },
    onSuccess: () => {
      showToast('success', t.p1.jobsLauncherSubmittedToast)
      setTargetId('')
      setParamsText('{}')
      setParamsError(null)
      setExpanded(false)
      void queryClient.invalidateQueries({ queryKey: ['jobs'] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  if (!workspaceSlug) return null

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault()
    setParamsError(null)
    let parsedParams: Record<string, unknown> | undefined
    const trimmed = paramsText.trim()
    if (trimmed && trimmed !== '{}') {
      try {
        const val: unknown = JSON.parse(trimmed)
        if (!val || typeof val !== 'object' || Array.isArray(val)) {
          setParamsError(t.p1.jobsLauncherParamsInvalid)
          return
        }
        parsedParams = val as Record<string, unknown>
      } catch {
        setParamsError(t.p1.jobsLauncherParamsInvalid)
        return
      }
    }
    submitMutation.mutate({
      kind,
      targetId: targetId.trim() || undefined,
      params: parsedParams,
    })
  }

  return (
    <div className="rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3 text-xs">
      <button
        type="button"
        data-action-layout="block"
        aria-expanded={expanded}
        onClick={() => setExpanded((prev) => !prev)}
        className="flex w-full cursor-pointer items-center justify-between gap-2 text-left font-semibold text-[var(--app-fg)]"
      >
        <span className="inline-flex items-center gap-1.5">
          <Play className="h-3.5 w-3.5 text-[var(--app-primary)]" />
          <span>{t.p1.jobsLauncherToggle}</span>
        </span>
        {expanded ? (
          <ChevronUp className="h-3.5 w-3.5 text-[var(--app-fg-muted)]" />
        ) : (
          <ChevronDown className="h-3.5 w-3.5 text-[var(--app-fg-muted)]" />
        )}
      </button>

      {expanded ? (
        <form
          onSubmit={handleSubmit}
          className="mt-3 space-y-2.5 border-t border-[var(--app-border)] pt-3"
        >
          <div className="space-y-1">
            <span className="block text-[11px] font-medium text-[var(--app-fg-muted)]">
              {t.p1.jobsLauncherKind}
            </span>
            <AppSelect
              layout="field"
              value={kind}
              onValueChange={(v) => setKind(v as SubmitJobRequest['kind'])}
              ariaLabel={t.p1.jobsLauncherKind}
              options={JOB_KINDS.map((k) => ({
                value: k,
                label: `${t.p1.jobsKindLabels[k]} (${k})`,
              }))}
            />
          </div>

          <div className="space-y-1">
            <label
              htmlFor="job-launcher-target"
              className="block text-[11px] font-medium text-[var(--app-fg-muted)]"
            >
              {t.p1.jobsLauncherTargetId}
            </label>
            <Input
              id="job-launcher-target"
              value={targetId}
              onChange={(e) => setTargetId(e.target.value)}
              placeholder={t.p1.jobsLauncherTargetPlaceholder}
              className="h-8 font-mono text-xs"
            />
          </div>

          <div className="space-y-1">
            <label
              htmlFor="job-launcher-params"
              className="block text-[11px] font-medium text-[var(--app-fg-muted)]"
            >
              {t.p1.jobsLauncherParams}
            </label>
            <AppCodeEditor
              id="job-launcher-params"
              language="json"
              value={paramsText}
              onChange={(next) => {
                setParamsText(next)
                if (paramsError) setParamsError(null)
              }}
              ariaLabel={t.p1.jobsLauncherParams}
              minRows={3}
              maxHeight={160}
            />
          </div>

          <AppFormValidationFeedback error={paramsError} fieldId="job-launcher-params" />

          <Button
            type="submit"
            size="sm"
            variant="default"
            data-action-layout="block"
            className="w-full"
            disabled={submitMutation.isPending}
          >
            <Play className="h-3.5 w-3.5" />
            {submitMutation.isPending ? t.p1.jobsLauncherSubmitting : t.p1.jobsLauncherSubmit}
          </Button>
        </form>
      ) : null}
    </div>
  )
}
