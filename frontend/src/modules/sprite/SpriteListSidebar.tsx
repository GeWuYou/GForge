import { Badge, cn } from '@gewuyou/gkit-ui'
import type { SpriteSummary } from '@/api/client'
import { useI18n } from '@/locales'

export interface SpriteListSidebarProps {
  sprites: readonly SpriteSummary[]
  selectedSpriteId: string
  onSelect: (id: string) => void
}

export function SpriteListSidebar({ sprites, selectedSpriteId, onSelect }: SpriteListSidebarProps) {
  const { t } = useI18n()

  return (
    <div className="space-y-2">
      <div className="text-xs font-semibold text-[var(--app-fg-muted)]">
        {t.sprite.selectSprite} ({sprites.length})
      </div>
      <div className="space-y-1">
        {sprites.map((sp) => {
          const selected = sp.id === selectedSpriteId
          return (
            <button
              key={sp.id}
              type="button"
              data-action-layout="block"
              onClick={() => onSelect(sp.id)}
              className={cn(
                'flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg border px-2.5 py-2 text-left text-xs transition-colors',
                selected
                  ? 'border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                  : 'border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[var(--app-fg)] hover:bg-[var(--app-surface-hover)]',
              )}
            >
              <div className="min-w-0 flex-1">
                <div className="truncate font-medium">{sp.id}</div>
                <div className="truncate font-mono text-[10px] text-[var(--app-fg-muted)]">
                  {sp.cols}×{sp.rows} · {sp.cellWidth}×{sp.cellHeight}
                </div>
              </div>
              <Badge variant={sp.layerAuditPassed ? 'success' : 'danger'}>
                {sp.layerAuditPassed ? t.wave3.statusOk : t.p1.statusFail}
              </Badge>
            </button>
          )
        })}
      </div>
    </div>
  )
}
