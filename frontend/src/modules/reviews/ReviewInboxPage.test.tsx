import { TooltipProvider, WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { useLocaleStore } from '@/locales'
import { ReviewInboxPage } from './ReviewInboxPage'

vi.mock('@/api/client', () => ({
  listWorkspaceReviews: vi.fn(),
  getWorkspaceReviewSummary: vi.fn(),
  batchSaveAssetFeedback: vi.fn(),
  listDeliveries: vi.fn(),
  saveAssetFeedback: vi.fn(),
}))

const sampleReviews: apiClient.ReviewItem[] = [
  {
    domain: 'palette',
    targetId: 'highland',
    name: 'Highland Theme',
    status: 'pending',
    notes: 'Check night fog',
    auditPassed: true,
    failCount: 0,
    studioUrl: '/w/demo-game/palette/highland',
    updatedAt: '2026-01-01T00:00:00Z',
  },
  {
    domain: 'uichrome',
    targetId: 'hud-main',
    name: 'Main HUD Chrome',
    status: 'revise',
    notes: 'Boost left edge delta',
    auditPassed: false,
    failCount: 1,
    studioUrl: '/w/demo-game/ui-chrome/hud-main',
    updatedAt: '2026-01-01T00:00:00Z',
  },
  {
    domain: 'sprite',
    targetId: 'scout-sheet',
    name: 'Scout Sheet',
    status: 'approved',
    auditPassed: true,
    failCount: 0,
    studioUrl: '/w/demo-game/sprites/scout-sheet',
    updatedAt: '2026-01-01T00:00:00Z',
  },
  {
    domain: 'audio',
    targetId: 'starter-sfx',
    name: 'Starter SFX Pack',
    status: 'pending',
    auditPassed: true,
    failCount: 0,
    studioUrl: '/w/demo-game/audio/starter-sfx',
    updatedAt: '2026-01-01T00:00:00Z',
  },
  {
    domain: 'portrait',
    targetId: 'commander-bust',
    name: 'Commander Bust',
    status: 'pending',
    auditPassed: true,
    failCount: 0,
    studioUrl: '/w/demo-game/portraits/commander-bust',
    updatedAt: '2026-01-01T00:00:00Z',
  },
  {
    domain: 'mediaqa',
    targetId: 'vfx-core',
    name: 'Core VFX Manifest',
    status: 'revise',
    auditPassed: false,
    failCount: 2,
    studioUrl: '/w/demo-game/media-qa/vfx-core',
    updatedAt: '2026-01-01T00:00:00Z',
  },
]

function renderReviews() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <TooltipProvider>
      <WorkbenchUiProvider locale="en">
        <QueryClientProvider client={queryClient}>
          <MemoryRouter initialEntries={['/w/demo-game/reviews']}>
            <Routes>
              <Route path="/w/:slug/reviews" element={<ReviewInboxPage />} />
            </Routes>
          </MemoryRouter>
        </QueryClientProvider>
      </WorkbenchUiProvider>
    </TooltipProvider>,
  )
}

