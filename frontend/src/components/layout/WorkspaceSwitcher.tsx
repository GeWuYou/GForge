import { useMemo, useState } from 'react'
import * as Popover from '@radix-ui/react-popover'
import * as Tooltip from '@radix-ui/react-tooltip'
import { Check, ChevronsUpDown, FolderGit2, GitBranch, Plus, Search, Settings2 } from 'lucide-react'
import type { WorkspaceContextResponse, WorkspaceSummary } from '@/api/client'
import { AppBadge } from '@/components/AppBadge'
import { AppScrollArea } from '@/components/AppScrollArea'
import { cn } from '@/components/cn'
import { useI18n } from '@/locales'

export interface WorkspaceSwitcherProps {
  workspaces: readonly WorkspaceSummary[]
  activeSlug: string
  workspaceContext?: WorkspaceContextResponse
  onSwitchCheckout?: (checkoutId: string) => void
  collapsed?: boolean
  onSelect: (slug: string) => void
  onRegister: () => void
  onManageAll: () => void
  triggerTestId?: string
}

function getMonogram(name?: string): string {
  const clean = (name ?? '').trim()
  if (!clean) return ''
  const parts = clean.split(/[\s_-]+/).filter(Boolean)
  if (parts.length >= 2) {
    return `${parts[0][0] ?? ''}${parts[1][0] ?? ''}`.toUpperCase()
  }
  return clean.slice(0, 2).toUpperCase()
}

