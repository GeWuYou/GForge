import { useState, type FormEvent } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  AppCheckbox,
  AppCodeBlock,
  AppDropzone,
  AppFormValidationFeedback,
  AppScrollArea,
  AppSegmentedControl,
  AppSelect,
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
import { CheckCircle2, Download, GitMerge, Package, Upload, X } from 'lucide-react'
import {
  exportReviewPack,
  importReviewPack,
  mergeReviewPack,
  uploadImportReviewPack,
  uploadMergeReviewPack,
  type AssetDomain,
  type ExportReviewPackResponse,
  type MergeReviewPackResponse,
} from '@/api/client'
import { formatApiError } from '@/api/formatError'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'

type PackMode = 'export' | 'import' | 'merge'
type MergeStrategy = 'strictest' | 'incoming' | 'local'

const DOMAIN_OPTIONS: readonly ('all' | AssetDomain)[] = [
  'all',
  'palette',
  'uichrome',
  'sprite',
  'audio',
  'portrait',
  'mediaqa',
  'tileset',
  'typography',
]

export interface ReviewPackModalProps {
  workspaceSlug: string
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function ReviewPackModal({ workspaceSlug, open, onOpenChange }: ReviewPackModalProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const showToast = useAppStore((s) => s.showToast)

  const [mode, setMode] = useState<PackMode>('export')
  const [outPath, setOutPath] = useState('')
  const [domain, setDomain] = useState<'all' | AssetDomain>('all')
  const [includeBlobs, setIncludeBlobs] = useState(true)
  const [packFile, setPackFile] = useState('')
  const [selectedFile, setSelectedFile] = useState<File | null>(null)
  const [strategy, setStrategy] = useState<MergeStrategy>('strictest')
  const [exportResult, setExportResult] = useState<ExportReviewPackResponse | null>(null)
  const [mergeResult, setMergeResult] = useState<MergeReviewPackResponse | null>(null)

  const invalidateReviews = () => {
    void queryClient.invalidateQueries({ queryKey: ['reviews', workspaceSlug] })
    void queryClient.invalidateQueries({ queryKey: ['review-summary', workspaceSlug] })
    void queryClient.invalidateQueries({ queryKey: ['workspace-context', workspaceSlug] })
    void queryClient.invalidateQueries({ queryKey: ['observed', workspaceSlug] })
  }

  const exportMutation = useMutation({
    mutationFn: () =>
      exportReviewPack(workspaceSlug, {
        outPath: outPath.trim() || undefined,
        domain: domain === 'all' ? undefined : domain,
        includeBlobs,
      }),
    onSuccess: (res) => {
      setExportResult(res)
      showToast('success', `${t.p2.packExportedToast}: ${res.outPath}`)
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const importMutation = useMutation({
    mutationFn: () =>
      selectedFile
        ? uploadImportReviewPack(workspaceSlug, selectedFile)
        : importReviewPack(workspaceSlug, { file: packFile.trim() }),
    onSuccess: (res) => {
      setMergeResult(res)
      invalidateReviews()
      showToast('success', t.p2.packMergedToast)
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const mergeMutation = useMutation({
    mutationFn: () =>
      selectedFile
        ? uploadMergeReviewPack(workspaceSlug, selectedFile, strategy)
        : mergeReviewPack(workspaceSlug, { file: packFile.trim(), strategy }),
    onSuccess: (res) => {
      setMergeResult(res)
      invalidateReviews()
      showToast('success', t.p2.packMergedToast)
    },
    onError: (err: Error) => showToast('error', formatApiError(err, t.app.unknownError)),
  })

  const activeError =
    mode === 'export'
      ? exportMutation.error
      : mode === 'import'
        ? importMutation.error
        : mergeMutation.error
  const isBusy = exportMutation.isPending || importMutation.isPending || mergeMutation.isPending
  const hasPackInput = Boolean(selectedFile || packFile.trim())

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault()
    if (mode === 'export') {
      exportMutation.mutate()
    } else if (mode === 'import') {
      if (!hasPackInput) return
      importMutation.mutate()
    } else {
      if (!hasPackInput) return
      mergeMutation.mutate()
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent closeLabel={t.app.close} className="max-w-lg">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Package className="h-4 w-4 text-[var(--app-primary)]" />
            <span>{t.p2.packTitle}</span>
          </DialogTitle>
          <DialogDescription>{workspaceSlug}</DialogDescription>
        </DialogHeader>

        <form onSubmit={handleSubmit} className="space-y-4 pt-2">
          <AppSegmentedControl
            size="sm"
            value={mode}
            onValueChange={(next) => {
              setMode(next as PackMode)
              setExportResult(null)
              setMergeResult(null)
            }}
            ariaLabel={t.p2.packTitle}
            options={[
              { value: 'export', label: t.p2.packExportTab },
              { value: 'import', label: t.p2.packImportTab },
              { value: 'merge', label: t.p2.packMergeTab },
            ]}
          />

          {mode === 'export' ? (
            <div className="space-y-3 text-xs">
              <div className="space-y-1">
                <label
                  htmlFor="pack-out-path"
                  className="block font-medium text-[var(--app-fg-muted)]"
                >
                  {t.p2.packOutPath}
                </label>
                <Input
                  id="pack-out-path"
                  value={outPath}
                  onChange={(e) => setOutPath(e.target.value)}
                  placeholder={t.p2.packOutPathPlaceholder}
                  className="font-mono text-xs"
                />
              </div>
              <div className="space-y-1">
                <span className="block font-medium text-[var(--app-fg-muted)]">
                  {t.p2.packDomainFilter}
                </span>
                <AppSelect
                  layout="field"
                  value={domain}
                  onValueChange={(v) => setDomain(v as 'all' | AssetDomain)}
                  ariaLabel={t.p2.packDomainFilter}
                  options={DOMAIN_OPTIONS.map((d) => ({
                    value: d,
                    label: d === 'all' ? t.p2.packAllDomains : t.reviews.domains[d],
                  }))}
                />
              </div>
              <label className="flex cursor-pointer items-center gap-2 text-xs text-[var(--app-fg)]">
                <AppCheckbox
                  checked={includeBlobs}
                  onCheckedChange={setIncludeBlobs}
                  ariaLabel={t.p2.packIncludeBlobs}
                />
                <span>{t.p2.packIncludeBlobs}</span>
              </label>

              {exportResult ? (
                <div className="space-y-2 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <Badge variant="success" className="font-mono">
                      {(exportResult.byteSize / 1024).toFixed(1)} KB
                    </Badge>
                    <Badge variant="neutral" className="font-mono">
                      {exportResult.manifest.reviewCount} {t.nav.reviews}
                    </Badge>
                    <Badge variant="neutral" className="font-mono">
                      {exportResult.manifest.threadCount} {t.p2.packAnnotationsImported}
                    </Badge>
                    <Badge variant="neutral" className="font-mono">
                      {exportResult.manifest.blobCount} {t.p2.packBlobsImported}
                    </Badge>
                  </div>
                  <AppCodeBlock
                    code={exportResult.outPath}
                    copyLabel={t.app.copy}
                    onCopied={() => showToast('success', t.app.copied)}
                  />
                </div>
              ) : null}
            </div>
          ) : (
            <div className="space-y-3 text-xs">
              <AppDropzone
                accept=".zip,.gforge-pack.zip,application/zip,application/x-zip-compressed"
                maxFiles={1}
                multiple={false}
                label={t.wave3.packDropLabel}
                description={
                  selectedFile
                    ? t.wave3.packDropSelected
                        .replace('{name}', selectedFile.name)
                        .replace('{kb}', Math.max(0.1, selectedFile.size / 1024).toFixed(1))
                    : t.wave3.packDropDesc
                }
                onFiles={(files) => {
                  const picked = files[0]
                  if (!picked) return
                  setSelectedFile(picked)
                  setPackFile('')
                }}
              />
              {selectedFile ? (
                <div className="flex items-center justify-between gap-2 rounded-[var(--app-radius-control)] border border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] px-2.5 py-1.5 text-[11px]">
                  <span className="truncate font-mono text-[var(--app-primary-text)]">
                    {selectedFile.name} ({Math.max(0.1, selectedFile.size / 1024).toFixed(1)} KB)
                  </span>
                  <Button
                    type="button"
                    size="sm"
                    variant="ghost"
                    className="h-6 px-1.5 text-[11px]"
                    onClick={() => setSelectedFile(null)}
                  >
                    <X className="h-3 w-3" />
                    {t.wave3.packDropClear}
                  </Button>
                </div>
              ) : null}
              <div className="space-y-1">
                <label
                  htmlFor="pack-file-path"
                  className="block font-medium text-[var(--app-fg-muted)]"
                >
                  {t.p2.packFilePath}
                </label>
                <Input
                  id="pack-file-path"
                  required={!selectedFile}
                  value={packFile}
                  onChange={(e) => {
                    setPackFile(e.target.value)
                    if (e.target.value.trim()) {
                      setSelectedFile(null)
                    }
                  }}
                  placeholder={t.p2.packFilePathPlaceholder}
                  className="font-mono text-xs"
                />
              </div>

              {mode === 'merge' ? (
                <div className="space-y-1">
                  <span className="block font-medium text-[var(--app-fg-muted)]">
                    {t.p2.packStrategyLabel}
                  </span>
                  <AppSelect
                    layout="field"
                    value={strategy}
                    onValueChange={(v) => setStrategy(v as MergeStrategy)}
                    ariaLabel={t.p2.packStrategyLabel}
                    options={[
                      { value: 'strictest', label: t.p2.packStrategyStrictest },
                      { value: 'incoming', label: t.p2.packStrategyIncoming },
                      { value: 'local', label: t.p2.packStrategyLocal },
                    ]}
                  />
                </div>
              ) : null}

              {mergeResult ? (
                <div className="space-y-2 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3">
                  <div className="flex flex-wrap items-center gap-1.5 font-mono">
                    <Badge variant="success">
                      {t.p2.packReviewsImported}: {mergeResult.reviewsImported}
                    </Badge>
                    <Badge variant="neutral">
                      {t.p2.packReviewsUnchanged}: {mergeResult.reviewsUnchanged}
                    </Badge>
                    <Badge variant="info">
                      {t.p2.packAnnotationsImported}: {mergeResult.annotationsImported}
                    </Badge>
                    <Badge variant="neutral">
                      {t.p2.packBlobsImported}: {mergeResult.blobsImported}
                    </Badge>
                  </div>
                  {mergeResult.conflicts.length === 0 ? (
                    <div className="flex items-center gap-1.5 text-[11px] text-[var(--app-success)]">
                      <CheckCircle2 className="h-3.5 w-3.5" />
                      <span>{t.p2.packNoConflicts}</span>
                    </div>
                  ) : (
                    <div className="space-y-1">
                      <div className="font-semibold text-[var(--app-fg)]">
                        {t.p2.packConflictsTitle} ({mergeResult.conflicts.length})
                      </div>
                      <AppScrollArea className="max-h-40" viewportClassName="space-y-1">
                        {mergeResult.conflicts.map((c) => (
                          <div
                            key={`${c.domain}:${c.targetId}`}
                            className="flex flex-wrap items-center justify-between gap-1 rounded border border-[var(--app-border)] bg-[var(--app-surface)] px-2 py-1 font-mono text-[10px]"
                          >
                            <span className="truncate text-[var(--app-fg)]">
                              {c.domain}/{c.targetId}
                            </span>
                            <span className="text-[var(--app-fg-muted)]">
                              {c.localStatus} vs {c.incomingStatus} →{' '}
                              <strong className="text-[var(--app-primary-text)]">
                                {c.resolvedStatus}
                              </strong>
                            </span>
                          </div>
                        ))}
                      </AppScrollArea>
                    </div>
                  )}
                </div>
              ) : null}
            </div>
          )}

          <AppFormValidationFeedback
            error={activeError ? formatApiError(activeError, t.app.unknownError) : null}
            fieldId={mode === 'export' ? 'pack-out-path' : 'pack-file-path'}
          />

          <DialogFooter>
            <Button variant="secondary" onClick={() => onOpenChange(false)}>
              {t.app.close}
            </Button>
            <Button
              type="submit"
              variant="default"
              disabled={isBusy || (mode !== 'export' && !hasPackInput)}
            >
              {mode === 'export' ? (
                <>
                  <Download className="h-3.5 w-3.5" />
                  {exportMutation.isPending ? t.p2.packExporting : t.p2.packExportRun}
                </>
              ) : mode === 'import' ? (
                <>
                  <Upload className="h-3.5 w-3.5" />
                  {importMutation.isPending ? t.p2.packImporting : t.p2.packImportRun}
                </>
              ) : (
                <>
                  <GitMerge className="h-3.5 w-3.5" />
                  {mergeMutation.isPending ? t.p2.packMerging : t.p2.packMergeRun}
                </>
              )}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
