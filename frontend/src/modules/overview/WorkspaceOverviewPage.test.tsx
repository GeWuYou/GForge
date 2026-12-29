import { WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { useLocaleStore } from '@/locales'
import { WorkspaceOverviewPage } from './WorkspaceOverviewPage'

vi.mock('@/api/client', () => ({
  getWorkspaceContext: vi.fn(),
  getWorkspaceGraph: vi.fn(),
  listWorkspaceReviews: vi.fn(),
  runWorkspaceCi: vi.fn(),
  runWorkspaceGc: vi.fn(),
}))

function renderOverview() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <WorkbenchUiProvider locale="en">
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={['/w/demo-game/overview']}>
          <Routes>
            <Route path="/w/:slug/overview" element={<WorkspaceOverviewPage />} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>
    </WorkbenchUiProvider>,
  )
}

describe('WorkspaceOverviewPage', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
    vi.mocked(apiClient.getWorkspaceContext).mockResolvedValue({
      projectId: 'demo-game',
      name: 'Demo Game',
      engine: 'godot4',
      branch: 'main',
      activeCheckout: 'primary',
      reviewStoreUri: 'local://project',
      previewStoreUri: 'local://project',
      studioPath: '/w/demo-game/overview',
      studioUrl: 'http://127.0.0.1:4173/w/demo-game/overview',
      countsByDomain: { palette: 2, sprite: 4, audio: 1 },
      stagedBatches: 0,
      warnings: ['Missing provenance entry'],
      reviewSummary: {
        total: 7,
        pending: 3,
        approved: 4,
        revise: 0,
        dropped: 0,
        failedGates: 1,
        changedVsHead: 2,
        stale: 0,
        storeUri: 'local://project',
      },
    })
    vi.mocked(apiClient.getWorkspaceGraph).mockResolvedValue({
      workspaceSlug: 'demo-game',
      nodes: [],
      edges: [],
      brokenRefs: [],
      staleExports: [],
      orphanFiles: [],
      stats: {
        nodeCount: 7,
        edgeCount: 4,
        brokenCount: 0,
        staleCount: 0,
        orphanCount: 1,
      },
    })
    vi.mocked(apiClient.listWorkspaceReviews).mockResolvedValue({
      reviews: [
        {
          domain: 'sprite',
          targetId: 'hero_walk',
          name: 'Hero Walk',
          auditPassed: true,
          failCount: 0,
          status: 'pending',
          updatedAt: '2026-01-01T00:00:00Z',
          studioPath: '/w/demo-game/sprites/hero_walk',
          studioUrl: 'http://127.0.0.1:4173/w/demo-game/sprites/hero_walk',
        },
      ],
      total: 1,
      page: 1,
      pageSize: 36,
      totalPages: 1,
    })
    vi.mocked(apiClient.runWorkspaceCi).mockResolvedValue({
      workspaceSlug: 'demo-game',
      passed: true,
      assetsChecked: 7,
      errorCount: 0,
      warningCount: 0,
      findings: [],
      durationMs: 42,
      checkedAt: '2026-01-01T00:00:00Z',
    })
    vi.mocked(apiClient.runWorkspaceGc).mockResolvedValue({
      workspaceSlug: 'demo-game',
      storeUri: 'local://project',
      dryRun: true,
      totalBlobs: 12,
      referencedBlobs: 10,
      orphanBlobs: 2,
      reclaimedBytes: 4096,
      deletedBlobs: [],
      orphanFiles: [],
    })
  })

  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('renders summary KPIs, quick lab cards, runs CI, runs GC preview, and toggles contact sheet', async () => {
    renderOverview()

    expect(await screen.findByText(/Demo Game · Workspace Overview/i)).toBeInTheDocument()
    expect(screen.getByText('Hero Walk')).toBeInTheDocument()

    const runCiButtons = screen.getAllByRole('button', { name: /Run CI/i })
    fireEvent.click(runCiButtons[0]!)
    await waitFor(() => {
      expect(apiClient.runWorkspaceCi).toHaveBeenCalledWith('demo-game', {
        checkProvenance: true,
        checkCrossDomain: true,
      })
    })
    expect(await screen.findByText('CI Passed')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /GC Preview/i }))
    await waitFor(() => {
      expect(apiClient.runWorkspaceGc).toHaveBeenCalledWith('demo-game', { dryRun: true })
    })
    expect(await screen.findByText(/4\.0 KB/i)).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Table View/i }))
    expect(screen.getByText('Hero Walk')).toBeInTheDocument()
  })
})
