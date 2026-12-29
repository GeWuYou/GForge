import { useMemo, useState, type ComponentType } from 'react'
import { useNavigate } from 'react-router-dom'
import { ConfirmDialog, Tooltip, WorkbenchTabStrip, type WorkbenchTabItem } from '@gewuyou/gkit-ui'
import {
  Activity,
  Clapperboard,
  Film,
  Grid3x3,
  Inbox,
  Layers,
  LayoutDashboard,
  Palette,
  Plus,
  ScanFace,
  Type,
  Volume2,
} from 'lucide-react'
import { useAppStore } from '@/app/store'
import { useTabStore, type WorkbenchTab } from '@/app/tabStore'
import { useI18n } from '@/locales'

export interface WorkbenchTabBarProps {
  reviewsHref: string
}

type DomainIcon = ComponentType<{ className?: string }>

const DOMAIN_ICONS: Record<NonNullable<WorkbenchTab['domain']>, DomainIcon> = {
  palette: Palette,
  uichrome: Layers,
  sprite: Film,
  audio: Volume2,
  portrait: ScanFace,
  mediaqa: Clapperboard,
  tileset: Grid3x3,
  typography: Type,
  overview: LayoutDashboard,
  reviews: Inbox,
  doctor: Activity,
}

type PendingCloseAction =
  | { kind: 'single'; targetId: string; dirtyCount: number }
  | { kind: 'left'; targetId: string; dirtyCount: number }
  | { kind: 'right'; targetId: string; dirtyCount: number }
  | { kind: 'others'; targetId: string; dirtyCount: number }
  | { kind: 'all'; dirtyCount: number }

