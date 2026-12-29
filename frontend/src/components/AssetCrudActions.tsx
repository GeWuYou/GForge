import { useEffect, useState } from 'react'
import { formatApiError } from '@/api/formatError'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AppItemActionsMenu,
  AppTagInput,
  Button,
  ConfirmDialog,
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Input,
} from '@gewuyou/gkit-ui'
import { Copy, Pencil, Tag, Trash2 } from 'lucide-react'
import {
  deleteManagedAsset,
  duplicateAsset,
  listAssetTags,
  renameAsset,
  setAssetTags,
  type AssetActionDomain,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'

export interface AssetCrudActionsProps {
  workspaceSlug: string
  domain: AssetActionDomain
  assetId: string
  assetName?: string
  invalidateKeys?: readonly (readonly unknown[])[]
  onRenamed?: (newId: string) => void
  onDuplicated?: (newId: string) => void
  onDeleted?: () => void
}

export function AssetCrudActions({
  workspaceSlug,
  domain,
  assetId,
  assetName,
  invalidateKeys = [],
  onRenamed,
  onDuplicated,
  onDeleted,
}: AssetCrudActionsProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [modalMode, setModalMode] = useState<'rename' | 'duplicate' | 'tags' | null>(null)
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [newId, setNewId] = useState('')
  const [newName, setNewName] = useState('')
  const [tags, setTags] = useState<string[]>([])
  const [collection, setCollection] = useState('')

  const tagsQuery = useQuery({
    queryKey: ['asset-tags', workspaceSlug, domain],
    queryFn: ({ signal }) => listAssetTags(workspaceSlug, { domain }, signal),
    enabled: Boolean(workspaceSlug && modalMode === 'tags'),
  })

  useEffect(() => {
    if (modalMode !== 'tags') return
    const existing = tagsQuery.data?.items.find((item) => item.targetId === assetId)
    setTags(existing?.tags ?? [])
    setCollection(existing?.collection ?? '')
  }, [modalMode, tagsQuery.data, assetId])

  const invalidateAll = () => {
    void queryClient.invalidateQueries({ queryKey: ['reviews', workspaceSlug] })
    void queryClient.invalidateQueries({ queryKey: ['review-summary', workspaceSlug] })
    void queryClient.invalidateQueries({ queryKey: ['workspace-context', workspaceSlug] })
    void queryClient.invalidateQueries({ queryKey: ['asset-tags', workspaceSlug] })
    for (const key of invalidateKeys) {
      void queryClient.invalidateQueries({ queryKey: [...key] })
    }
  }

  const renameMutation = useMutation({
    mutationFn: () =>
      renameAsset(workspaceSlug, domain, assetId, {
        newId: newId.trim(),
        newName: newName.trim() || undefined,
      }),
    onSuccess: (res) => {
      setModalMode(null)
      showToast('success', t.p1.crudRenamedToast)
      invalidateAll()
      onRenamed?.(res.newId)
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const duplicateMutation = useMutation({
    mutationFn: () =>
      duplicateAsset(workspaceSlug, domain, assetId, {
        newId: newId.trim(),
        newName: newName.trim() || undefined,
      }),
    onSuccess: (res) => {
      setModalMode(null)
      showToast('success', t.p1.crudDuplicatedToast)
      invalidateAll()
      onDuplicated?.(res.newId)
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const deleteMutation = useMutation({
    mutationFn: () => deleteManagedAsset(workspaceSlug, domain, assetId),
    onSuccess: () => {
      setDeleteOpen(false)
      showToast('info', t.p1.crudDeletedToast)
      invalidateAll()
      onDeleted?.()
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const tagsMutation = useMutation({
    mutationFn: () =>
      setAssetTags(workspaceSlug, domain, assetId, {
        tags,
        collection: collection.trim() || undefined,
      }),
    onSuccess: () => {
      setModalMode(null)
      showToast('success', t.p1.crudTagsSavedToast)
      invalidateAll()
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  if (!workspaceSlug || !assetId) return null

  return (
    <>
      <AppItemActionsMenu
        menuAriaLabel={t.p1.crudActions}
        items={[
          {
            key: 'rename',
            label: t.p1.crudRename,
            icon: <Pencil className="h-3.5 w-3.5" />,
            onSelect: () => {
              setNewId(assetId)
              setNewName(assetName ?? '')
              setModalMode('rename')
            },
          },
          {
            key: 'duplicate',
            label: t.p1.crudDuplicate,
            icon: <Copy className="h-3.5 w-3.5" />,
            onSelect: () => {
              setNewId(`${assetId}-copy`)
              setNewName(assetName ? `${assetName} (${t.palette.copySuffix})` : '')
              setModalMode('duplicate')
            },
          },
          {
            key: 'tags',
            label: t.p1.crudTags,
            icon: <Tag className="h-3.5 w-3.5" />,
            onSelect: () => setModalMode('tags'),
          },
          {
            key: 'delete',
            label: t.p1.crudDelete,
            icon: <Trash2 className="h-3.5 w-3.5" />,
            destructive: true,
            onSelect: () => setDeleteOpen(true),
          },
        ]}
      />

      <Dialog
        open={modalMode === 'rename' || modalMode === 'duplicate'}
        onOpenChange={(open) => {
          if (!open) setModalMode(null)
        }}
      >
        <DialogContent size="sm" closeLabel={t.app.close}>
          <DialogHeader>
            <DialogTitle>
              {modalMode === 'rename' ? t.p1.crudRename : t.p1.crudDuplicate}
            </DialogTitle>
            <DialogDescription className="font-mono text-xs">{assetId}</DialogDescription>
          </DialogHeader>
          <DialogBody className="space-y-3">
            <div className="space-y-1">
              <label
                htmlFor="crud-new-id"
                className="text-xs font-medium text-[var(--app-fg-muted)]"
              >
                {t.p1.crudNewId}
              </label>
              <Input
                id="crud-new-id"
                value={newId}
                onChange={(e) => setNewId(e.target.value)}
                className="font-mono text-xs"
              />
            </div>
            <div className="space-y-1">
              <label
                htmlFor="crud-new-name"
                className="text-xs font-medium text-[var(--app-fg-muted)]"
              >
                {t.p1.crudNewName}
              </label>
              <Input
                id="crud-new-name"
                value={newName}
                onChange={(e) => setNewName(e.target.value)}
                className="text-xs"
              />
            </div>
          </DialogBody>
          <DialogFooter>
            <Button size="sm" variant="secondary" onClick={() => setModalMode(null)}>
              {t.app.cancel}
            </Button>
            <Button
              size="sm"
              variant="default"
              disabled={!newId.trim() || renameMutation.isPending || duplicateMutation.isPending}
              onClick={() => {
                if (modalMode === 'rename') renameMutation.mutate()
                else duplicateMutation.mutate()
              }}
            >
              {t.app.save}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={modalMode === 'tags'}
        onOpenChange={(open) => {
          if (!open) setModalMode(null)
        }}
      >
        <DialogContent size="sm" closeLabel={t.app.close}>
          <DialogHeader>
            <DialogTitle>{t.p1.crudTags}</DialogTitle>
            <DialogDescription className="font-mono text-xs">{assetId}</DialogDescription>
          </DialogHeader>
          <DialogBody className="space-y-3">
            <AppTagInput
              value={tags}
              onChange={setTags}
              label={t.p1.crudTags}
              placeholder={t.p1.crudTagsPlaceholder}
            />
            <div className="space-y-1">
              <label
                htmlFor="crud-collection"
                className="text-xs font-medium text-[var(--app-fg-muted)]"
              >
                {t.p1.crudCollection}
              </label>
              <Input
                id="crud-collection"
                value={collection}
                onChange={(e) => setCollection(e.target.value)}
                placeholder={t.p1.crudCollectionPlaceholder}
                className="font-mono text-xs"
              />
            </div>
          </DialogBody>
          <DialogFooter>
            <Button size="sm" variant="secondary" onClick={() => setModalMode(null)}>
              {t.app.cancel}
            </Button>
            <Button
              size="sm"
              variant="default"
              disabled={tagsMutation.isPending}
              onClick={() => tagsMutation.mutate()}
            >
              {t.app.save}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        title={`${t.p1.crudDeleteConfirmTitle} (${assetId})`}
        description={t.p1.crudDeleteConfirmDesc}
        confirmLabel={t.p1.crudDelete}
        cancelLabel={t.app.cancel}
        danger
        loading={deleteMutation.isPending}
        onConfirm={() => deleteMutation.mutate()}
      />
    </>
  )
}
