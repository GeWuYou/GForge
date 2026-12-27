import { useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Download, ExternalLink, RefreshCw } from 'lucide-react'
import { applyUpdate, checkUpdate, type UpdateResult } from '@/api/client'
import { useI18n } from '@/locales'
import { AppBadge } from './AppBadge'
import { AppButton } from './AppButton'
import {
  AppDialog,
  AppDialogContent,
  AppDialogDescription,
  AppDialogFooter,
  AppDialogHeader,
  AppDialogTitle,
} from './AppDialog'
import { AppSelect } from './AppSelect'

export interface UpdateDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  currentVersion: string
}

export function UpdateDialog({ open, onOpenChange, currentVersion }: UpdateDialogProps) {
  const { t } = useI18n()
  const [channel, setChannel] = useState<'stable' | 'beta'>('stable')
  const [appliedResult, setAppliedResult] = useState<UpdateResult | null>(null)

  const checkQuery = useQuery({
    queryKey: ['update', channel],
    queryFn: ({ signal }) => checkUpdate(channel, signal),
    enabled: open,
    retry: false,
  })

  const applyMutation = useMutation({
    mutationFn: () => applyUpdate({ channel, restartDaemon: true }),
    onSuccess: (result) => {
      setAppliedResult(result)
    },
  })

  const info = appliedResult ?? checkQuery.data
  const errorMsg =
    applyMutation.error instanceof Error
      ? applyMutation.error.message
      : checkQuery.error instanceof Error
        ? checkQuery.error.message
        : null

  return (
    <AppDialog open={open} onOpenChange={onOpenChange}>
      <AppDialogContent closeLabel={t.app.close}>
        <AppDialogHeader>
          <AppDialogTitle>{t.update.title}</AppDialogTitle>
          <AppDialogDescription>{t.update.description}</AppDialogDescription>
        </AppDialogHeader>

        <div className="space-y-4">
          <div className="flex items-center justify-between gap-3">
            <span className="text-xs font-medium text-[var(--app-fg-muted)]">
              {t.update.channelLabel}
            </span>
            <AppSelect
              value={channel}
              onValueChange={(val) => {
                setAppliedResult(null)
                setChannel(val === 'beta' ? 'beta' : 'stable')
              }}
              ariaLabel={t.update.channelLabel}
              className="w-36"
              options={[
                { value: 'stable', label: t.update.channelStable },
                { value: 'beta', label: t.update.channelBeta },
              ]}
            />
          </div>

          <div className="grid grid-cols-2 gap-3 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3">
            <div>
              <div className="text-xs text-[var(--app-fg-muted)]">{t.update.currentVersion}</div>
              <div className="mt-1 font-mono text-sm font-semibold text-[var(--app-fg)]">
                {info?.currentVersion ?? currentVersion}
              </div>
            </div>
            <div>
              <div className="text-xs text-[var(--app-fg-muted)]">{t.update.latestVersion}</div>
              <div className="mt-1 flex items-center gap-2">
                <span className="font-mono text-sm font-semibold text-[var(--app-fg)]">
                  {info?.latestVersion ?? '—'}
                </span>
                {info ? (
                  <AppBadge tone={info.updateAvailable ? 'warning' : 'success'}>
                    {info.updateAvailable ? t.update.statusAvailable : t.update.statusUpToDate}
                  </AppBadge>
                ) : (
                  <AppBadge tone="neutral">{t.update.statusUnknown}</AppBadge>
                )}
              </div>
            </div>
          </div>

          {info?.message ? (
            <div className="rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface)] p-3 text-xs text-[var(--app-fg-muted)]">
              {info.message}
            </div>
          ) : null}

          {info?.assetSha256 ? (
            <div className="space-y-1 text-xs text-[var(--app-fg-muted)]">
              <div className="font-medium">{t.update.assetSha256}</div>
              <code className="block break-all rounded-[var(--app-radius-control)] bg-[var(--app-surface-muted)] px-2.5 py-1.5 text-[11px] text-[var(--app-fg)]">
                {info.assetSha256}
              </code>
            </div>
          ) : null}

          {info?.releaseUrl ? (
            <a
              href={info.releaseUrl}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1.5 text-xs font-medium text-[var(--app-primary-text)] hover:underline"
            >
              <ExternalLink className="h-3.5 w-3.5" />
              {t.update.viewRelease}
            </a>
          ) : null}

          {errorMsg ? (
            <div className="rounded-[var(--app-radius-control)] border border-[var(--app-danger-border)] bg-[var(--app-danger-soft)] p-3 text-xs text-[var(--app-danger)]">
              {errorMsg}
            </div>
          ) : null}
        </div>

        <AppDialogFooter>
          <AppButton
            variant="secondary"
            onClick={() => {
              setAppliedResult(null)
              void checkQuery.refetch()
            }}
            disabled={checkQuery.isFetching || applyMutation.isPending}
          >
            <RefreshCw className={`h-3.5 w-3.5 ${checkQuery.isFetching ? 'animate-spin' : ''}`} />
            {checkQuery.isFetching ? t.update.checking : t.update.checkNow}
          </AppButton>
          <AppButton
            variant="primary"
            onClick={() => applyMutation.mutate()}
            disabled={!info?.updateAvailable || applyMutation.isPending}
          >
            <Download className="h-3.5 w-3.5" />
            {applyMutation.isPending ? t.update.applying : t.update.applyNow}
          </AppButton>
        </AppDialogFooter>
      </AppDialogContent>
    </AppDialog>
  )
}
