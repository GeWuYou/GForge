import { AlertCircle, RefreshCw, ShieldCheck } from 'lucide-react'
import { useI18n } from '@/locales'
import { AppButton } from './AppButton'

export interface ConflictBannerProps {
  onKeepLocal: () => void
  onReloadDisk: () => void
}

export function ConflictBanner({ onKeepLocal, onReloadDisk }: ConflictBannerProps) {
  const { t } = useI18n()
  return (
    <div
      role="status"
      data-testid="external-conflict-banner"
      className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--app-radius-control)] border border-[var(--app-warning-border)] bg-[var(--app-warning-soft)] px-3 py-2 text-xs text-[var(--app-warning)]"
    >
      <div className="flex min-w-0 items-center gap-2">
        <AlertCircle className="h-4 w-4 shrink-0" />
        <div className="min-w-0">
          <div className="font-semibold">{t.conflict.bannerTitle}</div>
          <div className="text-[11px] opacity-90">{t.conflict.bannerBody}</div>
        </div>
      </div>
      <div className="flex shrink-0 items-center gap-1.5">
        <AppButton size="sm" variant="secondary" onClick={onKeepLocal}>
          <ShieldCheck className="h-3.5 w-3.5" />
          {t.conflict.keepLocal}
        </AppButton>
        <AppButton size="sm" variant="soft" onClick={onReloadDisk}>
          <RefreshCw className="h-3.5 w-3.5" />
          {t.conflict.reloadDisk}
        </AppButton>
      </div>
    </div>
  )
}
