import { useMemo } from 'react'
import { useNavigate } from 'react-router-dom'
import { useQueryClient } from '@tanstack/react-query'
import { AppCommandPalette, type CommandPaletteItem } from '@gewuyou/gkit-ui'
import {
  Activity,
  ArrowUpCircle,
  Clapperboard,
  Film,
  FolderGit2,
  Inbox,
  Languages,
  Layers,
  Moon,
  Palette,
  RefreshCw,
  ScanFace,
  Sun,
  Volume2,
} from 'lucide-react'
import type { ObservedCatalogResponse, ReviewListResponse, WorkspaceSummary } from '@/api/client'
import { useAppStore } from '@/app/store'
import { useTabStore } from '@/app/tabStore'
import { buildLabHrefForRow } from '@/components/table/tableUtils'
import { useI18n } from '@/locales'

export interface CommandPaletteProps {
  workspaces: readonly WorkspaceSummary[]
  activeSlug?: string
  paletteHref: string
  uiChromeHref: string
  spriteHref: string
  audioHref: string
  portraitHref: string
  mediaQaHref: string
  reviewsHref: string
}

export function CommandPalette({
  workspaces,
  activeSlug = '',
  paletteHref,
  uiChromeHref,
  spriteHref,
  audioHref,
  portraitHref,
  mediaQaHref,
  reviewsHref,
}: CommandPaletteProps) {
  const { t } = useI18n()
  const navigate = useNavigate()
  const queryClient = useQueryClient()

  const open = useAppStore((s) => s.commandOpen)
  const setOpen = useAppStore((s) => s.setCommandOpen)
  const theme = useAppStore((s) => s.theme)
  const toggleTheme = useAppStore((s) => s.toggleTheme)
  const toggleLocale = useAppStore((s) => s.toggleLocale)
  const setUpdateModalOpen = useAppStore((s) => s.setUpdateModalOpen)
  const setActiveWorkspaceSlug = useAppStore((s) => s.setActiveWorkspaceSlug)
  const showToast = useAppStore((s) => s.showToast)
  const openTab = useTabStore((s) => s.openTab)

  const items = useMemo<CommandPaletteItem[]>(() => {
    if (!open) return []

    const navItems: CommandPaletteItem[] = [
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
        navigate(`/w/${encodeURIComponent(ws.slug)}/palette`)
      },
    }))

    const actionItems: CommandPaletteItem[] = [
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
        icon: theme === 'dark' ? Sun : Moon,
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
      let reviewCount = 0
      const reviewQueries = queryClient.getQueriesData<ReviewListResponse>({
        queryKey: ['reviews', activeSlug],
      })
      for (const [, data] of reviewQueries) {
        for (const r of data?.reviews ?? []) {
          if (reviewCount >= 40) break
          const key = `${r.domain}:${r.targetId}`
          if (seenAssets.has(key)) continue
          seenAssets.add(key)
          reviewCount += 1
          const href = r.studioPath || buildLabHrefForRow(activeSlug, r.domain, r.targetId)
          assetItems.push({
            id: `asset-${key}`,
            group: t.contextMeta.searchAssetsGroup,
            label: `${r.name} (${r.relPath || r.targetId})`,
            icon: Film,
            onSelect: () => {
              openTab({ path: href, title: r.name, workspaceSlug: activeSlug, domain: r.domain })
              navigate(href)
            },
          })
        }
        if (reviewCount >= 40) break
      }

      let observedCount = 0
      const observedQueries = queryClient.getQueriesData<ObservedCatalogResponse>({
        queryKey: ['observed', activeSlug],
      })
      for (const [, data] of observedQueries) {
        for (const a of data?.assets ?? []) {
          if (observedCount >= 40) break
          const key = `${a.domain}:${a.canonicalId}`
          if (seenAssets.has(key)) continue
          seenAssets.add(key)
          observedCount += 1
          const href = buildLabHrefForRow(activeSlug, a.domain, a.canonicalId)
          assetItems.push({
            id: `obs-${key}`,
            group: t.contextMeta.searchAssetsGroup,
            label: `${a.name} (${a.relPath})`,
            icon: Layers,
            onSelect: () => {
              openTab({ path: href, title: a.name, workspaceSlug: activeSlug, domain: a.domain })
              navigate(href)
            },
          })
        }
        if (observedCount >= 40) break
      }
    }

    return [...navItems, ...workspaceItems, ...assetItems, ...actionItems]
  }, [
    open,
    t,
    workspaces,
    activeSlug,
    paletteHref,
    uiChromeHref,
    spriteHref,
    audioHref,
    portraitHref,
    mediaQaHref,
    reviewsHref,
    theme,
    navigate,
    queryClient,
    openTab,
    setActiveWorkspaceSlug,
    setUpdateModalOpen,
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
