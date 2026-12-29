import { useContext, useState } from 'react'
import { QueryClientContext } from '@tanstack/react-query'
import {
  AppFormValidationFeedback,
  AppSelect,
  AppTagInput,
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Input,
} from '@gewuyou/gkit-ui'
import { Tags } from 'lucide-react'
import { batchSetAssetTags, type BatchSetAssetTagsRequest } from '@/api/client'
import { formatApiError } from '@/api/formatError'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'
import type { AssetTableRow } from './tableUtils'

type BatchTagMode = NonNullable<BatchSetAssetTagsRequest['mode']>
const MODES: readonly BatchTagMode[] = ['add', 'remove', 'replace']

export interface BatchTagDialogProps {
  workspaceSlug: string
  rows: readonly AssetTableRow[]
  open: boolean
  onOpenChange: (open: boolean) => void
  onApplied?: () => void
}

export function BatchTagDialog({
  workspaceSlug,
  rows,
  open,
  onOpenChange,
  onApplied,
}: BatchTagDialogProps) {
  const { t } = useI18n()
  const queryClient = useContext(QueryClientContext)
  const showToast = useAppStore((s) => s.showToast)

  const [mode, setMode] = useState<BatchTagMode>('add')
  const [tags, setTags] = useState<string[]>([])
  const [collection, setCollection] = useState('')
  const [pending, setPending] = useState(false)
  const [errorMsg, setErrorMsg] = useState<string | null>(null)

  const handleSubmit = async () => {
    if (rows.length === 0 || pending) return
    setPending(true)
    setErrorMsg(null)
    try {
      const res = await batchSetAssetTags(workspaceSlug, {
        mode,
        tags,
        collection: collection.trim() || undefined,
        items: rows.map((row) => ({
          domain: row.domain,
          targetId: row.targetId,
        })),
      })
      showToast(
        'success',
        t.wave3.batchTagAppliedToast.replace('{count}', String(res.items.length || rows.length)),
      )
      setTags([])
      setCollection('')
      void queryClient?.invalidateQueries({ queryKey: ['asset-tags', workspaceSlug] })
      void queryClient?.invalidateQueries({ queryKey: ['reviews', workspaceSlug] })
      onApplied?.()
      onOpenChange(false)
    } catch (err) {
      const msg = formatApiError(err, t.app.unknownError)
      setErrorMsg(msg)
      showToast('error', msg)
    } finally {
      setPending(false)
    }
  }

  const canSubmit =
    rows.length > 0 &&
    !pending &&
    (tags.length > 0 || Boolean(collection.trim()) || mode === 'replace')

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent closeLabel={t.app.close} data-testid="batch-tag-dialog">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Tags className="h-4 w-4 text-[var(--app-primary)]" />
            <span>{t.wave3.batchTagTitle}</span>
          </DialogTitle>
          <DialogDescription>
            {t.wave3.batchTagDesc.replace('{count}', String(rows.length))}
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-3 pt-2 text-xs">
          <div className="space-y-1">
            <span className="font-medium text-[var(--app-fg-muted)]">
              {t.wave3.batchTagModeLabel}
            </span>
            <AppSelect
              layout="field"
              value={mode}
              onValueChange={(v) => setMode(v as BatchTagMode)}
              ariaLabel={t.wave3.batchTagModeLabel}
              options={MODES.map((m) => ({ value: m, label: t.wave3.batchTagModes[m] }))}
            />
          </div>

          <div className="space-y-1">
            <span className="font-medium text-[var(--app-fg-muted)]">
              {t.wave3.batchTagTagsLabel}
            </span>
            <AppTagInput
              label={t.wave3.batchTagTagsLabel}
              value={tags}
              onChange={setTags}
              placeholder={t.wave3.batchTagTagsPlaceholder}
            />
          </div>

          <div className="space-y-1">
            <label
              htmlFor="batch-tag-collection"
              className="font-medium text-[var(--app-fg-muted)]"
            >
              {t.wave3.batchTagCollectionLabel}
            </label>
            <Input
              id="batch-tag-collection"
              value={collection}
              onChange={(e) => setCollection(e.target.value)}
              placeholder={t.wave3.batchTagCollectionPlaceholder}
              className="h-8 font-mono text-xs"
            />
          </div>

          <AppFormValidationFeedback error={errorMsg} />
        </div>

        <DialogFooter>
          <Button variant="secondary" onClick={() => onOpenChange(false)}>
            {t.app.cancel}
          </Button>
          <Button variant="default" disabled={!canSubmit} onClick={() => void handleSubmit()}>
            {pending ? t.wave3.batchTagApplying : t.wave3.batchTagApply}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
