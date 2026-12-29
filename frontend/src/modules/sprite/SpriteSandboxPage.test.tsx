import { TooltipProvider, WorkbenchUiProvider } from '@gewuyou/gkit-ui'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as apiClient from '@/api/client'
import { useLocaleStore } from '@/locales'
import { SpriteSandboxPage } from './SpriteSandboxPage'

const TINY_PNG =
  'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=='

vi.mock('@/api/client', () => ({
  listSprites: vi.fn(),
  getSprite: vi.fn(),
  importSprite: vi.fn(),
  adjustSprite: vi.fn(),
  mirrorSpriteRow: vi.fn(),
  auditSprite: vi.fn(),
  createDelivery: vi.fn(),
  saveAssetFeedback: vi.fn(),
}))

function mockViewport(width: number) {
  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    value: vi.fn().mockImplementation((query: string) => {
      const minMatch = /min-width:\s*(\d+)px/.exec(query)
      const minPx = minMatch ? Number(minMatch[1]) : 0
      return {
        matches: width >= minPx,
        media: query,
        onchange: null,
        addListener: vi.fn(),
        removeListener: vi.fn(),
        addEventListener: vi.fn(),
        removeEventListener: vi.fn(),
        dispatchEvent: vi.fn(),
      }
    }),
  })
}

const sampleDetail: apiClient.SpriteDetailResponse = {
  id: 'scout-sheet',
  meta: {
    cols: 4,
    rows: 2,
    cellWidth: 64,
    cellHeight: 64,
    bottomPadRatio: 0.08,
    anchorXRatio: 0.5,
    anchorMode: 'foot',
    animations: { idle: 0, walk: 1 },
    fps: 9,
  },
  previewUrl: TINY_PNG,
  pngDataUrl: TINY_PNG,
  layerAudit: {
    size: [256, 128],
    s1BlackCorePx: 0,
    s1Mode: 'native_alpha',
    s2OrphanPx: 0,
    s2OrphanComponents: 0,
    s2TotalComponents: 8,
    s3StraightCuts: [],
    s3StraightCutCount: 0,
    s3MaxStraightCutPx: 0,
    s5DarkHaloPx: 0,
    s5Strict: false,
    passed: true,
    failures: [],
    advisories: [],
  },
  walkAudit: {
    rowIndex: 1,
    frameCount: 4,
    torsoJitterPx: 1.2,
    headYsPx: [12, 13, 12, 14],
    headBobRangePx: 2.0,
    legSpansPx: [10, 18, 11, 19],
    legSpanRangePx: 9.0,
    frontMinusBackLum: [4, -3, 5, -4],
    legLumSignFlips: 3,
    adjLegDiffs: [0.22, 0.24, 0.21],
    meanAdjLegDiff: 0.22,
    hasStrideAlternation: true,
    passed: true,
    failures: [],
  },
  feedback: {
    domain: 'sprite',
    targetId: 'scout-sheet',
    status: 'pending',
    notes: 'Check walk cadence',
    updatedAt: '2026-01-01T00:00:00Z',
  },
  filePath: '.gforge/sprites/scout-sheet.png',
  studioUrl: '/w/demo-game/sprites/scout-sheet',
}

function renderSpriteSandbox(width = 1600) {
  mockViewport(width)
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <TooltipProvider>
      <WorkbenchUiProvider locale="en">
        <QueryClientProvider client={queryClient}>
          <MemoryRouter initialEntries={['/w/demo-game/sprites/scout-sheet']}>
            <Routes>
              <Route path="/w/:slug/sprites/:spriteId" element={<SpriteSandboxPage />} />
            </Routes>
          </MemoryRouter>
        </QueryClientProvider>
      </WorkbenchUiProvider>
    </TooltipProvider>,
  )
}

describe('SpriteSandboxPage', () => {
  beforeEach(() => {
    useLocaleStore.getState().setLocale('en')
    vi.mocked(apiClient.listSprites).mockResolvedValue({
      sprites: [
        {
          id: 'scout-sheet',
          cols: 4,
          rows: 2,
          cellWidth: 64,
          cellHeight: 64,
          anchorMode: 'foot',
          layerAuditPassed: true,
          walkAuditPassed: true,
          feedbackStatus: 'pending',
          filePath: '.gforge/sprites/scout-sheet.png',
          studioUrl: '/w/demo-game/sprites/scout-sheet',
        },
      ],
    })
    vi.mocked(apiClient.getSprite).mockResolvedValue(structuredClone(sampleDetail))
    vi.mocked(apiClient.adjustSprite).mockResolvedValue(structuredClone(sampleDetail))
    vi.mocked(apiClient.mirrorSpriteRow).mockResolvedValue(structuredClone(sampleDetail))
    vi.mocked(apiClient.saveAssetFeedback).mockResolvedValue({
      domain: 'sprite',
      targetId: 'scout-sheet',
      status: 'approved',
      notes: 'Clean walk cycle',
      updatedAt: '2026-01-01T00:00:00Z',
    })
  })

  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('renders canvas sandbox, S1-S5 & walk gait metrics, and persists frame nudges', async () => {
    renderSpriteSandbox()

    expect(await screen.findByLabelText(/Sprite sandbox canvas scout-sheet/i)).toBeInTheDocument()
    expect(screen.getByText('Layer Integrity Audit (S1–S5)')).toBeInTheDocument()
    expect(screen.getByText('Bipedal Walk Gait Audit')).toBeInTheDocument()
    expect(screen.getByText('Alternating')).toBeInTheDocument()

    // Pause playback and select frame #0 before nudging by dX +1
    fireEvent.click(screen.getByRole('button', { name: /#0/i }))
    fireEvent.click(screen.getByRole('button', { name: /dX \+1/i }))
    fireEvent.click(screen.getByRole('button', { name: /Save Adjustments/i }))

    await waitFor(() => {
      expect(apiClient.adjustSprite).toHaveBeenCalledWith('demo-game', 'scout-sheet', {
        offsets: { '0:0': [1, 0] },
        excluded: [],
      })
    })
  })

  it('triggers row mirror and saves sprite review feedback', async () => {
    renderSpriteSandbox()
    await screen.findByLabelText(/Sprite sandbox canvas scout-sheet/i)

    const targetInput = screen.getByLabelText(/Target Row Name/i)
    fireEvent.change(targetInput, { target: { value: 'idle_left' } })
    fireEvent.click(screen.getByRole('button', { name: /Mirror Row/i }))

    await waitFor(() => {
      expect(apiClient.mirrorSpriteRow).toHaveBeenCalledWith('demo-game', 'scout-sheet', {
        sourceRow: 0,
        flipMode: 'horizontal',
        targetName: 'idle_left',
      })
    })

    const notesInput = screen.getByLabelText(/Reviewer Notes/i)
    fireEvent.change(notesInput, { target: { value: 'Clean walk cycle' } })
    fireEvent.click(screen.getByRole('button', { name: /Save Feedback/i }))

    await waitFor(() => {
      expect(apiClient.saveAssetFeedback).toHaveBeenCalledWith(
        'demo-game',
        'sprite',
        'scout-sheet',
        {
          status: 'pending',
          notes: 'Clean walk cycle',
        },
      )
    })
  })
})
