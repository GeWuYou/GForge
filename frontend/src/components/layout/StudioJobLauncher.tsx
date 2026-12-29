import { useState, type FormEvent } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  AppCheckbox,
  AppFormValidationFeedback,
  AppSelect,
  Button,
  Input,
  NumberScrubberInput,
} from '@gewuyou/gkit-ui'
import { AppCodeEditor } from '@gewuyou/gkit-ui/editor'
import { ChevronDown, ChevronUp, Code2, Play } from 'lucide-react'
import { submitWorkspaceJob, type SubmitJobRequest } from '@/api/client'
import { formatApiError } from '@/api/formatError'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'
import {
  buildDefaultFieldValues,
  JOB_FIELD_SCHEMAS,
  serializeJobFields,
  type JobKind,
} from './jobLauncherSchemas'

const JOB_KINDS: readonly JobKind[] = [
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
  const [kind, setKind] = useState<JobKind>('audio_render')
  const [targetId, setTargetId] = useState('')
  const [fieldValues, setFieldValues] = useState<Record<string, unknown>>(() =>
    buildDefaultFieldValues('audio_render'),
  )
  const [advancedJson, setAdvancedJson] = useState(false)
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
      setFieldValues(buildDefaultFieldValues(kind))
      setParamsText('{}')
      setParamsError(null)
      setExpanded(false)
      void queryClient.invalidateQueries({ queryKey: ['jobs'] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  if (!workspaceSlug) return null

  const handleKindChange = (nextKind: JobKind) => {
    setKind(nextKind)
    const defaults = buildDefaultFieldValues(nextKind)
    setFieldValues(defaults)
    setParamsText(JSON.stringify(serializeJobFields(nextKind, defaults) ?? {}, null, 2))
    setParamsError(null)
  }

  const toggleAdvancedJson = () => {
    if (!advancedJson) {
      const currentObj = serializeJobFields(kind, fieldValues) ?? {}
      setParamsText(JSON.stringify(currentObj, null, 2))
    } else {
      try {
        const parsed = JSON.parse(paramsText) as Record<string, unknown>
        if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
          setFieldValues((prev) => ({ ...prev, ...parsed }))
        }
      } catch {
        // Keep previous guided values if raw JSON is invalid.
      }
    }
    setParamsError(null)
    setAdvancedJson((prev) => !prev)
  }

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault()
    setParamsError(null)
    let parsedParams: Record<string, unknown> | undefined
    if (advancedJson) {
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
    } else {
      parsedParams = serializeJobFields(kind, fieldValues)
    }
    submitMutation.mutate({
      kind,
      targetId: targetId.trim() || undefined,
      params: parsedParams,
    })
  }

  const fields = JOB_FIELD_SCHEMAS[kind]
  const fieldLabels = t.wave3.jobFieldLabels as Record<string, string | undefined>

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
              onValueChange={(v) => handleKindChange(v as JobKind)}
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

          <div className="flex items-center justify-between gap-2 pt-0.5">
            <span className="text-[11px] font-medium text-[var(--app-fg-muted)]">
              {advancedJson ? t.p1.jobsLauncherParams : t.wave3.jobLauncherGuidedParams}
            </span>
            <Button
              type="button"
              size="sm"
              variant="ghost"
              data-testid="job-launcher-json-toggle"
              className="h-6 px-2 text-[11px]"
              onClick={toggleAdvancedJson}
            >
              <Code2 className="h-3 w-3" />
              {advancedJson ? t.wave3.jobLauncherUseForm : t.wave3.jobLauncherAdvancedJson}
            </Button>
          </div>

          {advancedJson ? (
            <div className="space-y-1">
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
          ) : (
            <div className="space-y-2 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface)] p-2.5">
              {fields.map((field) => {
                const label = fieldLabels[field.labelKey] ?? field.key
                if (field.type === 'text') {
                  return (
                    <div key={field.key} className="space-y-1">
                      <label
                        htmlFor={`job-field-${field.key}`}
                        className="block text-[11px] text-[var(--app-fg-muted)]"
                      >
                        {label}
                      </label>
                      <Input
                        id={`job-field-${field.key}`}
                        value={String(fieldValues[field.key] ?? '')}
                        onChange={(e) =>
                          setFieldValues((prev) => ({ ...prev, [field.key]: e.target.value }))
                        }
                        placeholder={field.placeholder}
                        className="h-8 font-mono text-xs"
                      />
                    </div>
                  )
                }
                if (field.type === 'number') {
                  return (
                    <NumberScrubberInput
                      key={field.key}
                      label={label}
                      min={field.min}
                      max={field.max}
                      step={field.step}
                      value={Number(fieldValues[field.key] ?? field.defaultValue)}
                      ariaLabel={label}
                      onChange={(v) =>
                        setFieldValues((prev) => ({ ...prev, [field.key]: Math.round(v) }))
                      }
                    />
                  )
                }
                if (field.type === 'select') {
                  return (
                    <div key={field.key} className="space-y-1">
                      <span className="block text-[11px] text-[var(--app-fg-muted)]">{label}</span>
                      <AppSelect
                        layout="field"
                        value={String(fieldValues[field.key] ?? field.defaultValue)}
                        onValueChange={(v) =>
                          setFieldValues((prev) => ({ ...prev, [field.key]: v }))
                        }
                        ariaLabel={label}
                        options={[...field.options]}
                      />
                    </div>
                  )
                }
                return (
                  <label
                    key={field.key}
                    className="flex cursor-pointer items-center gap-2 text-xs text-[var(--app-fg)]"
                  >
                    <AppCheckbox
                      checked={Boolean(fieldValues[field.key])}
                      onCheckedChange={(checked) =>
                        setFieldValues((prev) => ({ ...prev, [field.key]: checked }))
                      }
                      ariaLabel={label}
                    />
                    <span>{label}</span>
                  </label>
                )
              })}
            </div>
          )}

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
