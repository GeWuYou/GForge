import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { TooltipProvider, WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { useLocaleStore } from '@/locales'
import { PipelineInspectorPage } from './PipelineInspectorPage'
import {
  computeImpactCone,
  layoutBuildDag,
  layoutDependencyGraph,
  layoutRecipeGraph,
} from './graphLayout'

vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client')
  return {
    ...actual,
    getWorkspaceGraph: vi.fn(),
    getWorkspaceBuildPlan: vi.fn(),
    runWorkspaceBuild: vi.fn(),
    getBuildCacheStatus: vi.fn(),
    pushBuildCache: vi.fn(),
    pullBuildCache: vi.fn(),
    pruneBuildCache: vi.fn(),
    listRecipes: vi.fn(),
    createSampleRecipe: vi.fn(),
    getRecipe: vi.fn(),
    saveRecipe: vi.fn(),
    deleteRecipe: vi.fn(),
    executeRecipe: vi.fn(),
  }
})

function renderPipeline(initialEntry = '/w/demo/pipeline') {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <TooltipProvider>
      <WorkbenchUiProvider locale="en">
        <QueryClientProvider client={qc}>
          <MemoryRouter initialEntries={[initialEntry]}>
            <Routes>
              <Route path="/w/:slug/pipeline" element={<PipelineInspectorPage />} />
              <Route path="/w/:slug/pipeline/:recipeId" element={<PipelineInspectorPage />} />
              <Route path="/w/:slug/palette/:id" element={<div data-testid="palette-route" />} />
            </Routes>
          </MemoryRouter>
        </QueryClientProvider>
      </WorkbenchUiProvider>
    </TooltipProvider>,
  )
}

