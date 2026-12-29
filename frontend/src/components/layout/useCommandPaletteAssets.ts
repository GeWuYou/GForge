import { useMemo } from 'react'
import { useNavigate } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import type { CommandPaletteItem } from '@gewuyou/gkit-ui'
import {
  Clapperboard,
  Film,
  Grid3x3,
  Inbox,
  Layers,
  Palette,
  ScanFace,
  Type,
  Volume2,
} from 'lucide-react'
import {
  listWorkspaceReviews,
  type AudioPackListResponse,
  type MediaQaListResponse,
  type PaletteListResponse,
  type PortraitListResponse,
  type SpriteListResponse,
  type TilesetListResponse,
  type TypographyListResponse,
  type UiChromeListResponse,
} from '@/api/client'
import { useTabStore, type WorkbenchTabDomain } from '@/app/tabStore'
import { buildLabHrefForRow } from '@/components/table/tableUtils'
import { useI18n } from '@/locales'

export function useCommandPaletteAssets(open: boolean, activeSlug: string): CommandPaletteItem[] {
  const { t } = useI18n()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const openTab = useTabStore((s) => s.openTab)

  // Single unified workspace index query avoids 9-way eager network fan-out on Cmd+K open.
  const reviewsQuery = useQuery({
    queryKey: ['cmd-reviews', activeSlug],
    queryFn: ({ signal }) => listWorkspaceReviews(activeSlug, { pageSize: 80 }, signal),
    enabled: open && Boolean(activeSlug),
    staleTime: 30_000,
  })

  return useMemo<CommandPaletteItem[]>(() => {
    if (!open || !activeSlug) return []

    const seenAssets = new Set<string>()
    const assetItems: CommandPaletteItem[] = []
    const encoded = encodeURIComponent(activeSlug)

    const pushAsset = (
      key: string,
      label: string,
      href: string,
      icon: CommandPaletteItem['icon'],
      domain: WorkbenchTabDomain,
    ) => {
      if (seenAssets.has(key)) return
      seenAssets.add(key)
      assetItems.push({
        id: `asset-${key}`,
        group: t.contextMeta.searchAssetsGroup,
        label,
        icon,
        onSelect: () => {
          openTab({ path: href, title: label, workspaceSlug: activeSlug, domain })
          navigate(href)
        },
      })
    }

    // Reuse already-cached domain lists without firing extra network requests.
    const palettes = queryClient.getQueryData<PaletteListResponse>(['palettes', activeSlug])
    for (const p of palettes?.palettes ?? []) {
      pushAsset(
        `palette:${p.id}`,
        `${p.name} (${p.id})`,
        `/w/${encoded}/palette/${encodeURIComponent(p.id)}`,
        Palette,
        'palette',
      )
    }
    const chromes = queryClient.getQueryData<UiChromeListResponse>(['ui-chromes', activeSlug])
    for (const c of chromes?.uiChromes ?? []) {
      pushAsset(
        `uichrome:${c.id}`,
        `${c.name} (${c.id})`,
        `/w/${encoded}/ui-chrome/${encodeURIComponent(c.id)}`,
        Layers,
        'uichrome',
      )
    }
    const sprites = queryClient.getQueryData<SpriteListResponse>(['sprites', activeSlug])
    for (const sp of sprites?.sprites ?? []) {
      pushAsset(
        `sprite:${sp.id}`,
        sp.id,
        `/w/${encoded}/sprites/${encodeURIComponent(sp.id)}`,
        Film,
        'sprite',
      )
    }
    const audio = queryClient.getQueryData<AudioPackListResponse>(['audio-packs', activeSlug])
    for (const a of audio?.audioPacks ?? []) {
      pushAsset(
        `audio:${a.id}`,
        `${a.name} (${a.id})`,
        `/w/${encoded}/audio/${encodeURIComponent(a.id)}`,
        Volume2,
        'audio',
      )
    }
    const portraits = queryClient.getQueryData<PortraitListResponse>(['portraits', activeSlug])
    for (const pt of portraits?.portraits ?? []) {
      pushAsset(
        `portrait:${pt.id}`,
        `${pt.name} (${pt.id})`,
        `/w/${encoded}/portraits/${encodeURIComponent(pt.id)}`,
        ScanFace,
        'portrait',
      )
    }
    const mediaQa = queryClient.getQueryData<MediaQaListResponse>(['media-qa', activeSlug])
    for (const v of mediaQa?.vfxManifests ?? []) {
      pushAsset(
        `vfx:${v.id}`,
        `${v.name} (vfx/${v.id})`,
        `/w/${encoded}/media-qa/vfx/${encodeURIComponent(v.id)}`,
        Clapperboard,
        'mediaqa',
      )
    }
    for (const tr of mediaQa?.trailerManifests ?? []) {
      pushAsset(
        `trailer:${tr.id}`,
        `${tr.name} (trailer/${tr.id})`,
        `/w/${encoded}/media-qa/trailer/${encodeURIComponent(tr.id)}`,
        Clapperboard,
        'mediaqa',
      )
    }
    const tilesets = queryClient.getQueryData<TilesetListResponse>(['tilesets', activeSlug])
    for (const ts of tilesets?.tilesets ?? []) {
      pushAsset(
        `tileset:${ts.id}`,
        `${ts.name} (${ts.id})`,
        `/w/${encoded}/tilesets/${encodeURIComponent(ts.id)}`,
        Grid3x3,
        'tileset',
      )
    }
    const typography = queryClient.getQueryData<TypographyListResponse>([
      'typography-list',
      activeSlug,
    ])
    for (const ty of typography?.typography ?? []) {
      pushAsset(
        `typography:${ty.id}`,
        `${ty.name} (${ty.id})`,
        `/w/${encoded}/typography/${encodeURIComponent(ty.id)}`,
        Type,
        'typography',
      )
    }
    for (const r of reviewsQuery.data?.reviews ?? []) {
      const href = r.studioPath || buildLabHrefForRow(activeSlug, r.domain, r.targetId)
      const dedupKey =
        r.domain === 'mediaqa' && r.targetId.startsWith('trailer/')
          ? `trailer:${r.targetId.slice('trailer/'.length)}`
          : r.domain === 'mediaqa' && r.targetId.startsWith('vfx/')
            ? `vfx:${r.targetId.slice('vfx/'.length)}`
            : `${r.domain}:${r.targetId}`
      pushAsset(dedupKey, `${r.name} (${r.relPath || r.targetId})`, href, Inbox, r.domain)
    }

    return assetItems
  }, [open, activeSlug, queryClient, reviewsQuery.data, t, openTab, navigate])
}
