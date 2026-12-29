import { Badge, Card, CardContent, CardHeader, CardTitle, Tooltip } from '@gewuyou/gkit-ui'
import { Cloud, Database, HardDrive } from 'lucide-react'
import { useI18n } from '@/locales'

export interface StorageStatusCardProps {
  reviewStoreUri?: string
  previewStoreUri?: string
  workspaceName?: string
}

function classifyStoreUri(uri: string): 's3' | 'http' | 'repo' | 'local' {
  const lower = uri.trim().toLowerCase()
  if (lower.startsWith('s3://')) return 's3'
  if (lower.startsWith('http://') || lower.startsWith('https://')) return 'http'
  if (lower.startsWith('repo://')) return 'repo'
  return 'local'
}

export function StorageStatusCard({
  reviewStoreUri,
  previewStoreUri,
  workspaceName,
}: StorageStatusCardProps) {
  const { t } = useI18n()
  if (!reviewStoreUri && !previewStoreUri) return null

  const reviewKind = classifyStoreUri(reviewStoreUri ?? 'local://project')
  const previewKind = classifyStoreUri(previewStoreUri ?? 'cas://local')
  const isRemoteS3 = previewKind === 's3'

  const labelForKind = (kind: ReturnType<typeof classifyStoreUri>) => {
    if (kind === 's3') return t.p1.storageBadgeS3
    if (kind === 'http') return t.p1.storageBadgeHttp
    if (kind === 'repo') return t.p1.storageBadgeRepo
    return t.p1.storageBadgeLocal
  }

  const badgeVariant = (kind: ReturnType<typeof classifyStoreUri>) => {
    if (kind === 's3') return 'primary' as const
    if (kind === 'http') return 'info' as const
    if (kind === 'repo') return 'success' as const
    return 'neutral' as const
  }

  return (
    <Card>
      <CardHeader className="flex-wrap">
        <div className="flex min-w-0 items-center gap-2">
          {isRemoteS3 ? (
            <Cloud className="h-4 w-4 shrink-0 text-[var(--app-primary)]" />
          ) : (
            <HardDrive className="h-4 w-4 shrink-0 text-[var(--app-primary)]" />
          )}
          <CardTitle as="h2">{t.p1.storageTitle}</CardTitle>
          {workspaceName ? (
            <Badge variant="neutral" truncate className="max-w-[160px] font-mono text-[10px]">
              {workspaceName}
            </Badge>
          ) : null}
        </div>
        <Badge variant={badgeVariant(previewKind)}>{labelForKind(previewKind)}</Badge>
      </CardHeader>
      <CardContent>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div className="min-w-0 space-y-1 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3">
            <div className="flex items-center justify-between gap-2 text-xs">
              <span className="inline-flex items-center gap-1.5 font-medium text-[var(--app-fg-muted)]">
                <Database className="h-3.5 w-3.5 shrink-0" />
                {t.p1.storageReviewStore}
              </span>
              <Badge variant={badgeVariant(reviewKind)}>{labelForKind(reviewKind)}</Badge>
            </div>
            <Tooltip content={reviewStoreUri || 'local://project'}>
              <div className="truncate font-mono text-xs text-[var(--app-fg)]">
                {reviewStoreUri || 'local://project'}
              </div>
            </Tooltip>
          </div>

          <div className="min-w-0 space-y-1 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3">
            <div className="flex items-center justify-between gap-2 text-xs">
              <span className="inline-flex items-center gap-1.5 font-medium text-[var(--app-fg-muted)]">
                {isRemoteS3 ? (
                  <Cloud className="h-3.5 w-3.5 shrink-0" />
                ) : (
                  <HardDrive className="h-3.5 w-3.5 shrink-0" />
                )}
                {t.p1.storagePreviewStore}
              </span>
              <Badge variant={badgeVariant(previewKind)}>{labelForKind(previewKind)}</Badge>
            </div>
            <Tooltip content={previewStoreUri || 'cas://local'}>
              <div className="truncate font-mono text-xs text-[var(--app-fg)]">
                {previewStoreUri || 'cas://local'}
              </div>
            </Tooltip>
          </div>
        </div>
      </CardContent>
    </Card>
  )
}