export function WorkspaceSwitcher({
  workspaces,
  activeSlug,
  workspaceContext,
  onSwitchCheckout,
  collapsed = false,
  onSelect,
  onRegister,
  onManageAll,
  triggerTestId = 'workspace-switcher',
}: WorkspaceSwitcherProps) {
  const { t } = useI18n()
  const [open, setOpen] = useState(false)
  const [filter, setFilter] = useState('')

  const activeWorkspace = useMemo(
    () => workspaces.find((ws) => ws.slug === activeSlug) ?? null,
    [workspaces, activeSlug],
  )

  const filteredWorkspaces = useMemo(() => {
    const q = filter.trim().toLowerCase()
    if (!q) return workspaces
    return workspaces.filter(
      (ws) =>
        ws.name.toLowerCase().includes(q) ||
        ws.slug.toLowerCase().includes(q) ||
        ws.engine.toLowerCase().includes(q),
    )
  }, [workspaces, filter])

  const handleOpenChange = (next: boolean) => {
    setOpen(next)
    if (!next) setFilter('')
  }

  const handleSelect = (slug: string) => {
    setOpen(false)
    setFilter('')
    onSelect(slug)
  }

  const triggerLabel = activeWorkspace?.name ?? t.nav.noWorkspaceSelected
  const monogram = getMonogram(activeWorkspace?.name)

  const expandedTrigger = (
    <button
      type="button"
      data-testid={triggerTestId}
      aria-label={`${t.nav.workspaceSwitcher}: ${triggerLabel}`}
      className="flex w-full cursor-pointer items-center gap-2.5 rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)] px-2.5 py-2 text-left transition-colors hover:border-[var(--app-primary-border)] hover:bg-[var(--app-surface-hover)]"
    >
      <span className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-[var(--app-primary-border)] bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]">
        <FolderGit2 className="h-4 w-4" />
      </span>
      <span className="min-w-0 flex-1">
        <span className="flex items-center justify-between gap-1.5">
          <span className="truncate text-xs font-semibold text-[var(--app-fg)]">
            {triggerLabel}
          </span>
          <ChevronsUpDown className="h-3.5 w-3.5 shrink-0 text-[var(--app-fg-muted)]" />
        </span>
        <span className="block truncate text-[11px] text-[var(--app-fg-muted)]">
          {activeWorkspace
            ? workspaceContext?.branch
              ? `${activeWorkspace.engine} · ${workspaceContext.branch}`
              : `${activeWorkspace.engine} · ${activeWorkspace.paletteCount} ${t.doctor.workspacePalettes}`
            : t.nav.registerWorkspaceShortcut}
        </span>
      </span>
    </button>
  )

  const collapsedTrigger = (
    <button
      type="button"
      data-testid={triggerTestId}
      aria-label={`${t.nav.workspaceSwitcher}: ${triggerLabel}`}
      className="mx-auto flex h-10 w-10 cursor-pointer items-center justify-center rounded-xl border border-[var(--app-border)] bg-[var(--app-surface-muted)] text-xs font-semibold text-[var(--app-primary-text)] transition-colors hover:border-[var(--app-primary-border)] hover:bg-[var(--app-primary-soft)]"
    >
      {monogram ? (
        <span className="tracking-tight">{monogram}</span>
      ) : (
        <FolderGit2 className="h-4 w-4" />
      )}
    </button>
  )

  return (
    <Popover.Root open={open} onOpenChange={handleOpenChange}>
      {collapsed ? (
        <Tooltip.Provider delayDuration={200}>
          <Tooltip.Root>
            <Tooltip.Trigger asChild>
              <Popover.Trigger asChild>{collapsedTrigger}</Popover.Trigger>
            </Tooltip.Trigger>
            <Tooltip.Portal>
              <Tooltip.Content
                side="right"
                sideOffset={8}
                className="z-50 rounded-lg border border-[var(--app-border)] bg-[var(--app-surface-raised)] px-2.5 py-1.5 text-xs font-medium text-[var(--app-fg)] shadow-[var(--app-shadow-floating)]"
              >
                {triggerLabel}
              </Tooltip.Content>
            </Tooltip.Portal>
          </Tooltip.Root>
        </Tooltip.Provider>
      ) : (
        <Popover.Trigger asChild>{expandedTrigger}</Popover.Trigger>
      )}

      <Popover.Portal>
        <Popover.Content
          side={collapsed ? 'right' : 'bottom'}
          align="start"
          sideOffset={6}
          className="app-popover-motion z-50 w-64 rounded-[var(--app-radius-surface)] border border-[var(--app-border)] bg-[var(--app-surface-raised)] p-1.5 text-[var(--app-fg)] shadow-[var(--app-shadow-floating)]"
        >
          {workspaces.length > 3 ? (
            <div className="relative mb-1.5 px-1 pt-0.5">
              <Search className="pointer-events-none absolute top-2.5 left-3 h-3.5 w-3.5 text-[var(--app-fg-muted)]" />
              <input
                type="text"
                value={filter}
                onChange={(e) => setFilter(e.target.value)}
                placeholder={t.nav.searchWorkspaces}
                aria-label={t.nav.searchWorkspaces}
                className="h-8 w-full rounded-[var(--app-radius-control)] border border-[var(--app-border-control)] bg-[var(--app-surface)] pr-2.5 pl-8 text-xs text-[var(--app-fg)] placeholder:text-[var(--app-fg-faint)]"
              />
            </div>
          ) : null}

          <AppScrollArea className="max-h-56" viewportClassName="space-y-0.5">
            {filteredWorkspaces.length === 0 ? (
              <div className="px-2.5 py-3 text-center text-xs text-[var(--app-fg-muted)]">
                {workspaces.length === 0 ? t.nav.noWorkspaceSelected : t.nav.noMatchingWorkspaces}
              </div>
            ) : (
              filteredWorkspaces.map((ws) => {
                const isActive = ws.slug === activeSlug
                return (
                  <button
                    key={ws.slug}
                    type="button"
                    onClick={() => handleSelect(ws.slug)}
                    className={cn(
                      'flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg px-2 py-1.5 text-left transition-colors',
                      isActive
                        ? 'bg-[var(--app-primary-soft)] text-[var(--app-primary-text)]'
                        : 'text-[var(--app-fg)] hover:bg-[var(--app-surface-hover)]',
                    )}
                  >
                    <span className="flex min-w-0 flex-1 items-center gap-2">
                      <span className="inline-flex h-4 w-4 shrink-0 items-center justify-center">
                        {isActive ? (
                          <Check className="h-3.5 w-3.5 text-[var(--app-primary)]" />
                        ) : null}
                      </span>
                      <span className="min-w-0 flex-1">
                        <span className="block truncate text-xs font-medium">{ws.name}</span>
                        <span className="block truncate font-mono text-[10px] text-[var(--app-fg-faint)]">
                          {ws.slug}
                        </span>
                      </span>
                    </span>
                    <AppBadge tone="info" className="shrink-0">
                      {ws.engine}
                    </AppBadge>
                  </button>
                )
              })
            )}
          </AppScrollArea>

          {workspaceContext && (workspaceContext.checkouts?.length ?? 0) > 0 ? (
            <div className="mt-1.5 space-y-1 border-t border-[var(--app-border)] pt-1.5">
              <div className="px-2 text-[10px] font-semibold tracking-wider text-[var(--app-fg-faint)] uppercase">
                {t.contextMeta.checkoutsTitle}
              </div>
              {workspaceContext.checkouts?.map((co) => (
                <button
                  key={co.checkoutId}
                  type="button"
                  onClick={() => {
                    setOpen(false)
                    onSwitchCheckout?.(co.checkoutId)
                  }}
                  className={cn(
                    'flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg px-2 py-1 text-left text-[11px] transition-colors',
                    co.isActive
                      ? 'bg-[var(--app-primary-soft)] font-medium text-[var(--app-primary-text)]'
                      : 'text-[var(--app-fg-muted)] hover:bg-[var(--app-surface-hover)] hover:text-[var(--app-fg)]',
                  )}
                >
                  <span className="flex min-w-0 items-center gap-1.5">
                    <GitBranch className="h-3 w-3 shrink-0" />
                    <span className="truncate font-mono">{co.branch || co.checkoutId}</span>
                  </span>
                  <AppBadge tone={co.isActive ? 'primary' : 'neutral'}>{co.label}</AppBadge>
                </button>
              ))}
              <div className="space-y-0.5 px-2 pt-1 font-mono text-[10px] text-[var(--app-fg-faint)]">
                <div className="truncate" title={workspaceContext.reviewStoreUri}>
                  {t.contextMeta.reviewStore}: {workspaceContext.reviewStoreUri}
                </div>
                <div className="truncate" title={workspaceContext.previewStoreUri}>
                  {t.contextMeta.previewStore}: {workspaceContext.previewStoreUri}
                </div>
              </div>
            </div>
          ) : null}

          <div className="mt-1.5 space-y-0.5 border-t border-[var(--app-border)] pt-1.5">
            <button
              type="button"
              onClick={() => {
                setOpen(false)
                onRegister()
              }}
              className="flex w-full cursor-pointer items-center gap-2 rounded-lg px-2.5 py-1.5 text-left text-xs font-medium text-[var(--app-primary-text)] transition-colors hover:bg-[var(--app-primary-soft)]"
            >
              <Plus className="h-3.5 w-3.5 shrink-0" />
              <span className="truncate">{t.doctor.registerWorkspace}</span>
            </button>
            <button
              type="button"
              onClick={() => {
                setOpen(false)
                onManageAll()
              }}
              className="flex w-full cursor-pointer items-center gap-2 rounded-lg px-2.5 py-1.5 text-left text-xs text-[var(--app-fg-muted)] transition-colors hover:bg-[var(--app-surface-hover)] hover:text-[var(--app-fg)]"
            >
              <Settings2 className="h-3.5 w-3.5 shrink-0" />
              <span className="truncate">{t.nav.manageAllWorkspaces}</span>
            </button>
          </div>
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  )
}
