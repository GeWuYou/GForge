import { useMemo } from 'react'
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
import { AppSelect } from '@/components/AppSelect'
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
  selectedCount: number
  loopAudio: boolean
  columnSettings: TableColumnSettingsController<AssetTableRow>
  onQueryChange: (patch: Partial<AssetTableQueryState>) => void
  onToggleLoopAudio: () => void
  onCopyAiCommand: () => void
}

export function AssetTableToolbar({
  query,
  quickFilters,
  appliedFilters,
  showDomainFilter,
  showAudioLoopToggle = false,
  selectedCount,
  loopAudio,
  columnSettings,
  onQueryChange,
  onToggleLoopAudio,
  onCopyAiCommand,
}: AssetTableToolbarProps) {
  const { t } = useI18n()

  const domainOptions = useMemo(
    () =>
      DOMAIN_OPTIONS.map((dom) => ({
        value: dom,
        label: dom === 'all' ? t.reviews.allDomains : t.reviews.domains[dom],
      })),
    [t.reviews.allDomains, t.reviews.domains],
  )

  const sortOptions = useMemo(() => {
    const base = [
      { value: 'name', label: t.table.sortName },
      { value: 'status', label: t.table.sortStatus },
      { value: 'gate', label: t.table.sortGate },
      { value: 'updated', label: t.table.sortUpdated },
      { value: 'kind', label: t.table.sortKind },
    ]
    if (showDomainFilter) {
      base.push({ value: 'domain', label: t.table.sortDomain })
    }
    return base
  }, [showDomainFilter, t.table])

  const presetOptions = useMemo(
    () => quickFilters.map((qf) => ({ value: qf.id, label: qf.label })),
    [quickFilters],
  )

  const mobileFilterActiveCount =
    (showDomainFilter && query.domainFilter !== 'all' ? 1 : 0) +
    (query.preset !== 'all' ? 1 : 0) +
    (query.sortKey !== 'name' ? 1 : 0)

  const copyTooltip =
    selectedCount > 0
      ? t.table.copyAiSelected.replace('{count}', String(selectedCount))
      : t.table.copyAiRevise

  return (
    <AppListFilterToolbar
      searchValue={query.search}
      onSearchChange={(val) => onQueryChange({ search: val })}
      searchPlaceholder={t.table.searchPlaceholder}
      quickFilters={quickFilters}
      activeQuickFilter={query.preset}
      onQuickFilterChange={(id) => onQueryChange({ preset: id as TablePreset })}
      filters={
        <>
          {showDomainFilter ? (
            <AppSelect
              layout="compact"
              value={query.domainFilter}
              onValueChange={(v) => onQueryChange({ domainFilter: v as 'all' | AssetDomain })}
              ariaLabel={t.table.domainFilterLabel}
              className="h-9 text-xs"
              options={domainOptions}
            />
          ) : null}
          <AppSelect
            layout="compact"
            value={query.sortKey}
            onValueChange={(v) => onQueryChange({ sortKey: v as TableSortKey })}
            ariaLabel={t.table.sortLabel}
            className="h-9 text-xs"
            options={sortOptions}
          />
        </>
      }
      mobileFilterSheet={{
        title: t.table.filtersTitle,
        activeCount: mobileFilterActiveCount,
        onReset: () =>
          onQueryChange({ preset: 'all', domainFilter: 'all', sortKey: 'name', page: 1 }),
        content: (
          <div className="space-y-3">
            {showDomainFilter ? (
              <div className="space-y-1.5">
                <span className="text-xs font-medium text-[var(--app-fg-muted)]">
                  {t.table.domainFilterLabel}
                </span>
                <AppSelect
                  layout="field"
                  value={query.domainFilter}
                  onValueChange={(v) => onQueryChange({ domainFilter: v as 'all' | AssetDomain })}
                  ariaLabel={t.table.domainFilterLabel}
                  options={domainOptions}
                />
              </div>
            ) : null}
            <div className="space-y-1.5">
              <span className="text-xs font-medium text-[var(--app-fg-muted)]">
                {t.table.colStatus}
              </span>
              <AppSelect
                layout="field"
                value={query.preset}
                onValueChange={(v) => onQueryChange({ preset: v as TablePreset })}
                ariaLabel={t.table.colStatus}
                options={presetOptions}
              />
            </div>
            <div className="space-y-1.5">
              <span className="text-xs font-medium text-[var(--app-fg-muted)]">
                {t.table.sortLabel}
              </span>
              <AppSelect
                layout="field"
                value={query.sortKey}
                onValueChange={(v) => onQueryChange({ sortKey: v as TableSortKey })}
                ariaLabel={t.table.sortLabel}
                options={sortOptions}
              />
            </div>
          </div>
        ),
      }}
      trailing={
        <div className="flex items-center gap-1.5">
          {showAudioLoopToggle ? (
            <Tooltip content={t.table.loopAudio}>
              <AppButton
                size="icon"
                variant={loopAudio ? 'soft' : 'outline'}
                className="h-9 w-9 shrink-0"
                aria-pressed={loopAudio}
                onClick={onToggleLoopAudio}
                aria-label={t.table.loopAudio}
              >
                <Repeat className="h-4 w-4" aria-hidden="true" />
              </AppButton>
            </Tooltip>
          ) : null}
          <Tooltip content={copyTooltip}>
            <AppButton
              size="icon"
              variant="outline"
              className="h-9 w-9 shrink-0"
              onClick={onCopyAiCommand}
              aria-label={t.table.copyAiCommand}
            >
              <Copy className="h-4 w-4" aria-hidden="true" />
            </AppButton>
          </Tooltip>
          <AppTableColumnSettings controller={columnSettings} hideBelow="lg" />
        </div>
      }
      appliedFilters={appliedFilters}
      onResetAll={() => onQueryChange({ search: '', preset: 'all', domainFilter: 'all', page: 1 })}
    />
  )
}
