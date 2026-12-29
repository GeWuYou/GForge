import { AppCodeBlock, Button, EmptyState } from '@gewuyou/gkit-ui'
import { Film, Sparkles, Table2 } from 'lucide-react'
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
            <Button
              variant="default"
              size="sm"
              disabled={!slug || creatingSample}
              onClick={onCreateSample}
            >
              <Sparkles className="h-3.5 w-3.5" />
              {creatingSample ? t.mediaQa.creatingSample : t.mediaQa.newSampleVfx}
            </Button>
          }
          secondaryAction={
            observedCount > 0 ? (
              <Button variant="secondary" size="sm" onClick={onSwitchObserved}>
                <Table2 className="h-3.5 w-3.5" />
                {`${t.observed.switchToObserved} (${observedCount})`}
              </Button>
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
              <Button variant="default" size="sm" onClick={onSwitchObserved}>
                <Table2 className="h-3.5 w-3.5" />
                {`${t.observed.switchToObserved} (${observedCount})`}
              </Button>
            ) : (
              <Button
                variant="soft"
                size="sm"
                disabled={!slug || creatingSample}
                onClick={onCreateSample}
              >
                <Sparkles className="h-3.5 w-3.5" />
                {t.mediaQa.newSampleVfx}
              </Button>
            )
          }
          hint={hint}
        />
      )}
    </div>
  )
}
