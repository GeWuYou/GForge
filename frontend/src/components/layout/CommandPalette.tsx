import { useEffect, useMemo, useState, type KeyboardEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { useQueryClient } from '@tanstack/react-query'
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
  Search,
  Sun,
  Volume2,
} from 'lucide-react'
import type { ObservedCatalogResponse, ReviewListResponse, WorkspaceSummary } from '@/api/client'
import { useAppStore } from '@/app/store'
import { useTabStore } from '@/app/tabStore'
import { buildLabHrefForRow } from '@/components/table/tableUtils'
import {
  AppDialog,
  AppDialogContent,
  AppDialogHeader,
  AppDialogTitle,
} from '@/components/AppDialog'
import { AppScrollArea } from '@/components/AppScrollArea'
import { cn } from '@/components/cn'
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

  const [query, setQuery] = useState('')
  const [activeIndex, setActiveIndex] = useState(0)

  const commands = useMemo(() => {
    const navItems = [
      {
        id: 'nav-palette',
        group: t.command.groupNav,
        label: t.nav.palette,
        icon: Palette,
        run: () => navigate(paletteHref),
      },
      {
        id: 'nav-uichrome',
        group: t.command.groupNav,
        label: t.nav.uiChrome,
        icon: Layers,
        run: () => navigate(uiChromeHref),
      },
      {
        id: 'nav-sprites',
        group: t.command.groupNav,
        label: t.nav.sprites,
        icon: Film,
        run: () => navigate(spriteHref),
      },
      {
        id: 'nav-audio',
        group: t.command.groupNav,
        label: t.nav.audio,
        icon: Volume2,
        run: () => navigate(audioHref),
      },
      {
        id: 'nav-portraits',
        group: t.command.groupNav,
        label: t.nav.portraits,
        icon: ScanFace,
        run: () => navigate(portraitHref),
      },
      {
        id: 'nav-mediaqa',
        group: t.command.groupNav,
        label: t.nav.mediaQa,
        icon: Clapperboard,
        run: () => navigate(mediaQaHref),
      },
      {
        id: 'nav-reviews',
        group: t.command.groupNav,
        label: t.nav.reviews,
        icon: Inbox,
        run: () => navigate(reviewsHref),
      },
      {
        id: 'nav-doctor',
        group: t.command.groupNav,
        label: t.nav.doctor,
        icon: Activity,
        run: () => navigate('/doctor'),
      },
    ]

    const workspaceItems = workspaces.map((ws) => ({
      id: `ws-${ws.slug}`,
      group: t.command.groupWorkspaces,
      label: `${ws.name} (${ws.slug})`,
      icon: FolderGit2,
      run: () => {
        setActiveWorkspaceSlug(ws.slug)
        navigate(`/w/${encodeURIComponent(ws.slug)}/palette`)
      },
    }))

    const actionItems = [
      {
        id: 'act-refresh',
        group: t.command.groupActions,
        label: t.command.refreshProbes,
        icon: RefreshCw,
        run: () => {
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
        run: () => setUpdateModalOpen(true),
      },
      {
        id: 'act-theme',
        group: t.command.groupActions,
        label: t.command.toggleTheme,
        icon: theme === 'dark' ? Sun : Moon,
        run: () => toggleTheme(),
      },
      {
        id: 'act-locale',
        group: t.command.groupActions,
        label: t.command.toggleLocale,
        icon: Languages,
        run: () => toggleLocale(),
      },
    ]

    const cachedReviews = activeSlug
      ? (queryClient.getQueryData<ReviewListResponse>(['reviews', activeSlug])?.reviews ?? [])
      : []
    const cachedObserved = activeSlug
      ? (queryClient.getQueryData<ObservedCatalogResponse>(['observed', activeSlug, 'all'])
          ?.assets ?? [])
      : []
    const seenAssets = new Set<string>()
    const assetItems: {
      id: string
      group: string
      label: string
      icon: typeof Palette
      run: () => void
    }[] = []
    for (const r of cachedReviews.slice(0, 40)) {
      const key = `${r.domain}:${r.targetId}`
      if (seenAssets.has(key)) continue
      seenAssets.add(key)
      const href = r.studioPath || buildLabHrefForRow(activeSlug, r.domain, r.targetId)
      assetItems.push({
        id: `asset-${key}`,
        group: t.contextMeta.searchAssetsGroup,
        label: `${r.name} (${r.relPath || r.targetId})`,
        icon: Film,
        run: () => {
          openTab({ path: href, title: r.name, workspaceSlug: activeSlug, domain: r.domain })
          navigate(href)
        },
      })
    }
    for (const a of cachedObserved.slice(0, 40)) {
      const key = `${a.domain}:${a.canonicalId}`
      if (seenAssets.has(key)) continue
      seenAssets.add(key)
      const href = buildLabHrefForRow(activeSlug, a.domain, a.canonicalId)
      assetItems.push({
        id: `obs-${key}`,
        group: t.contextMeta.searchAssetsGroup,
        label: `${a.name} (${a.relPath})`,
        icon: Layers,
        run: () => {
          openTab({ path: href, title: a.name, workspaceSlug: activeSlug, domain: a.domain })
          navigate(href)
        },
      })
    }

    return [...navItems, ...workspaceItems, ...assetItems, ...actionItems]
  }, [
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

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase()
    if (!q) return commands
    return commands.filter(
      (c) => c.label.toLowerCase().includes(q) || c.group.toLowerCase().includes(q),
    )
  }, [commands, query])

  useEffect(() => {
    setActiveIndex(0)
  }, [query, open])

  const clampedIndex = filtered.length > 0 ? Math.min(activeIndex, filtered.length - 1) : 0

  const runItem = (fn: () => void) => {
    setOpen(false)
    setQuery('')
    setActiveIndex(0)
    fn()
  }

  const handleKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (filtered.length === 0) return
    if (event.key === 'ArrowDown') {
      event.preventDefault()
      setActiveIndex((prev) => (prev + 1) % filtered.length)
    } else if (event.key === 'ArrowUp') {
      event.preventDefault()
      setActiveIndex((prev) => (prev - 1 + filtered.length) % filtered.length)
    } else if (event.key === 'Enter') {
      event.preventDefault()
      const selected = filtered[clampedIndex]
      if (selected) {
        runItem(selected.run)
      }
    }
  }

  return (
    <AppDialog
      open={open}
      onOpenChange={(next) => {
        setOpen(next)
        if (!next) setQuery('')
      }}
    >
      <AppDialogContent closeLabel={t.app.close} className="sm:max-w-lg">
        <AppDialogHeader className="sr-only">
          <AppDialogTitle>{t.command.title}</AppDialogTitle>
        </AppDialogHeader>
        <div className="relative pr-7">
          <Search className="pointer-events-none absolute top-2.5 left-3 h-4 w-4 text-[var(--app-fg-muted)]" />
          <input
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={handleKeyDown}
            placeholder={t.command.placeholder}
            autoFocus
            className="h-9 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] pr-3 pl-9 text-sm text-[var(--app-fg)] placeholder:text-[var(--app-fg-faint)]"
          />
        </div>
        <AppScrollArea className="mt-3 max-h-72">
          <div className="space-y-1 pr-1" role="listbox" aria-label={t.command.title}>
            {filtered.length === 0 ? (
              <div className="py-8 text-center text-xs text-[var(--app-fg-muted)]">
                {t.command.empty}
              </div>
            ) : (
              filtered.map((item, idx) => {
                const Icon = item.icon
                const isSelected = idx === clampedIndex
                return (
                  <button
                    key={item.id}
                    type="button"
                    role="option"
                    aria-selected={isSelected}
                    data-active={isSelected ? 'true' : 'false'}
                    onMouseEnter={() => setActiveIndex(idx)}
                    onClick={() => runItem(item.run)}
                    className={cn(
                      'flex w-full cursor-pointer items-center justify-between gap-3 rounded-lg px-3 py-2 text-left text-sm transition-colors',
                      isSelected
                        ? 'bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                        : 'text-[var(--app-fg)] hover:bg-[var(--app-primary-soft)] hover:text-[var(--app-primary-text)]',
                    )}
                  >
                    <span className="flex min-w-0 items-center gap-2.5">
                      <Icon className="h-4 w-4 shrink-0 text-[var(--app-fg-muted)]" />
                      <span className="truncate font-medium">{item.label}</span>
                    </span>
                    <span className="shrink-0 text-[11px] text-[var(--app-fg-faint)]">
                      {item.group}
                    </span>
                  </button>
                )
              })
            )}
          </div>
        </AppScrollArea>
      </AppDialogContent>
    </AppDialog>
  )
}
