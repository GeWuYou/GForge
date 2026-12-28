import * as Tooltip from '@radix-ui/react-tooltip'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { WorkspaceSummary } from '@/api/client'
import { useAppStore } from '@/app/store'
import { AppSelect } from '@/components/AppSelect'
import { useLocaleStore } from '@/locales'
import { AppShellHeader } from './AppShellHeader'
import { AppShellMobileBottomNav } from './AppShellMobileBottomNav'
import { AppShellSidebar } from './AppShellSidebar'
import { CommandPalette } from './CommandPalette'
import { WorkspaceSwitcher } from './WorkspaceSwitcher'

const sampleWorkspaces: WorkspaceSummary[] = [
  {
    slug: 'alpha-game',
    name: 'Alpha Studio Project With Long Title',
    path: '/projects/alpha-game',
    engine: 'godot4',
    paletteCount: 3,
    registeredAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-01-01T00:00:00Z',
  },
  {
    slug: 'beta-game',
    name: 'Beta Project',
    path: '/projects/beta-game',
    engine: 'gframework',
    paletteCount: 1,
    registeredAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-01-01T00:00:00Z',
  },
]

describe('ResponsiveShell components', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
    useAppStore.getState().setCommandOpen(false)
  })

  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('AppSelect enforces single-line truncation classes and bounded layout width', () => {
    render(
      <AppSelect
        layout="compact"
        value="a"
        onValueChange={vi.fn()}
        triggerTestId="test-select"
        ariaLabel="Demo select"
        options={[{ value: 'a', label: 'A very long workspace display title that must not wrap' }]}
      />,
    )

    const trigger = screen.getByTestId('test-select')
    expect(trigger.className).toContain('min-w-0')
    expect(trigger.className).toContain('[&>span]:truncate')
    expect(trigger.className).toContain('w-[var(--app-select-compact-w)]')
  })

  it('WorkspaceSwitcher switches workspaces and triggers register/manage in expanded and collapsed modes', () => {
    const onSelect = vi.fn()
    const onRegister = vi.fn()
    const onManageAll = vi.fn()

    const { rerender } = render(
      <Tooltip.Provider>
        <WorkspaceSwitcher
          workspaces={sampleWorkspaces}
          activeSlug="alpha-game"
          onSelect={onSelect}
          onRegister={onRegister}
          onManageAll={onManageAll}
        />
      </Tooltip.Provider>,
    )

    const trigger = screen.getByTestId('workspace-switcher')
    expect(trigger).toHaveTextContent('Alpha Studio Project With Long Title')
    expect(trigger).toHaveTextContent('godot4 · 3 Palettes')

    fireEvent.click(trigger)
    fireEvent.click(screen.getByText('Beta Project'))
    expect(onSelect).toHaveBeenCalledWith('beta-game')

    // Re-open to test Register Workspace action
    fireEvent.click(trigger)
    fireEvent.click(screen.getByText('Register Workspace'))
    expect(onRegister).toHaveBeenCalledTimes(1)

    // Collapsed mode renders monogram avatar trigger
    rerender(
      <Tooltip.Provider>
        <WorkspaceSwitcher
          workspaces={sampleWorkspaces}
          activeSlug="beta-game"
          collapsed
          onSelect={onSelect}
          onRegister={onRegister}
          onManageAll={onManageAll}
        />
      </Tooltip.Provider>,
    )
    const collapsedTrigger = screen.getByTestId('workspace-switcher')
    expect(collapsedTrigger).toHaveTextContent('BP')
    fireEvent.click(collapsedTrigger)
    fireEvent.click(screen.getByText('Manage all workspaces'))
    expect(onManageAll).toHaveBeenCalledTimes(1)
  })

  it('AppShellHeader contains no workspace-switcher select and renders workspace breadcrumb on lab routes', () => {
    render(
      <Tooltip.Provider>
        <MemoryRouter>
          <AppShellHeader
            currentPageLabel="Palette Lab"
            isLabRoute
            activeWorkspace={sampleWorkspaces[0]}
            sidebarCollapsed={false}
            onToggleSidebar={vi.fn()}
            onOpenMobileMenu={vi.fn()}
            onOpenCommandPalette={vi.fn()}
          />
        </MemoryRouter>
      </Tooltip.Provider>,
    )

    expect(screen.queryByTestId('workspace-switcher')).toBeNull()
    expect(screen.getByText('Alpha Studio Project With Long Title')).toBeInTheDocument()
    expect(screen.getByText('Palette Lab')).toBeInTheDocument()
  })

  it('AppShellMobileBottomNav renders 4 tabs and opens more drawer', () => {
    const onOpenMore = vi.fn()
    render(
      <MemoryRouter>
        <AppShellMobileBottomNav
          pathname="/w/alpha-game/palette"
          paletteHref="/w/alpha-game/palette"
          spriteHref="/w/alpha-game/sprites"
          reviewsHref="/w/alpha-game/reviews"
          hasUpdate
          pendingReviewCount={3}
          onOpenMore={onOpenMore}
        />
      </MemoryRouter>,
    )

    expect(screen.getByText('Palette')).toBeInTheDocument()
    expect(screen.getByText('Sprites')).toBeInTheDocument()
    expect(screen.getByText('Reviews')).toBeInTheDocument()
    expect(screen.getByLabelText('3 pending review items')).toHaveTextContent('3')
    fireEvent.click(screen.getByRole('button', { name: 'More' }))
    expect(onOpenMore).toHaveBeenCalledTimes(1)
  })

  it('AppShellSidebar renders 6 Studio Labs & Operations groups with Review Inbox pending badge', () => {
    render(
      <Tooltip.Provider>
        <MemoryRouter>
          <AppShellSidebar
            collapsed={false}
            pathname="/w/alpha-game/reviews"
            paletteHref="/w/alpha-game/palette"
            uiChromeHref="/w/alpha-game/ui-chrome"
            spriteHref="/w/alpha-game/sprites"
            audioHref="/w/alpha-game/audio"
            portraitHref="/w/alpha-game/portraits"
            mediaQaHref="/w/alpha-game/media-qa"
            reviewsHref="/w/alpha-game/reviews"
            pendingReviewCount={5}
            workspaces={sampleWorkspaces}
            activeSlug="alpha-game"
            onWorkspaceSelect={vi.fn()}
            onRegisterWorkspace={vi.fn()}
            onManageWorkspaces={vi.fn()}
            displayVersion="v0.4.0"
            hasUpdate={false}
            onOpenUpdateModal={vi.fn()}
          />
        </MemoryRouter>
      </Tooltip.Provider>,
    )

    expect(screen.getByText('Studio Labs')).toBeInTheDocument()
    expect(screen.getByText('Operations')).toBeInTheDocument()
    expect(screen.getByText('UI Chrome Lab')).toBeInTheDocument()
    expect(screen.getByText('Sprite Sandbox')).toBeInTheDocument()
    expect(screen.getByText('Audio Lab')).toBeInTheDocument()
    expect(screen.getByText('Portrait Rig Lab')).toBeInTheDocument()
    expect(screen.getByText('Media & VFX QA')).toBeInTheDocument()
    expect(screen.getByText('Review Inbox')).toBeInTheDocument()
    expect(screen.getByLabelText('5 pending review items')).toHaveTextContent('5')
  })

  it('CommandPalette supports ArrowDown, ArrowUp, Enter, and all 6 lab jump entries', () => {
    const queryClient = new QueryClient()
    useAppStore.getState().setCommandOpen(true)

    render(
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={['/doctor']}>
          <CommandPalette
            workspaces={sampleWorkspaces}
            paletteHref="/w/alpha-game/palette"
            uiChromeHref="/w/alpha-game/ui-chrome"
            spriteHref="/w/alpha-game/sprites"
            audioHref="/w/alpha-game/audio"
            portraitHref="/w/alpha-game/portraits"
            mediaQaHref="/w/alpha-game/media-qa"
            reviewsHref="/w/alpha-game/reviews"
          />
        </MemoryRouter>
      </QueryClientProvider>,
    )

    expect(screen.getByText('UI Chrome Lab')).toBeInTheDocument()
    expect(screen.getByText('Sprite Sandbox')).toBeInTheDocument()
    expect(screen.getByText('Audio Lab')).toBeInTheDocument()
    expect(screen.getByText('Portrait Rig Lab')).toBeInTheDocument()
    expect(screen.getByText('Media & VFX QA')).toBeInTheDocument()
    expect(screen.getByText('Review Inbox')).toBeInTheDocument()

    const input = screen.getByPlaceholderText(/Jump to page/i)
    const options = screen.getAllByRole('option')
    expect(options[0]).toHaveAttribute('aria-selected', 'true')

    fireEvent.keyDown(input, { key: 'ArrowDown' })
    expect(screen.getAllByRole('option')[1]).toHaveAttribute('aria-selected', 'true')

    fireEvent.keyDown(input, { key: 'ArrowUp' })
    expect(screen.getAllByRole('option')[0]).toHaveAttribute('aria-selected', 'true')

    // Filter to theme toggle and press Enter
    const initialTheme = useAppStore.getState().theme
    fireEvent.change(input, { target: { value: 'Toggle Light / Dark' } })
    expect(screen.getAllByRole('option')).toHaveLength(1)
    fireEvent.keyDown(input, { key: 'Enter' })

    expect(useAppStore.getState().theme).not.toBe(initialTheme)
    expect(useAppStore.getState().commandOpen).toBe(false)
  })
})
