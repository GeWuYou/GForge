import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { useLocaleStore } from '@/locales'
import { ReviewPackModal } from './ReviewPackModal'

vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client')
  return {
    ...actual,
    exportReviewPack: vi.fn(),
    importReviewPack: vi.fn(),
    mergeReviewPack: vi.fn(),
  }
})

function renderModal() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <WorkbenchUiProvider locale="en">
      <QueryClientProvider client={qc}>
        <ReviewPackModal workspaceSlug="demo" open onOpenChange={vi.fn()} />
      </QueryClientProvider>
    </WorkbenchUiProvider>,
  )
}

describe('ReviewPackModal', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
    vi.mocked(apiClient.exportReviewPack).mockResolvedValue({
      outPath: '/tmp/demo.gforge-pack.zip',
      byteSize: 2048,
      sha256: 'abc1234567890def',
      manifest: {
        schemaVersion: 1,
        workspaceSlug: 'demo',
        exportedAt: '2026-04-01T00:00:00Z',
        reviewCount: 4,
        threadCount: 2,
        blobCount: 1,
        checksums: {},
      },
    })
    vi.mocked(apiClient.importReviewPack).mockResolvedValue({
      workspaceSlug: 'demo',
      packPath: '/tmp/in.zip',
      strategy: 'incoming',
      reviewsImported: 3,
      reviewsUnchanged: 1,
      annotationsImported: 1,
      repliesImported: 0,
      blobsImported: 1,
      conflicts: [],
    })
    vi.mocked(apiClient.mergeReviewPack).mockResolvedValue({
      workspaceSlug: 'demo',
      packPath: '/tmp/in.zip',
      strategy: 'strictest',
      reviewsImported: 1,
      reviewsUnchanged: 2,
      annotationsImported: 1,
      repliesImported: 0,
      blobsImported: 0,
      conflicts: [
        {
          domain: 'tileset',
          targetId: 'meadow',
          baseStatus: 'pending',
          localStatus: 'approved',
          incomingStatus: 'revise',
          resolvedStatus: 'revise',
          strategy: 'strictest',
        },
      ],
    })
  })

  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('exports a review pack and displays artifact path and counts', async () => {
    renderModal()
    fireEvent.change(screen.getByPlaceholderText(/Leave empty for default workspace pack path/i), {
      target: { value: '/tmp/demo.gforge-pack.zip' },
    })
    fireEvent.click(screen.getByRole('button', { name: /Export Review Pack/i }))

    await waitFor(() => {
      expect(apiClient.exportReviewPack).toHaveBeenCalledWith('demo', {
        outPath: '/tmp/demo.gforge-pack.zip',
        domain: undefined,
        includeBlobs: true,
      })
    })
    expect(await screen.findByText('/tmp/demo.gforge-pack.zip')).toBeInTheDocument()
  })

  it('imports a pack and runs 3-way merge displaying conflicts', async () => {
    renderModal()

    // Switch to Import mode
    fireEvent.click(screen.getByRole('button', { name: /^Import$/i }))
    const fileInput = screen.getByPlaceholderText(/Path to \.gforge-pack\.zip/i)
    fireEvent.change(fileInput, { target: { value: '/tmp/in.zip' } })
    fireEvent.click(screen.getByRole('button', { name: /Import Pack/i }))

    await waitFor(() => {
      expect(apiClient.importReviewPack).toHaveBeenCalledWith('demo', { file: '/tmp/in.zip' })
    })

    // Switch to 3-Way Merge mode
    fireEvent.click(screen.getByRole('button', { name: /3-Way Merge/i }))
    fireEvent.click(screen.getByRole('button', { name: /Merge Pack/i }))

    await waitFor(() => {
      expect(apiClient.mergeReviewPack).toHaveBeenCalledWith('demo', {
        file: '/tmp/in.zip',
        strategy: 'strictest',
      })
    })
    expect(await screen.findByText('tileset/meadow')).toBeInTheDocument()
    expect(screen.getByText(/approved vs revise/i)).toBeInTheDocument()
  })
})
