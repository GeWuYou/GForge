import { useState, type FormEvent } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { AppFormValidationFeedback, Input } from '@gewuyou/gkit-ui'
import {
  registerWorkspace,
  type RegisterWorkspaceRequest,
  type WorkspaceListResponse,
  type WorkspaceSummary,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { AppButton } from '@/components/AppButton'
import { AppCheckbox } from '@/components/AppCheckbox'
import {
  AppDialog,
  AppDialogContent,
  AppDialogDescription,
  AppDialogFooter,
  AppDialogHeader,
  AppDialogTitle,
} from '@/components/AppDialog'
import { AppSelect } from '@/components/AppSelect'
import { useI18n } from '@/locales'

export interface RegisterWorkspaceModalProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onRegistered?: (workspace: WorkspaceSummary) => void
}

export function RegisterWorkspaceModal({
  open,
  onOpenChange,
  onRegistered,
}: RegisterWorkspaceModalProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)
  const [path, setPath] = useState('')
  const [name, setName] = useState('')
  const [engine, setEngine] = useState<NonNullable<RegisterWorkspaceRequest['engine']>>('godot4')
  const [initIfMissing, setInitIfMissing] = useState(true)

  const mutation = useMutation({
    mutationFn: (payload: RegisterWorkspaceRequest) => registerWorkspace(payload),
    onSuccess: (created) => {
      queryClient.setQueryData<WorkspaceListResponse>(['workspaces'], (prev) => {
        const existing = prev?.workspaces ?? []
        const filtered = existing.filter((w) => w.slug !== created.slug)
        return { workspaces: [...filtered, created] }
      })
      void queryClient.invalidateQueries({ queryKey: ['workspaces'] })
      void queryClient.invalidateQueries({ queryKey: ['daemon'] })
      showToast('success', `${t.doctor.workspaceRegisteredToast}: ${created.name}`)
      setPath('')
      setName('')
      onOpenChange(false)
      onRegistered?.(created)
    },
  })

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault()
    const trimmedPath = path.trim()
    if (!trimmedPath) return
    mutation.mutate({
      path: trimmedPath,
      name: name.trim() || undefined,
      engine,
      initIfMissing,
    })
  }

  return (
    <AppDialog open={open} onOpenChange={onOpenChange}>
      <AppDialogContent closeLabel={t.app.close}>
        <AppDialogHeader>
          <AppDialogTitle>{t.doctor.registerModalTitle}</AppDialogTitle>
          <AppDialogDescription>{t.doctor.registerModalDesc}</AppDialogDescription>
        </AppDialogHeader>

        <form onSubmit={handleSubmit} className="space-y-4 pt-3">
          <div className="space-y-4">
            <div className="space-y-1.5">
              <label
                htmlFor="ws-path-input"
                className="block text-xs font-medium text-[var(--app-fg-muted)]"
              >
                {t.doctor.workspacePath}
              </label>
              <Input
                id="ws-path-input"
                type="text"
                required
                value={path}
                onChange={(e) => setPath(e.target.value)}
                placeholder={t.doctor.workspacePathPlaceholder}
                className="font-mono"
              />
            </div>

            <div className="space-y-1.5">
              <label
                htmlFor="ws-name-input"
                className="block text-xs font-medium text-[var(--app-fg-muted)]"
              >
                {t.doctor.workspaceName}
              </label>
              <Input
                id="ws-name-input"
                type="text"
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder={t.doctor.workspaceNamePlaceholder}
              />
            </div>

            <div className="space-y-1.5">
              <span className="block text-xs font-medium text-[var(--app-fg-muted)]">
                {t.doctor.workspaceEngine}
              </span>
              <AppSelect
                layout="field"
                value={engine}
                onValueChange={(val) => {
                  if (val === 'godot4' || val === 'gframework' || val === 'generic') {
                    setEngine(val)
                  }
                }}
                ariaLabel={t.doctor.workspaceEngine}
                options={[
                  { value: 'godot4', label: 'Godot 4' },
                  { value: 'gframework', label: 'GFramework' },
                  { value: 'generic', label: 'Generic' },
                ]}
              />
            </div>

            <label className="flex cursor-pointer items-center gap-2 text-xs text-[var(--app-fg-muted)]">
              <AppCheckbox
                checked={initIfMissing}
                onCheckedChange={setInitIfMissing}
                ariaLabel={t.doctor.workspaceInitIfMissing}
              />
              <span>{t.doctor.workspaceInitIfMissing}</span>
            </label>

            <AppFormValidationFeedback
              error={mutation.error instanceof Error ? mutation.error.message : null}
              fieldId="ws-path-input"
            />
          </div>

          <AppDialogFooter>
            <AppButton variant="secondary" onClick={() => onOpenChange(false)}>
              {t.app.cancel}
            </AppButton>
            <AppButton
              type="submit"
              variant="primary"
              disabled={!path.trim() || mutation.isPending}
            >
              {t.doctor.registerWorkspace}
            </AppButton>
          </AppDialogFooter>
        </form>
      </AppDialogContent>
    </AppDialog>
  )
}
