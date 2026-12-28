import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { useLocaleStore } from '@/locales'
import { ReviewInboxPage } from './ReviewInboxPage'

vi.mock('@/api/client', () => ({
  listWorkspaceReviews: vi.fn(),
  getWorkspaceReviewSummary: vi.fn(),
  listStagedBatches: vi.fn(),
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
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={['/w/demo-game/reviews']}>
        <Routes>
          <Route path="/w/:slug/reviews" element={<ReviewInboxPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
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
      return { reviews: filtered }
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
    vi.mocked(apiClient.listStagedBatches).mockResolvedValue({ batches: [] })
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

  it('renders KPIs, filters by domain, links to labs, and shows recent deliveries', async () => {
    renderReviews()

    expect(await screen.findByText('Highland Theme')).toBeInTheDocument()
    expect(screen.getByText('Main HUD Chrome')).toBeInTheDocument()
    expect(screen.getByText('Scout Sheet')).toBeInTheDocument()
    expect(screen.getByText('Starter SFX Pack')).toBeInTheDocument()
    expect(screen.getByText('Commander Bust')).toBeInTheDocument()
    expect(screen.getByText('Core VFX Manifest')).toBeInTheDocument()
    expect(screen.getByText('HUD Export')).toBeInTheDocument()

    // Filter to UI Chrome domain only
    fireEvent.click(screen.getByRole('button', { name: 'UI Chrome' }))
    await waitFor(() => {
      expect(screen.queryByText('Highland Theme')).toBeNull()
      expect(screen.getByText('Main HUD Chrome')).toBeInTheDocument()
    })
    expect(screen.getByText('1 fail(s)')).toBeInTheDocument()

    const openLink = screen.getByRole('link', { name: /Open in Lab/i })
    expect(openLink).toHaveAttribute('href', '/w/demo-game/ui-chrome/hud-main')

    // Filter to Audio, Portrait, and Media QA domains
    fireEvent.click(screen.getByRole('button', { name: 'Audio' }))
    expect(await screen.findByText('Starter SFX Pack')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /Open in Lab/i })).toHaveAttribute(
      'href',
      '/w/demo-game/audio/starter-sfx',
    )

    fireEvent.click(screen.getByRole('button', { name: 'Portrait' }))
    expect(await screen.findByText('Commander Bust')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /Open in Lab/i })).toHaveAttribute(
      'href',
      '/w/demo-game/portraits/commander-bust',
    )

    fireEvent.click(screen.getByRole('button', { name: 'Media QA' }))
    expect(await screen.findByText('Core VFX Manifest')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /Open in Lab/i })).toHaveAttribute(
      'href',
      '/w/demo-game/media-qa/vfx-core',
    )
  })
})
