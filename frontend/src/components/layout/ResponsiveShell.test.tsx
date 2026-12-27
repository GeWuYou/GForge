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

  it('AppSelect enforces single-line truncation classes on trigger and value wrapper', () => {
    render(
      <AppSelect
        value="a"
        onValueChange={vi.fn()}
        triggerTestId="test-select"
        ariaLabel="Demo select"
        options={[{ value: 'a', label: 'A very long workspace display title that must not wrap' }]}
      />,
    )

    const trigger = screen.getByTestId('test-select')
    expect(trigger.className).toContain('min-w-0')
    expect(trigger.className).toContain('whitespace-nowrap')
    expect(trigger.className).toContain('overflow-hidden')
    const valueWrapper = trigger.querySelector('span.truncate')
    expect(valueWrapper).not.toBeNull()
  })

  it('WorkspaceSwitcher switches workspaces and triggers register/manage in expanded and collapsed modes', () => {
    const onSelect = vi.fn()
    const onRegister = vi.fn()
    const onManageAll = vi.fn()

    const { rerender } = render(
      <WorkspaceSwitcher
        workspaces={sampleWorkspaces}
        activeSlug="alpha-game"
        onSelect={onSelect}
        onRegister={onRegister}
        onManageAll={onManageAll}
      />,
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
      <WorkspaceSwitcher
        workspaces={sampleWorkspaces}
        activeSlug="beta-game"
        collapsed
        onSelect={onSelect}
        onRegister={onRegister}
        onManageAll={onManageAll}
      />,
    )
    const collapsedTrigger = screen.getByTestId('workspace-switcher')
    expect(collapsedTrigger).toHaveTextContent('BP')
    fireEvent.click(collapsedTrigger)
    fireEvent.click(screen.getByText('Manage all workspaces'))
    expect(onManageAll).toHaveBeenCalledTimes(1)
  })

  it('AppShellHeader contains no workspace-switcher select and renders workspace breadcrumb on lab routes', () => {
    render(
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
      </MemoryRouter>,
    )

    expect(screen.queryByTestId('workspace-switcher')).toBeNull()
    expect(screen.getByText('Alpha Studio Project With Long Title')).toBeInTheDocument()
    expect(screen.getByText('Palette Lab')).toBeInTheDocument()
  })

  it('AppShellMobileBottomNav renders navigation items and opens more drawer', () => {
    const onOpenMore = vi.fn()
    render(
      <MemoryRouter>
        <AppShellMobileBottomNav
          pathname="/w/alpha-game/palette"
          paletteHref="/w/alpha-game/palette"
          hasUpdate
          onOpenMore={onOpenMore}
        />
      </MemoryRouter>,
    )

    expect(screen.getByText('Doctor')).toBeInTheDocument()
    expect(screen.getByText('Palette')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'More' }))
    expect(onOpenMore).toHaveBeenCalledTimes(1)
  })

  it('CommandPalette supports ArrowDown, ArrowUp, and Enter keyboard navigation', () => {
    const queryClient = new QueryClient()
    useAppStore.getState().setCommandOpen(true)

    render(
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={['/doctor']}>
          <CommandPalette workspaces={sampleWorkspaces} paletteHref="/w/alpha-game/palette" />
        </MemoryRouter>
      </QueryClientProvider>,
    )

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
