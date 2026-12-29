import { WorkbenchProviders } from '@gewuyou/gkit-ui'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useLocaleStore } from '@/locales'
import { CompareLightbox, type CompareTarget } from './CompareLightbox'

const sampleTarget: CompareTarget = {
  id: 'sprite:hero',
  workspaceSlug: 'demo',
  domain: 'sprite',
  name: 'Hero Idle',
  relPath: 'sprites/hero_idle.png',
  mimeType: 'image/png',
  previewUrl: '/blobs/after.png',
  headPreviewUrl: '/blobs/before.png',
  status: 'approved',
  annotations: [
    {
      id: 'ann-1',
      kind: 'pin',
      coords: { x: 0.25, y: 0.5 },
      body: 'Check boot silhouette',
      author: 'reviewer',
      createdAt: '2026-01-01T00:00:00Z',
      resolved: false,
      replies: [],
    },
  ],
}

function renderLightbox(onVerdict = vi.fn()) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  const onOpenChange = vi.fn()
  render(
    <WorkbenchProviders locale="en" confirmDialog={false}>
      <QueryClientProvider client={queryClient}>
        <CompareLightbox
          open
          onOpenChange={onOpenChange}
          target={sampleTarget}
          onVerdict={onVerdict}
        />
      </QueryClientProvider>
    </WorkbenchProviders>,
  )
  return { onVerdict, onOpenChange }
}

describe('CompareLightbox (GKit v0.8.0 composition)', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
  })

  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('renders headerExtra status badge, sidePanel annotations, active footerExtra verdict, and toggleable pixelated stage', () => {
    const onVerdict = vi.fn()
    renderLightbox(onVerdict)

    expect(screen.getByText('Hero Idle')).toBeInTheDocument()
    expect(screen.getByText('sprites/hero_idle.png')).toBeInTheDocument()
    expect(screen.getByText('Approved')).toBeInTheDocument()

    // Annotations side panel is mounted inside AppCompareLightbox's sidePanel slot.
    expect(document.querySelector('[data-slot="compare-side-panel"]')).toBeInTheDocument()
    expect(screen.getByText('Check boot silhouette')).toBeInTheDocument()

    // Active status button reflects target.status via aria-pressed.
    const approveBtn = screen.getByRole('button', { name: 'Approve' })
    const reviseBtn = screen.getByRole('button', { name: 'Revise' })
    expect(approveBtn).toHaveAttribute('aria-pressed', 'true')
    expect(reviseBtn).toHaveAttribute('aria-pressed', 'false')

    fireEvent.click(reviseBtn)
    expect(onVerdict).toHaveBeenCalledWith('revise', { force: false })

    // MediaViewportCanvas controls image-rendering rather than hardcoding pixelated on <img>.
    const stages = screen.getAllByTestId('media-viewport-stage')
    expect(stages[0]).toHaveAttribute('data-pixelated', 'true')
    const pixelToggle = screen.getAllByRole('button', { name: /^Pixel$/i })[0]
    fireEvent.click(pixelToggle)
    expect(stages[0]).toHaveAttribute('data-pixelated', 'false')
    const imgs = document.querySelectorAll('[data-testid="media-viewport-stage"] img')
    for (const img of imgs) {
      expect(img.className).not.toContain('pixelated')
    }
  })

  it('uses GKit <4px drag guard on pin overlay (ignores drags, drops pin on short click)', () => {
    renderLightbox()

    const overlay = screen.getByTestId('compare-pin-overlay')
    vi.spyOn(overlay, 'getBoundingClientRect').mockReturnValue({
      left: 0,
      top: 0,
      width: 200,
      height: 100,
      right: 200,
      bottom: 100,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    })

    // Drag >= 4px must NOT add a pending pin.
    fireEvent.pointerDown(overlay, { pointerId: 1, button: 0, clientX: 20, clientY: 20 })
    fireEvent.pointerMove(overlay, { pointerId: 1, button: 0, clientX: 50, clientY: 20 })
    fireEvent.pointerUp(overlay, { pointerId: 1, button: 0, clientX: 50, clientY: 20 })
    expect(screen.queryByText(/Pin \(/)).not.toBeInTheDocument()

    // Click < 4px travel adds a pending pin.
    fireEvent.pointerDown(overlay, { pointerId: 2, button: 0, clientX: 100, clientY: 50 })
    fireEvent.pointerUp(overlay, { pointerId: 2, button: 0, clientX: 101, clientY: 50 })
    expect(screen.getByText('Pin (51%, 50%)')).toBeInTheDocument()
  })
})
