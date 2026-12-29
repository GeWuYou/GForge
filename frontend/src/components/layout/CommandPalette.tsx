import { useMemo } from 'react'
import { useNavigate } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { AppCommandPalette, type CommandPaletteItem } from '@gewuyou/gkit-ui'
import {
  Activity,
  ArrowUpCircle,
  BookOpen,
  Clapperboard,
  Film,
  FolderGit2,
  Grid3x3,
  Inbox,
  Keyboard,
  Languages,
  Layers,
  LayoutDashboard,
  ListChecks,
  Maximize2,
  Moon,
  Palette,
  RefreshCw,
  ScanFace,
  Sun,
  Type,
  Volume2,
} from 'lucide-react'
import {
  listAudioPacks,
  listMediaQa,
  listPalettes,
  listPortraits,
  listSprites,
  listTilesets,
  listTypography,
  listUiChromes,
  listWorkspaceReviews,
  type WorkspaceSummary,
} from '@/api/client'
import { useAppStore } from '@/app/store'
import { useTabStore } from '@/app/tabStore'
import { buildLabHrefForRow } from '@/components/table/tableUtils'
import { useI18n } from '@/locales'

export interface CommandPaletteProps {
  workspaces: readonly WorkspaceSummary[]
  activeSlug?: string
  overviewHref: string
  paletteHref: string
  uiChromeHref: string
  spriteHref: string
  audioHref: string
  portraitHref: string
  mediaQaHref: string
  tilesetHref?: string
  typographyHref?: string
  reviewsHref: string
}

