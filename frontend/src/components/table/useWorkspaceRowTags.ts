import { useContext, useMemo } from 'react'
import { QueryClient, QueryClientContext, useQuery } from '@tanstack/react-query'
import { listAssetTags } from '@/api/client'
import type { AssetTableRow } from './tableUtils'

const FALLBACK_QUERY_CLIENT = new QueryClient({
  defaultOptions: { queries: { retry: false } },
})

export function useWorkspaceRowTags(
  workspaceSlug: string,
  rows: readonly AssetTableRow[],
): {
  enrichedRows: readonly AssetTableRow[]
  availableKinds: string[]
  availableTags: string[]
} {
  const queryClient = useContext(QueryClientContext)
  const tagsQuery = useQuery(
    {
      queryKey: ['asset-tags', workspaceSlug],
      queryFn: ({ signal }) => listAssetTags(workspaceSlug, undefined, signal),
      enabled: Boolean(queryClient && workspaceSlug),
      staleTime: 30_000,
      retry: false,
    },
    queryClient ?? FALLBACK_QUERY_CLIENT,
  )

  const tagItems = useMemo(() => tagsQuery.data?.items ?? [], [tagsQuery.data?.items])

  const enrichedRows = useMemo(() => {
    if (tagItems.length === 0) return rows
    const byKey = new Map(tagItems.map((it) => [`${it.domain}:${it.targetId}`, it]))
    return rows.map((row) => {
      const meta = byKey.get(`${row.domain}:${row.targetId}`)
      if (!meta) return row
      return {
        ...row,
        tags: meta.tags.length > 0 ? meta.tags : row.tags,
        collection: meta.collection || row.collection,
      }
    })
  }, [rows, tagItems])

  const availableKinds = useMemo(() => {
    const set = new Set<string>()
    for (const r of enrichedRows) {
      if (r.kind) set.add(r.kind)
    }
    return Array.from(set).sort()
  }, [enrichedRows])

  const availableTags = useMemo(() => {
    const set = new Set<string>()
    for (const r of enrichedRows) {
      if (r.collection) set.add(r.collection)
      for (const tag of r.tags ?? []) set.add(tag)
    }
    for (const it of tagItems) {
      if (it.collection) set.add(it.collection)
      for (const tag of it.tags) set.add(tag)
    }
    return Array.from(set).sort()
  }, [enrichedRows, tagItems])

  return { enrichedRows, availableKinds, availableTags }
}
