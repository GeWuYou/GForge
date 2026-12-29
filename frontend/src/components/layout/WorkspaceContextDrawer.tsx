import { useQuery } from '@tanstack/react-query'
import { AppCodeBlock, AppDrawer, Badge, EmptyState } from '@gewuyou/gkit-ui'
import { AlertTriangle, BookOpen, FileCheck2 } from 'lucide-react'
import type { WorkspaceContextResponse } from '@/api/client'
import { useAppStore, type ContextDrawerKind } from '@/app/store'
import { useI18n } from '@/locales'

function renderMarkdownBlocks(markdown: string) {
  const lines = markdown.replace(/\r\n/g, '\n').split('\n')
  return (
    <div className="space-y-1.5 text-xs leading-relaxed text-[var(--app-fg)]">
      {lines.map((line, idx) => {
        const trimmed = line.trim()
        if (!trimmed) return <div key={idx} className="h-1" />
        if (trimmed.startsWith('### ')) {
          return (
            <h4 key={idx} className="pt-2 text-xs font-semibold text-[var(--app-fg)]">
              {trimmed.slice(4)}
            </h4>
          )
        }
        if (trimmed.startsWith('## ')) {
          return (
            <h3 key={idx} className="pt-2 text-sm font-semibold text-[var(--app-fg)]">
              {trimmed.slice(3)}
            </h3>
          )
        }
        if (trimmed.startsWith('# ')) {
          return (
            <h2 key={idx} className="pt-1 text-base font-bold text-[var(--app-fg)]">
              {trimmed.slice(2)}
            </h2>
          )
        }
        if (trimmed.startsWith('- ') || trimmed.startsWith('* ')) {
          return (
            <div key={idx} className="flex gap-2 pl-2">
              <span className="text-[var(--app-primary)]">•</span>
              <span className="min-w-0 break-words">{trimmed.slice(2)}</span>
            </div>
          )
        }
        return (
          <p key={idx} className="break-words text-[var(--app-fg-muted)]">
            {line}
          </p>
        )
      })}
    </div>
  )
}

function formatProvenanceDocument(raw: string): string {
  try {
    const parsed: unknown = JSON.parse(raw)
    return JSON.stringify(parsed, null, 2)
  } catch {
    return raw
  }
}

export interface WorkspaceContextDrawerProps {
  kind: ContextDrawerKind
  onClose: () => void
  context?: WorkspaceContextResponse
}

export function WorkspaceContextDrawer({ kind, onClose, context }: WorkspaceContextDrawerProps) {
  const { t } = useI18n()
  const showToast = useAppStore((s) => s.showToast)

  const docUrl =
    kind === 'styleBible'
      ? context?.styleBibleUrl
      : kind === 'provenance'
        ? context?.provenanceUrl
        : undefined
  const inlineContent =
    kind === 'styleBible'
      ? context?.styleBibleContent
      : kind === 'provenance'
        ? context?.provenanceContent
        : undefined

  const docQuery = useQuery({
    queryKey: ['workspace-context-doc', context?.projectId, kind, docUrl],
    queryFn: async ({ signal }) => {
      if (!docUrl) return ''
      const res = await fetch(docUrl, { signal, credentials: 'same-origin' })
      if (!res.ok) throw new Error(`${res.status} ${res.statusText}`)
      return res.text()
    },
    enabled: Boolean(kind && kind !== 'warnings' && !inlineContent && docUrl),
    retry: false,
  })

  const resolvedContent = inlineContent ?? docQuery.data ?? ''
  const title =
    kind === 'styleBible'
      ? t.p1.contextStyleBible
      : kind === 'provenance'
        ? t.p1.contextProvenance
        : t.p1.contextWarnings
  const warnings = context?.warnings ?? []

  const hasStyleBible = Boolean(
    context?.styleBible || context?.styleBibleContent || context?.styleBibleUrl,
  )
  const hasProvenance = Boolean(
    context?.provenance || context?.provenanceContent || context?.provenanceUrl,
  )
  const styleBibleLabel = context?.styleBible || 'STYLE_BIBLE.md'
  const provenanceLabel = context?.provenance || 'SOURCE.md'

  return (
    <AppDrawer
      open={kind !== null}
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
      side="right"
      size="md"
      title={title}
      description={context ? `${context.name} · ${context.activeCheckout}` : undefined}
      closeLabel={t.app.close}
    >
      {kind === 'styleBible' ? (
        hasStyleBible ? (
          <div className="space-y-3 text-xs">
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-[11px] text-[var(--app-fg-muted)]">
                {t.p1.contextFilePath}:
              </span>
              <Badge variant="primary" className="font-mono">
                {styleBibleLabel}
              </Badge>
            </div>
            {docQuery.isLoading ? (
              <p className="text-[var(--app-fg-muted)]">{t.p1.contextLoading}</p>
            ) : resolvedContent ? (
              <div className="space-y-3">
                <div className="rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)] p-3.5">
                  {renderMarkdownBlocks(resolvedContent)}
                </div>
                <AppCodeBlock
                  code={resolvedContent}
                  scrollable
                  copyLabel={t.app.copy}
                  onCopied={() => showToast('success', t.app.copied)}
                />
              </div>
            ) : (
              <AppCodeBlock
                code={styleBibleLabel}
                copyLabel={t.app.copy}
                onCopied={() => showToast('success', t.app.copied)}
              />
            )}
          </div>
        ) : (
          <EmptyState minimal icon={BookOpen} title={t.p1.contextEmpty} />
        )
      ) : kind === 'provenance' ? (
        hasProvenance ? (
          <div className="space-y-3 text-xs">
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-[11px] text-[var(--app-fg-muted)]">
                {t.p1.contextFilePath}:
              </span>
              <Badge variant="info" className="font-mono">
                {provenanceLabel}
              </Badge>
            </div>
            {docQuery.isLoading ? (
              <p className="text-[var(--app-fg-muted)]">{t.p1.contextLoading}</p>
            ) : resolvedContent ? (
              <AppCodeBlock
                code={formatProvenanceDocument(resolvedContent)}
                scrollable
                copyLabel={t.app.copy}
                onCopied={() => showToast('success', t.app.copied)}
              />
            ) : (
              <AppCodeBlock
                code={provenanceLabel}
                copyLabel={t.app.copy}
                onCopied={() => showToast('success', t.app.copied)}
              />
            )}
          </div>
        ) : (
          <EmptyState minimal icon={FileCheck2} title={t.p1.contextEmpty} />
        )
      ) : warnings.length === 0 ? (
        <EmptyState minimal icon={AlertTriangle} title={t.p1.contextWarningsEmpty} />
      ) : (
        <div className="space-y-2">
          {warnings.map((w, idx) => (
            <div
              key={`${idx}-${w}`}
              className="rounded-[var(--app-radius-control)] border border-[var(--app-warning-border)] bg-[var(--app-warning-soft)] p-3 text-xs text-[var(--app-warning)]"
            >
              {w}
            </div>
          ))}
        </div>
      )}
    </AppDrawer>
  )
}
