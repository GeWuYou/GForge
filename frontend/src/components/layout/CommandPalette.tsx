import { useMemo } from 'react'
import { useNavigate } from 'react-router-dom'
import { useQueryClient } from '@tanstack/react-query'
import { AppCommandPalette, type CommandPaletteItem } from '@gewuyou/gkit-ui'
import {
  Activity,
  AlertTriangle,
  ArrowUpCircle,
  BookOpen,
  Clapperboard,
  FileCheck2,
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
  Workflow,
} from 'lucide-react'
import type { WorkspaceSummary } from '@/api/client'
import { useAppStore } from '@/app/store'
import { useI18n } from '@/locales'
import { useCommandPaletteAssets } from './useCommandPaletteAssets'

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
  pipelineHref?: string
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
  pipelineHref = '/doctor',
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

  const assetItems = useCommandPaletteAssets(open, activeSlug)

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
        id: 'nav-pipeline',
        group: t.command.groupNav,
        label: t.wave4.navPipeline,
        icon: Workflow,
        onSelect: () => navigate(pipelineHref),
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
        id: 'act-provenance',
        group: t.command.groupActions,
        label: t.p1.contextProvenance,
        icon: FileCheck2,
        onSelect: () => setContextDrawer('provenance'),
      },
      {
        id: 'act-warnings',
        group: t.command.groupActions,
        label: t.p1.contextWarnings,
        icon: AlertTriangle,
        onSelect: () => setContextDrawer('warnings'),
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

    return [...navItems, ...workspaceItems, ...assetItems, ...actionItems]
  }, [
    open,
    t,
    workspaces,
    assetItems,
    overviewHref,
    paletteHref,
    uiChromeHref,
    spriteHref,
    audioHref,
    portraitHref,
    mediaQaHref,
    tilesetHref,
    typographyHref,
    pipelineHref,
    reviewsHref,
    resolvedTheme,
    navigate,
    queryClient,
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
