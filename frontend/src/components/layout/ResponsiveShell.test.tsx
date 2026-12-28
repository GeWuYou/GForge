import * as Tooltip from '@radix-ui/react-tooltip'
import { WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { AppShell } from '@/app/AppShell'
import { useAppStore } from '@/app/store'
import { AppSelect } from '@/components/AppSelect'
import { useLocaleStore } from '@/locales'
import { AppShellHeader } from './AppShellHeader'
import { AppShellMobileBottomNav } from './AppShellMobileBottomNav'
import { AppShellMoreSheet } from './AppShellMoreSheet'
import { AppShellSidebar } from './AppShellSidebar'
import { CommandPalette } from './CommandPalette'
import { WorkspaceSwitcher } from './WorkspaceSwitcher'

vi.mock('@/api/useRealtimeStream', () => ({
  useRealtimeStream: vi.fn(),
}))

const sampleWorkspaces: apiClient.WorkspaceSummary[] = [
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

function mockViewport(width: number) {
  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    value: vi.fn().mockImplementation((query: string) => {
      const minMatch = /min-width:\s*(\d+)px/.exec(query)
      const maxMatch = /max-width:\s*(\d+)px/.exec(query)
      const minOk = minMatch ? width >= Number(minMatch[1]) : true
      const maxOk = maxMatch ? width <= Number(maxMatch[1]) : true
      return {
        matches: minOk && maxOk,
        media: query,
        onchange: null,
        addListener: vi.fn(),
        removeListener: vi.fn(),
        addEventListener: vi.fn(),
        removeEventListener: vi.fn(),
        dispatchEvent: vi.fn(),
      }
    }),
  })
}

