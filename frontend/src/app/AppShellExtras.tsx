import { useEffect, useMemo } from 'react'
import {
  Tooltip,
  useCommandBindings,
  useCommandPaletteShortcut,
  useToastQueue,
  type CommandDefinition,
  type ShellNavGroup,
  type ShortcutBinding,
} from '@gewuyou/gkit-ui'
import {
  Activity,
  AlertTriangle,
  BookOpen,
  Clapperboard,
  FileCheck2,
  Film,
  Grid3x3,
  Inbox,
  Keyboard,
  Layers,
  LayoutDashboard,
  ListChecks,
  Palette,
  ScanFace,
  Type,
  Volume2,
} from 'lucide-react'
import { AppBadge } from '@/components/AppBadge'
import { AppButton } from '@/components/AppButton'
import { AppearanceMenu } from '@/components/layout/AppearanceMenu'
import { LocaleMenu } from '@/components/layout/LocaleMenu'
import { RealtimeStatusBadge } from '@/components/layout/RealtimeStatusBadge'
import { useI18n, type LocaleMessages } from '@/locales'
import { subscribeAppToasts, useAppStore } from './store'
import type { WorkbenchTabDomain } from './tabStore'

export function safeDecodeURIComponent(value: string): string {
  try {
    return decodeURIComponent(value)
  } catch {
    return value
  }
}

export function StoreToastBridge() {
  const queue = useToastQueue()
  useEffect(() => {
    return subscribeAppToasts((entry) => {
      queue.toast(entry.kind, entry.text)
    })
  }, [queue])
  return null
}

const GLOBAL_SHORTCUT_SCOPE = { id: 'studio-global', kind: 'global' as const }

export function GlobalStudioShortcuts() {
  const { t } = useI18n()
  const setCommandOpen = useAppStore((s) => s.setCommandOpen)
  const toggleZenMode = useAppStore((s) => s.toggleZenMode)
  const setJobsDrawerOpen = useAppStore((s) => s.setJobsDrawerOpen)
  const setShortcutDialogOpen = useAppStore((s) => s.setShortcutDialogOpen)

  useCommandPaletteShortcut(() => setCommandOpen(true))

  const commands = useMemo<readonly CommandDefinition[]>(
    () => [
      {
        id: 'studio.command-palette',
        label: t.p1.shortcutCommandPalette,
        group: t.nav.groupStudio,
        execute: () => setCommandOpen(true),
      },
      {
        id: 'studio.zen-mode',
        label: t.p1.shortcutZenMode,
        group: t.nav.groupStudio,
        execute: () => toggleZenMode(),
      },
      {
        id: 'studio.jobs-drawer',
        label: t.p1.shortcutJobsDrawer,
        group: t.nav.groupOps,
        execute: () => setJobsDrawerOpen(true),
      },
      {
        id: 'studio.shortcuts',
        label: t.p1.shortcutsTitle,
        group: t.nav.groupOps,
        execute: () => setShortcutDialogOpen(true),
      },
    ],
    [t, setCommandOpen, toggleZenMode, setJobsDrawerOpen, setShortcutDialogOpen],
  )

  const bindings = useMemo<readonly ShortcutBinding[]>(
    () => [
      { command: 'studio.command-palette', keys: ['Mod+K'], category: 'navigation' },
      { command: 'studio.zen-mode', keys: ['\\'], category: 'action' },
      { command: 'studio.jobs-drawer', keys: ['Mod+Shift+J'], category: 'navigation' },
      { command: 'studio.shortcuts', keys: ['?'], category: 'essential' },
    ],
    [],
  )

  useCommandBindings(GLOBAL_SHORTCUT_SCOPE, commands, bindings)

  return null
}

export interface StudioRouteLinks {
  overviewHref: string
  paletteHref: string
  uiChromeHref: string
  spriteHref: string
  audioHref: string
  portraitHref: string
  mediaQaHref: string
  tilesetHref: string
  typographyHref: string
  reviewsHref: string
}

export function buildStudioRouteLinks(encodedSlug: string): StudioRouteLinks {
  return {
    overviewHref: encodedSlug ? `/w/${encodedSlug}/overview` : '/doctor',
    paletteHref: encodedSlug ? `/w/${encodedSlug}/palette` : '/doctor',
    uiChromeHref: encodedSlug ? `/w/${encodedSlug}/ui-chrome` : '/doctor',
    spriteHref: encodedSlug ? `/w/${encodedSlug}/sprites` : '/doctor',
    audioHref: encodedSlug ? `/w/${encodedSlug}/audio` : '/doctor',
    portraitHref: encodedSlug ? `/w/${encodedSlug}/portraits` : '/doctor',
    mediaQaHref: encodedSlug ? `/w/${encodedSlug}/media-qa` : '/doctor',
    tilesetHref: encodedSlug ? `/w/${encodedSlug}/tilesets` : '/doctor',
    typographyHref: encodedSlug ? `/w/${encodedSlug}/typography` : '/doctor',
    reviewsHref: encodedSlug ? `/w/${encodedSlug}/reviews` : '/doctor',
  }
}

export function deriveStudioRouteMeta(
  pathname: string,
  t: LocaleMessages,
): { label: string; domain: WorkbenchTabDomain } {
  if (pathname.includes('/overview')) return { label: t.p1.overviewNav, domain: 'overview' }
  if (pathname.includes('/ui-chrome')) return { label: t.nav.uiChrome, domain: 'uichrome' }
  if (pathname.includes('/sprites')) return { label: t.nav.sprites, domain: 'sprite' }
  if (pathname.includes('/audio')) return { label: t.nav.audio, domain: 'audio' }
  if (pathname.includes('/portraits')) return { label: t.nav.portraits, domain: 'portrait' }
  if (pathname.includes('/media-qa')) return { label: t.nav.mediaQa, domain: 'mediaqa' }
  if (pathname.includes('/tilesets')) return { label: t.p2.navTilesets, domain: 'tileset' }
  if (pathname.includes('/typography')) return { label: t.p2.navTypography, domain: 'typography' }
  if (pathname.includes('/reviews')) return { label: t.nav.reviews, domain: 'reviews' }
  if (pathname.includes('/palette')) return { label: t.nav.palette, domain: 'palette' }
  return { label: t.nav.doctor, domain: 'doctor' }
}

