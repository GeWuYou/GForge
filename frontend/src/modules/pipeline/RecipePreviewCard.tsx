import { AppIdentifier, Badge, Card, CardContent, CardHeader, CardTitle } from '@gewuyou/gkit-ui'
import { MediaViewportCanvas } from '@gewuyou/gkit-ui/media'
import type { ExecuteRecipeResponse, RecipeNodeResult } from '@/api/client'
import { useI18n } from '@/locales'

export interface RecipePreviewCardProps {
  selectedNodeResult: RecipeNodeResult | null
  execResult: ExecuteRecipeResponse | null
}

export function RecipePreviewCard({ selectedNodeResult, execResult }: RecipePreviewCardProps) {
  const { t } = useI18n()

  return (
    <Card>
      <CardHeader className="flex-wrap">
        <CardTitle as="h2">{t.wave4.recipePreviewTitle}</CardTitle>
        {selectedNodeResult ? (
          <div className="flex flex-wrap items-center gap-1.5 font-mono text-[10px]">
            <Badge variant="info">{selectedNodeResult.nodeId}</Badge>
            {selectedNodeResult.width && selectedNodeResult.height ? (
              <Badge variant="neutral">
                {selectedNodeResult.width}×{selectedNodeResult.height}
              </Badge>
            ) : null}
            <AppIdentifier
              value={selectedNodeResult.digest}
              label={t.wave4.recipeDigestLabel}
              head={8}
              tail={4}
            />
          </div>
        ) : null}
      </CardHeader>
      <CardContent className="space-y-3">
        <MediaViewportCanvas
          backdrop="checker"
          defaultPixelated
          height={240}
          ariaLabel={t.wave4.recipePreviewTitle}
        >
          {selectedNodeResult?.previewUrl ? (
            <img
              src={selectedNodeResult.previewUrl}
              alt={selectedNodeResult.nodeId}
              className="block"
            />
          ) : (
            <span className="px-4 text-center text-xs text-[var(--app-fg-muted)]">
              {t.wave4.recipePreviewEmpty}
            </span>
          )}
        </MediaViewportCanvas>

        {execResult && execResult.outputs.length > 0 ? (
          <div className="space-y-1.5 border-t border-[var(--app-border)] pt-2.5 text-xs">
            <div className="font-semibold text-[var(--app-fg)]">
              {t.wave4.recipeOutputsTitle} ({execResult.outputs.length})
            </div>
            {execResult.outputs.map((art) => (
              <div
                key={`${art.nodeId}-${art.name}`}
                className="flex flex-wrap items-center justify-between gap-2 rounded border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-2.5 py-1.5 font-mono text-[10px]"
              >
                <span className="truncate text-[var(--app-fg)]">
                  {art.path || art.name} ({art.format})
                </span>
                <div className="flex items-center gap-2">
                  <AppIdentifier value={art.sha256} label="SHA-256" head={8} tail={4} />
                  <span className="text-[var(--app-fg-muted)]">{art.byteSize} B</span>
                </div>
              </div>
            ))}
          </div>
        ) : null}
      </CardContent>
    </Card>
  )
}
