import { useNavigate } from 'react-router-dom'
import {
  Activity,
  Clapperboard,
  Film,
  Inbox,
  Layers,
  Palette,
  Pin,
  PinOff,
  Plus,
  ScanFace,
  Volume2,
  X,
} from 'lucide-react'
import { useTabStore, type WorkbenchTab } from '@/app/tabStore'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'

export interface WorkbenchTabBarProps {
  reviewsHref: string
}

function TabIcon({ domain }: { domain?: WorkbenchTab['domain'] }) {
  if (domain === 'uichrome') return <Layers className="h-3.5 w-3.5 shrink-0" />
  if (domain === 'sprite') return <Film className="h-3.5 w-3.5 shrink-0" />
  if (domain === 'audio') return <Volume2 className="h-3.5 w-3.5 shrink-0" />
  if (domain === 'portrait') return <ScanFace className="h-3.5 w-3.5 shrink-0" />
  if (domain === 'mediaqa') return <Clapperboard className="h-3.5 w-3.5 shrink-0" />
  if (domain === 'reviews') return <Inbox className="h-3.5 w-3.5 shrink-0" />
  if (domain === 'doctor') return <Activity className="h-3.5 w-3.5 shrink-0" />
  return <Palette className="h-3.5 w-3.5 shrink-0" />
}

export function WorkbenchTabBar({ reviewsHref }: WorkbenchTabBarProps) {
  const { t } = useI18n()
  const navigate = useNavigate()
  const tabs = useTabStore((s) => s.tabs)
  const activeTabId = useTabStore((s) => s.activeTabId)
  const focusTab = useTabStore((s) => s.focusTab)
  const closeTab = useTabStore((s) => s.closeTab)
  const togglePinTab = useTabStore((s) => s.togglePinTab)

  if (tabs.length === 0) return null

  const handleSelect = (tab: WorkbenchTab) => {
    focusTab(tab.id)
    navigate(tab.path)
  }

  const handleClose = (tab: WorkbenchTab) => {
    const fallbackPath = closeTab(tab.id)
    if (fallbackPath) {
      navigate(fallbackPath)
    }
  }

  return (
    <div
      role="tablist"
      aria-label={t.tabs.barLabel}
      data-testid="workbench-tab-bar"
      className="flex h-9 shrink-0 items-center gap-1 overflow-x-auto border-b border-[var(--app-border)] bg-[var(--app-surface-muted)] px-2"
    >
      {tabs.map((tab) => {
        const isActive = tab.id === activeTabId
        return (
          <div
            key={tab.id}
            role="tab"
            aria-selected={isActive}
            onAuxClick={(e) => {
              if (e.button === 1 && !tab.pinned) {
                e.preventDefault()
                handleClose(tab)
              }
            }}
            className={cn(
              'group flex h-7 max-w-[210px] shrink-0 items-center gap-1.5 rounded-t-md border px-2 text-xs transition-colors',
              isActive
                ? 'border-[var(--app-border)] bg-[var(--app-surface)] font-medium text-[var(--app-fg)] shadow-[var(--app-shadow-header)]'
                : 'border-transparent text-[var(--app-fg-muted)] hover:bg-[var(--app-surface-hover)] hover:text-[var(--app-fg)]',
            )}
          >
            <button
              type="button"
              onClick={() => handleSelect(tab)}
              title={tab.path}
              className="flex min-w-0 flex-1 cursor-pointer items-center gap-1.5 text-left"
            >
              <TabIcon domain={tab.domain} />
              <span className="truncate">{tab.title}</span>
              {tab.dirty ? (
                <span
                  aria-label={t.tabs.unsavedIndicator}
                  className="h-1.5 w-1.5 shrink-0 rounded-full bg-[var(--app-warning)]"
                />
              ) : null}
            </button>

            <button
              type="button"
              onClick={() => togglePinTab(tab.id)}
              aria-label={tab.pinned ? t.tabs.unpin : t.tabs.pin}
              title={tab.pinned ? t.tabs.unpin : t.tabs.pin}
              className={cn(
                'cursor-pointer rounded p-0.5 transition-opacity',
                tab.pinned
                  ? 'text-[var(--app-primary)] opacity-100'
                  : 'text-[var(--app-fg-faint)] opacity-0 group-hover:opacity-100 hover:text-[var(--app-fg)]',
              )}
            >
              {tab.pinned ? <PinOff className="h-3 w-3" /> : <Pin className="h-3 w-3" />}
            </button>

            {!tab.pinned && tabs.length > 1 ? (
              <button
                type="button"
                onClick={() => handleClose(tab)}
                aria-label={`${t.tabs.close} ${tab.title}`}
                className="cursor-pointer rounded p-0.5 text-[var(--app-fg-faint)] opacity-70 transition-opacity hover:bg-[var(--app-surface-muted)] hover:text-[var(--app-fg)] hover:opacity-100"
              >
                <X className="h-3 w-3" />
              </button>
            ) : null}
          </div>
        )
      })}

      <button
        type="button"
        onClick={() => navigate(reviewsHref)}
        title={t.tabs.openInbox}
        aria-label={t.tabs.openInbox}
        className="ml-1 inline-flex h-6 w-6 shrink-0 cursor-pointer items-center justify-center rounded-md text-[var(--app-fg-muted)] transition-colors hover:bg-[var(--app-surface)] hover:text-[var(--app-fg)]"
      >
        <Plus className="h-3.5 w-3.5" />
      </button>
    </div>
  )
}
