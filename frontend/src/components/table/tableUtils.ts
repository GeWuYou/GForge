import type {
  AssetDomain,
  FeedbackStatus,
  ObservedAssetItem,
  ReviewAnnotation,
  ReviewItem,
  StagedBatch,
} from '@/api/client'

export type TablePreset = 'all' | 'changed' | 'unreviewed' | 'revise' | 'failed' | 'staged'
export type TableSortKey = 'name' | 'status' | 'gate' | 'updated' | 'kind' | 'domain'
export type TableSortOrder = 'asc' | 'desc'

export interface AssetTableQueryState {
  search: string
  preset: TablePreset
  domainFilter: 'all' | AssetDomain
  kindFilter?: string
  tagFilter?: string
  sortKey: TableSortKey
  sortOrder?: TableSortOrder
  page: number
  pageSize: number
}

export const DEFAULT_TABLE_PAGE_SIZE = 25
export const TABLE_PAGE_SIZES = [10, 25, 50, 100] as const

export function createInitialTableQuery(
  initialPreset: TablePreset = 'all',
  domainFilter: 'all' | AssetDomain = 'all',
): AssetTableQueryState {
  return {
    search: '',
    preset: initialPreset,
    domainFilter,
    sortKey: 'name',
    page: 1,
    pageSize: DEFAULT_TABLE_PAGE_SIZE,
  }
}

export function mergeTableQuery(
  prev: AssetTableQueryState,
  patch: Partial<AssetTableQueryState>,
): AssetTableQueryState {
  const resetsPage =
    (patch.search !== undefined && patch.search !== prev.search) ||
    (patch.preset !== undefined && patch.preset !== prev.preset) ||
    (patch.domainFilter !== undefined && patch.domainFilter !== prev.domainFilter) ||
    (patch.kindFilter !== undefined && patch.kindFilter !== prev.kindFilter) ||
    (patch.tagFilter !== undefined && patch.tagFilter !== prev.tagFilter) ||
    (patch.sortKey !== undefined && patch.sortKey !== prev.sortKey) ||
    (patch.sortOrder !== undefined && patch.sortOrder !== prev.sortOrder) ||
    (patch.pageSize !== undefined && patch.pageSize !== prev.pageSize)
  return {
    ...prev,
    ...patch,
    page: patch.page ?? (resetsPage ? 1 : prev.page),
  }
}

export function computePresetCounts(
  rows: readonly AssetTableRow[],
  domainFilter: 'all' | AssetDomain = 'all',
): Record<TablePreset, number> {
  const counts: Record<TablePreset, number> = {
    all: 0,
    changed: 0,
    unreviewed: 0,
    revise: 0,
    failed: 0,
    staged: 0,
  }
  for (const row of rows) {
    if (domainFilter !== 'all' && row.domain !== domainFilter) continue
    counts.all++
    if (row.gitStatus && row.gitStatus !== 'clean') counts.changed++
    if (row.status === 'pending') counts.unreviewed++
    if (row.status === 'revise') counts.revise++
    if (!row.auditPassed || row.failCount > 0) counts.failed++
    if (row.origin === 'staged' || row.origin?.startsWith('staged:') || row.kind === 'staged') {
      counts.staged++
    }
  }
  return counts
}

export interface AssetTableRow {
  rowKey: string
  domain: AssetDomain
  targetId: string
  name: string
  relPath?: string
  kind?: string
  status: FeedbackStatus
  notes: string
  auditPassed: boolean
  failCount: number
  gitStatus?: string
  stale?: boolean
  origin?: string
  contentSha256?: string
  previewUrl?: string
  headPreviewUrl?: string
  mimeType?: string
  updatedAt?: string
  labHref?: string
  tags?: readonly string[]
  collection?: string
  annotations?: readonly ReviewAnnotation[]
  metadata?: Record<string, unknown>
}

export function isImageRow(row: AssetTableRow): boolean {
  if (row.mimeType?.startsWith('image/')) return true
  return Boolean(row.previewUrl && /\.(?:png|jpg|jpeg|webp|gif|svg)(?:$|\?)/i.test(row.previewUrl))
}

export function isVideoRow(row: AssetTableRow): boolean {
  if (row.mimeType?.startsWith('video/')) return true
  return /\.(?:mp4|webm|mov)(?:$|\?)/i.test(row.previewUrl ?? row.relPath ?? '')
}

