import { useNavigate } from 'react-router-dom'
import {
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  EmptyState,
  useCopyWithFeedback,
} from '@gewuyou/gkit-ui'
import { Check, Copy, ExternalLink, Link2 } from 'lucide-react'
import type { DeliveryItem } from '@/api/client'
import { useAppStore } from '@/app/store'
import { useTabStore } from '@/app/tabStore'
import { useI18n } from '@/locales'

function extractRoutePath(studioUrl: string): string {
  try {
    const parsed = new URL(studioUrl)
    return parsed.pathname + parsed.search
  } catch {
    return studioUrl.startsWith('/') ? studioUrl : '/doctor'
  }
}

export interface ReviewDeliveriesCardProps {
  workspaceSlug: string
  deliveries: readonly DeliveryItem[]
}

export function ReviewDeliveriesCard({ workspaceSlug, deliveries }: ReviewDeliveriesCardProps) {
  const { t } = useI18n()
  const navigate = useNavigate()
  const showToast = useAppStore((s) => s.showToast)
  const openTab = useTabStore((s) => s.openTab)
  const { copiedKey, copy } = useCopyWithFeedback()

  const handleCopyUrl = async (id: string, url: string) => {
    const ok = await copy(url, id)
    if (ok) showToast('success', t.app.copied)
    else showToast('error', t.app.unknownError)
  }

  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-2">
          <Link2 className="h-4 w-4 text-[var(--app-primary)]" />
          <CardTitle as="h2">{t.reviews.recentDeliveriesTitle}</CardTitle>
        </div>
        <Badge variant="neutral">{deliveries.length}</Badge>
      </CardHeader>
      <CardContent className="space-y-2">
        {deliveries.length === 0 ? (
          <EmptyState minimal title={t.reviews.noDeliveries} />
        ) : (
          deliveries.map((del) => (
            <div
              key={del.id}
              className="flex flex-col gap-2 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3 sm:flex-row sm:items-center sm:justify-between"
            >
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="truncate text-xs font-semibold text-[var(--app-fg)]">
                    {del.title}
                  </span>
                  <Badge variant="info">
                    {(t.reviews.domains as Record<string, string | undefined>)[del.domain] ??
                      del.domain}
                  </Badge>
                </div>
                <div className="truncate font-mono text-[11px] text-[var(--app-fg-muted)]">
                  {del.studioUrl}
                </div>
              </div>
              <div className="flex shrink-0 items-center gap-1.5">
                <Button
                  size="sm"
                  variant="secondary"
                  onClick={() => void handleCopyUrl(del.id, del.studioUrl)}
                >
                  {copiedKey === del.id ? (
                    <Check className="h-3.5 w-3.5 text-[var(--app-success)]" />
                  ) : (
                    <Copy className="h-3.5 w-3.5" />
                  )}
                  {copiedKey === del.id ? t.app.copied : t.doctor.deliveryCopy}
                </Button>
                <Button
                  size="sm"
                  variant="soft"
                  onClick={() => {
                    const targetPath = extractRoutePath(del.studioUrl)
                    openTab({
                      path: targetPath,
                      title: del.title,
                      shortTitle: del.title,
                      workspaceSlug,
                    })
                    navigate(targetPath)
                  }}
                >
                  <ExternalLink className="h-3.5 w-3.5" />
                  {t.doctor.deliveryOpen}
                </Button>
              </div>
            </div>
          ))
        )}
      </CardContent>
    </Card>
  )
}