describe('Wave 4 Pipeline Inspector & Graph Layout', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
  })

  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
    document.body.innerHTML = ''
  })

  it('computes deterministic layered layouts and upstream/downstream impact cones', () => {
    const nodes: apiClient.AssetGraphNode[] = [
      { id: 'palette:main', domain: 'palette', kind: 'spec', name: 'Main Theme' },
      { id: 'uichrome:hud', domain: 'uichrome', kind: 'spec', name: 'HUD Chrome' },
      { id: 'export:hud.png', domain: 'uichrome', kind: 'export', name: 'hud.png' },
    ]
    const edges: apiClient.AssetGraphEdge[] = [
      { from: 'palette:main', to: 'uichrome:hud', relation: 'palette-ref' },
      { from: 'uichrome:hud', to: 'export:hud.png', relation: 'exports' },
    ]

    const depLayout = layoutDependencyGraph(nodes, edges)
    expect(depLayout.nodes).toHaveLength(3)
    expect(depLayout.edges).toHaveLength(2)
    expect(depLayout.nodes.find((n) => n.id === 'palette:main')?.rank).toBe(0)
    expect(depLayout.nodes.find((n) => n.id === 'uichrome:hud')?.rank).toBe(1)
    expect(depLayout.nodes.find((n) => n.id === 'export:hud.png')?.rank).toBe(2)

    const cone = computeImpactCone('uichrome:hud', edges)
    expect(Array.from(cone.upstreamIds)).toEqual(['palette:main'])
    expect(Array.from(cone.downstreamIds)).toEqual(['export:hud.png'])
    expect(Array.from(cone.connectedEdgeIndices)).toEqual([0, 1])

    const buildLayout = layoutBuildDag([
      {
        step: { id: 'pal', domain: 'palette', action: 'export' },
        order: 0,
        cacheKey: 'k1',
        inputCount: 1,
        cached: true,
      },
      {
        step: { id: 'hud', domain: 'uichrome', action: 'export', dependsOn: ['pal'] },
        order: 1,
        cacheKey: 'k2',
        inputCount: 2,
        cached: false,
      },
    ])
    expect(buildLayout.nodes.find((n) => n.id === 'hud')?.rank).toBe(1)

    const recipeLayout = layoutRecipeGraph(
      [
        { id: 'src', op: 'source_image', label: 'Source' },
        { id: 'trim', op: 'crop_trim', label: 'Trim' },
      ],
      [{ from: 'src', to: 'trim' }],
    )
    expect(recipeLayout.nodes.find((n) => n.id === 'trim')?.rank).toBe(1)
    expect(recipeLayout.edges[0]?.path).toContain('M ')
  })

  it('renders Dependency Graph with impact cone highlighting and navigates to lab', async () => {
    vi.mocked(apiClient.getWorkspaceGraph).mockResolvedValue({
      workspaceSlug: 'demo',
      nodes: [
        {
          id: 'palette:forest',
          domain: 'palette',
          kind: 'spec',
          name: 'Forest Palette',
          path: '.gforge/palettes/forest.json',
        },
        {
          id: 'uichrome:panel',
          domain: 'uichrome',
          kind: 'spec',
          name: 'Panel Chrome',
          path: '.gforge/uichrome/panel.json',
        },
      ],
      edges: [
        {
          from: 'palette:forest',
          to: 'uichrome:panel',
          relation: 'palette-ref',
          stale: true,
        },
      ],
      brokenRefs: [],
      staleExports: [
        {
          code: 'STALE_EXPORT',
          severity: 'warning',
          domain: 'uichrome',
          sourceId: 'uichrome:panel',
          message: 'Panel chrome export is stale',
        },
      ],
      orphanFiles: [],
      stats: { nodeCount: 2, edgeCount: 1, brokenCount: 0, staleCount: 1, orphanCount: 0 },
    })

    renderPipeline('/w/demo/pipeline?tab=graph')
    expect(await screen.findByTestId('dependency-graph-svg')).toBeInTheDocument()

    const paletteNode = screen.getByRole('button', { name: /Forest Palette/i })
    fireEvent.click(paletteNode)

    expect(paletteNode).toHaveAttribute('data-impact-role', 'selected')
    expect(screen.getByRole('button', { name: /Panel Chrome/i })).toHaveAttribute(
      'data-impact-role',
      'downstream',
    )

    fireEvent.click(screen.getByRole('button', { name: /Open in Lab/i }))
    expect(await screen.findByTestId('palette-route')).toBeInTheDocument()
  })

  it('renders Build DAG & Cache tab, runs target build, syncs remote CAS, and prunes via ConfirmDialog', async () => {
    vi.mocked(apiClient.getWorkspaceGraph).mockResolvedValue({
      workspaceSlug: 'demo',
      nodes: [],
      edges: [],
      brokenRefs: [],
      staleExports: [],
      orphanFiles: [],
      stats: { nodeCount: 0, edgeCount: 0, brokenCount: 0, staleCount: 0, orphanCount: 0 },
    })
    vi.mocked(apiClient.getWorkspaceBuildPlan).mockResolvedValue({
      workspaceSlug: 'demo',
      topologicalOrder: ['bake-pal', 'bake-ui'],
      steps: [
        {
          step: { id: 'bake-pal', domain: 'palette', action: 'export' },
          order: 0,
          cacheKey: 'sha256:aaa111222333',
          inputCount: 2,
          cached: true,
        },
        {
          step: { id: 'bake-ui', domain: 'uichrome', action: 'export', dependsOn: ['bake-pal'] },
          order: 1,
          cacheKey: 'sha256:bbb444555666',
          inputCount: 3,
          cached: false,
        },
      ],
    })
    vi.mocked(apiClient.runWorkspaceBuild).mockResolvedValue({
      workspaceSlug: 'demo',
      dryRun: false,
      noCache: false,
      passed: true,
      stepsTotal: 1,
      cacheHits: 0,
      executed: 1,
      skipped: 0,
      durationMs: 145,
      artifacts: [],
      steps: [
        {
          stepId: 'bake-ui',
          domain: 'uichrome',
          action: 'export',
          status: 'executed',
          cacheKey: 'sha256:bbb444555666',
          cached: false,
          durationMs: 145,
        },
      ],
    })
    vi.mocked(apiClient.getBuildCacheStatus).mockResolvedValue({
      workspaceSlug: 'demo',
      remoteConfigured: true,
      remoteCasUri: 'file:///tmp/team-cas',
      stats: {
        cacheDir: '.gforge/cache',
        entryCount: 4,
        blobCount: 12,
        totalBytes: 2 * 1024 * 1024,
      },
      entries: [],
    })
    vi.mocked(apiClient.pushBuildCache).mockResolvedValue({
      workspaceSlug: 'demo',
      remoteUri: 'file:///tmp/team-cas',
      report: {
        direction: 'push',
        entriesScanned: 4,
        entriesSynced: 4,
        blobsUploaded: 3,
        blobsDownloaded: 0,
        blobsSkipped: 9,
        bytesTransferred: 40960,
      },
    })
    vi.mocked(apiClient.pruneBuildCache)
      .mockResolvedValueOnce({
        workspaceSlug: 'demo',
        report: {
          dryRun: true,
          entriesRemoved: 2,
          blobsRemoved: 5,
          bytesReclaimed: 102400,
          remainingBytes: 102400,
        },
      })
      .mockResolvedValueOnce({
        workspaceSlug: 'demo',
        report: {
          dryRun: false,
          entriesRemoved: 2,
          blobsRemoved: 5,
          bytesReclaimed: 102400,
          remainingBytes: 102400,
        },
      })

    renderPipeline('/w/demo/pipeline?tab=build')
    expect(await screen.findByTestId('build-dag-svg')).toBeInTheDocument()

    // Select bake-ui step & build single target
    fireEvent.click(screen.getByRole('button', { name: /bake-ui/i }))
    fireEvent.click(screen.getByRole('button', { name: /Build Target/i }))
    await waitFor(() => {
      expect(apiClient.runWorkspaceBuild).toHaveBeenCalledWith('demo', {
        target: 'bake-ui',
        noCache: false,
      })
    })
    expect(await screen.findByText('145 ms')).toBeInTheDocument()

    // Push to Remote CAS
    fireEvent.click(screen.getByRole('button', { name: /Push to Remote/i }))
    await waitFor(() => {
      expect(apiClient.pushBuildCache).toHaveBeenCalled()
    })

    // Prune Cache dry-run + ConfirmDialog execute
    fireEvent.click(screen.getByRole('button', { name: /Preview Prune/i }))
    const execBtn = await screen.findByRole('button', { name: /Execute Prune/i })
    fireEvent.click(execBtn)
    const confirmBtn = await screen.findByRole('button', { name: /Prune Cache/i })
    fireEvent.click(confirmBtn)
    await waitFor(() => {
      expect(apiClient.pruneBuildCache).toHaveBeenCalledTimes(2)
    })
  })

  it('renders Recipe Graph editor, previews selected node in MediaViewportCanvas, and exports', async () => {
    vi.mocked(apiClient.getWorkspaceGraph).mockResolvedValue({
      workspaceSlug: 'demo',
      nodes: [],
      edges: [],
      brokenRefs: [],
      staleExports: [],
      orphanFiles: [],
      stats: { nodeCount: 0, edgeCount: 0, brokenCount: 0, staleCount: 0, orphanCount: 0 },
    })
    vi.mocked(apiClient.listRecipes).mockResolvedValue({
      recipes: [
        {
          id: 'starter-cleanup',
          name: 'Starter Cleanup',
          nodeCount: 2,
          edgeCount: 1,
          outputCount: 1,
          filePath: '.gforge/recipes/starter-cleanup.json',
          studioUrl: '/w/demo/pipeline/starter-cleanup',
        },
      ],
    })
    vi.mocked(apiClient.getRecipe).mockResolvedValue({
      spec: {
        schemaVersion: 1,
        id: 'starter-cleanup',
        name: 'Starter Cleanup',
        nodes: [
          { id: 'src', op: 'source_image', label: 'Raw Sprite', params: { path: 'raw.png' } },
          { id: 'trim', op: 'crop_trim', label: 'Tight Trim', params: { alphaCutoff: 16 } },
        ],
        edges: [{ from: 'src', to: 'trim' }],
        outputs: [{ nodeId: 'trim', name: 'clean.png', format: 'png' }],
      },
      topologicalOrder: ['src', 'trim'],
      filePath: '.gforge/recipes/starter-cleanup.json',
      studioUrl: '/w/demo/pipeline/starter-cleanup',
    })
    vi.mocked(apiClient.executeRecipe).mockResolvedValue({
      recipeId: 'starter-cleanup',
      targetNodeId: 'trim',
      dryRun: false,
      passed: true,
      topologicalOrder: ['src', 'trim'],
      nodeResults: [
        {
          nodeId: 'trim',
          op: 'crop_trim',
          digest: 'abcdef1234567890',
          width: 64,
          height: 64,
          previewUrl: 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAAB',
        },
      ],
      outputs: [
        {
          name: 'clean.png',
          nodeId: 'trim',
          format: 'png',
          sha256: '1122334455667788',
          byteSize: 2048,
          previewUrl: 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAAB',
        },
      ],
    })

    renderPipeline('/w/demo/pipeline?tab=recipes')
    expect(await screen.findByTestId('recipe-dag-svg')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Tight Trim/i }))
    fireEvent.click(screen.getByRole('button', { name: /Preview Node/i }))

    await waitFor(() => {
      expect(apiClient.executeRecipe).toHaveBeenCalledWith('demo', 'starter-cleanup', {
        targetNodeId: 'trim',
        previewOnly: true,
        dryRun: false,
      })
    })
    expect(await screen.findByText('64×64')).toBeInTheDocument()
    expect(screen.getByRole('img', { name: 'trim' })).toHaveAttribute(
      'src',
      'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAAB',
    )
    expect(screen.getByText(/clean\.png/i)).toBeInTheDocument()
  })

  it('switches tabs cleanly away from deep-linked /w/:slug/pipeline/:recipeId URLs', async () => {
    vi.mocked(apiClient.getWorkspaceGraph).mockResolvedValue({
      workspaceSlug: 'demo',
      nodes: [
        {
          id: 'recipe:sample',
          domain: 'recipe',
          kind: 'spec',
          name: 'Sample Recipe',
          path: '.gforge/recipes/sample.recipe.json',
        },
      ],
      edges: [],
      brokenRefs: [],
      staleExports: [],
      orphanFiles: [],
      stats: { nodeCount: 1, edgeCount: 0, brokenCount: 0, staleCount: 0, orphanCount: 0 },
    })
    vi.mocked(apiClient.getWorkspaceBuildPlan).mockResolvedValue({
      workspaceSlug: 'demo',
      topologicalOrder: ['bake-pal'],
      steps: [
        {
          step: { id: 'bake-pal', domain: 'palette', action: 'export' },
          order: 0,
          cacheKey: 'sha256:aaa111222333',
          inputCount: 1,
          cached: true,
        },
      ],
    })
    vi.mocked(apiClient.getBuildCacheStatus).mockResolvedValue({
      workspaceSlug: 'demo',
      remoteConfigured: false,
      stats: { cacheDir: '.gforge/cache', entryCount: 1, blobCount: 1, totalBytes: 1024 },
      entries: [],
    })
    vi.mocked(apiClient.listRecipes).mockResolvedValue({
      recipes: [
        {
          id: 'sample',
          name: 'Sample Recipe',
          nodeCount: 1,
          edgeCount: 0,
          outputCount: 0,
          filePath: '.gforge/recipes/sample.recipe.json',
          studioUrl: '/w/demo/pipeline/sample',
        },
      ],
    })
    vi.mocked(apiClient.getRecipe).mockResolvedValue({
      spec: {
        schemaVersion: 1,
        id: 'sample',
        name: 'Sample Recipe',
        nodes: [{ id: 'src', op: 'source_image', label: 'Source', params: { path: 'raw.png' } }],
        edges: [],
        outputs: [],
      },
      topologicalOrder: ['src'],
      filePath: '.gforge/recipes/sample.recipe.json',
      studioUrl: '/w/demo/pipeline/sample',
    })

    renderPipeline('/w/demo/pipeline/sample')
    expect(await screen.findByTestId('recipe-dag-svg')).toBeInTheDocument()

    // Switch to Dependency Graph tab
    fireEvent.click(screen.getByRole('button', { name: /Dependency Graph/i }))
    expect(await screen.findByTestId('dependency-graph-svg')).toBeInTheDocument()

    // Clicking recipe:* node in Dependency Graph exposes Open in Lab -> /w/demo/pipeline/sample
    fireEvent.click(screen.getByRole('button', { name: /Sample Recipe/i }))
    expect(screen.getByRole('button', { name: /Open in Lab/i })).toBeInTheDocument()

    // Switch to Build DAG tab
    fireEvent.click(screen.getByRole('button', { name: /Build DAG/i }))
    expect(await screen.findByTestId('build-dag-svg')).toBeInTheDocument()
  })
})
