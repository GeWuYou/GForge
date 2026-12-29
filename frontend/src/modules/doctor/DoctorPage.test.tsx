import { TooltipProvider, WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { useLocaleStore } from '@/locales'
import { DoctorPage } from './DoctorPage'

vi.mock('@/api/client', () => ({
  getDaemonStatus: vi.fn(async () => ({
    running: true,
    pid: 4242,
    url: 'http://127.0.0.1:4173',
    version: '0.1.0',
    dataDir: '/home/dev/.local/share/gforge',
    stateDir: '/home/dev/.local/state/gforge',
    watchedWorkspaces: ['sample-game'],
  })),
  listWorkspaces: vi.fn(async () => ({
    workspaces: [
      {
        slug: 'sample-game',
        name: 'Sample Game',
        path: '/projects/sample-game',
        engine: 'godot4',
        paletteCount: 2,
        registeredAt: '2026-01-01T00:00:00Z',
        updatedAt: '2026-01-01T00:00:00Z',
      },
    ],
  })),
  listDeliveries: vi.fn(async () => ({
    deliveries: [
      {
        id: 'del-1',
        workspaceSlug: 'sample-game',
        domain: 'palette',
        targetId: 'highland',
        title: 'Highland Biome Export',
        summary: '5 assets exported',
        studioUrl: 'http://127.0.0.1:4173/w/sample-game/palette/highland',
        artifactPaths: ['out/highland.cube'],
        createdAt: '2026-01-01T00:00:00Z',
      },
    ],
  })),
  getDoctorReport: vi.fn(async () => ({
    version: '0.1.0',
    goos: 'linux',
    goarch: 'amd64',
    cgoEnabled: false,
    checkedAt: '2026-01-01T00:00:00Z',
    tools: [
      {
        name: 'godot',
        status: 'available',
        path: '/usr/bin/godot',
        version: '4.4.1',
        license: 'MIT',
      },
      {
        name: 'aseprite',
        status: 'missing',
        license: 'EULA',
      },
    ],
    plugins: [
      {
        name: 'gforge-audio',
        version: '1.0.0',
        license: 'MIT',
        description: 'Procedural SFX pipeline',
        executable: '/usr/local/bin/gforge-audio',
        commands: [{ name: 'bake', summary: 'Bake bank' }],
      },
    ],
  })),
  registerWorkspace: vi.fn(async () => ({
    slug: 'new-game',
    name: 'New Game',
    path: '/projects/new-game',
    engine: 'godot4',
    paletteCount: 0,
    registeredAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-01-01T00:00:00Z',
  })),
  deleteWorkspace: vi.fn(async () => ({ deleted: true })),
}))

function renderDoctorPage() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <TooltipProvider>
      <WorkbenchUiProvider locale="en">
        <QueryClientProvider client={queryClient}>
          <MemoryRouter initialEntries={['/doctor']}>
            <DoctorPage />
          </MemoryRouter>
        </QueryClientProvider>
      </WorkbenchUiProvider>
    </TooltipProvider>,
  )
}

describe('DoctorPage', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
  })

  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('renders daemon status, workspaces, deliveries, tools, and plugins', async () => {
    renderDoctorPage()

    expect(await screen.findByText('4242')).toBeInTheDocument()
    expect(screen.getByText('Sample Game')).toBeInTheDocument()
    expect(screen.getByText('Highland Biome Export')).toBeInTheDocument()
    expect(screen.getByText('godot')).toBeInTheDocument()
    expect(screen.getByText('gforge-audio')).toBeInTheDocument()
  })

  it('opens the Register Workspace modal', async () => {
    renderDoctorPage()
    const btn = await screen.findByRole('button', { name: /Register Workspace/i })
    fireEvent.click(btn)

    await waitFor(() => {
      expect(screen.getByText('Register Local Workspace')).toBeInTheDocument()
    })
  })

  it('requires ConfirmDialog confirmation before unregistering a workspace', async () => {
    renderDoctorPage()
    const unregBtn = await screen.findByRole('button', { name: /Unregister Sample Game/i })
    fireEvent.click(unregBtn)

    expect(apiClient.deleteWorkspace).not.toHaveBeenCalled()
    expect(await screen.findByRole('alertdialog')).toBeInTheDocument()

    // Cancel closes the confirmation without deleting
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(apiClient.deleteWorkspace).not.toHaveBeenCalled()

    // Re-open and confirm triggers deleteWorkspace
    fireEvent.click(unregBtn)
    const dialog = await screen.findByRole('alertdialog')
    fireEvent.click(
      dialog.querySelector('button[class*="danger"]') ??
        screen.getByRole('button', { name: 'Unregister' }),
    )
    await waitFor(() => {
      expect(apiClient.deleteWorkspace).toHaveBeenCalledWith('sample-game')
    })
  })
})
