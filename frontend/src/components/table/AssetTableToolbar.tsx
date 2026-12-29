import { useMemo } from 'react'
import {
  AppAdaptiveFilterToolbar,
  AppSelect,
  AppTableColumnSettings,
  Button,
  Tooltip,
  type AdaptiveFilterField,
  type AdaptiveQuickFilterOption,
  type TableColumnSettingsController,
  type ViewMode,
  ViewModeToggle,
} from '@gewuyou/gkit-ui'
import { Copy, Repeat } from 'lucide-react'
import type { AssetDomain } from '@/api/client'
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
  availableKinds?: readonly string[]
  availableTags?: readonly string[]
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
  availableKinds = [],
  availableTags = [],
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

  const kindLabels = t.table.assetKinds
  const allKindsLabel = t.p1.tableAllKinds
  const allTagsLabel = t.p1.tableAllTags

  const kindOptions = useMemo(
    () => [
      { value: 'all', label: allKindsLabel },
      ...availableKinds.map((k) => ({
        value: k,
        label: kindLabels[k as keyof typeof kindLabels] ?? k,
      })),
    ],
    [availableKinds, allKindsLabel, kindLabels],
  )

  const tagOptions = useMemo(
    () => [
      { value: 'all', label: allTagsLabel },
      ...availableTags.map((tag) => ({ value: tag, label: `#${tag}` })),
    ],
    [availableTags, allTagsLabel],
  )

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
    if (availableKinds.length > 0) {
      list.push({
        key: 'kindFilter',
        label: t.p1.tableKindFilter,
        control: 'select',
        value: query.kindFilter ?? 'all',
        defaultValue: 'all',
        priority: 2,
        options: kindOptions,
      })
    }
    if (availableTags.length > 0) {
      list.push({
        key: 'tagFilter',
        label: t.p1.tableTagFilter,
        control: 'select',
        value: query.tagFilter ?? 'all',
        defaultValue: 'all',
        priority: 3,
        options: tagOptions,
      })
    }
    return list
  }, [
    showDomainFilter,
    query.domainFilter,
    query.kindFilter,
    query.tagFilter,
    domainOptions,
    kindOptions,
    tagOptions,
    availableKinds.length,
    availableTags.length,
    t.table.domainFilterLabel,
    t.p1.tableKindFilter,
    t.p1.tableTagFilter,
  ])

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
        } else if (key === 'kindFilter' && typeof value === 'string') {
          onQueryChange({ kindFilter: value })
        } else if (key === 'tagFilter' && typeof value === 'string') {
          onQueryChange({ tagFilter: value })
        }
      }}
      onCommit={(changes) => {
        const patch: Partial<AssetTableQueryState> = {}
        if (typeof changes.domainFilter === 'string') {
          patch.domainFilter = changes.domainFilter as 'all' | AssetDomain
        }
        if (typeof changes.kindFilter === 'string') {
          patch.kindFilter = changes.kindFilter
        }
        if (typeof changes.tagFilter === 'string') {
          patch.tagFilter = changes.tagFilter
        }
        if (Object.keys(patch).length > 0) {
          onQueryChange(patch)
        }
      }}
      onResetAll={() =>
        onQueryChange({
          search: '',
          preset: 'all',
          domainFilter: 'all',
          kindFilter: 'all',
          tagFilter: 'all',
          page: 1,
        })
      }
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
              <Button
                size="icon"
                variant={loopAudio ? 'soft' : 'outline'}
                className="h-9 w-9 shrink-0"
                aria-pressed={loopAudio}
                onClick={onToggleLoopAudio}
                aria-label={t.table.loopAudio}
              >
                <Repeat className="h-4 w-4" aria-hidden="true" />
              </Button>
            </Tooltip>
          ) : null}
          <Tooltip content={copyTooltip}>
            <Button
              size="icon"
              variant="outline"
              className="h-9 w-9 shrink-0"
              onClick={onCopyAiCommand}
              aria-label={t.table.copyAiCommand}
            >
              <Copy className="h-4 w-4" aria-hidden="true" />
            </Button>
          </Tooltip>
          {viewMode === 'table' ? (
            <AppTableColumnSettings controller={columnSettings} hideBelow="lg" />
          ) : null}
        </div>
      }
    />
  )
}
