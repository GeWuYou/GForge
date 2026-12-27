import { useState, type FormEvent } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  registerWorkspace,
  type RegisterWorkspaceRequest,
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

        <form onSubmit={handleSubmit} className="flex min-h-0 flex-1 flex-col overflow-hidden">
          <div className="min-h-0 flex-1 space-y-4 overflow-y-auto pr-0.5">
            <div className="space-y-1.5">
              <label
                htmlFor="ws-path-input"
                className="block text-xs font-medium text-[var(--app-fg-muted)]"
              >
                {t.doctor.workspacePath}
              </label>
              <input
                id="ws-path-input"
                type="text"
                required
                value={path}
                onChange={(e) => setPath(e.target.value)}
                placeholder={t.doctor.workspacePathPlaceholder}
                className="h-9 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] px-3 font-mono text-sm text-[var(--app-fg)] placeholder:text-[var(--app-fg-faint)]"
              />
            </div>

            <div className="space-y-1.5">
              <label
                htmlFor="ws-name-input"
                className="block text-xs font-medium text-[var(--app-fg-muted)]"
              >
                {t.doctor.workspaceName}
              </label>
              <input
                id="ws-name-input"
                type="text"
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder={t.doctor.workspaceNamePlaceholder}
                className="h-9 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] px-3 text-sm text-[var(--app-fg)] placeholder:text-[var(--app-fg-faint)]"
              />
            </div>

            <div className="space-y-1.5">
              <span className="block text-xs font-medium text-[var(--app-fg-muted)]">
                {t.doctor.workspaceEngine}
              </span>
              <AppSelect
                value={engine}
                onValueChange={(val) => {
                  if (val === 'godot4' || val === 'gframework' || val === 'generic') {
                    setEngine(val)
                  }
                }}
                ariaLabel={t.doctor.workspaceEngine}
                className="w-full"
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

            {mutation.error instanceof Error ? (
              <div className="rounded-[var(--app-radius-control)] border border-[var(--app-danger-border)] bg-[var(--app-danger-soft)] p-2.5 text-xs text-[var(--app-danger)]">
                {mutation.error.message}
              </div>
            ) : null}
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