describe('ReviewInboxPage', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
    vi.mocked(apiClient.listWorkspaceReviews).mockImplementation(async (_slug, params) => {
      const filtered = sampleReviews.filter((r) => {
        if (params?.domain && r.domain !== params.domain) return false
        if (params?.status && r.status !== params.status) return false
        return true
      })
      return {
        reviews: filtered,
        total: filtered.length,
        page: params?.page ?? 1,
        pageSize: params?.pageSize ?? 25,
        totalPages: 1,
        presetCounts: {
          all: filtered.length,
          changed: 0,
          unreviewed: filtered.filter((r) => r.status === 'pending').length,
          revise: filtered.filter((r) => r.status === 'revise').length,
          failed: filtered.filter((r) => !r.auditPassed).length,
          staged: 0,
        },
      }
    })
    vi.mocked(apiClient.getWorkspaceReviewSummary).mockResolvedValue({
      total: sampleReviews.length,
      pending: 3,
      approved: 1,
      revise: 2,
      dropped: 0,
      failedGates: 2,
      changedVsHead: 0,
      stale: 0,
      storeUri: 'local://project',
    })
    vi.mocked(apiClient.batchSaveAssetFeedback).mockResolvedValue({ saved: [] })
    vi.mocked(apiClient.listDeliveries).mockResolvedValue({
      deliveries: [
        {
          id: 'del-1',
          workspaceSlug: 'demo-game',
          domain: 'uichrome',
          targetId: 'hud-main',
          title: 'HUD Export',
          studioUrl: 'http://127.0.0.1:4173/w/demo-game/ui-chrome/hud-main',
          createdAt: '2026-01-01T00:00:00Z',
        },
      ],
    })
    vi.mocked(apiClient.saveAssetFeedback).mockResolvedValue({
      domain: 'palette',
      targetId: 'highland',
      status: 'approved',
      notes: 'Check night fog',
      updatedAt: '2026-01-01T00:00:00Z',
    })
  })

  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('renders KPIs, queries server-side paginated reviews by domain, links to labs, and shows recent deliveries', async () => {
    renderReviews()

    const table = await screen.findByRole('table')
    expect(within(table).getByText('Highland Theme')).toBeInTheDocument()
    expect(within(table).getByText('Main HUD Chrome')).toBeInTheDocument()
    expect(within(table).getByText('Scout Sheet')).toBeInTheDocument()
    expect(within(table).getByText('Starter SFX Pack')).toBeInTheDocument()
    expect(within(table).getByText('Commander Bust')).toBeInTheDocument()
    expect(within(table).getByText('Core VFX Manifest')).toBeInTheDocument()
    expect(screen.getByText('HUD Export')).toBeInTheDocument()

    expect(apiClient.listWorkspaceReviews).toHaveBeenCalledWith(
      'demo-game',
      expect.objectContaining({ page: 1, pageSize: 25, preset: 'all', sort: 'name' }),
      expect.anything(),
    )

    const selectDomain = (label: string) => {
      fireEvent.click(screen.getByRole('combobox', { name: 'Domain' }))
      fireEvent.click(screen.getByRole('option', { name: label }))
    }

    // Filter to UI Chrome domain only
    selectDomain('UI Chrome')
    await waitFor(() => {
      const currentTable = screen.getByRole('table')
      expect(within(currentTable).queryByText('Highland Theme')).toBeNull()
      expect(within(currentTable).getByText('Main HUD Chrome')).toBeInTheDocument()
    })
    expect(within(screen.getByRole('table')).getByText('1 fail(s)')).toBeInTheDocument()

    const openLink = within(screen.getByRole('table')).getByRole('link', { name: /Open in Lab/i })
    expect(openLink).toHaveAttribute('href', '/w/demo-game/ui-chrome/hud-main')

    // Filter to Audio, Portrait, and Media QA domains
    selectDomain('Audio')
    await waitFor(() => {
      expect(within(screen.getByRole('table')).getByText('Starter SFX Pack')).toBeInTheDocument()
    })
    expect(
      within(screen.getByRole('table')).getByRole('link', { name: /Open in Lab/i }),
    ).toHaveAttribute('href', '/w/demo-game/audio/starter-sfx')

    selectDomain('Portrait')
    await waitFor(() => {
      expect(within(screen.getByRole('table')).getByText('Commander Bust')).toBeInTheDocument()
    })
    expect(
      within(screen.getByRole('table')).getByRole('link', { name: /Open in Lab/i }),
    ).toHaveAttribute('href', '/w/demo-game/portraits/commander-bust')

    selectDomain('Media QA')
    await waitFor(() => {
      expect(within(screen.getByRole('table')).getByText('Core VFX Manifest')).toBeInTheDocument()
    })
    expect(
      within(screen.getByRole('table')).getByRole('link', { name: /Open in Lab/i }),
    ).toHaveAttribute('href', '/w/demo-game/media-qa/vfx-core')
  })
})
