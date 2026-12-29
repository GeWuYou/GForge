import type { BuiltInSavedView } from '@gewuyou/gkit-ui'
import type { FeedbackStatus } from '@/api/client'
import type { AssetTableQueryState, TablePreset } from '@/components/table/tableUtils'
import { createInitialTableQuery } from '@/components/table/tableUtils'

export type ReviewBuiltInViewId = 'all' | 'pending' | 'revise' | 'approved' | 'failed'

export interface ReviewSavedViewFilter {
  domainFilter: AssetTableQueryState['domainFilter']
  kindFilter: string
  tagFilter: string
  search: string
  preset: TablePreset
  statusFilter?: FeedbackStatus
}

const VALID_PRESETS = new Set<TablePreset>([
  'all',
  'changed',
  'unreviewed',
  'revise',
  'failed',
  'staged',
])
const VALID_STATUSES = new Set<FeedbackStatus>(['pending', 'approved', 'revise', 'dropped'])

export function parseReviewSavedViewFilter(raw: unknown): ReviewSavedViewFilter | null {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return null
  const r = raw as Record<string, unknown>
  const preset =
    typeof r.preset === 'string' && VALID_PRESETS.has(r.preset as TablePreset)
      ? (r.preset as TablePreset)
      : 'all'
  const statusFilter =
    typeof r.statusFilter === 'string' && VALID_STATUSES.has(r.statusFilter as FeedbackStatus)
      ? (r.statusFilter as FeedbackStatus)
      : undefined
  return {
    domainFilter:
      typeof r.domainFilter === 'string'
        ? (r.domainFilter as AssetTableQueryState['domainFilter'])
        : 'all',
    kindFilter: typeof r.kindFilter === 'string' ? r.kindFilter : 'all',
    tagFilter: typeof r.tagFilter === 'string' ? r.tagFilter : 'all',
    search: typeof r.search === 'string' ? r.search : '',
    preset,
    statusFilter,
  }
}

export function buildReviewBuiltInViews(
  labels: {
    all: string
    pending: string
    revise: string
    approved: string
    failed: string
  },
  kpis: {
    total: number
    pending: number
    revise: number
    approved: number
    auditFail: number
  },
): BuiltInSavedView<ReviewBuiltInViewId>[] {
  return [
    { id: 'all', label: labels.all, count: kpis.total },
    { id: 'pending', label: labels.pending, count: kpis.pending },
    { id: 'revise', label: labels.revise, count: kpis.revise },
    { id: 'approved', label: labels.approved, count: kpis.approved },
    { id: 'failed', label: labels.failed, count: kpis.auditFail },
  ]
}

export function applyBuiltInReviewView(viewId: ReviewBuiltInViewId): {
  query: AssetTableQueryState
  statusFilter: FeedbackStatus | undefined
} {
  const base = createInitialTableQuery()
  switch (viewId) {
    case 'pending':
      return { query: base, statusFilter: 'pending' }
    case 'revise':
      return { query: { ...base, preset: 'revise' }, statusFilter: 'revise' }
    case 'approved':
      return { query: base, statusFilter: 'approved' }
    case 'failed':
      return { query: { ...base, preset: 'failed' }, statusFilter: undefined }
    default:
      return { query: base, statusFilter: undefined }
  }
}
