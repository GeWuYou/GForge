import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  AppDropzone,
  AppFormValidationFeedback,
  Badge,
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Input,
} from '@gewuyou/gkit-ui'
import { Upload } from 'lucide-react'
import { uploadStagedAssets, type AssetDomain } from '@/api/client'
import { formatApiError } from '@/api/formatError'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'

export interface StagedUploadTriggerProps {
  workspaceSlug: string
  domain: AssetDomain
  accept: string
  disabled?: boolean
}

export function StagedUploadTrigger({
  workspaceSlug,
  domain,
  accept,
  disabled,
}: StagedUploadTriggerProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [open, setOpen] = useState(false)
  const [files, setFiles] = useState<File[]>([])
  const [title, setTitle] = useState('')

  const uploadMutation = useMutation({
    mutationFn: () =>
      uploadStagedAssets(workspaceSlug, {
        files,
        domain,
        title: title.trim() || undefined,
      }),
    onSuccess: (batch) => {
      showToast(
        'success',
        t.wave3.stagedUploadSuccessToast.replace('{count}', String(batch.items.length)),
      )
      setFiles([])
      setTitle('')
      setOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['staged', workspaceSlug] })
      void queryClient.invalidateQueries({ queryKey: ['reviews', workspaceSlug] })
      void queryClient.invalidateQueries({ queryKey: ['observed', workspaceSlug] })
      void queryClient.invalidateQueries({ queryKey: ['workspace-context', workspaceSlug] })
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  return (
    <>
      <Button
        size="sm"
        variant="secondary"
        data-testid={`staged-upload-trigger-${domain}`}
        disabled={disabled || !workspaceSlug}
        onClick={() => setOpen(true)}
      >
        <Upload className="h-3.5 w-3.5" />
        {t.wave3.stagedUploadButton}
      </Button>

      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent closeLabel={t.app.close} data-testid={`staged-upload-dialog-${domain}`}>
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2">
              <Upload className="h-4 w-4 text-[var(--app-primary)]" />
              <span>{t.wave3.stagedUploadTitle}</span>
              <Badge variant="info" className="font-mono text-[10px]">
                {domain}
              </Badge>
            </DialogTitle>
            <DialogDescription>{t.wave3.stagedUploadDesc}</DialogDescription>
          </DialogHeader>

          <div className="space-y-3 pt-2 text-xs">
            <div className="space-y-1">
              <label
                htmlFor={`staged-title-${domain}`}
                className="font-medium text-[var(--app-fg-muted)]"
              >
                {t.wave3.stagedUploadBatchTitle}
              </label>
              <Input
                id={`staged-title-${domain}`}
                value={title}
                onChange={(e) => setTitle(e.target.value)}
                placeholder={t.wave3.stagedUploadBatchPlaceholder}
                className="h-8 text-xs"
              />
            </div>

            <AppDropzone
              accept={accept}
              multiple
              maxFiles={16}
              label={
                files.length > 0
                  ? t.wave3.stagedUploadSelected.replace('{count}', String(files.length))
                  : t.wave3.stagedUploadDropLabel
              }
              description={
                files.length > 0
                  ? files.map((f) => f.name).join(', ')
                  : t.wave3.stagedUploadDropDesc
              }
              onFiles={setFiles}
            />

            <AppFormValidationFeedback
              error={
                uploadMutation.error
                  ? formatApiError(uploadMutation.error, t.app.unknownError)
                  : null
              }
            />
          </div>

          <DialogFooter>
            <Button variant="secondary" onClick={() => setOpen(false)}>
              {t.app.cancel}
            </Button>
            <Button
              variant="default"
              disabled={files.length === 0 || uploadMutation.isPending}
              onClick={() => uploadMutation.mutate()}
            >
              <Upload className="h-3.5 w-3.5" />
              {uploadMutation.isPending ? t.wave3.stagedUploading : t.wave3.stagedUploadSubmit}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}
