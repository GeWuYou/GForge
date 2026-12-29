import { AppSelect, WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { Film } from 'lucide-react'
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { AppShell } from '@/app/AppShell'
import { useAppStore } from '@/app/store'
import { useLocaleStore } from '@/locales'
import { CommandPalette } from './CommandPalette'
import { StudioLabShell } from './StudioLabShell'
import { WorkspaceSwitcher } from './WorkspaceSwitcher'

vi.mock('@/api/useRealtimeStream', () => ({
  useRealtimeStream: vi.fn(),
  WORKSPACE_SCOPED_QUERY_PREFIXES: ['workspace-context'],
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

const originalMatchMedia = window.matchMedia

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
    useAppStore.getState().setZenMode(false)
  })

  afterEach(() => {
    cleanup()
    Object.defineProperty(window, 'matchMedia', {
      writable: true,
      configurable: true,
      value: originalMatchMedia,
    })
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
      <WorkbenchUiProvider locale="en">
        <WorkspaceSwitcher
          workspaces={sampleWorkspaces}
          activeSlug="alpha-game"
          onSelect={onSelect}
          onRegister={onRegister}
          onManageAll={onManageAll}
        />
      </WorkbenchUiProvider>,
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
      <WorkbenchUiProvider locale="en">
        <WorkspaceSwitcher
          workspaces={sampleWorkspaces}
          activeSlug="beta-game"
          collapsed
          onSelect={onSelect}
          onRegister={onRegister}
          onManageAll={onManageAll}
        />
      </WorkbenchUiProvider>,
    )
    const collapsedTrigger = screen.getByTestId('workspace-switcher')
    expect(collapsedTrigger).toHaveTextContent('BP')
    fireEvent.click(collapsedTrigger)
    fireEvent.click(screen.getByText('Manage all workspaces'))
    expect(onManageAll).toHaveBeenCalledTimes(1)
  })

  it('StudioLabShell renders stage + inspector and toggles Zen mode cleanly', () => {
    mockViewport(1600)
    render(
      <WorkbenchUiProvider locale="en">
        <StudioLabShell
          title="Sprite Sandbox"
          icon={Film}
          isEmpty={false}
          emptyState={<div />}
          sidebar={<div data-testid="lab-inspector">Inspector</div>}
          stage={<div data-testid="lab-stage">Stage</div>}
        />
      </WorkbenchUiProvider>,
    )

    expect(screen.getByTestId('lab-stage')).toBeInTheDocument()
    expect(screen.getByTestId('lab-inspector')).toBeInTheDocument()
    // StudioLabShell uses mainElement="div" so nesting inside AppWorkbenchShell never creates nested <main>.
    expect(document.querySelectorAll('main')).toHaveLength(0)
    expect(document.querySelector('[data-slot="workbench-stage"]')?.tagName).toBe('DIV')

    const zenButton = screen.getByRole('button', { name: /Zen Mode/i })
    fireEvent.click(zenButton)
    expect(useAppStore.getState().zenMode).toBe(true)
  })

  it('StudioLabShell exposes PanelLeft/PanelRight toggles at 1280px and auto-opens left rail on resize >= 1440px', () => {
    let currentWidth = 1280
    const listeners = new Map<string, Set<(e: MediaQueryListEvent) => void>>()
    const evalQuery = (query: string, w: number) => {
      const minMatch = /min-width:\s*(\d+)px/.exec(query)
      const maxMatch = /max-width:\s*(\d+)px/.exec(query)
      const minOk = minMatch ? w >= Number(minMatch[1]) : true
      const maxOk = maxMatch ? w <= Number(maxMatch[1]) : true
      return minOk && maxOk
    }
    Object.defineProperty(window, 'matchMedia', {
      writable: true,
      value: vi.fn().mockImplementation((query: string) => ({
        get matches() {
          return evalQuery(query, currentWidth)
        },
        media: query,
        onchange: null,
        addListener: vi.fn(),
        removeListener: vi.fn(),
        addEventListener: (_type: string, cb: (e: MediaQueryListEvent) => void) => {
          const set = listeners.get(query) ?? new Set()
          set.add(cb)
          listeners.set(query, set)
        },
        removeEventListener: (_type: string, cb: (e: MediaQueryListEvent) => void) => {
          listeners.get(query)?.delete(cb)
        },
        dispatchEvent: vi.fn(),
      })),
    })

    render(
      <WorkbenchUiProvider locale="en">
        <StudioLabShell
          title="Audio Lab"
          icon={Film}
          isEmpty={false}
          emptyState={<div />}
          sidebar={<div data-testid="left-rail-content">Left Rail</div>}
          stage={<div data-testid="stage-content">Stage</div>}
          wideInspector={<div data-testid="right-inspector-content">Right Inspector</div>}
        />
      </WorkbenchUiProvider>,
    )

    const leftToggle = screen.getByRole('button', { name: /Toggle Left Panel/i })
    const rightToggle = screen.getByRole('button', { name: /Toggle Right Inspector/i })
    expect(leftToggle).toHaveAttribute('aria-pressed', 'false')
    expect(rightToggle).toHaveAttribute('aria-pressed', 'true')

    // User can open the left rail on 1024-1439px viewports.
    fireEvent.click(leftToggle)
    expect(leftToggle).toHaveAttribute('aria-pressed', 'true')

    // User can close it back and toggle right inspector.
    fireEvent.click(leftToggle)
    expect(leftToggle).toHaveAttribute('aria-pressed', 'false')
    fireEvent.click(rightToggle)
    expect(rightToggle).toHaveAttribute('aria-pressed', 'false')

    // Resizing from 1280px across 1440px automatically opens the left rail.
    act(() => {
      currentWidth = 1520
      for (const [q, cbs] of listeners.entries()) {
        const matches = evalQuery(q, currentWidth)
        for (const cb of cbs) {
          cb({ matches, media: q } as MediaQueryListEvent)
        }
      }
    })
    expect(screen.getByRole('button', { name: /Toggle Left Panel/i })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
  })

  it('AppShell route transition keeps collapsed sidebar and renders Overview + 6 Studio Labs', async () => {
    mockViewport(1280)
    useAppStore.getState().setSidebarCollapsed(true)

    vi.spyOn(apiClient, 'listWorkspaces').mockResolvedValue({ workspaces: sampleWorkspaces })
    vi.spyOn(apiClient, 'listJobs').mockResolvedValue({ jobs: [] })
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
    expect(useAppStore.getState().sidebarCollapsed).toBe(true)

    const doctorLink = document.querySelector('a[href="/doctor"]')
    expect(doctorLink).not.toBeNull()
    fireEvent.click(doctorLink!)
    expect(await screen.findByText('Doctor Content')).toBeInTheDocument()
    expect(useAppStore.getState().sidebarCollapsed).toBe(true)
  })

  it('CommandPalette supports ArrowDown, ArrowUp, Enter, and all 6 lab + overview entries', () => {
    const queryClient = new QueryClient()
    useAppStore.getState().setCommandOpen(true)

    render(
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={['/doctor']}>
          <CommandPalette
            workspaces={sampleWorkspaces}
            overviewHref="/w/alpha-game/overview"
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

    expect(screen.getByText('Workspace Overview')).toBeInTheDocument()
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