export function WorkbenchTabBar({ reviewsHref }: WorkbenchTabBarProps) {
  const { t } = useI18n()
  const navigate = useNavigate()
  const pageTabsEnabled = useAppStore((s) => s.pageTabsEnabled)
  const tabs = useTabStore((s) => s.tabs)
  const activeTabId = useTabStore((s) => s.activeTabId)
  const closedHistory = useTabStore((s) => s.closedHistory)
  const focusTab = useTabStore((s) => s.focusTab)
  const closeTab = useTabStore((s) => s.closeTab)
  const closeLeftTabs = useTabStore((s) => s.closeLeftTabs)
  const closeRightTabs = useTabStore((s) => s.closeRightTabs)
  const closeOtherTabs = useTabStore((s) => s.closeOtherTabs)
  const closeAllClosableTabs = useTabStore((s) => s.closeAllClosableTabs)
  const reopenLastClosed = useTabStore((s) => s.reopenLastClosed)
  const togglePinTab = useTabStore((s) => s.togglePinTab)
  const [pendingClose, setPendingClose] = useState<PendingCloseAction | null>(null)

  const multiWorkspace = useMemo(() => {
    const slugs = new Set<string>()
    for (const tab of tabs) {
      if (tab.workspaceSlug) slugs.add(tab.workspaceSlug)
    }
    return slugs.size > 1
  }, [tabs])

  const tabItems = useMemo<WorkbenchTabItem[]>(
    () =>
      tabs.map((tab) => {
        const concise = tab.shortTitle || tab.title
        const label =
          multiWorkspace && tab.workspaceName && tab.shortTitle
            ? `${tab.workspaceName} · ${tab.shortTitle}`
            : concise
        const fullTitle =
          tab.workspaceName && tab.shortTitle
            ? `${tab.workspaceName} · ${tab.shortTitle}`
            : tab.title
        return {
          id: tab.id,
          label,
          icon: tab.domain ? DOMAIN_ICONS[tab.domain] : Palette,
          pinned: tab.pinned,
          closable: !tab.pinned && tabs.length > 1,
          badge: tab.dirty ? (
            <span
              aria-label={t.tabs.unsavedIndicator}
              className="h-1.5 w-1.5 shrink-0 rounded-full bg-[var(--app-warning)]"
            />
          ) : undefined,
          tooltip: (
            <div className="space-y-0.5">
              <div className="font-medium">{fullTitle}</div>
              <div className="font-mono text-[10px] text-[var(--app-fg-muted)]">{tab.path}</div>
            </div>
          ),
        }
      }),
    [tabs, multiWorkspace, t.tabs.unsavedIndicator],
  )

  if (!pageTabsEnabled || tabs.length === 0) return null

  const executeCloseAction = (action: PendingCloseAction) => {
    let fallbackPath: string | null = null
    if (action.kind === 'single') fallbackPath = closeTab(action.targetId)
    else if (action.kind === 'left') fallbackPath = closeLeftTabs(action.targetId)
    else if (action.kind === 'right') fallbackPath = closeRightTabs(action.targetId)
    else if (action.kind === 'others') fallbackPath = closeOtherTabs(action.targetId)
    else if (action.kind === 'all') fallbackPath = closeAllClosableTabs()
    if (fallbackPath) {
      navigate(fallbackPath)
    }
  }

  const requestClose = (action: PendingCloseAction) => {
    if (action.dirtyCount > 0) {
      setPendingClose(action)
    } else {
      executeCloseAction(action)
    }
  }

  const handleSelect = (id: string) => {
    const tab = tabs.find((item) => item.id === id)
    if (!tab) return
    focusTab(tab.id)
    navigate(tab.path)
  }

  const handleClose = (id: string) => {
    const tab = tabs.find((item) => item.id === id)
    if (!tab || tab.pinned) return
    requestClose({ kind: 'single', targetId: id, dirtyCount: tab.dirty ? 1 : 0 })
  }

  const handleCloseLeft = (id: string) => {
    const idx = tabs.findIndex((item) => item.id === id)
    if (idx <= 0) return
    const dirtyCount = tabs.slice(0, idx).filter((item) => !item.pinned && item.dirty).length
    requestClose({ kind: 'left', targetId: id, dirtyCount })
  }

  const handleCloseRight = (id: string) => {
    const idx = tabs.findIndex((item) => item.id === id)
    if (idx < 0 || idx >= tabs.length - 1) return
    const dirtyCount = tabs.slice(idx + 1).filter((item) => !item.pinned && item.dirty).length
    requestClose({ kind: 'right', targetId: id, dirtyCount })
  }

  const handleCloseOthers = (id: string) => {
    const dirtyCount = tabs.filter((item) => item.id !== id && !item.pinned && item.dirty).length
    requestClose({ kind: 'others', targetId: id, dirtyCount })
  }

  const handleCloseAll = () => {
    const hasPinned = tabs.some((item) => item.pinned)
    const keptUnpinnedId = !hasPinned ? (activeTabId ?? tabs[0]?.id) : null
    const dirtyCount = tabs.filter(
      (item) => !item.pinned && item.id !== keptUnpinnedId && item.dirty,
    ).length
    requestClose({ kind: 'all', dirtyCount })
  }

  const handleReopenClosed = () => {
    const reopened = reopenLastClosed()
    if (reopened) {
      navigate(reopened.path)
    }
  }

  return (
    <>
      <WorkbenchTabStrip
        testId="workbench-tab-bar"
        ariaLabel={t.tabs.barLabel}
        tabs={tabItems}
        activeId={activeTabId}
        onSelect={handleSelect}
        onClose={handleClose}
        onTogglePin={togglePinTab}
        onCloseLeft={handleCloseLeft}
        onCloseRight={handleCloseRight}
        onCloseOthers={handleCloseOthers}
        onCloseAll={handleCloseAll}
        onReopenClosed={handleReopenClosed}
        canReopenClosed={closedHistory.length > 0}
        trailing={
          <Tooltip content={t.tabs.openInbox} side="bottom">
            <button
              type="button"
              onClick={() => navigate(reviewsHref)}
              aria-label={t.tabs.openInbox}
              className="inline-flex h-7 w-7 shrink-0 cursor-pointer items-center justify-center rounded-md text-[var(--app-fg-muted)] transition-colors hover:bg-[var(--app-surface-muted)] hover:text-[var(--app-fg)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--app-ring)]"
            >
              <Plus className="h-3.5 w-3.5" />
            </button>
          </Tooltip>
        }
      />

      <ConfirmDialog
        open={Boolean(pendingClose)}
        onOpenChange={(open) => {
          if (!open) setPendingClose(null)
        }}
        title={t.tabs.dirtyCloseTitle}
        description={
          pendingClose && pendingClose.dirtyCount > 1
            ? t.tabs.dirtyCloseManyDescription
            : t.tabs.dirtyCloseDescription
        }
        confirmLabel={t.tabs.dirtyCloseConfirm}
        cancelLabel={t.app.cancel}
        danger
        onConfirm={() => {
          if (pendingClose) {
            executeCloseAction(pendingClose)
            setPendingClose(null)
          }
        }}
      />
    </>
  )
}