export function buildStudioNavGroups(
  t: LocaleMessages,
  links: StudioRouteLinks,
  pendingReviewCount: number,
): ShellNavGroup[] {
  return [
    {
      id: 'studio',
      title: t.nav.groupStudio,
      items: [
        {
          id: 'overview',
          to: links.overviewHref,
          label: t.p1.overviewNav,
          icon: LayoutDashboard,
          mobilePrimary: true,
        },
        {
          id: 'palette',
          to: links.paletteHref,
          label: t.nav.palette,
          icon: Palette,
          mobilePrimary: true,
        },
        { id: 'uichrome', to: links.uiChromeHref, label: t.nav.uiChrome, icon: Layers },
        {
          id: 'sprites',
          to: links.spriteHref,
          label: t.nav.sprites,
          icon: Film,
          mobilePrimary: true,
        },
        { id: 'audio', to: links.audioHref, label: t.nav.audio, icon: Volume2 },
        { id: 'portraits', to: links.portraitHref, label: t.nav.portraits, icon: ScanFace },
        { id: 'mediaqa', to: links.mediaQaHref, label: t.nav.mediaQa, icon: Clapperboard },
        { id: 'tilesets', to: links.tilesetHref, label: t.p2.navTilesets, icon: Grid3x3 },
        { id: 'typography', to: links.typographyHref, label: t.p2.navTypography, icon: Type },
      ],
    },
    {
      id: 'ops',
      title: t.nav.groupOps,
      items: [
        {
          id: 'reviews',
          to: links.reviewsHref,
          label: t.nav.reviews,
          icon: Inbox,
          badgeCount: pendingReviewCount,
          mobilePrimary: true,
        },
        {
          id: 'doctor',
          to: '/doctor',
          label: t.nav.doctor,
          icon: Activity,
        },
      ],
    },
  ]
}

export interface AppShellHeaderTrailingProps {
  effectiveSlug: string
  warningCount: number
  activeJobsCount: number
}

export function AppShellHeaderTrailing({
  effectiveSlug,
  warningCount,
  activeJobsCount,
}: AppShellHeaderTrailingProps) {
  const { t } = useI18n()
  const setJobsDrawerOpen = useAppStore((s) => s.setJobsDrawerOpen)
  const setContextDrawer = useAppStore((s) => s.setContextDrawer)
  const setShortcutDialogOpen = useAppStore((s) => s.setShortcutDialogOpen)

  return (
    <div className="flex shrink-0 items-center gap-1.5">
      <RealtimeStatusBadge />

      {effectiveSlug ? (
        <div className="hidden items-center gap-1 lg:inline-flex">
          <Tooltip content={t.p1.contextStyleBible} side="bottom">
            <AppButton
              size="iconSm"
              variant="ghost"
              aria-label={t.p1.contextStyleBible}
              onClick={() => setContextDrawer('styleBible')}
            >
              <BookOpen className="h-3.5 w-3.5" />
            </AppButton>
          </Tooltip>
          <Tooltip content={t.p1.contextProvenance} side="bottom">
            <AppButton
              size="iconSm"
              variant="ghost"
              aria-label={t.p1.contextProvenance}
              onClick={() => setContextDrawer('provenance')}
            >
              <FileCheck2 className="h-3.5 w-3.5" />
            </AppButton>
          </Tooltip>
          {warningCount > 0 ? (
            <Tooltip content={`${t.p1.contextWarnings} (${warningCount})`} side="bottom">
              <AppButton
                size="iconSm"
                variant="ghost"
                aria-label={t.p1.contextWarnings}
                onClick={() => setContextDrawer('warnings')}
              >
                <AlertTriangle className="h-3.5 w-3.5 text-[var(--app-warning)]" />
              </AppButton>
            </Tooltip>
          ) : null}
        </div>
      ) : null}

      <Tooltip content={t.p1.jobsTitle} side="bottom">
        <AppButton
          size="sm"
          variant={activeJobsCount > 0 ? 'soft' : 'ghost'}
          aria-label={t.p1.jobsTitle}
          onClick={() => setJobsDrawerOpen(true)}
          className="h-8 gap-1.5 px-2"
        >
          <ListChecks className="h-3.5 w-3.5" />
          <span className="hidden text-xs md:inline">{t.p1.jobsButton}</span>
          {activeJobsCount > 0 ? (
            <AppBadge tone="primary" className="font-mono text-[10px]">
              {activeJobsCount}
            </AppBadge>
          ) : null}
        </AppButton>
      </Tooltip>

      <Tooltip content={`${t.p1.shortcutsTitle} (?)`} side="bottom">
        <AppButton
          size="iconSm"
          variant="ghost"
          className="hidden sm:inline-flex"
          aria-label={t.p1.shortcutsTitle}
          onClick={() => setShortcutDialogOpen(true)}
        >
          <Keyboard className="h-3.5 w-3.5" />
        </AppButton>
      </Tooltip>

      <AppearanceMenu triggerClassName="hidden sm:inline-flex" />
      <LocaleMenu triggerClassName="hidden sm:inline-flex" />
    </div>
  )
}
