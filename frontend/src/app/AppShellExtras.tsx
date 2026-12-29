import { useMemo } from 'react'
import {
  Badge,
  Button,
  Tooltip,
  useCommandBindings,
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
  Workflow,
} from 'lucide-react'
import { AppearanceMenu } from '@/components/layout/AppearanceMenu'
import { LocaleMenu } from '@/components/layout/LocaleMenu'
import { RealtimeStatusBadge } from '@/components/layout/RealtimeStatusBadge'
import { useI18n, type LocaleMessages } from '@/locales'
import { useAppStore } from './store'
import type { WorkbenchTabDomain } from './tabStore'

export function safeDecodeURIComponent(value: string): string {
  try {
    return decodeURIComponent(value)
  } catch {
    return value
  }
}

const GLOBAL_SHORTCUT_SCOPE = { id: 'studio-global', kind: 'global' as const }

export function GlobalStudioShortcuts() {
  const { t } = useI18n()
  const setCommandOpen = useAppStore((s) => s.setCommandOpen)
  const toggleZenMode = useAppStore((s) => s.toggleZenMode)
  const setJobsDrawerOpen = useAppStore((s) => s.setJobsDrawerOpen)
  const setShortcutDialogOpen = useAppStore((s) => s.setShortcutDialogOpen)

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
      {
        command: 'studio.command-palette',
        keys: ['Mod+K'],
        category: 'navigation',
        allowInput: true,
      },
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
  pipelineHref: string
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
    pipelineHref: encodedSlug ? `/w/${encodedSlug}/pipeline` : '/doctor',
    reviewsHref: encodedSlug ? `/w/${encodedSlug}/reviews` : '/doctor',
  }
}

export function extractWorkspaceSection(pathname: string): string {
  const parts = pathname.split('/').filter(Boolean)
  if (parts[0] !== 'w' || parts.length < 3) return ''
  return parts[2] ?? ''
}

export function deriveStudioRouteMeta(
  pathname: string,
  t: LocaleMessages,
): { label: string; domain: WorkbenchTabDomain } {
  const section = extractWorkspaceSection(pathname)
  switch (section) {
    case 'overview':
      return { label: t.p1.overviewNav, domain: 'overview' }
    case 'ui-chrome':
      return { label: t.nav.uiChrome, domain: 'uichrome' }
    case 'sprites':
      return { label: t.nav.sprites, domain: 'sprite' }
    case 'audio':
      return { label: t.nav.audio, domain: 'audio' }
    case 'portraits':
      return { label: t.nav.portraits, domain: 'portrait' }
    case 'media-qa':
      return { label: t.nav.mediaQa, domain: 'mediaqa' }
    case 'tilesets':
      return { label: t.p2.navTilesets, domain: 'tileset' }
    case 'typography':
      return { label: t.p2.navTypography, domain: 'typography' }
    case 'pipeline':
      return { label: t.wave4.navPipeline, domain: 'pipeline' }
    case 'reviews':
      return { label: t.nav.reviews, domain: 'reviews' }
    case 'palette':
      return { label: t.nav.palette, domain: 'palette' }
    default:
      return { label: t.nav.doctor, domain: 'doctor' }
  }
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
          id: 'pipeline',
          to: links.pipelineHref,
          label: t.wave4.navPipeline,
          icon: Workflow,
        },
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
            <Button
              size="iconSm"
              variant="ghost"
              aria-label={t.p1.contextStyleBible}
              onClick={() => setContextDrawer('styleBible')}
            >
              <BookOpen className="h-3.5 w-3.5" />
            </Button>
          </Tooltip>
          <Tooltip content={t.p1.contextProvenance} side="bottom">
            <Button
              size="iconSm"
              variant="ghost"
              aria-label={t.p1.contextProvenance}
              onClick={() => setContextDrawer('provenance')}
            >
              <FileCheck2 className="h-3.5 w-3.5" />
            </Button>
          </Tooltip>
          {warningCount > 0 ? (
            <Tooltip content={`${t.p1.contextWarnings} (${warningCount})`} side="bottom">
              <Button
                size="iconSm"
                variant="ghost"
                aria-label={t.p1.contextWarnings}
                onClick={() => setContextDrawer('warnings')}
              >
                <AlertTriangle className="h-3.5 w-3.5 text-[var(--app-warning)]" />
              </Button>
            </Tooltip>
          ) : null}
        </div>
      ) : null}

      <Tooltip content={t.p1.jobsTitle} side="bottom">
        <Button
          size="sm"
          variant={activeJobsCount > 0 ? 'soft' : 'ghost'}
          aria-label={t.p1.jobsTitle}
          onClick={() => setJobsDrawerOpen(true)}
          className="h-8 gap-1.5 px-2"
        >
          <ListChecks className="h-3.5 w-3.5" />
          <span className="hidden text-xs md:inline">{t.p1.jobsButton}</span>
          {activeJobsCount > 0 ? (
            <Badge variant="primary" className="font-mono text-[10px]">
              {activeJobsCount}
            </Badge>
          ) : null}
        </Button>
      </Tooltip>

      <Tooltip content={`${t.p1.shortcutsTitle} (?)`} side="bottom">
        <Button
          size="iconSm"
          variant="ghost"
          className="hidden sm:inline-flex"
          aria-label={t.p1.shortcutsTitle}
          onClick={() => setShortcutDialogOpen(true)}
        >
          <Keyboard className="h-3.5 w-3.5" />
        </Button>
      </Tooltip>

      <AppearanceMenu triggerClassName="hidden sm:inline-flex" />
      <LocaleMenu triggerClassName="hidden sm:inline-flex" />
    </div>
  )
}

export interface AppShellMobileContextActionsProps {
  effectiveSlug: string
  warningCount: number
}

export function AppShellMobileContextActions({
  effectiveSlug,
  warningCount,
}: AppShellMobileContextActionsProps) {
  const { t } = useI18n()
  const setContextDrawer = useAppStore((s) => s.setContextDrawer)
  if (!effectiveSlug) return null

  return (
    <div className="flex flex-wrap items-center gap-1.5">
      <Button
        size="sm"
        variant="ghost"
        className="h-8 gap-1.5 px-2 text-xs"
        onClick={() => setContextDrawer('styleBible')}
      >
        <BookOpen className="h-3.5 w-3.5" />
        <span>{t.p1.contextStyleBible}</span>
      </Button>
      <Button
        size="sm"
        variant="ghost"
        className="h-8 gap-1.5 px-2 text-xs"
        onClick={() => setContextDrawer('provenance')}
      >
        <FileCheck2 className="h-3.5 w-3.5" />
        <span>{t.p1.contextProvenance}</span>
      </Button>
      <Button
        size="sm"
        variant={warningCount > 0 ? 'soft' : 'ghost'}
        className="h-8 gap-1.5 px-2 text-xs"
        onClick={() => setContextDrawer('warnings')}
      >
        <AlertTriangle
          className={
            warningCount > 0
              ? 'h-3.5 w-3.5 text-[var(--app-warning)]'
              : 'h-3.5 w-3.5 text-[var(--app-fg-muted)]'
          }
        />
        <span>{t.p1.contextWarnings}</span>
        {warningCount > 0 ? (
          <Badge variant="warning" className="font-mono text-[10px]">
            {warningCount}
          </Badge>
        ) : null}
      </Button>
    </div>
  )
}
