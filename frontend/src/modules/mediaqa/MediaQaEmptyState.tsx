import { AppCodeBlock, EmptyState } from '@gewuyou/gkit-ui'
import { Film, Sparkles, Table2 } from 'lucide-react'
import { AppButton } from '@/components/AppButton'
import { useI18n } from '@/locales'

export interface MediaQaEmptyStateProps {
  mode: 'vfx' | 'trailer'
  slug: string
  observedCount: number
  creatingSample: boolean
  onCreateSample: () => void
  onSwitchObserved: () => void
  onCopied: () => void
}

export function MediaQaEmptyState({
  mode,
  slug,
  observedCount,
  creatingSample,
  onCreateSample,
  onSwitchObserved,
  onCopied,
}: MediaQaEmptyStateProps) {
  const { t } = useI18n()
  const cliHintCmd =
    mode === 'vfx'
      ? `gforge observe --workspace ${slug || '<slug>'} --domain mediaqa --json`
      : `gforge trailer audit --workspace ${slug || '<slug>'} --json`

  const hint = (
    <AppCodeBlock label={t.mediaQa.cliHintLabel} code={cliHintCmd} scrollable onCopied={onCopied} />
  )

  return (
    <div className="mx-auto w-full max-w-3xl py-4">
      {mode === 'vfx' ? (
        <EmptyState
          size="lg"
          tone="primary"
          reserve
          icon={Sparkles}
          title={t.mediaQa.noVfxManifests}
          description={t.mediaQa.noVfxManifestsDesc}
          action={
            <AppButton
              variant="primary"
              size="sm"
              disabled={!slug || creatingSample}
              onClick={onCreateSample}
            >
              <Sparkles className="h-3.5 w-3.5" />
              {creatingSample ? t.mediaQa.creatingSample : t.mediaQa.newSampleVfx}
            </AppButton>
          }
          secondaryAction={
            observedCount > 0 ? (
              <AppButton variant="secondary" size="sm" onClick={onSwitchObserved}>
                <Table2 className="h-3.5 w-3.5" />
                {`${t.observed.switchToObserved} (${observedCount})`}
              </AppButton>
            ) : undefined
          }
          hint={hint}
        />
      ) : (
        <EmptyState
          size="lg"
          tone="primary"
          reserve
          icon={Film}
          title={t.mediaQa.noTrailerManifests}
          description={t.mediaQa.noTrailerManifestsDesc}
          action={
            observedCount > 0 ? (
              <AppButton variant="primary" size="sm" onClick={onSwitchObserved}>
                <Table2 className="h-3.5 w-3.5" />
                {`${t.observed.switchToObserved} (${observedCount})`}
              </AppButton>
            ) : (
              <AppButton
                variant="soft"
                size="sm"
                disabled={!slug || creatingSample}
                onClick={onCreateSample}
              >
                <Sparkles className="h-3.5 w-3.5" />
                {t.mediaQa.newSampleVfx}
              </AppButton>
            )
          }
          hint={hint}
        />
      )}
    </div>
  )
}
