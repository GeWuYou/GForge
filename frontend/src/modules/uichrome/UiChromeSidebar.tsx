import { AppSelect } from '@gewuyou/gkit-ui'
import { Copy, Plus, Trash2 } from 'lucide-react'
import type { UiChromePlateSpec, UiChromeSpec, UiChromeSummary } from '@/api/client'
import { AppButton } from '@/components/AppButton'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'

export interface UiChromeSidebarProps {
  chromes: readonly UiChromeSummary[]
  selectedChromeId: string
  draftSpec: UiChromeSpec | null
  activePlate: UiChromePlateSpec | null
  onSelectChrome: (id: string) => void
  onSelectPlate: (id: string) => void
  onAddPlate: () => void
  onDuplicatePlate: () => void
  onDeletePlate: (id: string) => void
}

export function UiChromeSidebar({
  chromes,
  selectedChromeId,
  draftSpec,
  activePlate,
  onSelectChrome,
  onSelectPlate,
  onAddPlate,
  onDuplicatePlate,
  onDeletePlate,
}: UiChromeSidebarProps) {
  const { t } = useI18n()

  return (
    <div className="space-y-4">
      <div className="space-y-2">
        <span className="text-xs font-semibold text-[var(--app-fg-muted)]">
          {t.uiChrome.selectChrome}
        </span>
        {chromes.length > 0 ? (
          <AppSelect
            layout="field"
            value={selectedChromeId}
            onValueChange={onSelectChrome}
            ariaLabel={t.uiChrome.selectChrome}
            options={chromes.map((c) => ({
              value: c.id,
              label: c.name,
              hint: `${c.plateCount}`,
            }))}
          />
        ) : null}
      </div>

      {draftSpec ? (
        <div className="space-y-2 border-t border-[var(--app-border)] pt-3">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold text-[var(--app-fg)]">
              {t.uiChrome.platesTitle} ({draftSpec.plates.length})
            </span>
            <div className="flex items-center gap-1">
              <AppButton size="sm" variant="secondary" onClick={onAddPlate}>
                <Plus className="h-3 w-3" />
                {t.uiChrome.addPlate}
              </AppButton>
              <AppButton
                size="sm"
                variant="ghost"
                disabled={!activePlate}
                onClick={onDuplicatePlate}
                aria-label={t.uiChrome.duplicatePlate}
              >
                <Copy className="h-3 w-3" />
              </AppButton>
            </div>
          </div>

          <div className="space-y-1">
            {draftSpec.plates.map((plate) => {
              const selected = plate.id === activePlate?.id
              return (
                <div
                  key={plate.id}
                  className={cn(
                    'flex items-center justify-between gap-2 rounded-lg border px-2.5 py-2 text-xs transition-colors',
                    selected
                      ? 'border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                      : 'border-[var(--app-border)] bg-[var(--app-surface-muted)] text-[var(--app-fg)] hover:bg-[var(--app-surface-hover)]',
                  )}
                >
                  <button
                    type="button"
                    data-action-layout="block"
                    onClick={() => onSelectPlate(plate.id)}
                    className="min-w-0 flex-1 cursor-pointer text-left"
                  >
                    <div className="truncate font-medium">{plate.name}</div>
                    <div className="truncate font-mono text-[10px] text-[var(--app-fg-muted)]">
                      {t.uiChrome.kinds[plate.kind]} · {plate.width}×{plate.height}
                    </div>
                  </button>
                  {draftSpec.plates.length > 1 ? (
                    <button
                      type="button"
                      aria-label={`${t.uiChrome.deletePlate} ${plate.name}`}
                      onClick={() => onDeletePlate(plate.id)}
                      className="cursor-pointer rounded p-1 text-[var(--app-fg-muted)] hover:text-[var(--app-danger)]"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  ) : null}
                </div>
              )
            })}
          </div>
        </div>
      ) : null}
    </div>
  )
}