export function isAudioRow(row: AssetTableRow): boolean {
  if (row.mimeType?.startsWith('audio/')) return true
  return Boolean(row.previewUrl && /\.(?:wav|ogg|mp3|flac|m4a)(?:$|\?)/i.test(row.previewUrl))
}

export function buildLabHrefForRow(slug: string, domain: AssetDomain, targetId: string): string {
  const s = encodeURIComponent(slug)
  const id = encodeURIComponent(targetId)
  if (domain === 'uichrome') return `/w/${s}/ui-chrome/${id}`
  if (domain === 'sprite') return `/w/${s}/sprites/${id}`
  if (domain === 'audio') return `/w/${s}/audio/${id}`
  if (domain === 'portrait') return `/w/${s}/portraits/${id}`
  if (domain === 'mediaqa') return `/w/${s}/media-qa/${id}`
  if (domain === 'tileset') return `/w/${s}/tilesets/${id}`
  if (domain === 'typography') return `/w/${s}/typography/${id}`
  return `/w/${s}/palette/${id}`
}

export function reviewItemsToRows(slug: string, items: readonly ReviewItem[]): AssetTableRow[] {
  return items.map((item) => ({
    rowKey: `${item.domain}:${item.targetId}`,
    domain: item.domain,
    targetId: item.targetId,
    name: item.name,
    relPath: item.relPath,
    kind: item.kind,
    status: item.status,
    notes: item.notes ?? '',
    auditPassed: item.auditPassed,
    failCount: item.failCount,
    gitStatus: item.gitStatus,
    stale: item.stale,
    origin: item.origin,
    contentSha256: item.contentSha256,
    previewUrl: item.previewUrl,
    headPreviewUrl: item.headPreviewUrl,
    mimeType: item.mimeType,
    updatedAt: item.updatedAt,
    annotations: item.annotations,
    labHref: item.studioPath || buildLabHrefForRow(slug, item.domain, item.targetId),
  }))
}

export function observedAssetsToRows(
  slug: string,
  items: readonly ObservedAssetItem[],
): AssetTableRow[] {
  return items.map((a) => ({
    rowKey: `${a.domain}:${a.canonicalId}`,
    domain: a.domain,
    targetId: a.canonicalId,
    name: a.name,
    relPath: a.relPath,
    kind: a.kind,
    status: (a.reviewStatus as FeedbackStatus) || 'pending',
    notes: a.reviewNotes ?? '',
    auditPassed: a.auditPassed ?? a.failCount === 0,
    failCount: a.failCount,
    gitStatus: a.gitStatus,
    stale: a.stale,
    origin: 'observed',
    contentSha256: a.sha256,
    previewUrl: a.previewUrl,
    headPreviewUrl: a.headPreviewUrl,
    mimeType: a.mimeType,
    labHref: buildLabHrefForRow(slug, a.domain, a.canonicalId),
    metadata: a.metadata,
  }))
}

export function stagedBatchesToRows(
  slug: string,
  batches: readonly StagedBatch[],
  reviewsByTarget?: ReadonlyMap<string, ReviewItem>,
): AssetTableRow[] {
  const rows: AssetTableRow[] = []
  for (const batch of batches) {
    for (const item of batch.items) {
      const targetId = item.id.startsWith('staged:') ? item.id : `staged:${batch.id}:${item.id}`
      const saved = reviewsByTarget?.get(targetId) ?? reviewsByTarget?.get(item.id)
      rows.push({
        rowKey: `${batch.domain}:${targetId}`,
        domain: batch.domain,
        targetId,
        name: item.name,
        relPath: item.relPath || `${batch.origin}/${item.name}`,
        kind: `staged:${item.mode}`,
        status: saved?.status ?? 'pending',
        notes: saved ? (saved.notes ?? '') : batch.title,
        auditPassed: saved?.auditPassed ?? true,
        failCount: saved?.failCount ?? 0,
        gitStatus: saved?.gitStatus ?? 'untracked',
        stale: saved?.stale,
        origin: batch.origin || 'staged',
        contentSha256: item.sha256,
        previewUrl: item.previewUrl,
        mimeType: item.mimeType,
        updatedAt: saved?.updatedAt ?? batch.createdAt,
        labHref: buildLabHrefForRow(slug, batch.domain, targetId),
      })
    }
  }
  return rows
}

const STATUS_RANK: Record<FeedbackStatus, number> = {
  revise: 0,
  pending: 1,
  dropped: 2,
  approved: 3,
}