export function CommandPalette({
  workspaces,
  activeSlug = '',
  overviewHref,
  paletteHref,
  uiChromeHref,
  spriteHref,
  audioHref,
  portraitHref,
  mediaQaHref,
  tilesetHref = '/doctor',
  typographyHref = '/doctor',
  reviewsHref,
}: CommandPaletteProps) {
  const { t } = useI18n()
  const navigate = useNavigate()
  const queryClient = useQueryClient()

  const open = useAppStore((s) => s.commandOpen)
  const setOpen = useAppStore((s) => s.setCommandOpen)
  const resolvedTheme = useAppStore((s) => s.resolvedTheme)
  const toggleTheme = useAppStore((s) => s.toggleTheme)
  const toggleLocale = useAppStore((s) => s.toggleLocale)
  const toggleZenMode = useAppStore((s) => s.toggleZenMode)
  const setUpdateModalOpen = useAppStore((s) => s.setUpdateModalOpen)
  const setJobsDrawerOpen = useAppStore((s) => s.setJobsDrawerOpen)
  const setShortcutDialogOpen = useAppStore((s) => s.setShortcutDialogOpen)
  const setContextDrawer = useAppStore((s) => s.setContextDrawer)
  const setActiveWorkspaceSlug = useAppStore((s) => s.setActiveWorkspaceSlug)
  const showToast = useAppStore((s) => s.showToast)
  const openTab = useTabStore((s) => s.openTab)

  // Live backend queries when Command Palette is open for cross-lab asset jump.
  const palettesQuery = useQuery({
    queryKey: ['palettes', activeSlug],
    queryFn: ({ signal }) => listPalettes(activeSlug, signal),
    enabled: open && Boolean(activeSlug),
    staleTime: 30_000,
  })
  const chromesQuery = useQuery({
    queryKey: ['ui-chromes', activeSlug],
    queryFn: ({ signal }) => listUiChromes(activeSlug, signal),
    enabled: open && Boolean(activeSlug),
    staleTime: 30_000,
  })
  const spritesQuery = useQuery({
    queryKey: ['sprites', activeSlug],
    queryFn: ({ signal }) => listSprites(activeSlug, signal),
    enabled: open && Boolean(activeSlug),
    staleTime: 30_000,
  })
  const audioQuery = useQuery({
    queryKey: ['audio-packs', activeSlug],
    queryFn: ({ signal }) => listAudioPacks(activeSlug, signal),
    enabled: open && Boolean(activeSlug),
    staleTime: 30_000,
  })
  const portraitsQuery = useQuery({
    queryKey: ['portraits', activeSlug],
    queryFn: ({ signal }) => listPortraits(activeSlug, signal),
    enabled: open && Boolean(activeSlug),
    staleTime: 30_000,
  })
  const mediaQaQuery = useQuery({
    queryKey: ['media-qa', activeSlug],
    queryFn: ({ signal }) => listMediaQa(activeSlug, signal),
    enabled: open && Boolean(activeSlug),
    staleTime: 30_000,
  })
  const tilesetsQuery = useQuery({
    queryKey: ['tilesets', activeSlug],
    queryFn: ({ signal }) => listTilesets(activeSlug, signal),
    enabled: open && Boolean(activeSlug),
    staleTime: 30_000,
  })
  const typographyQuery = useQuery({
    queryKey: ['typography-list', activeSlug],
    queryFn: ({ signal }) => listTypography(activeSlug, signal),
    enabled: open && Boolean(activeSlug),
    staleTime: 30_000,
  })
  const reviewsQuery = useQuery({
    queryKey: ['cmd-reviews', activeSlug],
    queryFn: ({ signal }) => listWorkspaceReviews(activeSlug, { pageSize: 40 }, signal),
    enabled: open && Boolean(activeSlug),
    staleTime: 30_000,
  })

  const items = useMemo<CommandPaletteItem[]>(() => {
    if (!open) return []

    const navItems: CommandPaletteItem[] = [
      {
        id: 'nav-overview',
        group: t.command.groupNav,
        label: t.p1.overviewNav,
        icon: LayoutDashboard,
        onSelect: () => navigate(overviewHref),
      },
      {
        id: 'nav-palette',
        group: t.command.groupNav,
        label: t.nav.palette,
        icon: Palette,
        onSelect: () => navigate(paletteHref),
      },
      {
        id: 'nav-uichrome',
        group: t.command.groupNav,
        label: t.nav.uiChrome,
        icon: Layers,
        onSelect: () => navigate(uiChromeHref),
      },
      {
        id: 'nav-sprites',
        group: t.command.groupNav,
        label: t.nav.sprites,
        icon: Film,
        onSelect: () => navigate(spriteHref),
      },
      {
        id: 'nav-audio',
        group: t.command.groupNav,
        label: t.nav.audio,
        icon: Volume2,
        onSelect: () => navigate(audioHref),
      },
      {
        id: 'nav-portraits',
        group: t.command.groupNav,
        label: t.nav.portraits,
        icon: ScanFace,
        onSelect: () => navigate(portraitHref),
      },
      {
        id: 'nav-mediaqa',
        group: t.command.groupNav,
        label: t.nav.mediaQa,
        icon: Clapperboard,
        onSelect: () => navigate(mediaQaHref),
      },
      {
        id: 'nav-tilesets',
        group: t.command.groupNav,
        label: t.p2.navTilesets,
        icon: Grid3x3,
        onSelect: () => navigate(tilesetHref),
      },
      {
        id: 'nav-typography',
        group: t.command.groupNav,
        label: t.p2.navTypography,
        icon: Type,
        onSelect: () => navigate(typographyHref),
      },
      {
        id: 'nav-reviews',
        group: t.command.groupNav,
        label: t.nav.reviews,
        icon: Inbox,
        onSelect: () => navigate(reviewsHref),
      },
      {
        id: 'nav-doctor',
        group: t.command.groupNav,
        label: t.nav.doctor,
        icon: Activity,
        onSelect: () => navigate('/doctor'),
      },
    ]

    const workspaceItems: CommandPaletteItem[] = workspaces.map((ws) => ({
      id: `ws-${ws.slug}`,
      group: t.command.groupWorkspaces,
      label: `${ws.name} (${ws.slug})`,
      icon: FolderGit2,
      onSelect: () => {
        setActiveWorkspaceSlug(ws.slug)
        navigate(`/w/${encodeURIComponent(ws.slug)}/overview`)
      },
    }))

    const actionItems: CommandPaletteItem[] = [
      {
        id: 'act-jobs',
        group: t.command.groupActions,
        label: t.p1.jobsTitle,
        icon: ListChecks,
        onSelect: () => setJobsDrawerOpen(true),
      },
      {
        id: 'act-zen',
        group: t.command.groupActions,
        label: t.p1.zenMode,
        icon: Maximize2,
        onSelect: () => toggleZenMode(),
      },
      {
        id: 'act-shortcuts',
        group: t.command.groupActions,
        label: t.p1.shortcutsTitle,
        icon: Keyboard,
        onSelect: () => setShortcutDialogOpen(true),
      },
      {
        id: 'act-style-bible',
        group: t.command.groupActions,
        label: t.p1.contextStyleBible,
        icon: BookOpen,
        onSelect: () => setContextDrawer('styleBible'),
      },
      {
        id: 'act-refresh',
        group: t.command.groupActions,
        label: t.command.refreshProbes,
        icon: RefreshCw,
        onSelect: () => {
          void queryClient.invalidateQueries({ queryKey: ['doctor'] })
          void queryClient.invalidateQueries({ queryKey: ['daemon'] })
          void queryClient.invalidateQueries({ queryKey: ['workspaces'] })
          showToast('info', t.command.refreshedToast)
        },
      },
      {
        id: 'act-update',
        group: t.command.groupActions,
        label: t.command.openUpdate,
        icon: ArrowUpCircle,
        onSelect: () => setUpdateModalOpen(true),
      },
      {
        id: 'act-theme',
        group: t.command.groupActions,
        label: t.command.toggleTheme,
        icon: resolvedTheme === 'dark' ? Sun : Moon,
        onSelect: () => toggleTheme(),
      },
      {
        id: 'act-locale',
        group: t.command.groupActions,
        label: t.command.toggleLocale,
        icon: Languages,
        onSelect: () => toggleLocale(),
      },
    ]

    const seenAssets = new Set<string>()
    const assetItems: CommandPaletteItem[] = []
    if (activeSlug) {
      const encoded = encodeURIComponent(activeSlug)
      const pushAsset = (
        key: string,
        label: string,
        href: string,
        icon: CommandPaletteItem['icon'],
        domain:
          | 'palette'
          | 'uichrome'
          | 'sprite'
          | 'audio'
          | 'portrait'
          | 'mediaqa'
          | 'tileset'
          | 'typography',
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

      for (const p of palettesQuery.data?.palettes ?? []) {
        pushAsset(
          `palette:${p.id}`,
          `${p.name} (${p.id})`,
          `/w/${encoded}/palette/${encodeURIComponent(p.id)}`,
          Palette,
          'palette',
        )
      }
      for (const c of chromesQuery.data?.uiChromes ?? []) {
        pushAsset(
          `uichrome:${c.id}`,
          `${c.name} (${c.id})`,
          `/w/${encoded}/ui-chrome/${encodeURIComponent(c.id)}`,
          Layers,
          'uichrome',
        )
      }
      for (const sp of spritesQuery.data?.sprites ?? []) {
        pushAsset(
          `sprite:${sp.id}`,
          sp.id,
          `/w/${encoded}/sprites/${encodeURIComponent(sp.id)}`,
          Film,
          'sprite',
        )
      }
      for (const a of audioQuery.data?.audioPacks ?? []) {
        pushAsset(
          `audio:${a.id}`,
          `${a.name} (${a.id})`,
          `/w/${encoded}/audio/${encodeURIComponent(a.id)}`,
          Volume2,
          'audio',
        )
      }
      for (const pt of portraitsQuery.data?.portraits ?? []) {
        pushAsset(
          `portrait:${pt.id}`,
          `${pt.name} (${pt.id})`,
          `/w/${encoded}/portraits/${encodeURIComponent(pt.id)}`,
          ScanFace,
          'portrait',
        )
      }
      for (const v of mediaQaQuery.data?.vfxManifests ?? []) {
        pushAsset(
          `mediaqa:${v.id}`,
          `${v.name} (vfx/${v.id})`,
          `/w/${encoded}/media-qa/vfx/${encodeURIComponent(v.id)}`,
          Clapperboard,
          'mediaqa',
        )
      }
      for (const tr of mediaQaQuery.data?.trailerManifests ?? []) {
        pushAsset(
          `mediaqa:${tr.id}`,
          `${tr.name} (trailer/${tr.id})`,
          `/w/${encoded}/media-qa/trailer/${encodeURIComponent(tr.id)}`,
          Clapperboard,
          'mediaqa',
        )
      }
      for (const ts of tilesetsQuery.data?.tilesets ?? []) {
        pushAsset(
          `tileset:${ts.id}`,
          `${ts.name} (${ts.id})`,
          `/w/${encoded}/tilesets/${encodeURIComponent(ts.id)}`,
          Grid3x3,
          'tileset',
        )
      }
      for (const ty of typographyQuery.data?.typography ?? []) {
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
        pushAsset(
          `${r.domain}:${r.targetId}`,
          `${r.name} (${r.relPath || r.targetId})`,
          href,
          Inbox,
          r.domain,
        )
      }
    }

    return [...navItems, ...workspaceItems, ...assetItems, ...actionItems]
  }, [
    open,
    t,
    workspaces,
    activeSlug,
    overviewHref,
    paletteHref,
    uiChromeHref,
    spriteHref,
    audioHref,
    portraitHref,
    mediaQaHref,
    tilesetHref,
    typographyHref,
    reviewsHref,
    resolvedTheme,
    palettesQuery.data,
    chromesQuery.data,
    spritesQuery.data,
    audioQuery.data,
    portraitsQuery.data,
    mediaQaQuery.data,
    tilesetsQuery.data,
    typographyQuery.data,
    reviewsQuery.data,
    navigate,
    queryClient,
    openTab,
    setActiveWorkspaceSlug,
    setUpdateModalOpen,
    setJobsDrawerOpen,
    setShortcutDialogOpen,
    setContextDrawer,
    toggleZenMode,
    toggleTheme,
    toggleLocale,
    showToast,
  ])

  return (
    <AppCommandPalette
      open={open}
      onOpenChange={setOpen}
      items={items}
      title={t.command.title}
      placeholder={t.command.placeholder}
      emptyText={t.command.empty}
      closeLabel={t.app.close}
    />
  )
}
