import { useMemo } from 'react'
import {
  AppAdaptiveFilterToolbar,
  AppSelect,
  AppTableColumnSettings,
  Tooltip,
  ViewModeToggle,
  type AdaptiveFilterField,
  type AdaptiveQuickFilterOption,
  type TableColumnSettingsController,
  type ViewMode,
} from '@gewuyou/gkit-ui'
import { Copy, Repeat } from 'lucide-react'
import type { AssetDomain } from '@/api/client'
import { AppButton } from '@/components/AppButton'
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
  'tileset',
  'typography',
]

export interface AssetTableToolbarProps {
  query: AssetTableQueryState
  quickFilters: readonly AdaptiveQuickFilterOption[]
  showDomainFilter: boolean
  showAudioLoopToggle?: boolean
  selectedCount: number
  loopAudio: boolean
  viewMode: ViewMode
  onViewModeChange: (mode: ViewMode) => void
  columnSettings: TableColumnSettingsController<AssetTableRow>
  onQueryChange: (patch: Partial<AssetTableQueryState>) => void
  onToggleLoopAudio: () => void
  onCopyAiCommand: () => void
}

export function AssetTableToolbar({
  query,
  quickFilters,
  showDomainFilter,
  showAudioLoopToggle = false,
  selectedCount,
  loopAudio,
  viewMode,
  onViewModeChange,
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

  const fields = useMemo<AdaptiveFilterField[]>(() => {
    const list: AdaptiveFilterField[] = []
    if (showDomainFilter) {
      list.push({
        key: 'domainFilter',
        label: t.table.domainFilterLabel,
        control: 'select',
        value: query.domainFilter,
        defaultValue: 'all',
        priority: 1,
        options: domainOptions,
      })
    }
    return list
  }, [showDomainFilter, query.domainFilter, domainOptions, t.table.domainFilterLabel])

  const copyTooltip =
    selectedCount > 0
      ? t.table.copyAiSelected.replace('{count}', String(selectedCount))
      : t.table.copyAiRevise

  return (
    <AppAdaptiveFilterToolbar
      label={t.table.filtersTitle}
      fields={fields}
      onFieldChange={(key, value) => {
        if (key === 'domainFilter' && typeof value === 'string') {
          onQueryChange({ domainFilter: value as 'all' | AssetDomain })
        }
      }}
      onCommit={(changes) => {
        if (typeof changes.domainFilter === 'string') {
          onQueryChange({ domainFilter: changes.domainFilter as 'all' | AssetDomain })
        }
      }}
      onResetAll={() => onQueryChange({ search: '', preset: 'all', domainFilter: 'all', page: 1 })}
      searchValue={query.search}
      onSearchChange={(val) => onQueryChange({ search: val })}
      searchPlaceholder={t.table.searchPlaceholder}
      quickFilters={quickFilters}
      activeQuickFilter={query.preset}
      onQuickFilterChange={(id) => onQueryChange({ preset: id as TablePreset })}
      sorting={
        <AppSelect
          layout="compact"
          value={query.sortKey}
          onValueChange={(v) => onQueryChange({ sortKey: v as TableSortKey })}
          ariaLabel={t.table.sortLabel}
          className="h-9 text-xs"
          options={sortOptions}
        />
      }
      trailing={
        <div className="flex items-center gap-1.5">
          <ViewModeToggle
            value={viewMode}
            onValueChange={onViewModeChange}
            modes={['table', 'grid']}
            labels={{ table: t.p1.viewTable, grid: t.p1.viewGrid }}
          />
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
          {viewMode === 'table' ? (
            <AppTableColumnSettings controller={columnSettings} hideBelow="lg" />
          ) : null}
        </div>
      }
    />
  )
}
