import {
  AppListFilterToolbar,
  AppTableColumnSettings,
  Tooltip,
  type AppliedFilterChip,
  type QuickFilterOption,
  type TableColumnSettingsController,
} from '@gewuyou/gkit-ui'
import { Copy, Repeat } from 'lucide-react'
import type { AssetDomain } from '@/api/client'
import { AppButton } from '@/components/AppButton'
import { AppCheckbox } from '@/components/AppCheckbox'
import { AppSelect } from '@/components/AppSelect'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'
import type { AssetTableQueryState, AssetTableRow, TablePreset, TableSortKey } from './tableUtils'

const DOMAIN_OPTIONS: readonly ('all' | AssetDomain)[] = [
  'all',
  'palette',
  'uichrome',
  'sprite',
  'audio',
  'portrait',
  'mediaqa',
]

export interface AssetTableToolbarProps {
  query: AssetTableQueryState
  quickFilters: readonly QuickFilterOption[]
  appliedFilters: readonly AppliedFilterChip[]
  showDomainFilter: boolean
  showAudioLoopToggle?: boolean
  allPageSelected: boolean
  loopAudio: boolean
  columnSettings: TableColumnSettingsController<AssetTableRow>
  onQueryChange: (patch: Partial<AssetTableQueryState>) => void
  onToggleSelectAll: (checked: boolean) => void
  onToggleLoopAudio: () => void
  onCopyAiCommand: () => void
}

export function AssetTableToolbar({
  query,
  quickFilters,
  appliedFilters,
  showDomainFilter,
  showAudioLoopToggle = false,
  allPageSelected,
  loopAudio,
  columnSettings,
  onQueryChange,
  onToggleSelectAll,
  onToggleLoopAudio,
  onCopyAiCommand,
}: AssetTableToolbarProps) {
  const { t } = useI18n()

  return (
    <>
      <AppListFilterToolbar
        searchValue={query.search}
        onSearchChange={(val) => onQueryChange({ search: val })}
        searchPlaceholder={t.table.searchPlaceholder}
        quickFilters={quickFilters}
        activeQuickFilter={query.preset}
        onQuickFilterChange={(id) => onQueryChange({ preset: id as TablePreset })}
        filters={
          <AppSelect
            layout="compact"
            value={query.sortKey}
            onValueChange={(v) => onQueryChange({ sortKey: v as TableSortKey })}
            ariaLabel={t.table.sortLabel}
            className="h-9 text-xs"
            options={[
              { value: 'name', label: t.table.sortName },
              { value: 'status', label: t.table.sortStatus },
              { value: 'gate', label: t.table.sortGate },
              { value: 'updated', label: t.table.sortUpdated },
            ]}
          />
        }
        trailing={
          <div className="flex items-center gap-1.5">
            <Tooltip content={t.table.selectAll}>
              <span className="inline-flex h-8 items-center gap-1.5 rounded-[var(--app-radius-control)] border border-[var(--app-border)] bg-[var(--app-surface)] px-2 text-xs text-[var(--app-fg-muted)]">
                <AppCheckbox
                  checked={allPageSelected}
                  ariaLabel={t.table.selectAll}
                  onCheckedChange={onToggleSelectAll}
                />
              </span>
            </Tooltip>
            {showAudioLoopToggle ? (
              <Tooltip content={t.table.loopAudio}>
                <AppButton
                  size="sm"
                  variant={loopAudio ? 'soft' : 'ghost'}
                  aria-pressed={loopAudio}
                  onClick={onToggleLoopAudio}
                  aria-label={t.table.loopAudio}
                >
                  <Repeat className="h-3.5 w-3.5" />
                </AppButton>
              </Tooltip>
            ) : null}
            <AppButton size="sm" variant="secondary" onClick={onCopyAiCommand}>
              <Copy className="h-3.5 w-3.5" />
              {t.table.copyAiCommand}
            </AppButton>
            <AppTableColumnSettings controller={columnSettings} />
          </div>
        }
        appliedFilters={appliedFilters}
        onResetAll={() =>
          onQueryChange({ search: '', preset: 'all', domainFilter: 'all', page: 1 })
        }
      />

      {showDomainFilter ? (
        <div className="flex flex-wrap items-center gap-1 border-b border-[var(--app-border)] bg-[var(--app-surface-muted)]/40 px-4 py-2">
          {DOMAIN_OPTIONS.map((dom) => (
            <button
              key={dom}
              type="button"
              aria-pressed={query.domainFilter === dom}
              onClick={() => onQueryChange({ domainFilter: dom })}
              className={cn(
                'cursor-pointer rounded-full border px-2.5 py-0.5 text-[11px] font-medium transition-colors',
                query.domainFilter === dom
                  ? 'border-[var(--app-primary)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                  : 'border-[var(--app-border)] bg-[var(--app-surface)] text-[var(--app-fg-muted)] hover:text-[var(--app-fg)]',
              )}
            >
              {dom === 'all' ? t.reviews.allDomains : t.reviews.domains[dom]}
            </button>
          ))}
        </div>
      ) : null}
    </>
  )
}
