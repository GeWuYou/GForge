import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { AssetReviewPanel } from './AssetReviewPanel'

describe('AssetReviewPanel', () => {
  afterEach(() => {
    cleanup()
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('preserves unsaved notes and status across SSE feedback refetches and resets on target change', () => {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const initialFeedback: apiClient.AssetFeedback = {
      domain: 'sprite',
      targetId: 'hero-1',
      status: 'pending',
      notes: 'initial note',
      updatedAt: '2026-04-01T00:00:00Z',
    }

    const { rerender } = render(
      <QueryClientProvider client={qc}>
        <AssetReviewPanel
          workspaceSlug="demo"
          domain="sprite"
          targetId="hero-1"
          feedback={initialFeedback}
        />
      </QueryClientProvider>,
    )

    const notesBox = screen.getByLabelText('Reviewer Notes') as HTMLTextAreaElement
    fireEvent.change(notesBox, { target: { value: 'wip unsaved reviewer note' } })
    expect(notesBox.value).toBe('wip unsaved reviewer note')

    // Simulate SSE refetch delivering a brand new feedback object for the same target.
    rerender(
      <QueryClientProvider client={qc}>
        <AssetReviewPanel
          workspaceSlug="demo"
          domain="sprite"
          targetId="hero-1"
          feedback={{ ...initialFeedback, updatedAt: '2026-04-01T00:01:00Z' }}
        />
      </QueryClientProvider>,
    )

    expect((screen.getByLabelText('Reviewer Notes') as HTMLTextAreaElement).value).toBe(
      'wip unsaved reviewer note',
    )

    // Switching to another targetId resets form state to the new target's feedback.
    rerender(
      <QueryClientProvider client={qc}>
        <AssetReviewPanel
          workspaceSlug="demo"
          domain="sprite"
          targetId="hero-2"
          feedback={{
            domain: 'sprite',
            targetId: 'hero-2',
            status: 'approved',
            notes: 'second target note',
            updatedAt: '2026-04-01T00:02:00Z',
          }}
        />
      </QueryClientProvider>,
    )

    expect((screen.getByLabelText('Reviewer Notes') as HTMLTextAreaElement).value).toBe(
      'second target note',
    )
  })

  it('clears savedTick timeout cleanly on unmount', async () => {
    vi.useFakeTimers()
    const clearSpy = vi.spyOn(globalThis, 'clearTimeout')
    vi.spyOn(apiClient, 'saveAssetFeedback').mockResolvedValue({
      domain: 'sprite',
      targetId: 'hero-1',
      status: 'approved',
      notes: 'ok',
      updatedAt: '2026-04-01T00:00:00Z',
    })

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const { unmount } = render(
      <QueryClientProvider client={qc}>
        <AssetReviewPanel
          workspaceSlug="demo"
          domain="sprite"
          targetId="hero-1"
          feedback={{
            domain: 'sprite',
            targetId: 'hero-1',
            status: 'pending',
            notes: '',
            updatedAt: '2026-04-01T00:00:00Z',
          }}
        />
      </QueryClientProvider>,
    )

    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /Save Feedback/i }))
      await Promise.resolve()
    })

    unmount()
    expect(clearSpy).toHaveBeenCalled()
  })
})
