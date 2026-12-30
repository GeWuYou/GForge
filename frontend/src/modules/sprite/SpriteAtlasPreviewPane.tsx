import { useMemo, useState } from 'react'
import { AppScrollArea, Badge, Button, useCopyWithFeedback } from '@gewuyou/gkit-ui'
import { Check, Copy, Layers } from 'lucide-react'
import type { PackSpriteAtlasResponse } from '@/api/client'
import { useI18n } from '@/locales'

export interface SpriteAtlasPreviewPaneProps {
  result: PackSpriteAtlasResponse | null
}

export function SpriteAtlasPreviewPane({ result }: SpriteAtlasPreviewPaneProps) {
  const { t } = useI18n()
  const { copiedKey, copy } = useCopyWithFeedback()
  const [activePage, setActivePage] = useState(0)

  const pages = result?.pages ?? []
  const safePage = pages.length > 0 ? Math.min(activePage, pages.length - 1) : 0
  const activePageFrames = useMemo(() => {
    if (!result) return []
    return result.frames.filter((f) => (f.page ?? 0) === safePage)
  }, [result, safePage])

  const activePageMeta = pages[safePage]
  const previewWidth = activePageMeta?.width ?? result?.width ?? 1
  const previewHeight = activePageMeta?.height ?? result?.height ?? 1
  const primaryEstimate = result?.textureEstimates?.[0]

  const summaryText = result
    ? [
        `Atlas: ${result.atlasId} (${result.width}x${result.height}, ${result.frames.length} frames, ${Math.round(result.efficiency * 100)}% fill)`,
        ...(result.artifacts ?? []).map((a) => `${a.target}: ${a.path} (${a.bytes} B)`),
      ].join('\n')
    : ''

  return (
    <div className="flex min-w-0 flex-col space-y-2.5 rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3">
      {result ? (
        <>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-1.5">
              <Badge variant="success" className="font-mono">
                {previewWidth}×{previewHeight}
              </Badge>
              <Badge variant="info" className="font-mono">
                {Math.round((activePageMeta?.efficiency ?? result.efficiency) * 100)}%
              </Badge>
              <Badge variant="neutral" className="font-mono">
                {activePageFrames.length} {t.wave3.atlasFramesLabel}
              </Badge>
              {result.textureFormat ? (
                <Badge variant="primary" className="font-mono uppercase">
                  {result.textureFormat}
                </Badge>
              ) : null}
            </div>
            <Button
              size="sm"
              variant="ghost"
              className="h-7 px-2 text-[11px]"
              onClick={() => void copy(summaryText, 'atlas-summary')}
            >
              {copiedKey === 'atlas-summary' ? (
                <Check className="h-3 w-3 text-[var(--app-success)]" />
              ) : (
                <Copy className="h-3 w-3" />
              )}
              {copiedKey === 'atlas-summary' ? t.app.copied : t.wave3.atlasCopySummary}
            </Button>
          </div>

          {pages.length > 1 ? (
            <div className="flex flex-wrap items-center gap-1">
              {pages.map((pg) => (
                <Button
                  key={pg.page}
                  size="sm"
                  variant={safePage === pg.page ? 'default' : 'secondary'}
                  className="h-6 px-2 font-mono text-[11px]"
                  onClick={() => setActivePage(pg.page)}
                >
                  #{pg.page + 1}
                </Button>
              ))}
            </div>
          ) : null}

          <div className="relative aspect-square max-h-56 w-full overflow-hidden rounded-lg border border-[var(--app-border)] bg-[var(--app-surface)]">
            {result.previewUrl && safePage === 0 ? (
              <img
                src={result.previewUrl}
                alt={result.atlasId}
                className="h-full w-full object-contain"
                style={{ imageRendering: 'pixelated' }}
              />
            ) : null}
            <svg
              viewBox={`0 0 ${previewWidth} ${previewHeight}`}
              className="pointer-events-none absolute inset-0 h-full w-full"
              preserveAspectRatio="xMidYMid meet"
            >
              {activePageFrames.map((f) => (
                <rect
                  key={`${f.name}-${f.x}-${f.y}`}
                  x={f.x}
                  y={f.y}
                  width={f.w}
                  height={f.h}
                  fill="none"
                  stroke="var(--app-primary)"
                  strokeWidth={Math.max(1, previewWidth / 240)}
                />
              ))}
            </svg>
          </div>

          {primaryEstimate ? (
            <div className="rounded-lg border border-[var(--app-border)] bg-[var(--app-surface)] px-2.5 py-1.5 font-mono text-[11px] text-[var(--app-fg-muted)]">
              VRAM: {Math.round(primaryEstimate.targetVramBytes / 1024)} KB (
              {primaryEstimate.vramSavingsPct >= 0 ? '-' : '+'}
              {Math.abs(Math.round(primaryEstimate.vramSavingsPct))}%) · Disk:{' '}
              {Math.round(primaryEstimate.outputBytes / 1024)} KB
            </div>
          ) : null}

          <AppScrollArea viewportClassName="max-h-28">
            <div className="space-y-1 font-mono text-[10px] text-[var(--app-fg-muted)]">
              {result.artifacts.map((art) => (
                <div
                  key={art.path}
                  className="flex items-center justify-between gap-2 rounded border border-[var(--app-border)] bg-[var(--app-surface)] px-2 py-1"
                >
                  <span className="truncate">{art.path}</span>
                  <span className="shrink-0 text-[var(--app-fg-faint)]">
                    {Math.max(1, Math.round(art.bytes / 1024))} KB
                  </span>
                </div>
              ))}
            </div>
          </AppScrollArea>
        </>
      ) : (
        <div className="flex flex-1 flex-col items-center justify-center gap-2 py-12 text-center text-[var(--app-fg-muted)]">
          <Layers className="h-7 w-7 opacity-40" />
          <p className="max-w-xs text-xs">{t.wave3.atlasPreviewEmpty}</p>
        </div>
      )}
    </div>
  )
}
