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
  getWorkspaceBudgets: vi.fn(),
  getWorkspaceBuildPlan: vi.fn(),
  runWorkspaceBuild: vi.fn(),
  getWorkspaceSbom: vi.fn(),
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
    vi.mocked(apiClient.getWorkspaceBudgets).mockResolvedValue({
      workspaceSlug: 'demo-game',
      vramFormat: 'BC7',
      passed: true,
      totalVramBytes: 67_108_864,
      totalVramMb: 64,
      maxTotalVramMb: 256,
      vramUtilizationPct: 25,
      totalAudioBytes: 8_388_608,
      totalAudioMb: 8,
      maxAudioBankMb: 64,
      audioUtilizationPct: 12.5,
      textureCount: 14,
      audioCount: 6,
      passCount: 4,
      failCount: 0,
      assets: [],
      findings: [],
    })
    vi.mocked(apiClient.getWorkspaceBuildPlan).mockResolvedValue({
      workspaceSlug: 'demo-game',
      topologicalOrder: ['palette-export', 'atlas-pack'],
      steps: [
        {
          step: { id: 'palette-export', domain: 'palette', action: 'export' },
          order: 0,
          cacheKey: 'sha256:aaa',
          inputCount: 2,
          cached: true,
        },
        {
          step: { id: 'atlas-pack', domain: 'sprite', action: 'pack' },
          order: 1,
          cacheKey: 'sha256:bbb',
          inputCount: 4,
          cached: false,
        },
      ],
    })
    vi.mocked(apiClient.runWorkspaceBuild).mockResolvedValue({
      workspaceSlug: 'demo-game',
      dryRun: false,
      noCache: false,
      passed: true,
      stepsTotal: 2,
      cacheHits: 1,
      executed: 1,
      skipped: 0,
      durationMs: 135,
      steps: [],
      artifacts: ['exports/atlas.png'],
    })
    vi.mocked(apiClient.getWorkspaceSbom).mockImplementation(async (_slug, format = 'json') => ({
      workspaceSlug: 'demo-game',
      format,
      generatedAt: '2026-04-01T00:00:00Z',
      assetCount: 10,
      licensedCount: 8,
      unlicensedCount: 2,
      aiDisclosedCount: 7,
      missingAiDisclosureCount: 1,
      licenseBreakdown: { 'CC-BY-4.0': 5, 'CC0-1.0': 3 },
      originBreakdown: { human: 6, ai_assisted: 4 },
      entries: [],
      document: { bomFormat: format, components: [] },
    }))
  })

  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('renders summary KPIs, quick lab cards, Wave 3 cards (budgets/DAG/SBOM), runs CI/GC/Build, and exports SBOM', async () => {
    const createObjUrl = vi.fn(() => 'blob:sbom-url')
    const revokeObjUrl = vi.fn()
    Object.defineProperty(URL, 'createObjectURL', { writable: true, value: createObjUrl })
    Object.defineProperty(URL, 'revokeObjectURL', { writable: true, value: revokeObjUrl })

    renderOverview()

    expect(await screen.findByText(/Demo Game · Workspace Overview/i)).toBeInTheDocument()
    expect(screen.getByText('Hero Walk')).toBeInTheDocument()

    // Wave 3 cards render VRAM/Audio AppMeters, Build Pipeline DAG, and SBOM Summary
    expect(await screen.findByText('BC7')).toBeInTheDocument()
    expect(screen.getAllByRole('meter').length).toBe(2)
    expect(screen.getByText('Within Budget')).toBeInTheDocument()
    expect(screen.getByText(/1\. palette-export/i)).toBeInTheDocument()
    expect(screen.getByText(/50% cached/i)).toBeInTheDocument()
    expect(screen.getByText('CC-BY-4.0: 5')).toBeInTheDocument()

    // Trigger Build Pipeline run
    fireEvent.click(screen.getByRole('button', { name: /Run Build/i }))
    await waitFor(() => {
      expect(apiClient.runWorkspaceBuild).toHaveBeenCalledWith('demo-game', {})
    })
    expect(await screen.findByText('Build Passed')).toBeInTheDocument()
    expect(screen.getByText(/2 steps · 1 cached · 1 ran · 135 ms/i)).toBeInTheDocument()

    // Trigger CycloneDX & SPDX SBOM exports
    fireEvent.click(screen.getByRole('button', { name: /Export CycloneDX/i }))
    await waitFor(() => {
      expect(apiClient.getWorkspaceSbom).toHaveBeenCalledWith('demo-game', 'cyclonedx')
    })
    fireEvent.click(screen.getByRole('button', { name: /Export SPDX/i }))
    await waitFor(() => {
      expect(apiClient.getWorkspaceSbom).toHaveBeenCalledWith('demo-game', 'spdx')
    })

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
