import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { useLocaleStore } from '@/locales'
import { StudioJobsDrawer, WorkspaceContextDrawer } from './StudioDrawers'

vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client')
  return {
    ...actual,
    listJobs: vi.fn(),
    submitWorkspaceJob: vi.fn(),
    cancelJob: vi.fn(),
  }
})

describe('StudioJobsDrawer & WorkspaceContextDrawer', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
    vi.mocked(apiClient.listJobs).mockResolvedValue({
      jobs: [
        {
          id: 'job-1',
          workspaceSlug: 'demo',
          kind: 'ui_bake',
          targetId: 'hud-kit',
          params: { target: 'godot4', compress: true },
          status: 'failed',
          progressPct: 100,
          message: 'Export failed',
          logs: ['starting export'],
          createdAt: '2026-04-01T00:00:00Z',
        },
      ],
    })
    vi.mocked(apiClient.submitWorkspaceJob).mockResolvedValue({
      id: 'job-2',
      workspaceSlug: 'demo',
      kind: 'ui_bake',
      targetId: 'hud-kit',
      params: { target: 'godot4', compress: true },
      status: 'queued',
      progressPct: 0,
      message: 'Queued',
      logs: [],
      createdAt: '2026-04-01T00:02:00Z',
    })
  })

  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('submits parameterized jobs via launcher and retries failed jobs with original targetId & params', async () => {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <WorkbenchUiProvider locale="en">
        <QueryClientProvider client={qc}>
          <StudioJobsDrawer open onOpenChange={vi.fn()} workspaceSlug="demo" />
        </QueryClientProvider>
      </WorkbenchUiProvider>,
    )

    // Retry existing failed job -> must forward persisted targetId and params
    const retryBtn = await screen.findByRole('button', { name: /Retry/i })
    fireEvent.click(retryBtn)

    await waitFor(() => {
      expect(apiClient.submitWorkspaceJob).toHaveBeenCalledWith('demo', {
        kind: 'ui_bake',
        targetId: 'hud-kit',
        params: { target: 'godot4', compress: true },
      })
    })

    // Expand launcher, switch to Advanced JSON mode, and submit a new parameterized job
    fireEvent.click(screen.getByRole('button', { name: /Run Tool \/ Pipeline Job/i }))
    fireEvent.change(screen.getByPlaceholderText(/e\.g\./i), {
      target: { value: 'hero-idle' },
    })
    fireEvent.click(screen.getByTestId('job-launcher-json-toggle'))
    fireEvent.change(screen.getByLabelText(/Parameters \(JSON\)/i), {
      target: { value: '{"dryRun":true}' },
    })
    fireEvent.click(screen.getByRole('button', { name: /Enqueue Job/i }))

    await waitFor(() => {
      expect(apiClient.submitWorkspaceJob).toHaveBeenCalledWith('demo', {
        kind: 'audio_render',
        targetId: 'hero-idle',
        params: { dryRun: true },
      })
    })
  })

  it('renders actual Style Bible Markdown and formatted Provenance JSON in WorkspaceContextDrawer', () => {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const context: apiClient.WorkspaceContextResponse = {
      projectId: 'demo',
      name: 'Demo Game',
      engine: 'godot4',
      branch: 'main',
      activeCheckout: 'primary',
      reviewStoreUri: 'local://project',
      previewStoreUri: 'local://project',
      styleBible: 'docs/STYLE_BIBLE.md',
      styleBibleContent: '# Art Direction\n- Warm rim highlights\n- Crisp 1px silhouettes',
      provenance: 'docs/PROVENANCE.json',
      provenanceContent: '{"license":"CC-BY-4.0","assets":3}',
      studioPath: '/w/demo/overview',
      studioUrl: 'http://127.0.0.1:4173/w/demo/overview',
      countsByDomain: {},
      stagedBatches: 0,
      warnings: [],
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
    }

    const { rerender } = render(
      <WorkbenchUiProvider locale="en">
        <QueryClientProvider client={qc}>
          <WorkspaceContextDrawer kind="styleBible" onClose={vi.fn()} context={context} />
        </QueryClientProvider>
      </WorkbenchUiProvider>,
    )

    expect(screen.getByText('Art Direction')).toBeInTheDocument()
    expect(screen.getByText('Warm rim highlights')).toBeInTheDocument()

    rerender(
      <WorkbenchUiProvider locale="en">
        <QueryClientProvider client={qc}>
          <WorkspaceContextDrawer kind="provenance" onClose={vi.fn()} context={context} />
        </QueryClientProvider>
      </WorkbenchUiProvider>,
    )

    expect(screen.getByText(/"license": "CC-BY-4\.0"/)).toBeInTheDocument()
  })

  it('renders default SOURCE.md provenance and style bible content even when explicit paths are omitted', () => {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const context: apiClient.WorkspaceContextResponse = {
      projectId: 'demo',
      name: 'Demo Game',
      engine: 'godot4',
      branch: 'main',
      activeCheckout: 'primary',
      reviewStoreUri: 'local://project',
      previewStoreUri: 'local://project',
      styleBibleContent: '# Default Bible\n- Crisp contrast',
      provenanceContent: '# Provenance\n| Domain | Asset | Path | SHA-256 |',
      studioPath: '/w/demo/overview',
      studioUrl: 'http://127.0.0.1:4173/w/demo/overview',
      countsByDomain: {},
      stagedBatches: 0,
      warnings: [],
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
    }

    const { rerender } = render(
      <WorkbenchUiProvider locale="en">
        <QueryClientProvider client={qc}>
          <WorkspaceContextDrawer kind="provenance" onClose={vi.fn()} context={context} />
        </QueryClientProvider>
      </WorkbenchUiProvider>,
    )

    expect(screen.getByText('SOURCE.md')).toBeInTheDocument()
    expect(screen.getByText(/# Provenance/)).toBeInTheDocument()

    rerender(
      <WorkbenchUiProvider locale="en">
        <QueryClientProvider client={qc}>
          <WorkspaceContextDrawer kind="styleBible" onClose={vi.fn()} context={context} />
        </QueryClientProvider>
      </WorkbenchUiProvider>,
    )

    expect(screen.getByText('STYLE_BIBLE.md')).toBeInTheDocument()
    expect(screen.getByText('Default Bible')).toBeInTheDocument()
  })
})