export function filterAndSortRows(
  rows: readonly AssetTableRow[],
  opts: {
    search: string
    preset: TablePreset
    domainFilter: 'all' | AssetDomain
    kindFilter?: string
    tagFilter?: string
    sortKey: TableSortKey
    sortOrder?: TableSortOrder
  },
): AssetTableRow[] {
  const q = opts.search.trim().toLowerCase()
  const filtered = rows.filter((row) => {
    if (opts.domainFilter !== 'all' && row.domain !== opts.domainFilter) return false
    if (opts.kindFilter && opts.kindFilter !== 'all' && row.kind !== opts.kindFilter) return false
    if (
      opts.tagFilter &&
      opts.tagFilter !== 'all' &&
      !(row.tags ?? []).includes(opts.tagFilter) &&
      row.collection !== opts.tagFilter
    ) {
      return false
    }
    if (opts.preset === 'changed' && (!row.gitStatus || row.gitStatus === 'clean')) return false
    if (opts.preset === 'unreviewed' && row.status !== 'pending') return false
    if (opts.preset === 'revise' && row.status !== 'revise') return false
    if (opts.preset === 'failed' && row.auditPassed && row.failCount === 0) return false
    if (
      opts.preset === 'staged' &&
      row.origin !== 'staged' &&
      !row.origin?.startsWith('staged:') &&
      row.kind !== 'staged'
    ) {
      return false
    }
    if (!q) return true
    return (
      row.name.toLowerCase().includes(q) ||
      (row.relPath ?? '').toLowerCase().includes(q) ||
      (row.kind ?? '').toLowerCase().includes(q) ||
      row.targetId.toLowerCase().includes(q) ||
      row.notes.toLowerCase().includes(q) ||
      (row.tags ?? []).some((tag) => tag.toLowerCase().includes(q)) ||
      (row.collection ?? '').toLowerCase().includes(q)
    )
  })

  const dir = opts.sortOrder === 'desc' ? -1 : 1
  return [...filtered].sort((a, b) => {
    if (opts.sortKey === 'gate') {
      const cmp = b.failCount - a.failCount
      if (cmp !== 0) return cmp * dir
      return a.name.localeCompare(b.name)
    }
    if (opts.sortKey === 'status') {
      const cmp = STATUS_RANK[a.status] - STATUS_RANK[b.status]
      if (cmp !== 0) return cmp * dir
      return a.name.localeCompare(b.name)
    }
    if (opts.sortKey === 'updated') {
      const cmp = (b.updatedAt ?? '').localeCompare(a.updatedAt ?? '')
      if (cmp !== 0) return cmp * dir
      return a.name.localeCompare(b.name)
    }
    if (opts.sortKey === 'kind') {
      const cmp = (a.kind ?? '').localeCompare(b.kind ?? '')
      if (cmp !== 0) return cmp * dir
      return a.name.localeCompare(b.name)
    }
    if (opts.sortKey === 'domain') {
      const cmp = a.domain.localeCompare(b.domain)
      if (cmp !== 0) return cmp * dir
      return a.name.localeCompare(b.name)
    }
    return a.name.localeCompare(b.name) * dir
  })
}

export function columnKeyToSortKey(colKey: string): TableSortKey {
  if (colKey === 'asset') return 'name'
  if (colKey === 'domain' || colKey === 'kind' || colKey === 'gate' || colKey === 'status') {
    return colKey
  }
  return 'name'
}

export function sortKeyToColumnKey(sortKey: TableSortKey): string {
  return sortKey === 'name' ? 'asset' : sortKey
}

export function buildAssetQuickFilters(
  presetCounts: Readonly<Record<string, number>>,
  labels: Readonly<Record<TablePreset, string>>,
): { id: TablePreset; label: string }[] {
  return (['all', 'changed', 'unreviewed', 'revise', 'failed', 'staged'] as const).map((id) => {
    const count = presetCounts[id]
    return {
      id,
      label: typeof count === 'number' ? `${labels[id]} (${count})` : labels[id],
    }
  })
}

export function buildAiRevisionCommand(slug: string, selected: readonly AssetTableRow[]): string {
  const lines = [
    `gforge review inbox --workspace ${slug} --status revise --json`,
    '# Selected assets for AI revision:',
  ]
  for (const row of selected) {
    const pathPart = row.relPath ? ` (${row.relPath})` : ''
    const notePart = row.notes ? ` — ${row.notes}` : ''
    lines.push(`- [${row.domain}] ${row.targetId}${pathPart} [${row.status}]${notePart}`)
  }
  return lines.join('\n')
}