describe('ResponsiveShell components', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
    useAppStore.getState().setCommandOpen(false)
    useAppStore.getState().setSidebarCollapsed(false)
  })

  afterEach(() => {
    cleanup()
    vi.restoreAllMocks()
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

    fireEvent.click(trigger)
    fireEvent.click(screen.getByText('Register Workspace'))
    expect(onRegister).toHaveBeenCalledTimes(1)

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

  it('AppShellHeader removes mobile hamburger menu and renders compact mobile workspace pill + desktop breadcrumb', () => {
    const onOpenMoreSheet = vi.fn()
    render(
      <Tooltip.Provider>
        <MemoryRouter>
          <AppShellHeader
            currentPageLabel="Palette Lab"
            isLabRoute
            activeWorkspace={sampleWorkspaces[0]}
            sidebarCollapsed={false}
            onToggleSidebar={vi.fn()}
            onOpenMoreSheet={onOpenMoreSheet}
            onOpenCommandPalette={vi.fn()}
          />
        </MemoryRouter>
      </Tooltip.Provider>,
    )

    expect(screen.queryByTestId('workspace-switcher')).toBeNull()
    expect(screen.queryByRole('button', { name: 'Open navigation menu' })).toBeNull()
    const mobilePill = screen.getByTestId('mobile-header-workspace-pill')
    expect(mobilePill).toHaveTextContent('Alpha Studio Project With Long Title')
    fireEvent.click(mobilePill)
    expect(onOpenMoreSheet).toHaveBeenCalledTimes(1)
    expect(screen.getByText('Palette Lab')).toBeInTheDocument()
  })

  it('AppShellMobileBottomNav renders 5 slots (Reviews, Palette, Sprites, Audio, More) and highlights More on overflow routes', () => {
    const onOpenMore = vi.fn()
    const { rerender } = render(
      <MemoryRouter>
        <AppShellMobileBottomNav
          pathname="/w/alpha-game/palette"
          paletteHref="/w/alpha-game/palette"
          spriteHref="/w/alpha-game/sprites"
          audioHref="/w/alpha-game/audio"
          reviewsHref="/w/alpha-game/reviews"
          hasUpdate
          pendingReviewCount={3}
          onOpenMore={onOpenMore}
        />
      </MemoryRouter>,
    )

    expect(screen.getByText('Reviews')).toBeInTheDocument()
    expect(screen.getByText('Palette')).toBeInTheDocument()
    expect(screen.getByText('Sprites')).toBeInTheDocument()
    expect(screen.getByText('Audio')).toBeInTheDocument()
    expect(screen.getByLabelText('3 pending review items')).toHaveTextContent('3')
    const moreBtn = screen.getByRole('button', { name: 'More' })
    expect(moreBtn).toHaveAttribute('data-active', 'false')
    fireEvent.click(moreBtn)
    expect(onOpenMore).toHaveBeenCalledTimes(1)

    rerender(
      <MemoryRouter>
        <AppShellMobileBottomNav
          pathname="/doctor"
          paletteHref="/w/alpha-game/palette"
          spriteHref="/w/alpha-game/sprites"
          audioHref="/w/alpha-game/audio"
          reviewsHref="/w/alpha-game/reviews"
          hasUpdate={false}
          pendingReviewCount={0}
          onOpenMore={onOpenMore}
        />
      </MemoryRouter>,
    )
    expect(screen.getByRole('button', { name: 'More' })).toHaveAttribute('data-active', 'true')
  })

  it('AppShellMoreSheet renders bottom sheet with workspace switcher, 2-col overflow tiles, and preferences', () => {
    const onOpenChange = vi.fn()
    render(
      <Tooltip.Provider>
        <WorkbenchUiProvider locale="en">
          <MemoryRouter>
            <AppShellMoreSheet
              open
              onOpenChange={onOpenChange}
              pathname="/w/alpha-game/ui-chrome"
              uiChromeHref="/w/alpha-game/ui-chrome"
              portraitHref="/w/alpha-game/portraits"
              mediaQaHref="/w/alpha-game/media-qa"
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
        </WorkbenchUiProvider>
      </Tooltip.Provider>,
    )

    const sheet = screen.getByTestId('mobile-more-sheet')
    expect(sheet).toBeInTheDocument()
    expect(screen.getByTestId('mobile-workspace-switcher')).toBeInTheDocument()
    expect(screen.getByText('UI Chrome Lab')).toBeInTheDocument()
    expect(screen.getByText('Portrait Rig Lab')).toBeInTheDocument()
    expect(screen.getByText('Media & VFX QA')).toBeInTheDocument()
    expect(screen.getByText('Doctor & Workspaces')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Light' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Dark' })).toBeInTheDocument()
  })

  it('AppShell route transition from /w/alpha-game/reviews to /doctor at 1280px does not auto-expand collapsed sidebar', async () => {
    mockViewport(1280)
    useAppStore.getState().setSidebarCollapsed(true)

    vi.spyOn(apiClient, 'listWorkspaces').mockResolvedValue({ workspaces: sampleWorkspaces })
    vi.spyOn(apiClient, 'getHealth').mockResolvedValue({
      status: 'ok',
      version: '0.8.0',
      gitCommit: 'abc1234',
      startedAt: '2026-01-01T00:00:00Z',
    })
    vi.spyOn(apiClient, 'getDaemonStatus').mockResolvedValue({
      running: true,
      managedBy: 'standalone',
      version: '0.8.0',
      url: 'http://127.0.0.1:4173',
      watchedWorkspaces: ['alpha-game'],
    })
    vi.spyOn(apiClient, 'checkUpdate').mockResolvedValue({
      currentVersion: '0.8.0',
      latestVersion: '0.8.0',
      latestTag: 'v0.8.0',
      updateAvailable: false,
      updated: false,
      action: 'none',
      message: 'up to date',
    })
    vi.spyOn(apiClient, 'getWorkspaceContext').mockResolvedValue({
      projectId: 'alpha-game',
      name: sampleWorkspaces[0].name,
      engine: 'godot4',
      activeCheckout: 'primary',
      reviewStoreUri: 'local://project',
      previewStoreUri: 'local://project',
      studioPath: '/w/alpha-game/reviews',
      studioUrl: 'http://127.0.0.1:4173/w/alpha-game/reviews',
      countsByDomain: {},
      stagedBatches: 0,
      reviewSummary: {
        total: 0,
        pending: 0,
        approved: 0,
        revise: 0,
        dropped: 0,
        failedGates: 0,
        changedVsHead: 0,
        stale: 0,
        storeUri: 'local://project',
      },
    })

    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={['/w/alpha-game/reviews']}>
          <Routes>
            <Route element={<AppShell />}>
              <Route path="/w/:slug/reviews" element={<div>Reviews Content</div>} />
              <Route path="/doctor" element={<div>Doctor Content</div>} />
            </Route>
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    )

    expect(screen.getByText('Reviews Content')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Expand sidebar' })).toBeInTheDocument()

    // Navigate to /doctor -> sidebar MUST remain collapsed!
    fireEvent.click(screen.getByRole('link', { name: 'Doctor & Workspaces' }))
    expect(await screen.findByText('Doctor Content')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Expand sidebar' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Collapse sidebar' })).toBeNull()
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
    expect(screen.getAllByRole('option')[0]).toHaveAttribute('aria-selected', 'true')

    fireEvent.keyDown(input, { key: 'ArrowDown' })
    expect(screen.getAllByRole('option')[1]).toHaveAttribute('aria-selected', 'true')

    fireEvent.keyDown(input, { key: 'ArrowUp' })
    expect(screen.getAllByRole('option')[0]).toHaveAttribute('aria-selected', 'true')

    const initialTheme = useAppStore.getState().theme
    fireEvent.change(input, { target: { value: 'Toggle Light / Dark' } })
    expect(screen.getAllByRole('option')).toHaveLength(1)
    fireEvent.keyDown(input, { key: 'Enter' })

    expect(useAppStore.getState().theme).not.toBe(initialTheme)
    expect(useAppStore.getState().commandOpen).toBe(false)
  })
})
